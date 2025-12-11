package tmpltr_test

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/mxcd/tmpltr/pkg/tmpltr"
)

func ExampleMergeValues() {
	base := map[string]any{
		"database": map[string]any{
			"host": "localhost",
			"port": 5432,
		},
		"debug": false,
	}

	override := map[string]any{
		"database": map[string]any{
			"host": "production.db.example.com",
		},
		"debug": true,
	}

	merged := tmpltr.MergeValues(base, override)

	database := merged["database"].(map[string]any)
	fmt.Printf("host: %s\n", database["host"])
	fmt.Printf("port: %v\n", database["port"])
	fmt.Printf("debug: %v\n", merged["debug"])
	// Output:
	// host: production.db.example.com
	// port: 5432
	// debug: true
}

func ExampleLoadValues() {
	// Create a temporary values file for the example
	tempDir, err := os.MkdirTemp("", "tmpltr-example")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	valuesContent := `
name: MyApp
version: 2.0.0
features:
  - auth
  - api
`
	valuesPath := filepath.Join(tempDir, "values.yaml")
	if err := os.WriteFile(valuesPath, []byte(valuesContent), 0644); err != nil {
		log.Fatal(err)
	}

	values, err := tmpltr.LoadValues(valuesPath)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("name: %s\n", values["name"])
	fmt.Printf("version: %s\n", values["version"])
	// Output:
	// name: MyApp
	// version: 2.0.0
}

func ExampleRender() {
	// Create temporary directories and files for the example
	tempDir, err := os.MkdirTemp("", "tmpltr-example")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	templatesDir := filepath.Join(tempDir, "templates")
	if err := os.MkdirAll(templatesDir, 0755); err != nil {
		log.Fatal(err)
	}

	// Create a template file
	templateContent := `# {{ .Values.title }}
Version: {{ .Values.version }}
`
	if err := os.WriteFile(filepath.Join(templatesDir, "readme.md"), []byte(templateContent), 0644); err != nil {
		log.Fatal(err)
	}

	// Create a values file
	valuesContent := `
title: My Project
version: 1.0.0
`
	valuesPath := filepath.Join(tempDir, "values.yaml")
	if err := os.WriteFile(valuesPath, []byte(valuesContent), 0644); err != nil {
		log.Fatal(err)
	}

	// Render templates
	results, err := tmpltr.Render(&tmpltr.RenderOptions{
		TemplatesDir: templatesDir,
		ValueFiles:   []string{valuesPath},
	})
	if err != nil {
		log.Fatal(err)
	}

	// Access rendered content programmatically
	for name, content := range results {
		fmt.Printf("Template: %s\n%s", name, content)
	}
	// Output:
	// Template: readme.md
	// # My Project
	// Version: 1.0.0
}

func ExampleRender_withInlineValues() {
	// Create temporary directories for the example
	tempDir, err := os.MkdirTemp("", "tmpltr-example")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	templatesDir := filepath.Join(tempDir, "templates")
	if err := os.MkdirAll(templatesDir, 0755); err != nil {
		log.Fatal(err)
	}

	// Create a template file
	templateContent := `Environment: {{ .Values.env }}
Debug: {{ .Values.debug }}
`
	if err := os.WriteFile(filepath.Join(templatesDir, "config.txt"), []byte(templateContent), 0644); err != nil {
		log.Fatal(err)
	}

	// Render with inline values only
	results, err := tmpltr.Render(&tmpltr.RenderOptions{
		TemplatesDir: templatesDir,
		Values: map[string]any{
			"env":   "production",
			"debug": false,
		},
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Print(results["config.txt"])
	// Output:
	// Environment: production
	// Debug: false
}

func ExampleRenderTemplate() {
	// Create temporary directories for the example
	tempDir, err := os.MkdirTemp("", "tmpltr-example")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	templatesDir := filepath.Join(tempDir, "templates")
	if err := os.MkdirAll(templatesDir, 0755); err != nil {
		log.Fatal(err)
	}

	// Create a template file
	templateContent := `Hello {{ .Values.name }}! Version: {{ .Values.version }}`
	if err := os.WriteFile(filepath.Join(templatesDir, "greeting.tmpl"), []byte(templateContent), 0644); err != nil {
		log.Fatal(err)
	}

	// Render a single template
	result, err := tmpltr.RenderTemplate(&tmpltr.RenderOptions{
		TemplatesDir: templatesDir,
		Values: map[string]any{
			"name":    "World",
			"version": "1.0.0",
		},
	}, "greeting.tmpl")
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(result)
	// Output: Hello World! Version: 1.0.0
}

func ExampleRenderWithManifest() {
	// Create a temporary manifest file
	tempDir, err := os.MkdirTemp("", "tmpltr-example")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	templatesDir := filepath.Join(tempDir, "templates")
	if err := os.MkdirAll(templatesDir, 0755); err != nil {
		log.Fatal(err)
	}

	// Create a simple template
	templateContent := `name: {{ .Values.appName }}`
	if err := os.WriteFile(filepath.Join(templatesDir, "config.tmpl"), []byte(templateContent), 0644); err != nil {
		log.Fatal(err)
	}

	// Create values file
	valuesContent := `appName: MyApp`
	if err := os.WriteFile(filepath.Join(tempDir, "values.yaml"), []byte(valuesContent), 0644); err != nil {
		log.Fatal(err)
	}

	manifestContent := `
values:
  - values.yaml

renderings:
  - template: config.tmpl
    output: output/config.yaml
`
	manifestPath := filepath.Join(tempDir, "manifest.yaml")
	if err := os.WriteFile(manifestPath, []byte(manifestContent), 0644); err != nil {
		log.Fatal(err)
	}

	tasks, err := tmpltr.RenderWithManifest(&tmpltr.ManifestOptions{
		ManifestPath: manifestPath,
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Tasks: %d\n", len(tasks))
	fmt.Printf("Template: %s\n", tasks[0].Template)
	fmt.Printf("AppName: %s\n", tasks[0].Values["appName"])
	// Output:
	// Tasks: 1
	// Template: config.tmpl
	// AppName: MyApp
}