package values

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadFile(t *testing.T) {
	tests := []struct {
		name        string
		content     string
		wantErr     bool
		errContains string
		validate    func(*testing.T, map[string]interface{})
	}{
		{
			name: "valid YAML",
			content: `
appName: TestApp
version: "1.0.0"
database:
  host: localhost
  port: 5432
`,
			wantErr: false,
			validate: func(t *testing.T, values map[string]interface{}) {
				if values["appName"] != "TestApp" {
					t.Errorf("expected appName 'TestApp', got %v", values["appName"])
				}
				if values["version"] != "1.0.0" {
					t.Errorf("expected version '1.0.0', got %v", values["version"])
				}
				database, ok := values["database"].(map[string]interface{})
				if !ok {
					t.Fatalf("expected database to be a map")
				}
				if database["host"] != "localhost" {
					t.Errorf("expected database.host 'localhost', got %v", database["host"])
				}
				if database["port"] != 5432 {
					t.Errorf("expected database.port 5432, got %v", database["port"])
				}
			},
		},
		{
			name:    "empty file",
			content: "",
			wantErr: false,
			validate: func(t *testing.T, values map[string]interface{}) {
				if len(values) != 0 {
					t.Errorf("expected empty map, got %v", values)
				}
			},
		},
		{
			name: "YAML with lists",
			content: `
items:
  - first
  - second
  - third
`,
			wantErr: false,
			validate: func(t *testing.T, values map[string]interface{}) {
				items, ok := values["items"].([]interface{})
				if !ok {
					t.Fatalf("expected items to be a list")
				}
				if len(items) != 3 {
					t.Errorf("expected 3 items, got %d", len(items))
				}
			},
		},
		{
			name: "invalid YAML",
			content: `
key: [invalid
`,
			wantErr:     true,
			errContains: "parsing YAML",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			tempDir := t.TempDir()
			filePath := filepath.Join(tempDir, "values.yaml")
			if err := os.WriteFile(filePath, []byte(testCase.content), 0644); err != nil {
				t.Fatalf("failed to write test file: %v", err)
			}

			values, err := LoadFile(filePath)
			if testCase.wantErr {
				if err == nil {
					t.Errorf("expected error, got nil")
				} else if testCase.errContains != "" && !containsString(err.Error(), testCase.errContains) {
					t.Errorf("error %q does not contain %q", err.Error(), testCase.errContains)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if testCase.validate != nil {
				testCase.validate(t, values)
			}
		})
	}
}

func TestLoadFileNotFound(t *testing.T) {
	_, err := LoadFile("/nonexistent/path/values.yaml")
	if err == nil {
		t.Error("expected error for non-existent file, got nil")
	}
}

func TestLoadFiles(t *testing.T) {
	tempDir := t.TempDir()

	// Create base values file
	baseContent := `
appName: BaseApp
environment: development
database:
  host: localhost
  port: 5432
`
	baseFile := filepath.Join(tempDir, "base.yaml")
	if err := os.WriteFile(baseFile, []byte(baseContent), 0644); err != nil {
		t.Fatalf("failed to write base file: %v", err)
	}

	// Create override values file
	overrideContent := `
environment: production
database:
  host: prod-db.example.com
  replicas: 3
`
	overrideFile := filepath.Join(tempDir, "override.yaml")
	if err := os.WriteFile(overrideFile, []byte(overrideContent), 0644); err != nil {
		t.Fatalf("failed to write override file: %v", err)
	}

	tests := []struct {
		name     string
		paths    []string
		validate func(*testing.T, map[string]interface{})
		wantErr  bool
	}{
		{
			name:  "single file",
			paths: []string{baseFile},
			validate: func(t *testing.T, values map[string]interface{}) {
				if values["appName"] != "BaseApp" {
					t.Errorf("expected appName 'BaseApp', got %v", values["appName"])
				}
			},
		},
		{
			name:  "multiple files with override",
			paths: []string{baseFile, overrideFile},
			validate: func(t *testing.T, values map[string]interface{}) {
				// appName should be from base
				if values["appName"] != "BaseApp" {
					t.Errorf("expected appName 'BaseApp', got %v", values["appName"])
				}
				// environment should be overridden
				if values["environment"] != "production" {
					t.Errorf("expected environment 'production', got %v", values["environment"])
				}
				// database should be merged
				database, ok := values["database"].(map[string]interface{})
				if !ok {
					t.Fatalf("expected database to be a map")
				}
				if database["host"] != "prod-db.example.com" {
					t.Errorf("expected database.host 'prod-db.example.com', got %v", database["host"])
				}
				if database["port"] != 5432 {
					t.Errorf("expected database.port 5432, got %v", database["port"])
				}
				if database["replicas"] != 3 {
					t.Errorf("expected database.replicas 3, got %v", database["replicas"])
				}
			},
		},
		{
			name:  "empty paths list",
			paths: []string{},
			validate: func(t *testing.T, values map[string]interface{}) {
				if len(values) != 0 {
					t.Errorf("expected empty map, got %v", values)
				}
			},
		},
		{
			name:    "non-existent file in list",
			paths:   []string{baseFile, "/nonexistent.yaml"},
			wantErr: true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			values, err := LoadFiles(testCase.paths)
			if testCase.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if testCase.validate != nil {
				testCase.validate(t, values)
			}
		})
	}
}

