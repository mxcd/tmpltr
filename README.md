# tmpltr

```
__       __                  ____      
\ \     / /_____ ___  ____  / / /______
 \ \   / __/ __ `__ \/ __ \/ / __/ ___/
 / /  / /_/ / / / / / /_/ / / /_/ /    
/_/   \__/_/ /_/ /_/ .___/_/\__/_/     
                  /_/                  
```
A Go-based text templating tool similar to Helm. Supports Go text templates with YAML values, working both as a CLI tool and a Go library.

## Installation

```bash
go install github.com/mxcd/tmpltr/cmd/tmpltr@latest
```

Or build from source:

```bash
git clone https://github.com/mxcd/tmpltr.git
cd tmpltr
go build -o tmpltr ./cmd/tmpltr
```

## CLI Usage

### Basic Usage

By default, tmpltr looks for templates in `./templates` and a `values.yaml` file in the current directory:

```bash
tmpltr
```

### Using a Project Directory

You can specify a project directory as a positional argument. This is similar to how Helm handles chart directories:

```bash
# Render from a specific project directory
tmpltr render ./my-project

# Equivalent shorthand (without explicit render command)
tmpltr ./my-project

# Combine with other flags
tmpltr render ./my-project -f override.yaml
```

When a directory is provided:
- Uses `<dir>/templates` as the templates directory (unless `--templates` is explicitly set)
- Auto-detects `<dir>/values.yaml` or `<dir>/values.yml` (unless `--values` is explicitly set)
- The directory becomes the base for relative path resolution

This is equivalent to:

```bash
tmpltr render -t ./my-project/templates -f ./my-project/values.yaml
```

### The `render` Command

```bash
tmpltr render [directory] [flags]
```

#### Flags

| Flag | Alias | Default | Description |
|------|-------|---------|-------------|
| `--templates` | `-t` | `./templates` | Path to templates directory |
| `--values` | `-f` | Auto-detected | Values file(s) - can be repeated for merging |
| `--output` | `-o` | `-` (stdout) | Output path: `-` for stdout, or file path |
| `--output-dir` | `-d` | | Output directory for multi-file rendering |
| `--manifest` | `-m` | | Manifest file for template→output mappings |
| `--repo` | `-r` | | Git repository URL to clone templates from |
| `--ref` | | `HEAD` | Git branch, tag, or commit to checkout |
| `--repo-path` | | | Subdirectory within the repository to use |
| `--clear` | `-c` | `false` | Clear output directory before writing |
| `--dry-run` | `-n` | `false` | Preview without writing files |
| `--verbose` | `-v` | `false` | Enable verbose output |

### Examples

#### Render templates to stdout

```bash
tmpltr render -t ./templates -f values.yaml
```

#### Render with multiple values files (merged in order)

```bash
tmpltr render -t ./templates -f base.yaml -f production.yaml
```

#### Render to a single output file

```bash
tmpltr render -t ./templates -f values.yaml -o output.yaml
```

#### Render to an output directory

```bash
tmpltr render -t ./templates -f values.yaml -d ./output
```

#### Preview changes without writing (dry-run)

```bash
tmpltr render -t ./templates -f values.yaml -d ./output --dry-run
```

#### Use a manifest file for complex rendering

```bash
tmpltr render -m manifest.yaml
```

#### Clone templates from a Git repository

```bash
# Clone repo and render templates
tmpltr render -r https://github.com/user/templates.git -f values.yaml

# Use a specific branch or tag
tmpltr render -r https://github.com/user/templates.git --ref v1.0.0 -f values.yaml

# Use a subdirectory within the repository
tmpltr render -r https://github.com/user/templates.git --repo-path templates/app -f values.yaml

