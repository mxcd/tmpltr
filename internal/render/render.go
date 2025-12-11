// Package render provides the rendering orchestration for tmpltr.
// It coordinates the template engine and values loading to produce output.
package render

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/template"

	"github.com/mxcd/tmpltr/internal/engine"
	"github.com/mxcd/tmpltr/internal/manifest"
	"github.com/mxcd/tmpltr/internal/repo"
	"github.com/mxcd/tmpltr/internal/values"
)

// Config contains all configuration options for the Renderer.
type Config struct {
	// TemplatesDir is the directory containing template files.
	TemplatesDir string
	// ValueFiles is a list of paths to value files (YAML).
	// If a path is a directory, it looks for values.yaml or values.yml within it.
	ValueFiles []string
	// OutputPath specifies where to write output.
	// "-" for stdout, a file path for single file output, or empty for directory output.
	OutputPath string
	// OutputDir specifies the directory for multi-file output.
	// Used when rendering multiple templates to separate files.
	OutputDir string
	// ManifestPath is the path to a manifest file for template-to-output mappings.
	// When set, manifest-based rendering is used instead of directory-based rendering.
	ManifestPath string
	// RepoURL is the Git repository URL to clone templates from (optional).
	// When set, templates are loaded from the cloned repository instead of TemplatesDir.
	RepoURL string
	// RepoRef is the branch, tag, or commit to checkout (optional, default: HEAD).
	RepoRef string
	// RepoPath is the subdirectory within the repository to use as templates (optional).
	RepoPath string
	// Clear removes all files in OutputDir before writing (only applies to directory output).
	Clear bool
	// DryRun prevents actual file writes; output is discarded or written to stdout.
	DryRun bool
	// Verbose enables verbose output logging.
	Verbose bool
	// Stdout is the writer for standard output (defaults to os.Stdout).
	Stdout io.Writer
	// Stderr is the writer for error/verbose output (defaults to os.Stderr).
	Stderr io.Writer
}

// Renderer orchestrates the template engine and values loading.
type Renderer struct {
	config     *Config
	engine     *engine.Engine
	values     map[string]interface{}
	repository *repo.Repository
}

// NewRenderer creates a new Renderer instance with the given configuration.
// It initializes the template engine and loads all value files.
func NewRenderer(config *Config) (*Renderer, error) {
	if config == nil {
		return nil, fmt.Errorf("config cannot be nil")
	}

	// Set default writers
	if config.Stdout == nil {
		config.Stdout = os.Stdout
	}
	if config.Stderr == nil {
		config.Stderr = os.Stderr
	}

	var engineInstance *engine.Engine
	var repository *repo.Repository

	// Check if we're using a Git repository as template source
	if config.RepoURL != "" {
		// Clone the repository in-memory
		repoOptions := &repo.Options{
			URL:     config.RepoURL,
			Ref:     config.RepoRef,
			SubPath: config.RepoPath,
			Auth:    repo.AuthFromEnv(),
		}

		var err error
		repository, err = repo.Clone(repoOptions)
		if err != nil {
			return nil, fmt.Errorf("cloning repository: %w", err)
		}

		// Create engine from repository filesystem
		engineInstance, err = engine.NewEngineFromFS(repository.TemplateFS(), &engine.Options{})
		if err != nil {
			return nil, fmt.Errorf("initializing engine from repository: %w", err)
		}

		if config.Verbose {
			fmt.Fprintf(config.Stderr, "Cloned repository: %s\n", config.RepoURL)
			if config.RepoRef != "" {
				fmt.Fprintf(config.Stderr, "Ref: %s\n", config.RepoRef)
			}
			if config.RepoPath != "" {
				fmt.Fprintf(config.Stderr, "SubPath: %s\n", config.RepoPath)
			}
		}
	} else {
		// For manifest-based rendering, we don't require TemplatesDir upfront
		// as the templates directory will be derived from the manifest location
		if config.ManifestPath == "" {
			// Validate configuration for non-manifest mode
			if config.TemplatesDir == "" {
				return nil, fmt.Errorf("templates directory is required")
			}

			// Check templates directory exists
			if _, err := os.Stat(config.TemplatesDir); err != nil {
				return nil, fmt.Errorf("templates directory: %w", err)
			}
		}

		// Initialize engine only if templates directory is specified
		if config.TemplatesDir != "" {
			var err error
			engineInstance, err = engine.NewEngine(&engine.Options{
				TemplatesDir: config.TemplatesDir,
			})
			if err != nil {
				return nil, fmt.Errorf("initializing engine: %w", err)
			}
		}
	}

	// Load CLI values (used for both manifest and non-manifest modes)
	loadedValues := make(map[string]interface{})
	if len(config.ValueFiles) > 0 {
		resolvedPaths, err := values.ResolveValueFiles(config.ValueFiles)
		if err != nil {
			return nil, fmt.Errorf("resolving value files: %w", err)
		}

		loadedValues, err = values.LoadFiles(resolvedPaths)
		if err != nil {
			return nil, fmt.Errorf("loading values: %w", err)
		}
	}

	return &Renderer{
		config:     config,
		engine:     engineInstance,
		values:     loadedValues,
		repository: repository,
	}, nil
}

