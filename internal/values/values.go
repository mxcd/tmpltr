// Package values provides functionality for loading and merging YAML value files.
package values

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// LoadFile loads a single YAML file and returns its contents as a map.
func LoadFile(path string) (map[string]interface{}, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading file %s: %w", path, err)
	}

	var result map[string]interface{}
	if err := yaml.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("parsing YAML in %s: %w", path, err)
	}

	if result == nil {
		result = make(map[string]interface{})
	}

	return result, nil
}

// LoadFiles loads and merges multiple YAML files.
// Files are merged in order, with later files overriding earlier ones.
func LoadFiles(paths []string) (map[string]interface{}, error) {
	result := make(map[string]interface{})

	for _, path := range paths {
		values, err := LoadFile(path)
		if err != nil {
			return nil, fmt.Errorf("loading values from %s: %w", path, err)
		}
		result = Merge(result, values)
	}

	return result, nil
}

// Merge performs a deep merge of two maps.
// Values from override take precedence over values from base.
// Nested maps are merged recursively.
func Merge(base, override map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{})

	// Copy base values
	for key, value := range base {
		result[key] = deepCopy(value)
	}

	// Merge override values
	for key, overrideValue := range override {
		if baseValue, exists := result[key]; exists {
			// Both have the key - check if both are maps for deep merge
			baseMap, baseIsMap := baseValue.(map[string]interface{})
			overrideMap, overrideIsMap := overrideValue.(map[string]interface{})

			if baseIsMap && overrideIsMap {
				result[key] = Merge(baseMap, overrideMap)
			} else {
				// Override takes precedence
				result[key] = deepCopy(overrideValue)
			}
		} else {
			result[key] = deepCopy(overrideValue)
		}
	}

	return result
}

// deepCopy creates a deep copy of a value.
func deepCopy(value interface{}) interface{} {
	if value == nil {
		return nil
	}

	switch v := value.(type) {
	case map[string]interface{}:
		result := make(map[string]interface{}, len(v))
		for key, val := range v {
			result[key] = deepCopy(val)
		}
		return result
	case []interface{}:
		result := make([]interface{}, len(v))
		for i, val := range v {
			result[i] = deepCopy(val)
		}
		return result
	default:
		// Primitive types are already copies
		return v
	}
}

// FindValuesFile looks for a values.yaml or values.yml file in the given directory.
// Returns the path to the found file, or an empty string if not found.
func FindValuesFile(directory string) (string, error) {
	candidates := []string{"values.yaml", "values.yml"}

	for _, candidate := range candidates {
		path := filepath.Join(directory, candidate)
		if _, err := os.Stat(path); err == nil {
			return path, nil
		} else if !os.IsNotExist(err) {
			return "", fmt.Errorf("checking for %s: %w", path, err)
		}
	}

	return "", nil
}

// IsYAMLFile returns true if the file has a .yaml or .yml extension.
func IsYAMLFile(path string) bool {
	ext := filepath.Ext(path)
	return ext == ".yaml" || ext == ".yml"
}

// ResolveValueFiles resolves a list of value file paths.
// If a path is a directory, it looks for values.yaml or values.yml within it.
// Returns the resolved list of file paths.
func ResolveValueFiles(paths []string) ([]string, error) {
	var resolved []string

	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("accessing %s: %w", path, err)
		}

		if info.IsDir() {
			valuesFile, err := FindValuesFile(path)
			if err != nil {
				return nil, err
			}
			if valuesFile == "" {
				return nil, fmt.Errorf("no values.yaml or values.yml found in directory %s", path)
			}
			resolved = append(resolved, valuesFile)
		} else {
			resolved = append(resolved, path)
		}
	}

	return resolved, nil
}