# With authentication (via environment variables)
TMPLTR_GIT_TOKEN=xxx tmpltr render -r https://github.com/user/private-templates.git -f values.yaml
```

#### Verbose output

```bash
tmpltr -v render -t ./templates -f values.yaml
```

## Git Repository Templates

tmpltr supports cloning Git repositories in-memory as a template source. This is useful for:

- Sharing templates across projects
- Versioning templates with Git tags
- Using private template repositories

### Authentication

Authentication is configured via environment variables:

| Variable | Description |
|----------|-------------|
| `TMPLTR_GIT_TOKEN` | Personal access token (GitHub, GitLab, etc.) |
| `TMPLTR_GIT_USERNAME` | Username for HTTPS authentication |
| `TMPLTR_GIT_PASSWORD` | Password for HTTPS authentication |
| `TMPLTR_GIT_SSH_KEY` | SSH private key content |
| `TMPLTR_GIT_SSH_KEY_FILE` | Path to SSH private key file |
| `TMPLTR_GIT_SSH_KEY_PASSWORD` | Passphrase for SSH key (if encrypted) |

### Examples

```bash
# Public repository
tmpltr render -r https://github.com/org/templates.git -f values.yaml

# Private repository with token
TMPLTR_GIT_TOKEN=ghp_xxxx tmpltr render -r https://github.com/org/private-templates.git -f values.yaml

# Specific version/tag
tmpltr render -r https://github.com/org/templates.git --ref v2.1.0 -f values.yaml

# Using a subdirectory
tmpltr render -r https://github.com/org/monorepo.git --repo-path packages/templates -f values.yaml

# SSH authentication
TMPLTR_GIT_SSH_KEY_FILE=~/.ssh/id_rsa tmpltr render -r git@github.com:org/templates.git -f values.yaml
```

## Template Functions

tmpltr provides Helm-like template functions for use in your templates:

### String Functions

| Function | Description | Example |
|----------|-------------|---------|
| `upper` | Convert to uppercase | `{{ .Values.name \| upper }}` → `HELLO` |
| `lower` | Convert to lowercase | `{{ .Values.name \| lower }}` → `hello` |
| `title` | Convert to title case | `{{ "hello world" \| title }}` → `Hello World` |
| `trim` | Remove leading/trailing whitespace | `{{ "  hello  " \| trim }}` → `hello` |
| `trimPrefix` | Remove prefix | `{{ trimPrefix "hello" "helloworld" }}` → `world` |
| `trimSuffix` | Remove suffix | `{{ trimSuffix "world" "helloworld" }}` → `hello` |
| `replace` | Replace occurrences | `{{ replace "o" "0" "hello" }}` → `hell0` |
| `quote` | Wrap in double quotes | `{{ quote "hello" }}` → `"hello"` |
| `squote` | Wrap in single quotes | `{{ squote "hello" }}` → `'hello'` |

### Default Function

| Function | Description | Example |
|----------|-------------|---------|
| `default` | Return default if value is empty | `{{ default "N/A" .Values.missing }}` → `N/A` |

### Conditional Functions

| Function | Description | Example |
|----------|-------------|---------|
| `ternary` | Conditional value | `{{ ternary "yes" "no" .Values.enabled }}` |
| `empty` | Check if value is empty | `{{ if empty .Values.value }}empty{{ end }}` |

### List Functions

| Function | Description | Example |
|----------|-------------|---------|
| `first` | Get first element | `{{ first .Values.items }}` |
| `last` | Get last element | `{{ last .Values.items }}` |
| `join` | Join with separator | `{{ join "," .Values.items }}` → `a,b,c` |

### Map Functions

| Function | Description | Example |
|----------|-------------|---------|
| `get` | Get value from map | `{{ get .Values.data "key" }}` |
| `hasKey` | Check if key exists | `{{ if hasKey .Values.data "key" }}...{{ end }}` |

### Type Conversion

| Function | Description | Example |
|----------|-------------|---------|
| `toString` | Convert to string | `{{ toString 42 }}` → `"42"` |
| `toInt` | Convert to integer | `{{ toInt "42" }}` → `42` |
| `toBool` | Convert to boolean | `{{ toBool "true" }}` → `true` |

### Formatting Functions

| Function | Description | Example |
|----------|-------------|---------|
| `indent` | Add indentation to each line | `{{ .Values.data \| indent 4 }}` |
| `nindent` | Add newline then indent each line | `{{ include "app.labels" . \| nindent 4 }}` |

### Control Flow Functions

| Function | Description | Example |
|----------|-------------|---------|
| `fail` | Fail template rendering with message | `{{ fail "Invalid configuration" }}` |
| `required` | Fail if value is empty | `{{ required "name is required" .Values.name }}` |
| `include` | Execute template and return as string | `{{ include "app.labels" . \| nindent 4 }}` |

## Helper Templates (`_helpers.tpl`)

tmpltr supports Helm-style helper templates for defining reusable template snippets. Any file named `_helpers.tpl` in your templates directory will be automatically loaded and its definitions made available to all other templates.

### Creating Helper Templates

Create a file named `_helpers.tpl` in your templates directory:

```yaml
# templates/_helpers.tpl