// Run executes the full rendering pipeline.
func (r *Renderer) Run() error {
	// Check if manifest-based rendering is requested
	if r.config.ManifestPath != "" {
		return r.runManifestBased()
	}

	// Render all templates
	results, err := r.engine.RenderAll(r.values)
	if err != nil {
		return fmt.Errorf("rendering templates: %w", err)
	}

	// Determine output mode
	if r.config.OutputPath == "-" {
		// Single output to stdout
		return r.writeToStdout(results)
	} else if r.config.OutputPath != "" {
		// Single file output
		return r.writeToSingleFile(results)
	} else if r.config.OutputDir != "" {
		// Directory output
		return r.writeToDirectory(results)
	}

	// Default: stdout
	return r.writeToStdout(results)
}

// runManifestBased executes the manifest-based rendering pipeline.
func (r *Renderer) runManifestBased() error {
	// Load manifest
	manifestData, err := manifest.LoadManifest(r.config.ManifestPath)
	if err != nil {
		return fmt.Errorf("loading manifest: %w", err)
	}

	// Get the manifest's directory for resolving relative paths
	manifestDir := filepath.Dir(r.config.ManifestPath)
	if manifestDir == "" || manifestDir == "." {
		manifestDir, err = os.Getwd()
		if err != nil {
			return fmt.Errorf("getting current directory: %w", err)
		}
	} else if !filepath.IsAbs(manifestDir) {
		currentDirectory, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("getting current directory: %w", err)
		}
		manifestDir = filepath.Join(currentDirectory, manifestDir)
	}

	// Determine templates directory
	templatesDirectory := r.config.TemplatesDir
	if templatesDirectory == "" {
		// Default to a "templates" subdirectory relative to the manifest
		templatesDirectory = filepath.Join(manifestDir, "templates")
	}

	// Load all templates into a shared template tree (including helpers)
	sharedTemplates, err := r.loadSharedTemplates(templatesDirectory)
	if err != nil {
		return fmt.Errorf("loading shared templates: %w", err)
	}

	// Collect all render tasks from manifest
	tasks, err := manifestData.CollectRenderings(manifestDir, r.values)
	if err != nil {
		return fmt.Errorf("collecting renderings from manifest: %w", err)
	}

	if r.config.Verbose {
		fmt.Fprintf(r.config.Stderr, "Found %d render tasks in manifest\n", len(tasks))
	}

	// Process each render task
	for _, task := range tasks {
		if err := r.renderTaskWithShared(task, sharedTemplates, templatesDirectory); err != nil {
			return fmt.Errorf("rendering task %s -> %s: %w", task.Template, task.Output, err)
		}
	}

	return nil
}

