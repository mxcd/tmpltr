package render

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManifestBasedRendering(t *testing.T) {
	// Setup test directory structure
	tempDir := t.TempDir()
	templatesDir := filepath.Join(tempDir, "templates")
	outputDir := filepath.Join(tempDir, "output")

	if err := os.MkdirAll(templatesDir, 0755); err != nil {
		t.Fatalf("failed to create templates directory: %v", err)
	}
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		t.Fatalf("failed to create output directory: %v", err)
	}

	// Create base values file
	baseValues := `
appName: TestApp
environment: development
version: "1.0.0"
`
	if err := os.WriteFile(filepath.Join(tempDir, "base-values.yaml"), []byte(baseValues), 0644); err != nil {
		t.Fatalf("failed to write base-values.yaml: %v", err)
	}

	// Create template file
	configTemplate := `# {{ .Values.appName }} Configuration
environment: {{ .Values.environment }}
version: {{ .Values.version }}
`
	if err := os.WriteFile(filepath.Join(templatesDir, "config.yaml.tmpl"), []byte(configTemplate), 0644); err != nil {
		t.Fatalf("failed to write config.yaml.tmpl: %v", err)
	}

	// Create manifest file
	manifestContent := `
values:
  - base-values.yaml
renderings:
  - template: config.yaml.tmpl
    output: ./output/config.yaml
`
	manifestPath := filepath.Join(tempDir, "manifest.yaml")
	if err := os.WriteFile(manifestPath, []byte(manifestContent), 0644); err != nil {
		t.Fatalf("failed to write manifest.yaml: %v", err)
	}

	// Create renderer
	var stdout, stderr bytes.Buffer
	config := &Config{
		ManifestPath: manifestPath,
		Verbose:      true,
		Stdout:       &stdout,
		Stderr:       &stderr,
	}

	renderer, err := NewRenderer(config)
	if err != nil {
		t.Fatalf("failed to create renderer: %v", err)
	}

	// Run rendering
	if err := renderer.Run(); err != nil {
		t.Fatalf("rendering failed: %v", err)
	}

	// Verify output
	outputPath := filepath.Join(tempDir, "output", "config.yaml")
	outputContent, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("failed to read output file: %v", err)
	}

	output := string(outputContent)
	if !strings.Contains(output, "TestApp Configuration") {
		t.Errorf("output does not contain expected app name")
	}
	if !strings.Contains(output, "environment: development") {
		t.Errorf("output does not contain expected environment")
	}
	if !strings.Contains(output, "version: 1.0.0") {
		t.Errorf("output does not contain expected version")
	}
}

func TestManifestWithNestedGroups(t *testing.T) {
	tempDir := t.TempDir()
	templatesDir := filepath.Join(tempDir, "templates")

	if err := os.MkdirAll(templatesDir, 0755); err != nil {
		t.Fatalf("failed to create templates directory: %v", err)
	}

	// Create values files
	baseValues := `
appName: TestApp
environment: development
`
	prodValues := `
environment: production
replicas: 3
`
	if err := os.WriteFile(filepath.Join(tempDir, "base.yaml"), []byte(baseValues), 0644); err != nil {
		t.Fatalf("failed to write base.yaml: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tempDir, "prod.yaml"), []byte(prodValues), 0644); err != nil {
		t.Fatalf("failed to write prod.yaml: %v", err)
	}

	// Create template
	deployTemplate := `name: {{ .Values.appName }}
env: {{ .Values.environment }}
replicas: {{ .Values.replicas }}
`
	if err := os.WriteFile(filepath.Join(templatesDir, "deploy.tmpl"), []byte(deployTemplate), 0644); err != nil {
		t.Fatalf("failed to write deploy.tmpl: %v", err)
	}

	// Create manifest with nested groups
	manifestContent := `
values:
  - base.yaml
groups:
  - name: production
    values:
      - prod.yaml
    renderings:
      - template: deploy.tmpl
        output: ./output/prod/deploy.yaml
`
	manifestPath := filepath.Join(tempDir, "manifest.yaml")
	if err := os.WriteFile(manifestPath, []byte(manifestContent), 0644); err != nil {
		t.Fatalf("failed to write manifest.yaml: %v", err)
	}

	// Create and run renderer
	var stdout, stderr bytes.Buffer
	config := &Config{
		ManifestPath: manifestPath,
		Stdout:       &stdout,
		Stderr:       &stderr,
	}

	renderer, err := NewRenderer(config)
	if err != nil {
		t.Fatalf("failed to create renderer: %v", err)
	}

	if err := renderer.Run(); err != nil {
		t.Fatalf("rendering failed: %v", err)
	}

	// Verify output
	outputPath := filepath.Join(tempDir, "output", "prod", "deploy.yaml")
	outputContent, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("failed to read output file: %v", err)
	}

	output := string(outputContent)
	if !strings.Contains(output, "name: TestApp") {
		t.Errorf("output does not contain expected app name from base")
	}
	if !strings.Contains(output, "env: production") {
		t.Errorf("output does not contain expected environment from prod")
	}
	if !strings.Contains(output, "replicas: 3") {
		t.Errorf("output does not contain expected replicas from prod")
	}
}