{{- define "app.name" -}}
{{ .Values.appName | default "my-app" | lower }}
{{- end -}}

{{- define "app.labels" -}}
app: {{ include "app.name" . }}
version: {{ .Values.version | default "latest" }}
environment: {{ .Values.environment | default "development" }}
{{- end -}}

{{- define "app.selectorLabels" -}}
app: {{ include "app.name" . }}
{{- end -}}
```

### Using Helper Templates

Use the `include` function to call defined templates. Unlike `template`, `include` returns the output as a string, allowing you to pipe it through other functions like `indent` or `nindent`:

```yaml
# templates/deployment.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: {{ include "app.name" . }}
  labels:
    {{- include "app.labels" . | nindent 4 }}
spec:
  replicas: {{ required "replicas is required" .Values.replicas }}
  selector:
    matchLabels:
      {{- include "app.selectorLabels" . | nindent 6 }}
  template:
    metadata:
      labels:
        {{- include "app.labels" . | nindent 8 }}
```

### Key Differences from `template`

| Feature | `template` | `include` |
|---------|------------|-----------|
| Returns output | No (writes directly) | Yes (as string) |
| Can be piped | No | Yes |
| Use case | Direct output | Formatting with `indent`/`nindent` |

### The `required` Function

Use `required` to ensure critical values are provided:

```yaml
# Fail with descriptive error if replicas is not set
replicas: {{ required "replicas must be specified in values.yaml" .Values.replicas }}

# Works with nested values too
host: {{ required "database.host is required" .Values.database.host }}
```

If the value is empty, nil, or missing, rendering will fail with your custom error message.

### The `fail` Function

Use `fail` to explicitly fail rendering with a custom error message:

```yaml
{{- if not .Values.environment }}
{{ fail "environment must be set to 'production' or 'staging'" }}
{{- end }}

{{- if and (eq .Values.environment "production") (lt .Values.replicas 3) }}
{{ fail "production environment requires at least 3 replicas" }}
{{- end }}
```

### Indentation Functions

The `indent` and `nindent` functions are essential for YAML formatting:

```yaml
# indent: adds spaces to each line
data: |
{{ .Values.multilineData | indent 2 }}

# nindent: adds newline first, then indents each line
# Perfect for use with include
metadata:
  labels:
    {{- include "app.labels" . | nindent 4 }}
```

**When to use which:**
- Use `indent` when you're already on a new line
- Use `nindent` with `include` to start on a new line with proper indentation

### Complete Example

**values.yaml:**
```yaml
appName: my-service
version: "1.2.3"
environment: production
replicas: 3

database:
  host: db.example.com
  port: 5432
```

**templates/_helpers.tpl:**
```yaml
{{- define "app.name" -}}
{{ .Values.appName | default "app" | lower }}
{{- end -}}

{{- define "app.labels" -}}
app.kubernetes.io/name: {{ include "app.name" . }}
app.kubernetes.io/version: {{ .Values.version | quote }}
app.kubernetes.io/environment: {{ .Values.environment }}
{{- end -}}
```

**templates/configmap.yaml:**
```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: {{ include "app.name" . }}-config
  labels:
    {{- include "app.labels" . | nindent 4 }}
data:
  DATABASE_HOST: {{ required "database.host is required" .Values.database.host | quote }}
  DATABASE_PORT: {{ .Values.database.port | default 5432 | quote }}
