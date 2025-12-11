package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewEngine(t *testing.T) {
	tests := []struct {
		name        string
		options     *Options
		setup       func(string) error
		wantErr     bool
		errContains string
	}{
		{
			name:        "nil options",
			options:     nil,
			wantErr:     true,
			errContains: "options cannot be nil",
		},
		{
			name: "empty templates directory",
			options: &Options{
				TemplatesDir: "",
			},
			wantErr:     true,
			errContains: "templates directory cannot be empty",
		},
		{
			name: "non-existent templates directory",
			options: &Options{
				TemplatesDir: "/nonexistent/path",
			},
			wantErr:     true,
			errContains: "walking templates directory",
		},
		{
			name: "valid templates directory",
			options: &Options{
				TemplatesDir: "", // Will be set in test
			},
			setup: func(directory string) error {
				return os.WriteFile(filepath.Join(directory, "test.tmpl"), []byte("Hello {{ .Values.name }}"), 0644)
			},
			wantErr: false,
		},
		{
			name: "empty templates directory (no files)",
			options: &Options{
				TemplatesDir: "", // Will be set in test
			},
			wantErr: false,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var templatesDir string
			if testCase.options != nil && testCase.options.TemplatesDir == "" && !testCase.wantErr {
				templatesDir = t.TempDir()
				testCase.options.TemplatesDir = templatesDir
			}

			if testCase.setup != nil && templatesDir != "" {
				if err := testCase.setup(templatesDir); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
			}

			engine, err := NewEngine(testCase.options)
			if testCase.wantErr {
				if err == nil {
					t.Errorf("expected error, got nil")
				} else if testCase.errContains != "" && !strings.Contains(err.Error(), testCase.errContains) {
					t.Errorf("error %q does not contain %q", err.Error(), testCase.errContains)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if engine == nil {
				t.Error("expected non-nil engine")
			}
		})
	}
}

func TestEngineRender(t *testing.T) {
	templatesDir := t.TempDir()

	// Create test template
	templateContent := `Hello {{ .Values.name }}!
Environment: {{ .Values.environment }}
`
	if err := os.WriteFile(filepath.Join(templatesDir, "greeting.tmpl"), []byte(templateContent), 0644); err != nil {
		t.Fatalf("failed to write template: %v", err)
	}

	engine, err := NewEngine(&Options{TemplatesDir: templatesDir})
	if err != nil {
		t.Fatalf("failed to create engine: %v", err)
	}

	tests := []struct {
		name         string
		templateName string
		values       map[string]interface{}
		wantContains []string
		wantErr      bool
	}{
		{
			name:         "valid template with values",
			templateName: "greeting.tmpl",
			values: map[string]interface{}{
				"name":        "World",
				"environment": "production",
			},
			wantContains: []string{"Hello World!", "Environment: production"},
			wantErr:      false,
		},
		{
			name:         "template not found",
			templateName: "nonexistent.tmpl",
			values:       map[string]interface{}{},
			wantErr:      true,
		},
		{
			name:         "missing values (uses zero values)",
			templateName: "greeting.tmpl",
			values:       map[string]interface{}{},
			wantContains: []string{"Hello", "Environment"},
			wantErr:      false,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result, err := engine.Render(testCase.templateName, testCase.values)
			if testCase.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			for _, expected := range testCase.wantContains {
				if !strings.Contains(result, expected) {
					t.Errorf("result does not contain %q, got: %s", expected, result)
				}
			}
		})
	}
}

func TestEngineRenderAll(t *testing.T) {
	templatesDir := t.TempDir()

	// Create multiple templates
	templates := map[string]string{
		"template1.tmpl": "Template 1: {{ .Values.value }}",
		"template2.tmpl": "Template 2: {{ .Values.value | upper }}",
	}

	for name, content := range templates {
		if err := os.WriteFile(filepath.Join(templatesDir, name), []byte(content), 0644); err != nil {
			t.Fatalf("failed to write template %s: %v", name, err)
		}
	}

	engine, err := NewEngine(&Options{TemplatesDir: templatesDir})
	if err != nil {
		t.Fatalf("failed to create engine: %v", err)
	}

	values := map[string]interface{}{
		"value": "test",
	}

	results, err := engine.RenderAll(values)
	if err != nil {
		t.Fatalf("RenderAll failed: %v", err)
	}

	if len(results) != 2 {
		t.Errorf("expected 2 results, got %d", len(results))
	}

	if result, ok := results["template1.tmpl"]; !ok {
		t.Error("template1.tmpl not in results")
	} else if !strings.Contains(result, "Template 1: test") {
		t.Errorf("template1 result incorrect: %s", result)
	}

	if result, ok := results["template2.tmpl"]; !ok {
		t.Error("template2.tmpl not in results")
	} else if !strings.Contains(result, "Template 2: TEST") {
		t.Errorf("template2 result incorrect: %s", result)
	}
}

