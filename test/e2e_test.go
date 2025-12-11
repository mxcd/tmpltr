// Package test provides end-to-end tests for tmpltr.
package test

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/mxcd/tmpltr/internal/render"
	"gopkg.in/yaml.v3"
)

// TestConfig represents optional test configuration from test.yaml
type TestConfig struct {
	Type          string   `yaml:"type"`          // render, manifest, error
	Flags         []string `yaml:"flags"`         // CLI-like flags
	ExpectError   bool     `yaml:"expectError"`   // Whether to expect an error
	ErrorContains string   `yaml:"errorContains"` // Expected error substring
}

// TestCase represents a discovered test case
type TestCase struct {
	Name       string
	Path       string
	Config     TestConfig
	IsError    bool
	IsDryRun   bool
	IsManifest bool
}

// discoverTestCases scans the cases directory and returns all test cases
func discoverTestCases(casesDir string) ([]TestCase, error) {
	var cases []TestCase

	entries, err := os.ReadDir(casesDir)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		casePath := filepath.Join(casesDir, entry.Name())
		testCase := TestCase{
			Name: entry.Name(),
			Path: casePath,
		}

		// Check if it's an error test case directory
		if entry.Name() == "errors" {
			// Handle error subdirectories
			errorCases, err := discoverErrorCases(casePath)
			if err != nil {
				return nil, err
			}
			cases = append(cases, errorCases...)
			continue
		}

		// Load optional test.yaml configuration
		configPath := filepath.Join(casePath, "test.yaml")
		if configData, err := os.ReadFile(configPath); err == nil {
			if err := yaml.Unmarshal(configData, &testCase.Config); err != nil {
				return nil, err
			}
		}

		// Auto-detect test type if not specified
		if testCase.Config.Type == "" {
			testCase.Config.Type = detectTestType(casePath)
		}

		testCase.IsManifest = testCase.Config.Type == "manifest"
		testCase.IsDryRun = strings.Contains(entry.Name(), "dry-run")

		cases = append(cases, testCase)
	}

	// Sort cases by name for consistent ordering
	sort.Slice(cases, func(i, j int) bool {
		return cases[i].Name < cases[j].Name
	})

	return cases, nil
}

// discoverErrorCases discovers test cases in the errors directory
func discoverErrorCases(errorsDir string) ([]TestCase, error) {
	var cases []TestCase

	entries, err := os.ReadDir(errorsDir)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		casePath := filepath.Join(errorsDir, entry.Name())
		testCase := TestCase{
			Name:    "errors/" + entry.Name(),
			Path:    casePath,
			IsError: true,
			Config: TestConfig{
				Type:        "error",
				ExpectError: true,
			},
		}

		// Load expected error message
		expectedErrorPath := filepath.Join(casePath, "expected_error.txt")
		if errorData, err := os.ReadFile(expectedErrorPath); err == nil {
			testCase.Config.ErrorContains = strings.TrimSpace(string(errorData))
		}

		// Load optional test.yaml configuration
		configPath := filepath.Join(casePath, "test.yaml")
		if configData, err := os.ReadFile(configPath); err == nil {
			if err := yaml.Unmarshal(configData, &testCase.Config); err != nil {
				return nil, err
			}
		}

		cases = append(cases, testCase)
	}

	return cases, nil
}

// detectTestType auto-detects the test type based on directory contents
func detectTestType(casePath string) string {
	// Check for manifest file
	if _, err := os.Stat(filepath.Join(casePath, "manifest.yaml")); err == nil {
		return "manifest"
	}

	// Check for expected_stdout.txt (dry-run test)
	if _, err := os.Stat(filepath.Join(casePath, "expected_stdout.txt")); err == nil {
		return "dryrun"
	}

	// Default to render
	return "render"
}

