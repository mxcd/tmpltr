// Package manifest provides functionality for loading and processing manifest files
// that define template-to-output mappings with hierarchical value inheritance.
package manifest

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/mxcd/tmpltr/internal/values"
	"gopkg.in/yaml.v3"
)

// Rendering represents a single template-to-output mapping.
type Rendering struct {
	Template string `yaml:"template"`
	Output   string `yaml:"output"`
}

// Group represents a named group with values and renderings.
// Groups can be nested to create hierarchical value inheritance.
type Group struct {
	Name       string      `yaml:"name"`
	Values     []string    `yaml:"values,omitempty"`
	Renderings []Rendering `yaml:"renderings,omitempty"`
	Groups     []Group     `yaml:"groups,omitempty"`
}

// Manifest represents the complete manifest file structure.
type Manifest struct {
	Values     []string    `yaml:"values,omitempty"`
	Renderings []Rendering `yaml:"renderings,omitempty"`
	Groups     []Group     `yaml:"groups,omitempty"`
}

// RenderTask represents a single rendering task with its template, output path, and merged values.
type RenderTask struct {
	Template string                 // Template file path (relative to templates directory)
	Output   string                 // Output file path
	Values   map[string]interface{} // Merged values for this rendering
}

// Options contains configuration options for manifest loading.
type Options struct {
	// BaseDir is the base directory for resolving relative paths in the manifest.
	// Typically this is the directory containing the manifest file.
	BaseDir string
}

// LoadManifest loads and parses a manifest YAML file from the given path.
func LoadManifest(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading manifest file %s: %w", path, err)
	}

	var manifest Manifest
	if err := yaml.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("parsing manifest YAML in %s: %w", path, err)
	}

	return &manifest, nil
}

// CollectRenderings recursively collects all renderings from the manifest with their merged values.
// The baseDir parameter specifies the directory for resolving relative paths (typically the manifest's directory).
// The cliValues parameter contains additional CLI-provided values that override all manifest values.
func (m *Manifest) CollectRenderings(baseDir string, cliValues map[string]interface{}) ([]RenderTask, error) {
	// Load root-level values
	rootValues, err := loadValuesFromPaths(m.Values, baseDir)
	if err != nil {
		return nil, fmt.Errorf("loading root values: %w", err)
	}

	// Merge CLI values on top of root values
	if cliValues != nil {
		rootValues = values.Merge(rootValues, cliValues)
	}

	var tasks []RenderTask

	// Collect root-level renderings
	for _, rendering := range m.Renderings {
		task := RenderTask{
			Template: rendering.Template,
			Output:   resolveOutputPath(rendering.Output, baseDir),
			Values:   deepCopyValues(rootValues),
		}
		tasks = append(tasks, task)
	}

	// Recursively collect renderings from groups
	for _, group := range m.Groups {
		groupTasks, err := collectGroupRenderings(&group, baseDir, rootValues, cliValues)
		if err != nil {
			return nil, fmt.Errorf("collecting renderings from group %q: %w", group.Name, err)
		}
		tasks = append(tasks, groupTasks...)
	}

	return tasks, nil
}

// collectGroupRenderings recursively collects renderings from a group and its subgroups.
func collectGroupRenderings(group *Group, baseDir string, parentValues map[string]interface{}, cliValues map[string]interface{}) ([]RenderTask, error) {
	// Load group-specific values
	groupValues, err := loadValuesFromPaths(group.Values, baseDir)
	if err != nil {
		return nil, fmt.Errorf("loading values for group %q: %w", group.Name, err)
	}

	// Merge: parent values -> group values -> CLI values
	mergedValues := values.Merge(parentValues, groupValues)
	if cliValues != nil {
		mergedValues = values.Merge(mergedValues, cliValues)
	}

	var tasks []RenderTask

	// Collect renderings from this group
	for _, rendering := range group.Renderings {
		task := RenderTask{
			Template: rendering.Template,
			Output:   resolveOutputPath(rendering.Output, baseDir),
			Values:   deepCopyValues(mergedValues),
		}
		tasks = append(tasks, task)
	}

	// Recursively collect renderings from subgroups
	for _, subgroup := range group.Groups {
		subgroupTasks, err := collectGroupRenderings(&subgroup, baseDir, mergedValues, cliValues)
		if err != nil {
			return nil, fmt.Errorf("collecting renderings from subgroup %q: %w", subgroup.Name, err)
		}
		tasks = append(tasks, subgroupTasks...)
	}

	return tasks, nil
}

// loadValuesFromPaths loads and merges values from a list of file paths.
func loadValuesFromPaths(paths []string, baseDir string) (map[string]interface{}, error) {
	result := make(map[string]interface{})

	for _, path := range paths {
		// Resolve path relative to baseDir
		fullPath := path
		if !filepath.IsAbs(path) {
			fullPath = filepath.Join(baseDir, path)
		}

		fileValues, err := values.LoadFile(fullPath)
		if err != nil {
			return nil, fmt.Errorf("loading values from %s: %w", fullPath, err)
		}

		result = values.Merge(result, fileValues)
	}

	return result, nil
}

// resolveOutputPath resolves an output path relative to the base directory.
func resolveOutputPath(outputPath, baseDir string) string {
	if filepath.IsAbs(outputPath) {
		return outputPath
	}
	return filepath.Join(baseDir, outputPath)
}

// deepCopyValues creates a deep copy of a values map.
func deepCopyValues(source map[string]interface{}) map[string]interface{} {
	if source == nil {
		return make(map[string]interface{})
	}

	result := make(map[string]interface{}, len(source))
	for key, value := range source {
		result[key] = deepCopyValue(value)
	}
	return result
}

// deepCopyValue creates a deep copy of a value.
func deepCopyValue(value interface{}) interface{} {
	if value == nil {
		return nil
	}

	switch v := value.(type) {
	case map[string]interface{}:
		return deepCopyValues(v)
	case []interface{}:
		result := make([]interface{}, len(v))
		for i, item := range v {
			result[i] = deepCopyValue(item)
		}
		return result
	default:
		// Primitive types are already copies
		return v
	}
}