func TestEngineTemplateNames(t *testing.T) {
	templatesDir := t.TempDir()

	// Create templates
	templates := []string{"a.tmpl", "b.tmpl", "c.tmpl"}
	for _, name := range templates {
		if err := os.WriteFile(filepath.Join(templatesDir, name), []byte("content"), 0644); err != nil {
			t.Fatalf("failed to write template %s: %v", name, err)
		}
	}

	engine, err := NewEngine(&Options{TemplatesDir: templatesDir})
	if err != nil {
		t.Fatalf("failed to create engine: %v", err)
	}

	names := engine.TemplateNames()
	if len(names) != len(templates) {
		t.Errorf("expected %d template names, got %d", len(templates), len(names))
	}

	nameMap := make(map[string]bool)
	for _, name := range names {
		nameMap[name] = true
	}

	for _, expected := range templates {
		if !nameMap[expected] {
			t.Errorf("expected template name %q not found", expected)
		}
	}
}

func TestEngineNestedTemplates(t *testing.T) {
	templatesDir := t.TempDir()
	subDir := filepath.Join(templatesDir, "subdir")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatalf("failed to create subdir: %v", err)
	}

	// Create templates in nested structure
	if err := os.WriteFile(filepath.Join(templatesDir, "root.tmpl"), []byte("root"), 0644); err != nil {
		t.Fatalf("failed to write root template: %v", err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "nested.tmpl"), []byte("nested"), 0644); err != nil {
		t.Fatalf("failed to write nested template: %v", err)
	}

	engine, err := NewEngine(&Options{TemplatesDir: templatesDir})
	if err != nil {
		t.Fatalf("failed to create engine: %v", err)
	}

	names := engine.TemplateNames()
	if len(names) != 2 {
		t.Errorf("expected 2 templates, got %d", len(names))
	}

	// Check that nested template has correct path
	found := false
	for _, name := range names {
		if name == filepath.Join("subdir", "nested.tmpl") || name == "subdir/nested.tmpl" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("nested template path not found in %v", names)
	}
}

func TestEngineCustomDelimiters(t *testing.T) {
	templatesDir := t.TempDir()

	// Create template with custom delimiters
	templateContent := `Hello [[ .Values.name ]]!`
	if err := os.WriteFile(filepath.Join(templatesDir, "custom.tmpl"), []byte(templateContent), 0644); err != nil {
		t.Fatalf("failed to write template: %v", err)
	}

	engine, err := NewEngine(&Options{
		TemplatesDir:   templatesDir,
		LeftDelimiter:  "[[",
		RightDelimiter: "]]",
	})
	if err != nil {
		t.Fatalf("failed to create engine: %v", err)
	}

	result, err := engine.Render("custom.tmpl", map[string]interface{}{"name": "World"})
	if err != nil {
		t.Fatalf("render failed: %v", err)
	}

	if result != "Hello World!" {
		t.Errorf("expected 'Hello World!', got %q", result)
	}
}