// TestE2E runs all end-to-end tests
func TestE2E(t *testing.T) {
	casesDir := filepath.Join(".", "cases")
	cases, err := discoverTestCases(casesDir)
	if err != nil {
		t.Fatalf("failed to discover test cases: %v", err)
	}

	for _, testCase := range cases {
		testCase := testCase // capture range variable
		t.Run(testCase.Name, func(t *testing.T) {
			t.Parallel()
			runTestCase(t, testCase)
		})
	}
}

// runTestCase executes a single test case
func runTestCase(t *testing.T, testCase TestCase) {
	switch testCase.Config.Type {
	case "error":
		runErrorTest(t, testCase)
	case "manifest":
		runManifestTest(t, testCase)
	case "dryrun":
		runDryRunTest(t, testCase)
	default:
		runRenderTest(t, testCase)
	}
}

// runRenderTest runs a standard render test
func runRenderTest(t *testing.T, testCase TestCase) {
	// Create temp output directory
	outputDir := t.TempDir()

	// Build render config from test case
	config := buildRenderConfig(t, testCase, outputDir)

	// Create and run renderer
	renderer, err := render.NewRenderer(config)
	if err != nil {
		if testCase.Config.ExpectError {
			checkErrorContains(t, err, testCase.Config.ErrorContains)
			return
		}
		t.Fatalf("failed to create renderer: %v", err)
	}

	err = renderer.Run()
	if testCase.Config.ExpectError {
		if err == nil {
			t.Fatal("expected error but got none")
		}
		checkErrorContains(t, err, testCase.Config.ErrorContains)
		return
	}
	if err != nil {
		t.Fatalf("render failed: %v", err)
	}

	// Compare output with expected
	expectedDir := filepath.Join(testCase.Path, "expected")
	compareDirectories(t, expectedDir, outputDir)
}

// runManifestTest runs a manifest-based render test
func runManifestTest(t *testing.T, testCase TestCase) {
	// Determine manifest path
	manifestPath := filepath.Join(testCase.Path, "manifest.yaml")

	// Load values files if present
	var valueFiles []string
	valuesPath := filepath.Join(testCase.Path, "values.yaml")
	if _, err := os.Stat(valuesPath); err == nil {
		valueFiles = append(valueFiles, valuesPath)
	}

	// Create render config
	config := &render.Config{
		ManifestPath: manifestPath,
		ValueFiles:   valueFiles,
		Verbose:      false,
		Stdout:       &bytes.Buffer{},
		Stderr:       &bytes.Buffer{},
	}

	// Create and run renderer
	renderer, err := render.NewRenderer(config)
	if err != nil {
		if testCase.Config.ExpectError {
			checkErrorContains(t, err, testCase.Config.ErrorContains)
			return
		}
		t.Fatalf("failed to create renderer: %v", err)
	}

	err = renderer.Run()
	if testCase.Config.ExpectError {
		if err == nil {
			t.Fatal("expected error but got none")
		}
		checkErrorContains(t, err, testCase.Config.ErrorContains)
		return
	}
	if err != nil {
		t.Fatalf("render failed: %v", err)
	}

	// Compare output with expected
	expectedDir := filepath.Join(testCase.Path, "expected")
	compareManifestOutput(t, testCase.Path, expectedDir)
}

// runDryRunTest runs a dry-run test and compares stdout output
func runDryRunTest(t *testing.T, testCase TestCase) {
	// Build render config with dry-run enabled
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	templatesDir := filepath.Join(testCase.Path, "templates")
	valuesPath := filepath.Join(testCase.Path, "values.yaml")

	var valueFiles []string
	if _, err := os.Stat(valuesPath); err == nil {
		valueFiles = append(valueFiles, valuesPath)
	}

	config := &render.Config{
		TemplatesDir: templatesDir,
		ValueFiles:   valueFiles,
		OutputPath:   "-",
		DryRun:       true,
		Verbose:      true,
		Stdout:       &stdout,
		Stderr:       &stderr,
	}

	// Create and run renderer
	renderer, err := render.NewRenderer(config)
	if err != nil {
		t.Fatalf("failed to create renderer: %v", err)
	}

	err = renderer.Run()
	if err != nil {
		t.Fatalf("render failed: %v", err)
	}

	// Compare stdout with expected
	expectedPath := filepath.Join(testCase.Path, "expected_stdout.txt")
	expectedData, err := os.ReadFile(expectedPath)
	if err != nil {
		t.Fatalf("failed to read expected stdout: %v", err)
	}

	// Normalize line endings and trailing whitespace
	expected := normalizeOutput(string(expectedData))
	actual := normalizeOutput(stdout.String())

	if expected != actual {
		t.Errorf("stdout mismatch:\nexpected:\n%s\nactual:\n%s", expected, actual)
	}
}

