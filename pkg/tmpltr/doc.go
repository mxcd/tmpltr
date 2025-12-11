/*
Package tmpltr provides Go text template rendering with YAML values.

tmpltr is a flexible template engine that supports Helm-like template functions,
hierarchical value merging, and manifest-based rendering for complex multi-file
output scenarios.

# Basic Usage

Load values and render templates from a directory:

	results, err := tmpltr.Render(&tmpltr.RenderOptions{
		TemplatesDir: "./templates",
		ValueFiles:   []string{"values.yaml"},
	})
	if err != nil {
		log.Fatal(err)
	}
	for name, content := range results {
		fmt.Printf("--- %s ---\n%s\n", name, content)
	}

# Load and Merge Values

Load and merge multiple value files:

	values, err := tmpltr.LoadValues("base.yaml", "env.yaml", "local.yaml")
	if err != nil {
		log.Fatal(err)
	}

	// Programmatic value merging
	merged := tmpltr.MergeValues(values, map[string]any{
		"override": "value",
	})

# Render Single Template

Render a specific template from a directory:

	content, err := tmpltr.RenderTemplate(&tmpltr.RenderOptions{
		TemplatesDir: "./templates",
		Values: map[string]any{
			"name": "World",
		},
	}, "greeting.tmpl")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(content)

# Manifest-Based Rendering

For complex scenarios with multiple output files and hierarchical values:

	tasks, err := tmpltr.RenderWithManifest(&tmpltr.ManifestOptions{
		ManifestPath: "manifest.yaml",
	})
	if err != nil {
		log.Fatal(err)
	}
	for _, task := range tasks {
		fmt.Printf("Template: %s -> Output: %s\n", task.Template, task.Output)
	}

# Template Functions

tmpltr provides Helm-like template functions:

  - String: upper, lower, trim, trimPrefix, trimSuffix, replace, quote, squote
  - Default: default (fallback value)
  - Conditional: ternary, empty
  - List: first, last, join
  - Dict: get, hasKey
  - Type conversion: toString, toInt, toBool
*/
package tmpltr