// Test all template functions
func TestTemplateFunctions(t *testing.T) {
	templatesDir := t.TempDir()

	tests := []struct {
		name     string
		template string
		values   map[string]interface{}
		expected string
	}{
		{
			name:     "upper",
			template: `{{ "hello" | upper }}`,
			expected: "HELLO",
		},
		{
			name:     "lower",
			template: `{{ "HELLO" | lower }}`,
			expected: "hello",
		},
		{
			name:     "title",
			template: `{{ "hello world" | title }}`,
			expected: "Hello World",
		},
		{
			name:     "title single word",
			template: `{{ "hello" | title }}`,
			expected: "Hello",
		},
		{
			name:     "trim",
			template: `{{ "  hello  " | trim }}`,
			expected: "hello",
		},
		{
			name:     "trimPrefix",
			template: `{{ trimPrefix "helloworld" "hello" }}`,
			expected: "world",
		},
		{
			name:     "trimSuffix",
			template: `{{ trimSuffix "helloworld" "world" }}`,
			expected: "hello",
		},
		{
			name:     "replace",
			template: `{{ replace "o" "0" "hello" }}`,
			expected: "hell0",
		},
		{
			name:     "quote",
			template: `{{ quote "hello" }}`,
			expected: `"hello"`,
		},
		{
			name:     "squote",
			template: `{{ squote "hello" }}`,
			expected: `'hello'`,
		},
		{
			name:     "default with empty",
			template: `{{ default "default" "" }}`,
			expected: "default",
		},
		{
			name:     "default with value",
			template: `{{ default "default" "actual" }}`,
			expected: "actual",
		},
		{
			name:     "ternary true",
			template: `{{ ternary "yes" "no" true }}`,
			expected: "yes",
		},
		{
			name:     "ternary false",
			template: `{{ ternary "yes" "no" false }}`,
			expected: "no",
		},
		{
			name:     "empty string",
			template: `{{ if empty "" }}empty{{ else }}not empty{{ end }}`,
			expected: "empty",
		},
		{
			name:     "empty nil",
			template: `{{ if empty .Values.missing }}empty{{ else }}not empty{{ end }}`,
			expected: "empty",
		},
		{
			name:     "first",
			template: `{{ first .Values.items }}`,
			values:   map[string]interface{}{"items": []interface{}{"a", "b", "c"}},
			expected: "a",
		},
		{
			name:     "last",
			template: `{{ last .Values.items }}`,
			values:   map[string]interface{}{"items": []interface{}{"a", "b", "c"}},
			expected: "c",
		},
		{
			name:     "join",
			template: `{{ join "," .Values.items }}`,
			values:   map[string]interface{}{"items": []interface{}{"a", "b", "c"}},
			expected: "a,b,c",
		},
		{
			name:     "get",
			template: `{{ get .Values.data "key" }}`,
			values:   map[string]interface{}{"data": map[string]interface{}{"key": "value"}},
			expected: "value",
		},
		{
			name:     "hasKey true",
			template: `{{ if hasKey .Values.data "key" }}has{{ else }}no{{ end }}`,
			values:   map[string]interface{}{"data": map[string]interface{}{"key": "value"}},
			expected: "has",
		},
		{
			name:     "hasKey false",
			template: `{{ if hasKey .Values.data "missing" }}has{{ else }}no{{ end }}`,
			values:   map[string]interface{}{"data": map[string]interface{}{"key": "value"}},
			expected: "no",
		},
		{
			name:     "toString int",
			template: `{{ toString 42 }}`,
			expected: "42",
		},
		{
			name:     "toString float",
			template: `{{ toString 3.14 }}`,
			expected: "3.14",
		},
		{
			name:     "toString bool",
			template: `{{ toString true }}`,
			expected: "true",
		},
		{
			name:     "toInt string",
			template: `{{ toInt "42" }}`,
			expected: "42",
		},
		{
			name:     "toInt float",
			template: `{{ toInt 3.7 }}`,
			expected: "3",
		},
		{
			name:     "toBool string true",
			template: `{{ if toBool "true" }}yes{{ else }}no{{ end }}`,
			expected: "yes",
		},
		{
			name:     "toBool string false",
			template: `{{ if toBool "false" }}yes{{ else }}no{{ end }}`,
			expected: "no",
		},
		{
			name:     "toBool int nonzero",
			template: `{{ if toBool 1 }}yes{{ else }}no{{ end }}`,
			expected: "yes",
		},
		{
			name:     "toBool int zero",
			template: `{{ if toBool 0 }}yes{{ else }}no{{ end }}`,
			expected: "no",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			templatePath := filepath.Join(templatesDir, testCase.name+".tmpl")
			if err := os.WriteFile(templatePath, []byte(testCase.template), 0644); err != nil {
				t.Fatalf("failed to write template: %v", err)
			}

			engine, err := NewEngine(&Options{TemplatesDir: templatesDir})
			if err != nil {
				t.Fatalf("failed to create engine: %v", err)
			}

			values := testCase.values
			if values == nil {
				values = make(map[string]interface{})
			}

			result, err := engine.Render(testCase.name+".tmpl", values)
			if err != nil {
				t.Fatalf("render failed: %v", err)
			}

			result = strings.TrimSpace(result)
			if result != testCase.expected {
				t.Errorf("expected %q, got %q", testCase.expected, result)
			}

			// Clean up template file for next test
			os.Remove(templatePath)
		})
	}
}

