// Package engine provides the core templating engine for tmpltr.
// It wraps Go's text/template package and provides Helm-like template functions.
package engine

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/template"
)

// FS is a filesystem interface for reading template files.
// This allows templates to be loaded from various sources including
// in-memory filesystems (like cloned Git repositories) or the local disk.
type FS interface {
	// ReadFile reads a file and returns its contents.
	ReadFile(path string) ([]byte, error)
	// ListFiles returns a list of all file paths in the filesystem.
	ListFiles() ([]string, error)
}

// Options contains configuration options for the Engine.
type Options struct {
	// TemplatesDir is the directory containing template files.
	TemplatesDir string
	// Delimiters allows customizing the template delimiters (optional).
	// If not set, defaults to {{ and }}.
	LeftDelimiter  string
	RightDelimiter string
}

// FailError is returned when a template explicitly fails using the fail function.
type FailError struct {
	Message string
}

func (e *FailError) Error() string {
	return e.Message
}

// Engine is the core templating engine that wraps Go's text/template.
type Engine struct {
	Options   *Options
	templates *template.Template
	files     map[string]string // maps template name to file path
	helpers   map[string]bool   // helper files (not rendered as output)
}

// NewEngine creates a new Engine instance with the given options.
// It loads all template files from the specified directory.
func NewEngine(options *Options) (*Engine, error) {
	if options == nil {
		return nil, fmt.Errorf("options cannot be nil")
	}
	if options.TemplatesDir == "" {
		return nil, fmt.Errorf("templates directory cannot be empty")
	}

	engine := &Engine{
		Options: options,
		files:   make(map[string]string),
		helpers: make(map[string]bool),
	}

	if err := engine.loadTemplates(); err != nil {
		return nil, fmt.Errorf("loading templates: %w", err)
	}

	return engine, nil
}

// NewEngineFromFS creates a new Engine instance from an abstract filesystem.
// This allows loading templates from in-memory sources like cloned Git repositories.
func NewEngineFromFS(filesystem FS, options *Options) (*Engine, error) {
	if filesystem == nil {
		return nil, fmt.Errorf("filesystem cannot be nil")
	}
	if options == nil {
		options = &Options{}
	}

	leftDelim := options.LeftDelimiter
	rightDelim := options.RightDelimiter
	if leftDelim == "" {
		leftDelim = "{{"
	}
	if rightDelim == "" {
		rightDelim = "}}"
	}

	engine := &Engine{
		Options: options,
		files:   make(map[string]string),
		helpers: make(map[string]bool),
	}

	engine.templates = template.New("").Delims(leftDelim, rightDelim).Funcs(engine.templateFunctionsWithInclude())

	// List all files in the filesystem
	files, err := filesystem.ListFiles()
	if err != nil {
		return nil, fmt.Errorf("listing files: %w", err)
	}

	// Separate helpers from regular templates
	var helperFiles []string
	var regularFiles []string
	for _, filePath := range files {
		baseName := filepath.Base(filePath)
		if baseName == "_helpers.tpl" {
			helperFiles = append(helperFiles, filePath)
		} else {
			regularFiles = append(regularFiles, filePath)
		}
	}

	// Load helpers first
	for _, filePath := range helperFiles {
		content, err := filesystem.ReadFile(filePath)
		if err != nil {
			return nil, fmt.Errorf("reading helper file %s: %w", filePath, err)
		}

		_, err = engine.templates.New(filePath).Parse(string(content))
		if err != nil {
			return nil, fmt.Errorf("parsing helper %s: %w", filePath, err)
		}

		engine.helpers[filePath] = true
	}

	// Then load regular templates
	for _, filePath := range regularFiles {
		content, err := filesystem.ReadFile(filePath)
		if err != nil {
			return nil, fmt.Errorf("reading template file %s: %w", filePath, err)
		}

		_, err = engine.templates.New(filePath).Parse(string(content))
		if err != nil {
			return nil, fmt.Errorf("parsing template %s: %w", filePath, err)
		}

		engine.files[filePath] = filePath
	}

	return engine, nil
}

