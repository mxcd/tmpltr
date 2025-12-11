package tmpltr

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadValues(t *testing.T) {
	tempDir := t.TempDir()

	// Create test values files
	baseContent := `
appName: TestApp
environment: development
`
	overrideContent := `
environment: production
newKey: newValue
`

	baseFile := filepath.Join(tempDir, "base.yaml")
	overrideFile := filepath.Join(tempDir, "override.yaml")

	if err := os.WriteFile(baseFile, []byte(baseContent), 0644); err != nil {
		t.Fatalf("failed to write base file: %v", err)
	}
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
				if values["appName"] != "TestApp" {
					t.Errorf("expected appName 'TestApp', got %v", values["appName"])
				}
				if values["environment"] != "development" {
					t.Errorf("expected environment 'development', got %v", values["environment"])
				}
			},
		},
		{
			name:  "multiple files with merge",
			paths: []string{baseFile, overrideFile},
			validate: func(t *testing.T, values map[string]interface{}) {
				if values["appName"] != "TestApp" {
					t.Errorf("expected appName 'TestApp', got %v", values["appName"])
				}
				if values["environment"] != "production" {
					t.Errorf("expected environment 'production', got %v", values["environment"])
				}
				if values["newKey"] != "newValue" {
					t.Errorf("expected newKey 'newValue', got %v", values["newKey"])
				}
			},
		},
		{
			name:  "no files",
			paths: []string{},
			validate: func(t *testing.T, values map[string]interface{}) {
				if len(values) != 0 {
					t.Errorf("expected empty map, got %v", values)
				}
			},
		},
		{
			name:    "non-existent file",
			paths:   []string{"/nonexistent/file.yaml"},
			wantErr: true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			values, err := LoadValues(testCase.paths...)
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

func TestMergeValues(t *testing.T) {
	tests := []struct {
		name     string
		maps     []map[string]interface{}
		expected map[string]interface{}
	}{
		{
			name:     "empty inputs",
			maps:     []map[string]interface{}{},
			expected: map[string]interface{}{},
		},
		{
			name: "single map",
			maps: []map[string]interface{}{
				{"key": "value"},
			},
			expected: map[string]interface{}{
				"key": "value",
			},
		},
		{
			name: "multiple maps with override",
			maps: []map[string]interface{}{
				{"key": "first", "only1": "value1"},
				{"key": "second", "only2": "value2"},
				{"key": "third"},
			},
			expected: map[string]interface{}{
				"key":   "third",
				"only1": "value1",
				"only2": "value2",
			},
		},
		{
			name: "deep merge",
			maps: []map[string]interface{}{
				{
					"database": map[string]interface{}{
						"host": "localhost",
						"port": 5432,
					},
				},
				{
					"database": map[string]interface{}{
						"host":     "prod-db",
						"replicas": 3,
					},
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
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result := MergeValues(testCase.maps...)
			if !reflect.DeepEqual(result, testCase.expected) {
				t.Errorf("expected %v, got %v", testCase.expected, result)
			}
		})
	}
}

func TestRender(t *testing.T) {
	tempDir := t.TempDir()
	templatesDir := filepath.Join(tempDir, "templates")
	if err := os.MkdirAll(templatesDir, 0755); err != nil {
		t.Fatalf("failed to create templates directory: %v", err)
	}

	// Create test templates
	template1 := `Hello {{ .Values.name }}!`
	template2 := `Environment: {{ .Values.environment }}`

	if err := os.WriteFile(filepath.Join(templatesDir, "greeting.tmpl"), []byte(template1), 0644); err != nil {
		t.Fatalf("failed to write template1: %v", err)
	}
	if err := os.WriteFile(filepath.Join(templatesDir, "env.tmpl"), []byte(template2), 0644); err != nil {
		t.Fatalf("failed to write template2: %v", err)
	}

	// Create values file
	valuesContent := `
name: World
environment: production
`
	valuesFile := filepath.Join(tempDir, "values.yaml")
	if err := os.WriteFile(valuesFile, []byte(valuesContent), 0644); err != nil {
		t.Fatalf("failed to write values file: %v", err)
	}

	tests := []struct {
		name         string
		options      *RenderOptions
		wantContains map[string][]string
		wantErr      bool
	}{
		{
			name: "render with value files",
			options: &RenderOptions{
				TemplatesDir: templatesDir,
				ValueFiles:   []string{valuesFile},
			},
			wantContains: map[string][]string{
				"greeting.tmpl": {"Hello World!"},
				"env.tmpl":      {"Environment: production"},
			},
		},
		{
			name: "render with inline values",
			options: &RenderOptions{
				TemplatesDir: templatesDir,
				Values: map[string]interface{}{
					"name":        "Test",
					"environment": "staging",
				},
			},
			wantContains: map[string][]string{
				"greeting.tmpl": {"Hello Test!"},
				"env.tmpl":      {"Environment: staging"},
			},
		},
		{
			name: "render with merged values",
			options: &RenderOptions{
				TemplatesDir: templatesDir,
				ValueFiles:   []string{valuesFile},
				Values: map[string]interface{}{
					"environment": "staging", // Override file value
				},
			},
			wantContains: map[string][]string{
				"greeting.tmpl": {"Hello World!"},
				"env.tmpl":      {"Environment: staging"},
			},
		},
		{
			name: "render with nil options",
			options: &RenderOptions{
				TemplatesDir: templatesDir,
			},
			wantContains: map[string][]string{
				"greeting.tmpl": {"Hello"},
				"env.tmpl":      {"Environment"},
			},
		},
		{
			name: "non-existent templates directory",
			options: &RenderOptions{
				TemplatesDir: "/nonexistent/templates",
			},
			wantErr: true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			results, err := Render(testCase.options)
			if testCase.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			for templateName, expectedContents := range testCase.wantContains {
				result, ok := results[templateName]
				if !ok {
					t.Errorf("template %q not in results", templateName)
					continue
				}
				for _, expected := range expectedContents {
					if !strings.Contains(result, expected) {
						t.Errorf("template %q result does not contain %q, got: %s", templateName, expected, result)
					}
				}
			}
		})
	}
}

func TestRenderTemplate(t *testing.T) {
	tempDir := t.TempDir()
	templatesDir := filepath.Join(tempDir, "templates")
	if err := os.MkdirAll(templatesDir, 0755); err != nil {
		t.Fatalf("failed to create templates directory: %v", err)
	}

	// Create test template
	templateContent := `Hello {{ .Values.name }}!`
	if err := os.WriteFile(filepath.Join(templatesDir, "greeting.tmpl"), []byte(templateContent), 0644); err != nil {
		t.Fatalf("failed to write template: %v", err)
	}

	tests := []struct {
		name         string
		options      *RenderOptions
		templateName string
		wantContains string
		wantErr      bool
	}{
		{
			name: "render single template",
			options: &RenderOptions{
				TemplatesDir: templatesDir,
				Values:       map[string]interface{}{"name": "World"},
			},
			templateName: "greeting.tmpl",
			wantContains: "Hello World!",
		},
		{
			name: "render non-existent template",
			options: &RenderOptions{
				TemplatesDir: templatesDir,
			},
			templateName: "nonexistent.tmpl",
			wantErr:      true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			result, err := RenderTemplate(testCase.options, testCase.templateName)
			if testCase.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !strings.Contains(result, testCase.wantContains) {
				t.Errorf("result does not contain %q, got: %s", testCase.wantContains, result)
			}
		})
	}
}

