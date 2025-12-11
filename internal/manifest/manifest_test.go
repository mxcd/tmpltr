package manifest

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadManifest(t *testing.T) {
	tests := []struct {
		name        string
		content     string
		wantErr     bool
		errContains string
		validate    func(*testing.T, *Manifest)
	}{
		{
			name: "valid manifest with all fields",
			content: `
values:
  - base-values.yaml
  - common.yaml
renderings:
  - template: config.yaml.tmpl
    output: ./output/config.yaml
groups:
  - name: production
    values:
      - prod-values.yaml
    renderings:
      - template: deployment.yaml.tmpl
        output: ./output/prod/deployment.yaml
`,
			wantErr: false,
			validate: func(t *testing.T, m *Manifest) {
				if len(m.Values) != 2 {
					t.Errorf("expected 2 values, got %d", len(m.Values))
				}
				if len(m.Renderings) != 1 {
					t.Errorf("expected 1 rendering, got %d", len(m.Renderings))
				}
				if len(m.Groups) != 1 {
					t.Errorf("expected 1 group, got %d", len(m.Groups))
				}
				if m.Groups[0].Name != "production" {
					t.Errorf("expected group name 'production', got %q", m.Groups[0].Name)
				}
			},
		},
		{
			name:    "empty manifest",
			content: ``,
			wantErr: false,
			validate: func(t *testing.T, m *Manifest) {
				if len(m.Values) != 0 {
					t.Errorf("expected 0 values, got %d", len(m.Values))
				}
				if len(m.Renderings) != 0 {
					t.Errorf("expected 0 renderings, got %d", len(m.Renderings))
				}
				if len(m.Groups) != 0 {
					t.Errorf("expected 0 groups, got %d", len(m.Groups))
				}
			},
		},
		{
			name: "nested groups",
			content: `
groups:
  - name: level1
    groups:
      - name: level2
        groups:
          - name: level3
            renderings:
              - template: deep.tmpl
                output: ./deep/output.yaml
`,
			wantErr: false,
			validate: func(t *testing.T, m *Manifest) {
				if len(m.Groups) != 1 {
					t.Fatalf("expected 1 top-level group, got %d", len(m.Groups))
				}
				level1 := m.Groups[0]
				if level1.Name != "level1" {
					t.Errorf("expected level1, got %q", level1.Name)
				}
				if len(level1.Groups) != 1 {
					t.Fatalf("expected 1 level2 group, got %d", len(level1.Groups))
				}
				level2 := level1.Groups[0]
				if len(level2.Groups) != 1 {
					t.Fatalf("expected 1 level3 group, got %d", len(level2.Groups))
				}
				level3 := level2.Groups[0]
				if len(level3.Renderings) != 1 {
					t.Errorf("expected 1 rendering in level3, got %d", len(level3.Renderings))
				}
			},
		},
		{
			name: "invalid YAML",
			content: `
values:
  - base.yaml
  invalid yaml here
`,
			wantErr:     true,
			errContains: "parsing manifest YAML",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			// Create temp file
			tempDir := t.TempDir()
			manifestPath := filepath.Join(tempDir, "manifest.yaml")
			if err := os.WriteFile(manifestPath, []byte(testCase.content), 0644); err != nil {
				t.Fatalf("failed to write test manifest: %v", err)
			}

			manifest, err := LoadManifest(manifestPath)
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
				testCase.validate(t, manifest)
			}
		})
	}
}

func TestLoadManifestFileNotFound(t *testing.T) {
	_, err := LoadManifest("/nonexistent/path/manifest.yaml")
	if err == nil {
		t.Error("expected error for non-existent file, got nil")
	}
}