func TestManifestWithCLIValuesOverride(t *testing.T) {
	tempDir := t.TempDir()
	templatesDir := filepath.Join(tempDir, "templates")

	if err := os.MkdirAll(templatesDir, 0755); err != nil {
		t.Fatalf("failed to create templates directory: %v", err)
	}

	// Create base values file
	baseValues := `
appName: TestApp
environment: development
`
	if err := os.WriteFile(filepath.Join(tempDir, "base.yaml"), []byte(baseValues), 0644); err != nil {
		t.Fatalf("failed to write base.yaml: %v", err)
	}

	// Create CLI override values file
	cliValues := `
environment: staging
customValue: fromCLI
`
	if err := os.WriteFile(filepath.Join(tempDir, "cli-values.yaml"), []byte(cliValues), 0644); err != nil {
		t.Fatalf("failed to write cli-values.yaml: %v", err)
	}

	// Create template
	configTemplate := `app: {{ .Values.appName }}
env: {{ .Values.environment }}
custom: {{ .Values.customValue }}
`
	if err := os.WriteFile(filepath.Join(templatesDir, "config.tmpl"), []byte(configTemplate), 0644); err != nil {
		t.Fatalf("failed to write config.tmpl: %v", err)
	}

	// Create manifest
	manifestContent := `
values:
  - base.yaml
renderings:
  - template: config.tmpl
    output: ./output/config.yaml
`
	manifestPath := filepath.Join(tempDir, "manifest.yaml")
	if err := os.WriteFile(manifestPath, []byte(manifestContent), 0644); err != nil {
		t.Fatalf("failed to write manifest.yaml: %v", err)
	}

	// Create renderer with CLI values
	var stdout, stderr bytes.Buffer
	config := &Config{
		ManifestPath: manifestPath,
		ValueFiles:   []string{filepath.Join(tempDir, "cli-values.yaml")},
		Stdout:       &stdout,
		Stderr:       &stderr,
	}

	renderer, err := NewRenderer(config)
	if err != nil {
		t.Fatalf("failed to create renderer: %v", err)
	}

	if err := renderer.Run(); err != nil {
		t.Fatalf("rendering failed: %v", err)
	}

	// Verify output
	outputPath := filepath.Join(tempDir, "output", "config.yaml")
	outputContent, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("failed to read output file: %v", err)
	}

	output := string(outputContent)
	// CLI values should override manifest values
	if !strings.Contains(output, "env: staging") {
		t.Errorf("CLI values did not override manifest values, expected 'staging'")
	}
	if !strings.Contains(output, "custom: fromCLI") {
		t.Errorf("CLI values not present in output")
	}
	if !strings.Contains(output, "app: TestApp") {
		t.Errorf("base values not inherited")
	}
}