// runErrorTest runs an error test case
func runErrorTest(t *testing.T, testCase TestCase) {
	config := buildErrorTestConfig(t, testCase)

	renderer, err := render.NewRenderer(config)
	if err != nil {
		// Some errors occur during renderer creation
		checkErrorContains(t, err, testCase.Config.ErrorContains)
		return
	}

	err = renderer.Run()
	if err == nil {
		t.Fatal("expected error but got none")
	}

	checkErrorContains(t, err, testCase.Config.ErrorContains)
}

// buildRenderConfig builds a render config from test case
func buildRenderConfig(t *testing.T, testCase TestCase, outputDir string) *render.Config {
	templatesDir := filepath.Join(testCase.Path, "templates")
	var valueFiles []string

	// Check for values.yaml
	valuesPath := filepath.Join(testCase.Path, "values.yaml")
	if _, err := os.Stat(valuesPath); err == nil {
		valueFiles = append(valueFiles, valuesPath)
	}

	// Check for base.yaml and override.yaml (for multiple values tests)
	basePath := filepath.Join(testCase.Path, "base.yaml")
	if _, err := os.Stat(basePath); err == nil {
		valueFiles = append(valueFiles, basePath)
	}
	overridePath := filepath.Join(testCase.Path, "override.yaml")
	if _, err := os.Stat(overridePath); err == nil {
		valueFiles = append(valueFiles, overridePath)
	}

	// Handle source-dir-arg test case
	if strings.Contains(testCase.Name, "source-dir-arg") {
		// Use myproject subdirectory
		myprojectDir := filepath.Join(testCase.Path, "myproject")
		templatesDir = filepath.Join(myprojectDir, "templates")
		valuesPath := filepath.Join(myprojectDir, "values.yaml")
		if _, err := os.Stat(valuesPath); err == nil {
			valueFiles = []string{valuesPath}
		}
	}

	return &render.Config{
		TemplatesDir: templatesDir,
		ValueFiles:   valueFiles,
		OutputDir:    outputDir,
		Verbose:      false,
		Stdout:       &bytes.Buffer{},
		Stderr:       &bytes.Buffer{},
	}
}

// buildErrorTestConfig builds a render config for error tests
func buildErrorTestConfig(t *testing.T, testCase TestCase) *render.Config {
	config := &render.Config{
		Stdout: &bytes.Buffer{},
		Stderr: &bytes.Buffer{},
	}

	// Check for templates directory
	templatesDir := filepath.Join(testCase.Path, "templates")
	if _, err := os.Stat(templatesDir); err == nil {
		config.TemplatesDir = templatesDir
	} else {
		// For missing-templates-dir test, point to non-existent directory
		config.TemplatesDir = filepath.Join(testCase.Path, "templates")
	}

	// Handle special error cases based on test.yaml flags
	for _, flag := range testCase.Config.Flags {
		if strings.HasPrefix(flag, "--values=") {
			valuesFile := strings.TrimPrefix(flag, "--values=")
			config.ValueFiles = []string{filepath.Join(testCase.Path, valuesFile)}
		} else if strings.HasPrefix(flag, "--manifest=") {
			manifestFile := strings.TrimPrefix(flag, "--manifest=")
			config.ManifestPath = filepath.Join(testCase.Path, manifestFile)
		}
	}

	// If no special flags, use default detection
	if len(testCase.Config.Flags) == 0 {
		// Check for values file
		valuesPath := filepath.Join(testCase.Path, "values.yaml")
		if _, err := os.Stat(valuesPath); err == nil {
			config.ValueFiles = []string{valuesPath}
		}

		// Check for manifest file
		manifestPath := filepath.Join(testCase.Path, "manifest.yaml")
		if _, err := os.Stat(manifestPath); err == nil {
			config.ManifestPath = manifestPath
		}
	}

	config.OutputPath = "-"

	return config
}