func TestCollectRenderings(t *testing.T) {
	// Setup test directory structure
	tempDir := t.TempDir()

	// Create values files
	baseValues := `
appName: TestApp
environment: development
database:
  host: localhost
  port: 5432
`
	prodValues := `
environment: production
database:
  host: prod-db.example.com
  replicas: 3
`
	regionValues := `
region: us-east-1
database:
  host: us-east-db.example.com
`

	if err := os.WriteFile(filepath.Join(tempDir, "base-values.yaml"), []byte(baseValues), 0644); err != nil {
		t.Fatalf("failed to write base-values.yaml: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tempDir, "prod-values.yaml"), []byte(prodValues), 0644); err != nil {
		t.Fatalf("failed to write prod-values.yaml: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(tempDir, "regions"), 0755); err != nil {
		t.Fatalf("failed to create regions directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tempDir, "regions", "us-east.yaml"), []byte(regionValues), 0644); err != nil {
		t.Fatalf("failed to write us-east.yaml: %v", err)
	}

	tests := []struct {
		name      string
		manifest  *Manifest
		cliValues map[string]interface{}
		validate  func(*testing.T, []RenderTask)
		wantErr   bool
	}{
		{
			name: "root level renderings with base values",
			manifest: &Manifest{
				Values: []string{"base-values.yaml"},
				Renderings: []Rendering{
					{Template: "config.tmpl", Output: "./output/config.yaml"},
				},
			},
			validate: func(t *testing.T, tasks []RenderTask) {
				if len(tasks) != 1 {
					t.Fatalf("expected 1 task, got %d", len(tasks))
				}
				task := tasks[0]
				if task.Template != "config.tmpl" {
					t.Errorf("expected template 'config.tmpl', got %q", task.Template)
				}
				if task.Values["appName"] != "TestApp" {
					t.Errorf("expected appName 'TestApp', got %v", task.Values["appName"])
				}
				if task.Values["environment"] != "development" {
					t.Errorf("expected environment 'development', got %v", task.Values["environment"])
				}
			},
		},
		{
			name: "group inherits parent values",
			manifest: &Manifest{
				Values: []string{"base-values.yaml"},
				Groups: []Group{
					{
						Name:   "production",
						Values: []string{"prod-values.yaml"},
						Renderings: []Rendering{
							{Template: "deployment.tmpl", Output: "./output/deployment.yaml"},
						},
					},
				},
			},
			validate: func(t *testing.T, tasks []RenderTask) {
				if len(tasks) != 1 {
					t.Fatalf("expected 1 task, got %d", len(tasks))
				}
				task := tasks[0]
				// Should have appName from base
				if task.Values["appName"] != "TestApp" {
					t.Errorf("expected appName 'TestApp', got %v", task.Values["appName"])
				}
				// Should have overridden environment from prod
				if task.Values["environment"] != "production" {
					t.Errorf("expected environment 'production', got %v", task.Values["environment"])
				}
				// Should have merged database values
				database, ok := task.Values["database"].(map[string]interface{})
				if !ok {
					t.Fatalf("expected database to be a map, got %T", task.Values["database"])
				}
				if database["host"] != "prod-db.example.com" {
					t.Errorf("expected database.host 'prod-db.example.com', got %v", database["host"])
				}
				// Port should be inherited from base
				if database["port"] != 5432 {
					t.Errorf("expected database.port 5432, got %v", database["port"])
				}
				// Replicas should be added from prod
				if database["replicas"] != 3 {
					t.Errorf("expected database.replicas 3, got %v", database["replicas"])
				}
			},
		},
		{
			name: "nested group inheritance",
			manifest: &Manifest{
				Values: []string{"base-values.yaml"},
				Groups: []Group{
					{
						Name:   "production",
						Values: []string{"prod-values.yaml"},
						Groups: []Group{
							{
								Name:   "us-east",
								Values: []string{"regions/us-east.yaml"},
								Renderings: []Rendering{
									{Template: "ingress.tmpl", Output: "./output/ingress.yaml"},
								},
							},
						},
					},
				},
			},
			validate: func(t *testing.T, tasks []RenderTask) {
				if len(tasks) != 1 {
					t.Fatalf("expected 1 task, got %d", len(tasks))
				}
				task := tasks[0]
				// Should have appName from base
				if task.Values["appName"] != "TestApp" {
					t.Errorf("expected appName 'TestApp', got %v", task.Values["appName"])
				}
				// Should have environment from prod
				if task.Values["environment"] != "production" {
					t.Errorf("expected environment 'production', got %v", task.Values["environment"])
				}
				// Should have region from us-east
				if task.Values["region"] != "us-east-1" {
					t.Errorf("expected region 'us-east-1', got %v", task.Values["region"])
				}
				// Database host should be from us-east (most specific)
				database, ok := task.Values["database"].(map[string]interface{})
				if !ok {
					t.Fatalf("expected database to be a map, got %T", task.Values["database"])
				}
				if database["host"] != "us-east-db.example.com" {
					t.Errorf("expected database.host 'us-east-db.example.com', got %v", database["host"])
				}
			},
		},
		{
			name: "CLI values override manifest values",
			manifest: &Manifest{
				Values: []string{"base-values.yaml"},
				Renderings: []Rendering{
					{Template: "config.tmpl", Output: "./output/config.yaml"},
				},
			},
			cliValues: map[string]interface{}{
				"environment": "staging",
				"customKey":   "customValue",
			},
			validate: func(t *testing.T, tasks []RenderTask) {
				if len(tasks) != 1 {
					t.Fatalf("expected 1 task, got %d", len(tasks))
				}
				task := tasks[0]
				// CLI values should override
				if task.Values["environment"] != "staging" {
					t.Errorf("expected environment 'staging', got %v", task.Values["environment"])
				}
				// CLI values should be added
				if task.Values["customKey"] != "customValue" {
					t.Errorf("expected customKey 'customValue', got %v", task.Values["customKey"])
				}
				// Base values should still be present
				if task.Values["appName"] != "TestApp" {
					t.Errorf("expected appName 'TestApp', got %v", task.Values["appName"])
				}
			},
		},
		{
			name: "multiple renderings at different levels",
			manifest: &Manifest{
				Values: []string{"base-values.yaml"},
				Renderings: []Rendering{
					{Template: "root.tmpl", Output: "./output/root.yaml"},
				},
				Groups: []Group{
					{
						Name:   "group1",
						Values: []string{"prod-values.yaml"},
						Renderings: []Rendering{
							{Template: "group1.tmpl", Output: "./output/group1.yaml"},
						},
					},
				},
			},
			validate: func(t *testing.T, tasks []RenderTask) {
				if len(tasks) != 2 {
					t.Fatalf("expected 2 tasks, got %d", len(tasks))
				}
				// Find root task
				var rootTask, group1Task *RenderTask
				for i := range tasks {
					if tasks[i].Template == "root.tmpl" {
						rootTask = &tasks[i]
					}
					if tasks[i].Template == "group1.tmpl" {
						group1Task = &tasks[i]
					}
				}
				if rootTask == nil {
					t.Fatal("root task not found")
				}
				if group1Task == nil {
					t.Fatal("group1 task not found")
				}
				// Root should have base values only
				if rootTask.Values["environment"] != "development" {
					t.Errorf("root task: expected environment 'development', got %v", rootTask.Values["environment"])
				}
				// Group1 should have merged values
				if group1Task.Values["environment"] != "production" {
					t.Errorf("group1 task: expected environment 'production', got %v", group1Task.Values["environment"])
				}
			},
		},
		{
			name: "missing values file",
			manifest: &Manifest{
				Values: []string{"nonexistent-values.yaml"},
				Renderings: []Rendering{
					{Template: "config.tmpl", Output: "./output/config.yaml"},
				},
			},
			wantErr: true,
		},
		{
			name: "empty manifest produces no tasks",
			manifest: &Manifest{
				Values:     []string{},
				Renderings: []Rendering{},
				Groups:     []Group{},
			},
			validate: func(t *testing.T, tasks []RenderTask) {
				if len(tasks) != 0 {
					t.Errorf("expected 0 tasks, got %d", len(tasks))
				}
			},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			tasks, err := testCase.manifest.CollectRenderings(tempDir, testCase.cliValues)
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
				testCase.validate(t, tasks)
			}
		})
	}
}

func TestResolveOutputPath(t *testing.T) {
	tests := []struct {
		name       string
		outputPath string
		baseDir    string
		want       string
	}{
		{
			name:       "relative path",
			outputPath: "./output/config.yaml",
			baseDir:    "/base/dir",
			want:       "/base/dir/output/config.yaml",
		},
		{
			name:       "absolute path",
			outputPath: "/absolute/path/config.yaml",
			baseDir:    "/base/dir",
			want:       "/absolute/path/config.yaml",
		},
		{
			name:       "simple relative",
			outputPath: "config.yaml",
			baseDir:    "/base/dir",
			want:       "/base/dir/config.yaml",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := resolveOutputPath(testCase.outputPath, testCase.baseDir)
			if got != testCase.want {
				t.Errorf("resolveOutputPath(%q, %q) = %q, want %q", testCase.outputPath, testCase.baseDir, got, testCase.want)
			}
		})
	}
}

func TestDeepCopyValues(t *testing.T) {
	original := map[string]interface{}{
		"string": "value",
		"number": 42,
		"nested": map[string]interface{}{
			"key": "nestedValue",
		},
		"list": []interface{}{"a", "b", "c"},
	}

	copied := deepCopyValues(original)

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

func TestDeepCopyValuesNil(t *testing.T) {
	copied := deepCopyValues(nil)
	if copied == nil {
		t.Error("expected non-nil map, got nil")
	}
	if len(copied) != 0 {
		t.Errorf("expected empty map, got %d elements", len(copied))
	}
}

// containsString checks if s contains substr
func containsString(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsSubstring(s, substr))
}

func containsSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}