func TestManifestDryRun(t *testing.T) {
	tempDir := t.TempDir()
	templatesDir := filepath.Join(tempDir, "templates")

	if err := os.MkdirAll(templatesDir, 0755); err != nil {
		t.Fatalf("failed to create templates directory: %v", err)
	}

	// Create minimal values and template
	if err := os.WriteFile(filepath.Join(tempDir, "values.yaml"), []byte("key: value"), 0644); err != nil {
		t.Fatalf("failed to write values.yaml: %v", err)
	}
	if err := os.WriteFile(filepath.Join(templatesDir, "test.tmpl"), []byte("test: {{ .Values.key }}"), 0644); err != nil {
		t.Fatalf("failed to write test.tmpl: %v", err)
	}

	manifestContent := `
values:
  - values.yaml
renderings:
  - template: test.tmpl
    output: ./output/test.yaml
`
	manifestPath := filepath.Join(tempDir, "manifest.yaml")
	if err := os.WriteFile(manifestPath, []byte(manifestContent), 0644); err != nil {
		t.Fatalf("failed to write manifest.yaml: %v", err)
	}

	// Create renderer with dry run
	var stdout, stderr bytes.Buffer
	config := &Config{
		ManifestPath: manifestPath,
		DryRun:       true,
		Verbose:      true,
		Stdout:       &stdout,
		Stderr:       &stderr,
	}

	renderer, err := NewRenderer(config)
	if err != nil {
		t.Fatalf("failed to create renderer: %v", err)
	}

	if err := renderer.Run(); err != nil {
		t.Fatalf("rendering failed: %v", err)
	}

	// Verify output file was NOT created
	outputPath := filepath.Join(tempDir, "output", "test.yaml")
	if _, err := os.Stat(outputPath); !os.IsNotExist(err) {
		t.Errorf("output file should not exist in dry run mode")
	}

	// Verify dry run message in stderr
	stderrOutput := stderr.String()
	if !strings.Contains(stderrOutput, "[dry-run]") {
		t.Errorf("expected dry-run message in stderr")
	}
}

func TestManifestMissingValuesFile(t *testing.T) {
	tempDir := t.TempDir()
	templatesDir := filepath.Join(tempDir, "templates")

	if err := os.MkdirAll(templatesDir, 0755); err != nil {
		t.Fatalf("failed to create templates directory: %v", err)
	}

	// Create template but NO values file
	if err := os.WriteFile(filepath.Join(templatesDir, "test.tmpl"), []byte("test"), 0644); err != nil {
		t.Fatalf("failed to write test.tmpl: %v", err)
	}

	manifestContent := `
values:
  - nonexistent-values.yaml
renderings:
  - template: test.tmpl
    output: ./output/test.yaml
`
	manifestPath := filepath.Join(tempDir, "manifest.yaml")
	if err := os.WriteFile(manifestPath, []byte(manifestContent), 0644); err != nil {
		t.Fatalf("failed to write manifest.yaml: %v", err)
	}

	var stdout, stderr bytes.Buffer
	config := &Config{
		ManifestPath: manifestPath,
		Stdout:       &stdout,
		Stderr:       &stderr,
	}

	renderer, err := NewRenderer(config)
	if err != nil {
		t.Fatalf("failed to create renderer: %v", err)
	}

	err = renderer.Run()
	if err == nil {
		t.Error("expected error for missing values file, got nil")
	}
}