func TestMerge(t *testing.T) {
	tests := []struct {
		name     string
		base     map[string]interface{}
		override map[string]interface{}
		expected map[string]interface{}
	}{
		{
			name:     "empty maps",
			base:     map[string]interface{}{},
			override: map[string]interface{}{},
			expected: map[string]interface{}{},
		},
		{
			name: "empty base",
			base: map[string]interface{}{},
			override: map[string]interface{}{
				"key": "value",
			},
			expected: map[string]interface{}{
				"key": "value",
			},
		},
		{
			name: "empty override",
			base: map[string]interface{}{
				"key": "value",
			},
			override: map[string]interface{}{},
			expected: map[string]interface{}{
				"key": "value",
			},
		},
		{
			name: "simple override",
			base: map[string]interface{}{
				"key": "base",
			},
			override: map[string]interface{}{
				"key": "override",
			},
			expected: map[string]interface{}{
				"key": "override",
			},
		},
		{
			name: "deep merge nested maps",
			base: map[string]interface{}{
				"database": map[string]interface{}{
					"host": "localhost",
					"port": 5432,
				},
			},
			override: map[string]interface{}{
				"database": map[string]interface{}{
					"host":     "prod-db",
					"replicas": 3,
				},
			},
			expected: map[string]interface{}{
				"database": map[string]interface{}{
					"host":     "prod-db",
					"port":     5432,
					"replicas": 3,
				},
			},
		},
		{
			name: "override replaces non-map with map",
			base: map[string]interface{}{
				"key": "string-value",
			},
			override: map[string]interface{}{
				"key": map[string]interface{}{
					"nested": "value",
				},
			},
			expected: map[string]interface{}{
				"key": map[string]interface{}{
					"nested": "value",
				},
			},
		},
		{
			name: "override replaces map with non-map",
			base: map[string]interface{}{
				"key": map[string]interface{}{
					"nested": "value",
				},
			},
			override: map[string]interface{}{
				"key": "string-value",
			},
			expected: map[string]interface{}{
				"key": "string-value",
			},
		},
		{
			name: "arrays are replaced not merged",
			base: map[string]interface{}{
				"items": []interface{}{"a", "b"},
			},
			override: map[string]interface{}{
				"items": []interface{}{"c", "d", "e"},
			},
			expected: map[string]interface{}{
				"items": []interface{}{"c", "d", "e"},
			},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result := Merge(testCase.base, testCase.override)
			if !reflect.DeepEqual(result, testCase.expected) {
				t.Errorf("Merge result mismatch.\nExpected: %v\nGot: %v", testCase.expected, result)
			}
		})
	}
}

func TestMergeDoesNotModifyOriginal(t *testing.T) {
	base := map[string]interface{}{
		"key": "base",
		"nested": map[string]interface{}{
			"inner": "base-inner",
		},
	}
	override := map[string]interface{}{
		"key": "override",
	}

	result := Merge(base, override)

	// Modify result
	result["key"] = "modified"
	result["nested"].(map[string]interface{})["inner"] = "modified-inner"

	// Original should be unchanged
	if base["key"] != "base" {
		t.Errorf("base key was modified")
	}
	if base["nested"].(map[string]interface{})["inner"] != "base-inner" {
		t.Errorf("base nested value was modified")
	}
}

func TestDeepCopy(t *testing.T) {
	original := map[string]interface{}{
		"string": "value",
		"number": 42,
		"nested": map[string]interface{}{
			"key": "nestedValue",
		},
		"list": []interface{}{"a", "b", "c"},
	}

	copied := deepCopy(original).(map[string]interface{})

	// Modify original
	original["string"] = "modified"
	original["nested"].(map[string]interface{})["key"] = "modifiedNested"
	original["list"].([]interface{})[0] = "modified"

	// Check copy is unchanged
	if copied["string"] != "value" {
		t.Errorf("expected string 'value', got %v", copied["string"])
	}
	if copied["nested"].(map[string]interface{})["key"] != "nestedValue" {
		t.Errorf("expected nested.key 'nestedValue', got %v", copied["nested"].(map[string]interface{})["key"])
	}
	if copied["list"].([]interface{})[0] != "a" {
		t.Errorf("expected list[0] 'a', got %v", copied["list"].([]interface{})[0])
	}
}