// loadSharedTemplates loads all templates from the directory into a shared template tree.
// Helper files (_helpers.tpl) are loaded first and not rendered as output.
func (r *Renderer) loadSharedTemplates(templatesDirectory string) (*template.Template, error) {
	root := template.New("")

	// Add include function that captures the root template
	funcs := getTemplateFunctions()
	funcs["include"] = func(name string, data interface{}) (string, error) {
		tmpl := root.Lookup(name)
		if tmpl == nil {
			return "", fmt.Errorf("template %q not found", name)
		}
		var buf strings.Builder
		if err := tmpl.Execute(&buf, data); err != nil {
			return "", err
		}
		return buf.String(), nil
	}

	root = root.Funcs(funcs)

	// Check if templates directory exists
	if _, err := os.Stat(templatesDirectory); os.IsNotExist(err) {
		return root, nil // Return empty template tree if directory doesn't exist
	}

	// Collect all files, separating helpers from regular templates
	var helperPaths []string
	var regularPaths []string

	err := filepath.WalkDir(templatesDirectory, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}

		baseName := filepath.Base(path)
		if baseName == "_helpers.tpl" {
			helperPaths = append(helperPaths, path)
		} else {
			regularPaths = append(regularPaths, path)
		}
		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("walking templates directory: %w", err)
	}

	// Load helpers first so their definitions are available to other templates
	for _, path := range helperPaths {
		relPath, err := filepath.Rel(templatesDirectory, path)
		if err != nil {
			return nil, fmt.Errorf("calculating relative path for %s: %w", path, err)
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("reading helper file %s: %w", path, err)
		}

		_, err = root.New(relPath).Parse(string(content))
		if err != nil {
			return nil, fmt.Errorf("parsing helper %s: %w", relPath, err)
		}

		if r.config.Verbose {
			fmt.Fprintf(r.config.Stderr, "Loaded helper: %s\n", relPath)
		}
	}

	// Then load regular templates
	for _, path := range regularPaths {
		relPath, err := filepath.Rel(templatesDirectory, path)
		if err != nil {
			return nil, fmt.Errorf("calculating relative path for %s: %w", path, err)
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("reading template file %s: %w", path, err)
		}

		_, err = root.New(relPath).Parse(string(content))
		if err != nil {
			return nil, fmt.Errorf("parsing template %s: %w", relPath, err)
		}
	}

	return root, nil
}

// renderTaskWithShared renders a single template task using the shared template tree.
func (r *Renderer) renderTaskWithShared(task manifest.RenderTask, sharedTemplates *template.Template, templatesDirectory string) error {
	// Look up the template in the shared tree
	tmpl := sharedTemplates.Lookup(task.Template)
	if tmpl == nil {
		return fmt.Errorf("template %q not found in shared templates", task.Template)
	}

	// Prepare output
	if r.config.DryRun {
		if r.config.Verbose {
			fmt.Fprintf(r.config.Stderr, "[dry-run] Would render: %s -> %s\n", task.Template, task.Output)
		}
		return nil
	}

	// Ensure output directory exists
	outputDirectory := filepath.Dir(task.Output)
	if err := os.MkdirAll(outputDirectory, 0755); err != nil {
		return fmt.Errorf("creating output directory %s: %w", outputDirectory, err)
	}

	// Create output file
	outputFile, err := os.Create(task.Output)
	if err != nil {
		return fmt.Errorf("creating output file %s: %w", task.Output, err)
	}
	defer outputFile.Close()

	// Wrap values in .Values object like Helm
	data := map[string]interface{}{
		"Values": task.Values,
	}

	// Execute template
	if err := tmpl.Execute(outputFile, data); err != nil {
		return fmt.Errorf("executing template %s: %w", task.Template, err)
	}

	if r.config.Verbose {
		fmt.Fprintf(r.config.Stderr, "Rendered: %s -> %s\n", task.Template, task.Output)
	}

	return nil
}

// FailError is returned when a template explicitly fails using the fail function.
type FailError struct {
	Message string
}

func (e *FailError) Error() string {
	return e.Message
}

// getTemplateFunctions returns the template function map for manifest-based rendering.
// This mirrors the functions from the engine package.
func getTemplateFunctions() template.FuncMap {
	return template.FuncMap{
		// String functions
		"upper":      upper,
		"lower":      lower,
		"title":      title,
		"trim":       trim,
		"trimPrefix": trimPrefix,
		"trimSuffix": trimSuffix,
		"replace":    replace,
		"quote":      quote,
		"squote":     squote,

		// Default function
		"default": defaultValue,

		// Conditional functions
		"ternary": ternary,
		"empty":   empty,

		// List functions
		"first": first,
		"last":  last,
		"join":  join,

		// Dict functions
		"get":    get,
		"hasKey": hasKey,

		// Type conversion
		"toString": toString,
		"toInt":    toInt,
		"toBool":   toBool,

		// Error functions
		"fail":     fail,
		"required": required,

		// Indentation functions
		"indent":  indent,
		"nindent": nindent,
	}
}