func TestRenderWithManifest(t *testing.T) {
	tempDir := t.TempDir()
	templatesDir := filepath.Join(tempDir, "templates")
	if err := os.MkdirAll(templatesDir, 0755); err != nil {
		t.Fatalf("failed to create templates directory: %v", err)
	}

	// Create template
	templateContent := `name: {{ .Values.appName }}`
	if err := os.WriteFile(filepath.Join(templatesDir, "config.tmpl"), []byte(templateContent), 0644); err != nil {
		t.Fatalf("failed to write template: %v", err)
	}

	// Create values file
	valuesContent := `
appName: TestApp
environment: development
`
	valuesFile := filepath.Join(tempDir, "values.yaml")
	if err := os.WriteFile(valuesFile, []byte(valuesContent), 0644); err != nil {
		t.Fatalf("failed to write values file: %v", err)
	}

	// Create manifest
	manifestContent := `
values:
  - values.yaml
renderings:
  - template: config.tmpl
    output: ./output/config.yaml
groups:
  - name: production
    renderings:
      - template: config.tmpl
        output: ./output/prod/config.yaml
`
	manifestPath := filepath.Join(tempDir, "manifest.yaml")
	if err := os.WriteFile(manifestPath, []byte(manifestContent), 0644); err != nil {
		t.Fatalf("failed to write manifest: %v", err)
	}

	tests := []struct {
		name          string
		options       *ManifestOptions
		expectedTasks int
		validate      func(*testing.T, []RenderTask)
		wantErr       bool
	}{
		{
			name: "basic manifest",
			options: &ManifestOptions{
				ManifestPath: manifestPath,
			},
			expectedTasks: 2, // One root rendering + one group rendering
			validate: func(t *testing.T, tasks []RenderTask) {
				for _, task := range tasks {
					if task.Values["appName"] != "TestApp" {
						t.Errorf("expected appName 'TestApp', got %v", task.Values["appName"])
					}
				}
			},
		},
		{
			name: "manifest with override values",
			options: &ManifestOptions{
				ManifestPath: manifestPath,
				Values: map[string]interface{}{
					"appName": "OverrideApp",
				},
			},
			expectedTasks: 2,
			validate: func(t *testing.T, tasks []RenderTask) {
				for _, task := range tasks {
					if task.Values["appName"] != "OverrideApp" {
						t.Errorf("expected appName 'OverrideApp', got %v", task.Values["appName"])
					}
				}
			},
		},
		{
			name: "non-existent manifest",
			options: &ManifestOptions{
				ManifestPath: "/nonexistent/manifest.yaml",
			},
			wantErr: true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			tasks, err := RenderWithManifest(testCase.options)
			if testCase.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if len(tasks) != testCase.expectedTasks {
				t.Errorf("expected %d tasks, got %d", testCase.expectedTasks, len(tasks))
			}

			if testCase.validate != nil {
				testCase.validate(t, tasks)
			}
		})
	}
}