func TestManifestMissingTemplateFile(t *testing.T) {
	tempDir := t.TempDir()
	templatesDir := filepath.Join(tempDir, "templates")

	if err := os.MkdirAll(templatesDir, 0755); err != nil {
		t.Fatalf("failed to create templates directory: %v", err)
	}

	// Create values but NO template file
	if err := os.WriteFile(filepath.Join(tempDir, "values.yaml"), []byte("key: value"), 0644); err != nil {
		t.Fatalf("failed to write values.yaml: %v", err)
	}

	manifestContent := `
values:
  - values.yaml
renderings:
  - template: nonexistent.tmpl
    output: ./output/test.yaml
`
	manifestPath := filepath.Join(tempDir, "manifest.yaml")
	if err := os.WriteFile(manifestPath, []byte(manifestContent), 0644); err != nil {
		t.Fatalf("failed to write manifest.yaml: %v", err)
	}

	var stdout, stderr bytes.Buffer
	config := &Config{
		ManifestPath: manifestPath,
		Stdout:       &stdout,
		Stderr:       &stderr,
	}

	renderer, err := NewRenderer(config)
	if err != nil {
		t.Fatalf("failed to create renderer: %v", err)
	}

	err = renderer.Run()
	if err == nil {
		t.Error("expected error for missing template file, got nil")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("expected 'not found' in error message, got: %v", err)
	}
}

func TestManifestEmptyRenderings(t *testing.T) {
	tempDir := t.TempDir()

	// Create minimal values file
	if err := os.WriteFile(filepath.Join(tempDir, "values.yaml"), []byte("key: value"), 0644); err != nil {
		t.Fatalf("failed to write values.yaml: %v", err)
	}

	manifestContent := `
values:
  - values.yaml
renderings: []
groups: []
`
	manifestPath := filepath.Join(tempDir, "manifest.yaml")
	if err := os.WriteFile(manifestPath, []byte(manifestContent), 0644); err != nil {
		t.Fatalf("failed to write manifest.yaml: %v", err)
	}

	var stdout, stderr bytes.Buffer
	config := &Config{
		ManifestPath: manifestPath,
		Verbose:      true,
		Stdout:       &stdout,
		Stderr:       &stderr,
	}

	renderer, err := NewRenderer(config)
	if err != nil {
		t.Fatalf("failed to create renderer: %v", err)
	}

	if err := renderer.Run(); err != nil {
		t.Fatalf("rendering failed: %v", err)
	}

	// Should complete successfully with no output
	stderrOutput := stderr.String()
	if !strings.Contains(stderrOutput, "Found 0 render tasks") {
		t.Errorf("expected '0 render tasks' message, got: %s", stderrOutput)
	}
}

func TestManifestInvalidManifestFile(t *testing.T) {
	tempDir := t.TempDir()

	// Create invalid YAML manifest
	manifestContent := `
values:
  - values.yaml
  invalid yaml content here
`
	manifestPath := filepath.Join(tempDir, "manifest.yaml")
	if err := os.WriteFile(manifestPath, []byte(manifestContent), 0644); err != nil {
		t.Fatalf("failed to write manifest.yaml: %v", err)
	}

	var stdout, stderr bytes.Buffer
	config := &Config{
		ManifestPath: manifestPath,
		Stdout:       &stdout,
		Stderr:       &stderr,
	}

	renderer, err := NewRenderer(config)
	if err != nil {
		t.Fatalf("failed to create renderer: %v", err)
	}

	err = renderer.Run()
	if err == nil {
		t.Error("expected error for invalid manifest YAML, got nil")
	}
}

func TestManifestNonExistentManifestFile(t *testing.T) {
	var stdout, stderr bytes.Buffer
	config := &Config{
		ManifestPath: "/nonexistent/path/manifest.yaml",
		Stdout:       &stdout,
		Stderr:       &stderr,
	}

	renderer, err := NewRenderer(config)
	if err != nil {
		t.Fatalf("failed to create renderer: %v", err)
	}

	err = renderer.Run()
	if err == nil {
		t.Error("expected error for non-existent manifest file, got nil")
	}
}