// writeToStdout writes all rendered templates to stdout.
// Templates are written in sorted order for consistent output.
func (r *Renderer) writeToStdout(results map[string]string) error {
	// Get sorted keys for consistent output order
	names := make([]string, 0, len(results))
	for name := range results {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		content := results[name]
		if r.config.Verbose {
			fmt.Fprintf(r.config.Stderr, "--- %s ---\n", name)
		}
		fmt.Fprint(r.config.Stdout, content)
	}
	return nil
}

// writeToSingleFile writes all rendered templates to a single file.
// Templates are written in sorted order for consistent output.
func (r *Renderer) writeToSingleFile(results map[string]string) error {
	if r.config.DryRun {
		if r.config.Verbose {
			fmt.Fprintf(r.config.Stderr, "[dry-run] Would write to: %s\n", r.config.OutputPath)
		}
		return r.writeToStdout(results)
	}

	// Ensure parent directory exists
	parentDir := filepath.Dir(r.config.OutputPath)
	if err := os.MkdirAll(parentDir, 0755); err != nil {
		return fmt.Errorf("creating parent directory: %w", err)
	}

	file, err := os.Create(r.config.OutputPath)
	if err != nil {
		return fmt.Errorf("creating output file: %w", err)
	}
	defer file.Close()

	// Get sorted keys for consistent output order
	names := make([]string, 0, len(results))
	for name := range results {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		content := results[name]
		if r.config.Verbose {
			fmt.Fprintf(r.config.Stderr, "Writing %s to %s\n", name, r.config.OutputPath)
		}
		if _, err := file.WriteString(content); err != nil {
			return fmt.Errorf("writing content: %w", err)
		}
	}

	return nil
}

// writeToDirectory writes each rendered template to a separate file in the output directory.
func (r *Renderer) writeToDirectory(results map[string]string) error {
	// Clear directory if requested
	if r.config.Clear && !r.config.DryRun {
		if err := r.clearDirectory(r.config.OutputDir); err != nil {
			return fmt.Errorf("clearing output directory: %w", err)
		}
	}

	for name, content := range results {
		outputPath := filepath.Join(r.config.OutputDir, name)

		if r.config.DryRun {
			if r.config.Verbose {
				fmt.Fprintf(r.config.Stderr, "[dry-run] Would write: %s\n", outputPath)
			}
			continue
		}

		// Ensure parent directory exists
		parentDir := filepath.Dir(outputPath)
		if err := os.MkdirAll(parentDir, 0755); err != nil {
			return fmt.Errorf("creating directory for %s: %w", name, err)
		}

		if r.config.Verbose {
			fmt.Fprintf(r.config.Stderr, "Writing: %s\n", outputPath)
		}

		if err := os.WriteFile(outputPath, []byte(content), 0644); err != nil {
			return fmt.Errorf("writing %s: %w", outputPath, err)
		}
	}

	return nil
}

// clearDirectory removes all files and subdirectories in the given directory.
func (r *Renderer) clearDirectory(directory string) error {
	entries, err := os.ReadDir(directory)
	if os.IsNotExist(err) {
		return nil // Nothing to clear
	}
	if err != nil {
		return fmt.Errorf("reading directory: %w", err)
	}

	for _, entry := range entries {
		path := filepath.Join(directory, entry.Name())
		if r.config.Verbose {
			fmt.Fprintf(r.config.Stderr, "Removing: %s\n", path)
		}
		if err := os.RemoveAll(path); err != nil {
			return fmt.Errorf("removing %s: %w", path, err)
		}
	}

	return nil
}

// Values returns the loaded values map.
// This can be useful for debugging or inspection.
func (r *Renderer) Values() map[string]interface{} {
	return r.values
}

// TemplateNames returns the list of loaded template names.
func (r *Renderer) TemplateNames() []string {
	return r.engine.TemplateNames()
}

// RenderTemplate renders a single template and returns its content.
// This is useful for testing or programmatic access to individual templates.
func (r *Renderer) RenderTemplate(name string) (string, error) {
	return r.engine.Render(name, r.values)
}

// RenderAll renders all templates and returns a map of names to content.
// This is useful for programmatic access without writing to files.
func (r *Renderer) RenderAll() (map[string]string, error) {
	return r.engine.RenderAll(r.values)
}

// Template function implementations for manifest-based rendering.
// These mirror the functions in the engine package.

