// Package tmpltr provides a public API for the tmpltr templating tool.
// It offers functions for rendering Go templates with YAML values.
package tmpltr

import (
	"path/filepath"

	"github.com/mxcd/tmpltr/internal/engine"
	"github.com/mxcd/tmpltr/internal/manifest"
	"github.com/mxcd/tmpltr/internal/repo"
	"github.com/mxcd/tmpltr/internal/values"
)

// RenderTemplateOptions contains options for rendering a single template.
type RenderTemplateOptions struct {
	// TemplateContent is the template string to render.
	TemplateContent string
	// Values is the map of values to use for rendering.
	Values map[string]interface{}
}

// RenderOptions contains options for rendering templates from a directory.
type RenderOptions struct {
	// TemplatesDir is the path to the directory containing templates.
	TemplatesDir string
	// ValueFiles is a list of YAML value file paths to load and merge.
	ValueFiles []string
	// Values is an optional map of values to merge on top of loaded values.
	Values map[string]interface{}
	// Repo specifies a Git repository as template source (optional).
	// When set, templates are loaded from the cloned repository instead of TemplatesDir.
	Repo *RepoOptions
}

// RepoOptions contains options for cloning templates from a Git repository.
type RepoOptions struct {
	// URL is the Git repository URL (https:// or git@).
	URL string
	// Ref is the branch, tag, or commit to checkout (optional, default: HEAD).
	Ref string
	// SubPath is the subdirectory within the repo to use as templates (optional).
	SubPath string
	// Auth contains authentication credentials (optional).
	Auth *RepoAuth
}

// RepoAuth contains authentication credentials for Git operations.
type RepoAuth struct {
	// Username for HTTPS authentication.
	Username string
	// Password or token for HTTPS authentication.
	Password string
	// SSHKey is the private key content for SSH authentication.
	SSHKey []byte
	// SSHKeyPassword is the passphrase for the SSH key (optional).
	SSHKeyPassword string
}

// TemplateRepo represents a cloned Git repository containing templates.
type TemplateRepo struct {
	repository *repo.Repository
}

// CloneTemplates clones a Git repository in-memory and returns a TemplateRepo.
func CloneTemplates(options *RepoOptions) (*TemplateRepo, error) {
	if options == nil {
		return nil, nil
	}

	repoOptions := &repo.Options{
		URL:     options.URL,
		Ref:     options.Ref,
		SubPath: options.SubPath,
	}

	// Convert auth if provided
	if options.Auth != nil {
		repoOptions.Auth = &repo.Auth{
			Username:       options.Auth.Username,
			Password:       options.Auth.Password,
			SSHKey:         options.Auth.SSHKey,
			SSHKeyPassword: options.Auth.SSHKeyPassword,
		}
	} else {
		// Try to get auth from environment
		repoOptions.Auth = repo.AuthFromEnv()
	}

	repository, err := repo.Clone(repoOptions)
	if err != nil {
		return nil, err
	}

	return &TemplateRepo{
		repository: repository,
	}, nil
}

// ListFiles returns all template files in the repository.
func (t *TemplateRepo) ListFiles() ([]string, error) {
	return t.repository.ListFiles()
}

// ReadFile reads a template file from the repository.
func (t *TemplateRepo) ReadFile(path string) ([]byte, error) {
	return t.repository.ReadFile(path)
}

// ManifestOptions contains options for manifest-based rendering.
type ManifestOptions struct {
	// ManifestPath is the path to the manifest YAML file.
	ManifestPath string
	// ValueFiles is a list of additional YAML value file paths to merge.
	ValueFiles []string
	// Values is an optional map of values to merge on top of loaded values.
	Values map[string]interface{}
}

// RenderTask represents a single template rendering task.
type RenderTask struct {
	// Template is the template file path (relative to templates directory).
	Template string
	// Output is the output file path.
	Output string
	// Values is the merged values map for this rendering.
	Values map[string]interface{}
}

// LoadValues loads and merges values from one or more YAML files.
// Files are merged in order, with later files overriding earlier ones.
func LoadValues(paths ...string) (map[string]interface{}, error) {
	return values.LoadFiles(paths)
}