// loadTemplates loads all template files from the templates directory.
// Helper files (_helpers.tpl) are loaded first and not included in the output.
func (e *Engine) loadTemplates() error {
	leftDelim := e.Options.LeftDelimiter
	rightDelim := e.Options.RightDelimiter
	if leftDelim == "" {
		leftDelim = "{{"
	}
	if rightDelim == "" {
		rightDelim = "}}"
	}

	e.templates = template.New("").Delims(leftDelim, rightDelim).Funcs(e.templateFunctionsWithInclude())

	// Collect all files, separating helpers from regular templates
	var helperPaths []string
	var regularPaths []string

	err := filepath.WalkDir(e.Options.TemplatesDir, func(path string, d fs.DirEntry, err error) error {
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
		return fmt.Errorf("walking templates directory: %w", err)
	}

	// Load helpers first so their definitions are available to other templates
	for _, path := range helperPaths {
		relPath, err := filepath.Rel(e.Options.TemplatesDir, path)
		if err != nil {
			return fmt.Errorf("calculating relative path for %s: %w", path, err)
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("reading helper file %s: %w", path, err)
		}

		_, err = e.templates.New(relPath).Parse(string(content))
		if err != nil {
			return fmt.Errorf("parsing helper %s: %w", relPath, err)
		}

		e.helpers[relPath] = true
	}

	// Then load regular templates
	for _, path := range regularPaths {
		relPath, err := filepath.Rel(e.Options.TemplatesDir, path)
		if err != nil {
			return fmt.Errorf("calculating relative path for %s: %w", path, err)
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("reading template file %s: %w", path, err)
		}

		_, err = e.templates.New(relPath).Parse(string(content))
		if err != nil {
			return fmt.Errorf("parsing template %s: %w", relPath, err)
		}

		e.files[relPath] = path
	}

	return nil
}

// TemplateNames returns a list of all loaded template names.
// The names are sorted alphabetically for consistent ordering.
func (e *Engine) TemplateNames() []string {
	names := make([]string, 0, len(e.files))
	for name := range e.files {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// wrapValues wraps the user values in a .Values object like Helm does.
// This allows templates to access values as .Values.xxx instead of .xxx.
func wrapValues(values map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{
		"Values": values,
	}
}

// Render renders a single template with the given values.
// Values are wrapped in a .Values object, so templates should access them as .Values.xxx
func (e *Engine) Render(templateName string, values map[string]interface{}) (string, error) {
	tmpl := e.templates.Lookup(templateName)
	if tmpl == nil {
		return "", fmt.Errorf("template %q not found", templateName)
	}

	// Wrap values in .Values object like Helm
	data := wrapValues(values)

	var buf strings.Builder
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("executing template %q: %w", templateName, err)
	}

	return buf.String(), nil
}

// RenderAll renders all templates with the given values.
// It returns a map of template names to their rendered content.
// Values are wrapped in a .Values object, so templates should access them as .Values.xxx
// Templates are rendered in sorted order for consistent output.
func (e *Engine) RenderAll(values map[string]interface{}) (map[string]string, error) {
	results := make(map[string]string, len(e.files))

	// Get sorted template names for consistent ordering
	names := e.TemplateNames()

	for _, name := range names {
		rendered, err := e.Render(name, values)
		if err != nil {
			return nil, fmt.Errorf("rendering template %q: %w", name, err)
		}
		results[name] = rendered
	}

	return results, nil
}

// templateFunctions returns the function map with Helm-like template functions.
// This is used for functions that don't need access to the engine.
func templateFunctions() template.FuncMap {
	return template.FuncMap{
		// String functions
		"upper":      strings.ToUpper,
		"lower":      strings.ToLower,
		"title":      title,
		"trim":       strings.TrimSpace,
		"trimPrefix": strings.TrimPrefix,
		"trimSuffix": strings.TrimSuffix,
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

// templateFunctionsWithInclude returns template functions including the include function
// which requires access to the engine's template tree.
func (e *Engine) templateFunctionsWithInclude() template.FuncMap {
	funcs := templateFunctions()

	// Add include function that captures the engine's templates
	funcs["include"] = func(name string, data interface{}) (string, error) {
		tmpl := e.templates.Lookup(name)
		if tmpl == nil {
			return "", fmt.Errorf("template %q not found", name)
		}
		var buf strings.Builder
		if err := tmpl.Execute(&buf, data); err != nil {
			return "", err
		}
		return buf.String(), nil
	}

	return funcs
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

// replace replaces all occurrences of old with new in s.
func replace(old, new, s string) string {
	return strings.ReplaceAll(s, old, new)
}

// quote wraps a string in double quotes.
func quote(s string) string {
	return fmt.Sprintf("%q", s)
}

// squote wraps a string in single quotes.
func squote(s string) string {
	return "'" + s + "'"
}

// defaultValue returns the default value if the given value is empty.
func defaultValue(defaultVal, val interface{}) interface{} {
	if empty(val) {
		return defaultVal
	}
	return val
}

// ternary returns trueVal if condition is true, otherwise falseVal.
func ternary(trueVal, falseVal interface{}, condition bool) interface{} {
	if condition {
		return trueVal
	}
	return falseVal
}

// empty returns true if the value is considered empty.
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

// first returns the first element of a list.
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

// last returns the last element of a list.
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

// join concatenates list elements with a separator.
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

// get retrieves a value from a map by key.
func get(m map[string]interface{}, key string) interface{} {
	if m == nil {
		return nil
	}
	return m[key]
}

// hasKey returns true if the map contains the given key.
func hasKey(m map[string]interface{}, key string) bool {
	if m == nil {
		return false
	}
	_, ok := m[key]
	return ok
}

// toString converts a value to a string.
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

// toInt converts a value to an integer.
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

// toBool converts a value to a boolean.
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