func TestDeepCopyNil(t *testing.T) {
	result := deepCopy(nil)
	if result != nil {
		t.Errorf("expected nil, got %v", result)
	}
}

func TestDeepCopyPrimitives(t *testing.T) {
	// Primitives should be returned as-is
	if deepCopy("string") != "string" {
		t.Error("string copy failed")
	}
	if deepCopy(42) != 42 {
		t.Error("int copy failed")
	}
	if deepCopy(3.14) != 3.14 {
		t.Error("float copy failed")
	}
	if deepCopy(true) != true {
		t.Error("bool copy failed")
	}
}

func TestFindValuesFile(t *testing.T) {
	tests := []struct {
		name       string
		files      []string
		expectFile string
	}{
		{
			name:       "values.yaml exists",
			files:      []string{"values.yaml"},
			expectFile: "values.yaml",
		},
		{
			name:       "values.yml exists",
			files:      []string{"values.yml"},
			expectFile: "values.yml",
		},
		{
			name:       "values.yaml preferred over values.yml",
			files:      []string{"values.yaml", "values.yml"},
			expectFile: "values.yaml",
		},
		{
			name:       "no values file",
			files:      []string{"other.yaml"},
			expectFile: "",
		},
		{
			name:       "empty directory",
			files:      []string{},
			expectFile: "",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			tempDir := t.TempDir()
			for _, file := range testCase.files {
				if err := os.WriteFile(filepath.Join(tempDir, file), []byte("key: value"), 0644); err != nil {
					t.Fatalf("failed to write file: %v", err)
				}
			}

			result, err := FindValuesFile(tempDir)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if testCase.expectFile == "" {
				if result != "" {
					t.Errorf("expected empty result, got %q", result)
				}
			} else {
				expectedPath := filepath.Join(tempDir, testCase.expectFile)
				if result != expectedPath {
					t.Errorf("expected %q, got %q", expectedPath, result)
				}
			}
		})
	}
}

func TestFindValuesFileNonExistentDirectory(t *testing.T) {
	_, err := FindValuesFile("/nonexistent/directory")
	if err == nil {
		// This may not error on all systems - just checking it doesn't panic
		t.Log("FindValuesFile returned no error for non-existent directory")
	}
}

func TestIsYAMLFile(t *testing.T) {
	tests := []struct {
		path     string
		expected bool
	}{
		{"file.yaml", true},
		{"file.yml", true},
		{"file.json", false},
		{"file.txt", false},
		{"file", false},
		{"path/to/file.yaml", true},
		{"file.YAML", false}, // case sensitive
	}

	for _, testCase := range tests {
		t.Run(testCase.path, func(t *testing.T) {
			result := IsYAMLFile(testCase.path)
			if result != testCase.expected {
				t.Errorf("IsYAMLFile(%q) = %v, want %v", testCase.path, result, testCase.expected)
			}
		})
	}
}

func TestResolveValueFiles(t *testing.T) {
	tempDir := t.TempDir()

	// Create a values file
	valuesFile := filepath.Join(tempDir, "values.yaml")
	if err := os.WriteFile(valuesFile, []byte("key: value"), 0644); err != nil {
		t.Fatalf("failed to write values file: %v", err)
	}

	// Create a subdirectory with values file
	subDir := filepath.Join(tempDir, "subdir")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatalf("failed to create subdir: %v", err)
	}
	subValuesFile := filepath.Join(subDir, "values.yaml")
	if err := os.WriteFile(subValuesFile, []byte("sub: value"), 0644); err != nil {
		t.Fatalf("failed to write sub values file: %v", err)
	}

	// Create a directory without values file
	emptyDir := filepath.Join(tempDir, "empty")
	if err := os.MkdirAll(emptyDir, 0755); err != nil {
		t.Fatalf("failed to create empty dir: %v", err)
	}

	tests := []struct {
		name     string
		paths    []string
		expected []string
		wantErr  bool
	}{
		{
			name:     "direct file paths",
			paths:    []string{valuesFile},
			expected: []string{valuesFile},
		},
		{
			name:     "directory with values file",
			paths:    []string{subDir},
			expected: []string{subValuesFile},
		},
		{
			name:     "mixed paths",
			paths:    []string{valuesFile, subDir},
			expected: []string{valuesFile, subValuesFile},
		},
		{
			name:    "directory without values file",
			paths:   []string{emptyDir},
			wantErr: true,
		},
		{
			name:    "non-existent path",
			paths:   []string{"/nonexistent/path"},
			wantErr: true,
		},
		{
			name:     "empty paths",
			paths:    []string{},
			expected: nil,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result, err := ResolveValueFiles(testCase.paths)
			if testCase.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !reflect.DeepEqual(result, testCase.expected) {
				t.Errorf("expected %v, got %v", testCase.expected, result)
			}
		})
	}
}

// containsString checks if s contains substr
func containsString(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}