func TestEmptyFunction(t *testing.T) {
	tests := []struct {
		name     string
		value    interface{}
		expected bool
	}{
		{"nil", nil, true},
		{"empty string", "", true},
		{"non-empty string", "hello", false},
		{"false bool", false, true},
		{"true bool", true, false},
		{"zero int", 0, true},
		{"non-zero int", 42, false},
		{"zero float", 0.0, true},
		{"non-zero float", 3.14, false},
		{"empty slice", []interface{}{}, true},
		{"non-empty slice", []interface{}{"a"}, false},
		{"empty map", map[string]interface{}{}, true},
		{"non-empty map", map[string]interface{}{"key": "value"}, false},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result := empty(testCase.value)
			if result != testCase.expected {
				t.Errorf("empty(%v) = %v, want %v", testCase.value, result, testCase.expected)
			}
		})
	}
}

func TestFirstLastWithEmptySlice(t *testing.T) {
	if result := first([]interface{}{}); result != nil {
		t.Errorf("first of empty slice should be nil, got %v", result)
	}
	if result := last([]interface{}{}); result != nil {
		t.Errorf("last of empty slice should be nil, got %v", result)
	}
}

func TestFirstLastWithStringSlice(t *testing.T) {
	slice := []string{"a", "b", "c"}
	if result := first(slice); result != "a" {
		t.Errorf("first of string slice should be 'a', got %v", result)
	}
	if result := last(slice); result != "c" {
		t.Errorf("last of string slice should be 'c', got %v", result)
	}
}

func TestJoinWithStringSlice(t *testing.T) {
	slice := []string{"a", "b", "c"}
	result := join(",", slice)
	if result != "a,b,c" {
		t.Errorf("expected 'a,b,c', got %q", result)
	}
}

func TestGetAndHasKeyWithNilMap(t *testing.T) {
	if result := get(nil, "key"); result != nil {
		t.Errorf("get from nil map should return nil, got %v", result)
	}
	if result := hasKey(nil, "key"); result != false {
		t.Errorf("hasKey from nil map should return false, got %v", result)
	}
}

func TestToStringVariousTypes(t *testing.T) {
	tests := []struct {
		value    interface{}
		expected string
	}{
		{nil, ""},
		{"hello", "hello"},
		{42, "42"},
		{int64(100), "100"},
		{3.14, "3.14"},
		{true, "true"},
		{false, "false"},
	}

	for _, testCase := range tests {
		result := toString(testCase.value)
		if result != testCase.expected {
			t.Errorf("toString(%v) = %q, want %q", testCase.value, result, testCase.expected)
		}
	}
}

func TestToIntVariousTypes(t *testing.T) {
	tests := []struct {
		value    interface{}
		expected int
	}{
		{nil, 0},
		{42, 42},
		{int64(100), 100},
		{3.7, 3},
		{"42", 42},
		{true, 1},
		{false, 0},
		{"invalid", 0},
	}

	for _, testCase := range tests {
		result := toInt(testCase.value)
		if result != testCase.expected {
			t.Errorf("toInt(%v) = %d, want %d", testCase.value, result, testCase.expected)
		}
	}
}

func TestToBoolVariousTypes(t *testing.T) {
	tests := []struct {
		value    interface{}
		expected bool
	}{
		{nil, false},
		{true, true},
		{false, false},
		{"true", true},
		{"false", false},
		{"1", true},
		{"0", false},
		{3.14, true},
		{0.0, false},
	}

	for _, testCase := range tests {
		result := toBool(testCase.value)
		if result != testCase.expected {
			t.Errorf("toBool(%v) = %v, want %v", testCase.value, result, testCase.expected)
		}
	}
}

func TestInvalidTemplateSyntax(t *testing.T) {
	templatesDir := t.TempDir()

	// Create template with invalid syntax
	invalidTemplate := `{{ .Values.name }`
	if err := os.WriteFile(filepath.Join(templatesDir, "invalid.tmpl"), []byte(invalidTemplate), 0644); err != nil {
		t.Fatalf("failed to write template: %v", err)
	}

	_, err := NewEngine(&Options{TemplatesDir: templatesDir})
	if err == nil {
		t.Error("expected error for invalid template syntax, got nil")
	}
}