```

**Output:**
```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: my-service-config
  labels:
    app.kubernetes.io/name: my-service
    app.kubernetes.io/version: "1.2.3"
    app.kubernetes.io/environment: production
data:
  DATABASE_HOST: "db.example.com"
  DATABASE_PORT: "5432"
```

## Manifest File

For complex rendering scenarios with multiple outputs and environments, use a manifest file:

### Basic Structure

```yaml
# Root-level values files (applied to all renderings)
values:
  - base-values.yaml

# Root-level renderings
renderings:
  - template: config.yaml.tmpl
    output: ./output/config.yaml

# Groups for hierarchical value inheritance
groups:
  - name: production
    values:
      - prod-values.yaml
    renderings:
      - template: deployment.yaml.tmpl
        output: ./output/prod/deployment.yaml
```

### Nested Groups with Value Inheritance

Values are inherited from parent groups and merged with child values:

```yaml
values:
  - base.yaml

groups:
  - name: production
    values:
      - prod.yaml
    groups:
      - name: us-east
        values:
          - regions/us-east.yaml
        renderings:
          - template: ingress.tmpl
            output: ./output/prod/us-east/ingress.yaml
      - name: eu-west
        values:
          - regions/eu-west.yaml
        renderings:
          - template: ingress.tmpl
            output: ./output/prod/eu-west/ingress.yaml
```

### Full Example

Given this directory structure:

```
project/
├── manifest.yaml
├── base-values.yaml
├── prod-values.yaml
├── staging-values.yaml
└── templates/
    ├── config.yaml.tmpl
    └── deployment.yaml.tmpl
```

**manifest.yaml:**

```yaml
values:
  - base-values.yaml

renderings:
  - template: config.yaml.tmpl
    output: ./output/config.yaml

groups:
  - name: staging
    values:
      - staging-values.yaml
    renderings:
      - template: deployment.yaml.tmpl
        output: ./output/staging/deployment.yaml

  - name: production
    values:
      - prod-values.yaml
    renderings:
      - template: deployment.yaml.tmpl
        output: ./output/prod/deployment.yaml
```

Run with:

```bash
tmpltr render -m manifest.yaml
```

## Library Usage

tmpltr can be used as a Go library for programmatic template rendering.

### Installation

```go
import "github.com/mxcd/tmpltr/pkg/tmpltr"
```

### Loading Values

```go
package main

import (
    "fmt"
    "log"

    "github.com/mxcd/tmpltr/pkg/tmpltr"
)

func main() {
    // Load values from files
    values, err := tmpltr.LoadValues("base.yaml", "override.yaml")
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("Loaded values: %v\n", values)

    // Merge values programmatically
    merged := tmpltr.MergeValues(
        map[string]interface{}{"key": "base"},
        map[string]interface{}{"key": "override", "new": "value"},
    )
    fmt.Printf("Merged values: %v\n", merged)
}
```

### Rendering Templates

```go
package main

import (
    "fmt"
    "log"

    "github.com/mxcd/tmpltr/pkg/tmpltr"
)

func main() {
    // Render all templates in a directory
    results, err := tmpltr.Render(&tmpltr.RenderOptions{
        TemplatesDir: "./templates",
        ValueFiles:   []string{"values.yaml"},
        Values: map[string]interface{}{
            "environment": "production", // Override/add values
        },
    })
    if err != nil {
        log.Fatal(err)
    }

    for name, content := range results {
        fmt.Printf("=== %s ===\n%s\n", name, content)
    }
}
```

### Rendering a Single Template

```go
package main

import (
    "fmt"
    "log"

    "github.com/mxcd/tmpltr/pkg/tmpltr"
)

func main() {
    content, err := tmpltr.RenderTemplate(
        &tmpltr.RenderOptions{
            TemplatesDir: "./templates",
            Values: map[string]interface{}{
                "name": "World",
            },
        },
        "greeting.tmpl",
    )
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(content)
}
```

### Using Manifests Programmatically

```go
package main