func TestRenderWithNilOptions(t *testing.T) {
	// Test that Render handles nil options gracefully
	_, err := Render(nil)
	if err == nil {
		t.Log("Render with nil options returned nil error (acceptable for empty templates)")
	}
}

func TestRenderTemplateWithNilOptions(t *testing.T) {
	// Test that RenderTemplate handles nil options gracefully
	_, err := RenderTemplate(nil, "test.tmpl")
	if err == nil {
		t.Log("RenderTemplate with nil options returned nil error (acceptable)")
	}
}

func TestRenderWithManifestNilOptions(t *testing.T) {
	// Test that RenderWithManifest handles nil options gracefully
	_, err := RenderWithManifest(nil)
	if err == nil {
		t.Error("expected error for nil manifest options, got nil")
	}
}

func TestRenderTaskStructure(t *testing.T) {
	task := RenderTask{
		Template: "test.tmpl",
		Output:   "./output/test.yaml",
		Values: map[string]interface{}{
			"key": "value",
		},
	}

	if task.Template != "test.tmpl" {
		t.Errorf("unexpected Template: %s", task.Template)
	}
	if task.Output != "./output/test.yaml" {
		t.Errorf("unexpected Output: %s", task.Output)
	}
	if task.Values["key"] != "value" {
		t.Errorf("unexpected Values: %v", task.Values)
	}
}