// MergeValues performs a deep merge of multiple value maps.
// Later maps override earlier ones. Nested maps are merged recursively.
func MergeValues(maps ...map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{})
	for _, m := range maps {
		result = values.Merge(result, m)
	}
	return result
}

// Render renders all templates in a directory with the provided values.
// It returns a map of template names to their rendered content.
func Render(options *RenderOptions) (map[string]string, error) {
	if options == nil {
		options = &RenderOptions{}
	}

	// Load values from files
	loadedValues := make(map[string]interface{})
	if len(options.ValueFiles) > 0 {
		var err error
		loadedValues, err = values.LoadFiles(options.ValueFiles)
		if err != nil {
			return nil, err
		}
	}

	// Merge with provided values
	if options.Values != nil {
		loadedValues = values.Merge(loadedValues, options.Values)
	}

	var eng *engine.Engine

	// Check if we're using a Git repository as template source
	if options.Repo != nil {
		templateRepo, err := CloneTemplates(options.Repo)
		if err != nil {
			return nil, err
		}

		eng, err = engine.NewEngineFromFS(templateRepo.repository.TemplateFS(), &engine.Options{})
		if err != nil {
			return nil, err
		}
	} else {
		// Create engine from local directory
		var err error
		eng, err = engine.NewEngine(&engine.Options{
			TemplatesDir: options.TemplatesDir,
		})
		if err != nil {
			return nil, err
		}
	}

	return eng.RenderAll(loadedValues)
}

// RenderTemplate renders a single template from a directory with the provided values.
// It returns the rendered content as a string.
func RenderTemplate(options *RenderOptions, templateName string) (string, error) {
	if options == nil {
		options = &RenderOptions{}
	}

	// Load values from files
	loadedValues := make(map[string]interface{})
	if len(options.ValueFiles) > 0 {
		var err error
		loadedValues, err = values.LoadFiles(options.ValueFiles)
		if err != nil {
			return "", err
		}
	}

	// Merge with provided values
	if options.Values != nil {
		loadedValues = values.Merge(loadedValues, options.Values)
	}

	var eng *engine.Engine

	// Check if we're using a Git repository as template source
	if options.Repo != nil {
		templateRepo, err := CloneTemplates(options.Repo)
		if err != nil {
			return "", err
		}

		eng, err = engine.NewEngineFromFS(templateRepo.repository.TemplateFS(), &engine.Options{})
		if err != nil {
			return "", err
		}
	} else {
		// Create engine from local directory
		var err error
		eng, err = engine.NewEngine(&engine.Options{
			TemplatesDir: options.TemplatesDir,
		})
		if err != nil {
			return "", err
		}
	}

	return eng.Render(templateName, loadedValues)
}

// RenderWithManifest loads a manifest file and collects all render tasks.
// It returns a list of RenderTask objects that can be processed.
func RenderWithManifest(options *ManifestOptions) ([]RenderTask, error) {
	if options == nil {
		options = &ManifestOptions{}
	}

	// Load manifest
	manifestData, err := manifest.LoadManifest(options.ManifestPath)
	if err != nil {
		return nil, err
	}

	// Load CLI values
	cliValues := make(map[string]interface{})
	if len(options.ValueFiles) > 0 {
		cliValues, err = values.LoadFiles(options.ValueFiles)
		if err != nil {
			return nil, err
		}
	}

	// Merge with provided values
	if options.Values != nil {
		cliValues = values.Merge(cliValues, options.Values)
	}

	// Get manifest directory for resolving paths
	manifestDir := filepath.Dir(options.ManifestPath)

	// Collect render tasks
	tasks, err := manifestData.CollectRenderings(manifestDir, cliValues)
	if err != nil {
		return nil, err
	}

	// Convert internal tasks to public API tasks
	result := make([]RenderTask, len(tasks))
	for i, task := range tasks {
		result[i] = RenderTask{
			Template: task.Template,
			Output:   task.Output,
			Values:   task.Values,
		}
	}

	return result, nil
}