func upper(s string) string {
	return strings.ToUpper(s)
}

func lower(s string) string {
	return strings.ToLower(s)
}

// title converts a string to title case (first letter of each word capitalized).
func title(s string) string {
	words := strings.Fields(s)
	for i, word := range words {
		if len(word) > 0 {
			runes := []rune(word)
			runes[0] = []rune(strings.ToUpper(string(runes[0])))[0]
			words[i] = string(runes)
		}
	}
	return strings.Join(words, " ")
}

func trim(s string) string {
	return strings.TrimSpace(s)
}

func trimPrefix(prefix, s string) string {
	return strings.TrimPrefix(s, prefix)
}

func trimSuffix(suffix, s string) string {
	return strings.TrimSuffix(s, suffix)
}

func replace(old, new, s string) string {
	return strings.ReplaceAll(s, old, new)
}

func quote(s string) string {
	return fmt.Sprintf("%q", s)
}

func squote(s string) string {
	return "'" + s + "'"
}

func defaultValue(defaultVal, val interface{}) interface{} {
	if empty(val) {
		return defaultVal
	}
	return val
}

func ternary(trueVal, falseVal interface{}, condition bool) interface{} {
	if condition {
		return trueVal
	}
	return falseVal
}

func empty(val interface{}) bool {
	if val == nil {
		return true
	}
	switch v := val.(type) {
	case string:
		return v == ""
	case bool:
		return !v
	case int, int8, int16, int32, int64:
		return v == 0
	case uint, uint8, uint16, uint32, uint64:
		return v == 0
	case float32:
		return v == 0
	case float64:
		return v == 0
	case []interface{}:
		return len(v) == 0
	case map[string]interface{}:
		return len(v) == 0
	default:
		return false
	}
}

func first(list interface{}) interface{} {
	switch v := list.(type) {
	case []interface{}:
		if len(v) > 0 {
			return v[0]
		}
	case []string:
		if len(v) > 0 {
			return v[0]
		}
	}
	return nil
}

func last(list interface{}) interface{} {
	switch v := list.(type) {
	case []interface{}:
		if len(v) > 0 {
			return v[len(v)-1]
		}
	case []string:
		if len(v) > 0 {
			return v[len(v)-1]
		}
	}
	return nil
}

func join(sep string, list interface{}) string {
	switch v := list.(type) {
	case []interface{}:
		strs := make([]string, len(v))
		for i, item := range v {
			strs[i] = toString(item)
		}
		return strings.Join(strs, sep)
	case []string:
		return strings.Join(v, sep)
	}
	return ""
}

func get(m map[string]interface{}, key string) interface{} {
	if m == nil {
		return nil
	}
	return m[key]
}

func hasKey(m map[string]interface{}, key string) bool {
	if m == nil {
		return false
	}
	_, ok := m[key]
	return ok
}

func toString(val interface{}) string {
	if val == nil {
		return ""
	}
	switch v := val.(type) {
	case string:
		return v
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	default:
		return fmt.Sprintf("%v", v)
	}
}

func toInt(val interface{}) int {
	if val == nil {
		return 0
	}
	switch v := val.(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case string:
		i, _ := strconv.Atoi(v)
		return i
	case bool:
		if v {
			return 1
		}
		return 0
	default:
		return 0
	}
}

func toBool(val interface{}) bool {
	if val == nil {
		return false
	}
	switch v := val.(type) {
	case bool:
		return v
	case string:
		b, _ := strconv.ParseBool(v)
		return b
	case int, int64:
		return v != 0
	case float64:
		return v != 0
	default:
		return false
	}
}

// fail returns an error with the given message, stopping template execution.
func fail(msg string) (string, error) {
	return "", &FailError{Message: msg}
}

// required returns the value if it's not empty, otherwise returns an error.
func required(msg string, val interface{}) (interface{}, error) {
	if empty(val) {
		return nil, &FailError{Message: msg}
	}
	return val, nil
}

// indent adds spaces to the beginning of each line in a string.
func indent(spaces int, s string) string {
	if s == "" {
		return s
	}
	pad := strings.Repeat(" ", spaces)
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = pad + line
		}
	}
	return strings.Join(lines, "\n")
}

// nindent adds a newline, then indents each line in a string.
func nindent(spaces int, s string) string {
	return "\n" + indent(spaces, s)
}