func TestRenderOptionsStructure(t *testing.T) {
	options := RenderOptions{
		TemplatesDir: "./templates",
		ValueFiles:   []string{"values.yaml"},
		Values: map[string]interface{}{
			"key": "value",
		},
	}

	if options.TemplatesDir != "./templates" {
		t.Errorf("unexpected TemplatesDir: %s", options.TemplatesDir)
	}
	if len(options.ValueFiles) != 1 {
		t.Errorf("unexpected ValueFiles length: %d", len(options.ValueFiles))
	}
	if options.Values["key"] != "value" {
		t.Errorf("unexpected Values: %v", options.Values)
	}
}

func TestManifestOptionsStructure(t *testing.T) {
	options := ManifestOptions{
		ManifestPath: "./manifest.yaml",
		ValueFiles:   []string{"values.yaml"},
		Values: map[string]interface{}{
			"key": "value",
		},
	}

	if options.ManifestPath != "./manifest.yaml" {
		t.Errorf("unexpected ManifestPath: %s", options.ManifestPath)
	}
	if len(options.ValueFiles) != 1 {
		t.Errorf("unexpected ValueFiles length: %d", len(options.ValueFiles))
	}
	if options.Values["key"] != "value" {
		t.Errorf("unexpected Values: %v", options.Values)
	}
}

func TestRenderWithValueFilesError(t *testing.T) {
	tempDir := t.TempDir()
	templatesDir := filepath.Join(tempDir, "templates")
	if err := os.MkdirAll(templatesDir, 0755); err != nil {
		t.Fatalf("failed to create templates directory: %v", err)
	}

	// Create a template
	if err := os.WriteFile(filepath.Join(templatesDir, "test.tmpl"), []byte("test"), 0644); err != nil {
		t.Fatalf("failed to write template: %v", err)
	}

	// Test with non-existent value file
	options := &RenderOptions{
		TemplatesDir: templatesDir,
		ValueFiles:   []string{"/nonexistent/values.yaml"},
	}

	_, err := Render(options)
	if err == nil {
		t.Error("expected error for non-existent value file, got nil")
	}
}

func TestRenderTemplateWithValueFilesError(t *testing.T) {
	tempDir := t.TempDir()
	templatesDir := filepath.Join(tempDir, "templates")
	if err := os.MkdirAll(templatesDir, 0755); err != nil {
		t.Fatalf("failed to create templates directory: %v", err)
	}

	// Create a template
	if err := os.WriteFile(filepath.Join(templatesDir, "test.tmpl"), []byte("test"), 0644); err != nil {
		t.Fatalf("failed to write template: %v", err)
	}

	// Test with non-existent value file
	options := &RenderOptions{
		TemplatesDir: templatesDir,
		ValueFiles:   []string{"/nonexistent/values.yaml"},
	}

	_, err := RenderTemplate(options, "test.tmpl")
	if err == nil {
		t.Error("expected error for non-existent value file, got nil")
	}
}

func TestRenderWithManifestValueFilesError(t *testing.T) {
	tempDir := t.TempDir()

	// Create a simple manifest
	manifestContent := `
renderings:
  - template: test.tmpl
    output: ./output/test.yaml
`
	manifestPath := filepath.Join(tempDir, "manifest.yaml")
	if err := os.WriteFile(manifestPath, []byte(manifestContent), 0644); err != nil {
		t.Fatalf("failed to write manifest: %v", err)
	}

	// Test with non-existent value file
	options := &ManifestOptions{
		ManifestPath: manifestPath,
		ValueFiles:   []string{"/nonexistent/values.yaml"},
	}

	_, err := RenderWithManifest(options)
	if err == nil {
		t.Error("expected error for non-existent value file, got nil")
	}
}