// checkErrorContains verifies an error contains the expected substring
func checkErrorContains(t *testing.T, err error, expectedSubstr string) {
	t.Helper()
	if expectedSubstr == "" {
		return // No specific error message expected
	}

	errStr := err.Error()
	if !strings.Contains(strings.ToLower(errStr), strings.ToLower(expectedSubstr)) {
		t.Errorf("error message does not contain expected substring:\nexpected to contain: %s\nactual error: %s", expectedSubstr, errStr)
	}
}

// compareDirectories compares expected and actual output directories
func compareDirectories(t *testing.T, expectedDir, actualDir string) {
	t.Helper()

	// Collect expected files
	expectedFiles := make(map[string]string)
	err := filepath.WalkDir(expectedDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}

		relPath, err := filepath.Rel(expectedDir, path)
		if err != nil {
			return err
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		expectedFiles[relPath] = normalizeOutput(string(content))
		return nil
	})
	if err != nil {
		t.Fatalf("failed to walk expected directory: %v", err)
	}

	// Collect actual files
	actualFiles := make(map[string]string)
	err = filepath.WalkDir(actualDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}

		relPath, err := filepath.Rel(actualDir, path)
		if err != nil {
			return err
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		actualFiles[relPath] = normalizeOutput(string(content))
		return nil
	})
	if err != nil {
		t.Fatalf("failed to walk actual directory: %v", err)
	}

	// Compare files
	for name, expectedContent := range expectedFiles {
		actualContent, ok := actualFiles[name]
		if !ok {
			t.Errorf("missing expected file: %s", name)
			continue
		}

		if expectedContent != actualContent {
			t.Errorf("file %s content mismatch:\nexpected:\n%s\nactual:\n%s", name, expectedContent, actualContent)
		}
	}

	// Check for extra files
	for name := range actualFiles {
		if _, ok := expectedFiles[name]; !ok {
			t.Errorf("unexpected file: %s", name)
		}
	}
}

// compareManifestOutput compares manifest output with expected files
func compareManifestOutput(t *testing.T, testCasePath, expectedDir string) {
	t.Helper()

	// For manifest tests, the output is written to paths defined in manifest
	// We need to check if those output files match expected
	err := filepath.WalkDir(expectedDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}

		relPath, err := filepath.Rel(expectedDir, path)
		if err != nil {
			return err
		}

		expectedContent, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		// The manifest output path is relative to the manifest directory
		actualPath := filepath.Join(testCasePath, relPath)
		if strings.HasPrefix(relPath, "output") {
			actualPath = filepath.Join(testCasePath, relPath)
		}

		actualContent, err := os.ReadFile(actualPath)
		if err != nil {
			t.Errorf("missing expected output file: %s (expected at %s)", relPath, actualPath)
			return nil
		}

		if normalizeOutput(string(expectedContent)) != normalizeOutput(string(actualContent)) {
			t.Errorf("file %s content mismatch:\nexpected:\n%s\nactual:\n%s", relPath, string(expectedContent), string(actualContent))
		}

		return nil
	})
	if err != nil {
		t.Fatalf("failed to walk expected directory: %v", err)
	}
}

// normalizeOutput normalizes output for comparison
func normalizeOutput(s string) string {
	// Normalize line endings
	s = strings.ReplaceAll(s, "\r\n", "\n")
	// Trim trailing whitespace from lines
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}
	// Join and trim trailing newlines
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}