import (
    "fmt"
    "log"

    "github.com/mxcd/tmpltr/pkg/tmpltr"
)

func main() {
    tasks, err := tmpltr.RenderWithManifest(&tmpltr.ManifestOptions{
        ManifestPath: "manifest.yaml",
        Values: map[string]interface{}{
            "version": "2.0.0", // Override manifest values
        },
    })
    if err != nil {
        log.Fatal(err)
    }

    for _, task := range tasks {
        fmt.Printf("Template: %s -> Output: %s\n", task.Template, task.Output)
        fmt.Printf("Values: %v\n", task.Values)
    }
}
```

### Using Git Repository Templates

```go
package main

import (
    "fmt"
    "log"

    "github.com/mxcd/tmpltr/pkg/tmpltr"
)

func main() {
    // Render templates from a Git repository
    results, err := tmpltr.Render(&tmpltr.RenderOptions{
        Repo: &tmpltr.RepoOptions{
            URL:     "https://github.com/org/templates.git",
            Ref:     "v1.0.0",
            SubPath: "app-templates",
        },
        ValueFiles: []string{"values.yaml"},
        Values: map[string]interface{}{
            "environment": "production",
        },
    })
    if err != nil {
        log.Fatal(err)
    }

    for name, content := range results {
        fmt.Printf("=== %s ===\n%s\n", name, content)
    }
}
```

### Cloning Templates Separately

```go
package main

import (
    "fmt"
    "log"

    "github.com/mxcd/tmpltr/pkg/tmpltr"
)

func main() {
    // Clone templates repository
    repo, err := tmpltr.CloneTemplates(&tmpltr.RepoOptions{
        URL: "https://github.com/org/templates.git",
        Ref: "main",
        Auth: &tmpltr.RepoAuth{
            Username: "git",
            Password: "your-token",
        },
    })
    if err != nil {
        log.Fatal(err)
    }

    // List available templates
    files, err := repo.ListFiles()
    if err != nil {
        log.Fatal(err)
    }

    fmt.Println("Available templates:")
    for _, file := range files {
        fmt.Printf("  - %s\n", file)
    }

    // Read a specific template
    content, err := repo.ReadFile("deployment.yaml.tmpl")
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("Template content:\n%s\n", string(content))
}
```

## Project Structure

```
tmpltr/
├── cmd/tmpltr/          # CLI entry point
│   └── main.go
├── pkg/tmpltr/          # Public library API
│   ├── tmpltr.go
│   └── tmpltr_test.go
├── internal/            # Internal implementation
│   ├── engine/          # Template engine
│   ├── manifest/        # Manifest parsing
│   ├── render/          # Rendering orchestration
│   ├── repo/            # Git repository handling
│   └── values/          # Values loading and merging
├── go.mod
└── README.md
```

## Values File Format

Values files are YAML documents that define variables for template rendering:

```yaml
# values.yaml
appName: MyApp
version: "1.0.0"

database:
  host: localhost
  port: 5432
  name: myapp

replicas: 3

features:
  - authentication
  - logging
  - metrics
```

Use in templates:

```yaml
# templates/config.yaml.tmpl
name: {{ .Values.appName }}
version: {{ .Values.version }}
database:
  host: {{ .Values.database.host }}
  port: {{ .Values.database.port }}
replicas: {{ .Values.replicas }}
features:
{{- range .Values.features }}
  - {{ . }}
{{- end }}
```

## Values Merging

When multiple values files are provided, they are merged in order with later files overriding earlier ones:

```bash
tmpltr render -f base.yaml -f production.yaml
```

**base.yaml:**
```yaml
environment: development
database:
  host: localhost
  port: 5432
```

**production.yaml:**
```yaml
environment: production
database:
  host: prod-db.example.com
  replicas: 3
```

**Result (merged):**
```yaml
environment: production        # overridden
database:
  host: prod-db.example.com   # overridden
  port: 5432                  # inherited from base
  replicas: 3                 # added from production
```

## License

MIT License - see LICENSE file for details  
  
Made with &#9829;, pizza and beer by MaPa