func TestManifestTemplateFunctions(t *testing.T) {
	tempDir := t.TempDir()
	templatesDir := filepath.Join(tempDir, "templates")

	if err := os.MkdirAll(templatesDir, 0755); err != nil {
		t.Fatalf("failed to create templates directory: %v", err)
	}

	// Create values
	valuesContent := "name: TestApp\nitems:\n  - first\n  - second\n  - third\n"
	if err := os.WriteFile(filepath.Join(tempDir, "values.yaml"), []byte(valuesContent), 0644); err != nil {
		t.Fatalf("failed to write values.yaml: %v", err)
	}

	// Create template with various functions
	templateContent := `upper: {{ .Values.name | upper }}
lower: {{ .Values.name | lower }}
quoted: {{ .Values.name | quote }}
first: {{ .Values.items | first }}
last: {{ .Values.items | last }}
default: {{ .Values.missing | default "defaultValue" }}
`
	if err := os.WriteFile(filepath.Join(templatesDir, "funcs.tmpl"), []byte(templateContent), 0644); err != nil {
		t.Fatalf("failed to write funcs.tmpl: %v", err)
	}

	manifestContent := `
values:
  - values.yaml
renderings:
  - template: funcs.tmpl
    output: ./output/funcs.yaml
`
	manifestPath := filepath.Join(tempDir, "manifest.yaml")
	if err := os.WriteFile(manifestPath, []byte(manifestContent), 0644); err != nil {
		t.Fatalf("failed to write manifest.yaml: %v", err)
	}

	var stdout, stderr bytes.Buffer
	config := &Config{
		ManifestPath: manifestPath,
		Stdout:       &stdout,
		Stderr:       &stderr,
	}

	renderer, err := NewRenderer(config)
	if err != nil {
		t.Fatalf("failed to create renderer: %v", err)
	}

	if err := renderer.Run(); err != nil {
		t.Fatalf("rendering failed: %v", err)
	}

	outputPath := filepath.Join(tempDir, "output", "funcs.yaml")
	outputContent, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("failed to read output file: %v", err)
	}

	output := string(outputContent)
	if !strings.Contains(output, "upper: TESTAPP") {
		t.Errorf("upper function not working correctly")
	}
	if !strings.Contains(output, "lower: testapp") {
		t.Errorf("lower function not working correctly")
	}
	if !strings.Contains(output, `quoted: "TestApp"`) {
		t.Errorf("quote function not working correctly")
	}
	if !strings.Contains(output, "first: first") {
		t.Errorf("first function not working correctly")
	}
	if !strings.Contains(output, "last: third") {
		t.Errorf("last function not working correctly")
	}
	if !strings.Contains(output, "default: defaultValue") {
		t.Errorf("default function not working correctly")
	}
}

func TestManifestInvalidTemplate(t *testing.T) {
	tempDir := t.TempDir()
	templatesDir := filepath.Join(tempDir, "templates")

	if err := os.MkdirAll(templatesDir, 0755); err != nil {
		t.Fatalf("failed to create templates directory: %v", err)
	}

	// Create values
	if err := os.WriteFile(filepath.Join(tempDir, "values.yaml"), []byte("key: value"), 0644); err != nil {
		t.Fatalf("failed to write values.yaml: %v", err)
	}

	// Create invalid template
	templateContent := `{{ .Values.key }
missing closing brace
`
	if err := os.WriteFile(filepath.Join(templatesDir, "invalid.tmpl"), []byte(templateContent), 0644); err != nil {
		t.Fatalf("failed to write invalid.tmpl: %v", err)
	}

	manifestContent := `
values:
  - values.yaml
renderings:
  - template: invalid.tmpl
    output: ./output/output.yaml
`
	manifestPath := filepath.Join(tempDir, "manifest.yaml")
	if err := os.WriteFile(manifestPath, []byte(manifestContent), 0644); err != nil {
		t.Fatalf("failed to write manifest.yaml: %v", err)
	}

	var stdout, stderr bytes.Buffer
	config := &Config{
		ManifestPath: manifestPath,
		Stdout:       &stdout,
		Stderr:       &stderr,
	}

	renderer, err := NewRenderer(config)
	if err != nil {
		t.Fatalf("failed to create renderer: %v", err)
	}

	err = renderer.Run()
	if err == nil {
		t.Error("expected error for invalid template syntax, got nil")
	}
	if !strings.Contains(err.Error(), "parsing template") {
		t.Errorf("expected 'parsing template' in error message, got: %v", err)
	}
}