package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mxcd/tmpltr/internal/render"
	"github.com/mxcd/tmpltr/internal/values"
	"github.com/urfave/cli/v3"
)

const version = "0.1.0"

func main() {
	app := &cli.Command{
		Name:    "tmpltr",
		Version: version,
		Usage:   "A template rendering tool",
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:    "verbose",
				Aliases: []string{"v"},
				Usage:   "Enable verbose/debug output",
			},
		},
		Commands: []*cli.Command{
			renderCommand(),
			versionCommand(),
		},
		Action: func(ctx context.Context, command *cli.Command) error {
			// Default action: run render with defaults
			return runRender(ctx, command)
		},
	}

	if err := app.Run(context.Background(), os.Args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func renderCommand() *cli.Command {
	return &cli.Command{
		Name:  "render",
		Usage: "Render templates with values",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "templates",
				Aliases: []string{"t"},
				Value:   "./templates",
				Usage:   "Path to templates directory",
			},
			&cli.StringSliceFlag{
				Name:    "values",
				Aliases: []string{"f"},
				Usage:   "Values file(s) - can be repeated for merging (order: general→specific)",
			},
			&cli.StringFlag{
				Name:    "output",
				Aliases: []string{"o"},
				Value:   "-",
				Usage:   "Output path: `-` for stdout, file path",
			},
			&cli.StringFlag{
				Name:    "output-dir",
				Aliases: []string{"d"},
				Usage:   "Output directory",
			},
			&cli.StringFlag{
				Name:    "manifest",
				Aliases: []string{"m"},
				Usage:   "Manifest file for template→output mappings (placeholder for now)",
			},
			&cli.StringFlag{
				Name:    "repo",
				Aliases: []string{"r"},
				Usage:   "Git repository URL to clone templates from",
			},
			&cli.StringFlag{
				Name:  "ref",
				Usage: "Git branch, tag, or commit to checkout (default: HEAD)",
			},
			&cli.StringFlag{
				Name:  "repo-path",
				Usage: "Subdirectory within the repository to use as templates",
			},
			&cli.BoolFlag{
				Name:    "clear",
				Aliases: []string{"c"},
				Usage:   "Clear output directory/file before rendering",
			},
			&cli.BoolFlag{
				Name:    "dry-run",
				Aliases: []string{"n"},
				Usage:   "Show what would be rendered without writing",
			},
		},
		Action: func(ctx context.Context, command *cli.Command) error {
			return runRender(ctx, command)
		},
	}
}

func versionCommand() *cli.Command {
	return &cli.Command{
		Name:  "version",
		Usage: "Show version information",
		Action: func(ctx context.Context, command *cli.Command) error {
			fmt.Printf("tmpltr version %s\n", version)
			return nil
		},
	}
}

func runRender(ctx context.Context, command *cli.Command) error {
	// Get global verbose flag from root command
	verbose := command.Root().Bool("verbose")

	// Get render-specific flags (with defaults for when called as default action)
	templatesDir := "./templates"
	outputPath := "-"
	outputDir := ""
	manifestPath := ""
	repoURL := ""
	repoRef := ""
	repoPath := ""
	clear := false
	dryRun := false
	var valueFiles []string

	// Check for positional source directory argument
	sourceDir := ""
	if args := command.Args(); args.Len() > 0 {
		sourceDir = args.First()
	}

	// Track if templates flag was explicitly set
	templatesExplicitlySet := false

	// Check if we're running as a subcommand with flags defined
	if command.Name == "render" {
		// Check if --templates was explicitly provided (not just default value)
		templatesExplicitlySet = command.IsSet("templates")
		templatesDir = command.String("templates")
		outputPath = command.String("output")
		outputDir = command.String("output-dir")
		manifestPath = command.String("manifest")
		repoURL = command.String("repo")
		repoRef = command.String("ref")
		repoPath = command.String("repo-path")
		clear = command.Bool("clear")
		dryRun = command.Bool("dry-run")
		valueFiles = command.StringSlice("values")
	}

	// When using repo, templates directory is not required and sourceDir is ignored
	if repoURL != "" {
		templatesDir = "" // Templates will be loaded from repository
		sourceDir = ""    // Ignore sourceDir when using repo
	}

	// Apply sourceDir defaults if provided and not using repo
	if sourceDir != "" && repoURL == "" {
		// Use sourceDir/templates if --templates was not explicitly set
		if !templatesExplicitlySet {
			templatesDir = filepath.Join(sourceDir, "templates")
			if verbose {
				fmt.Fprintf(os.Stderr, "Using templates directory: %s\n", templatesDir)
			}
		}

		// Auto-detect values file from sourceDir if no --values provided
		if len(valueFiles) == 0 && manifestPath == "" {
			valuesFile, err := values.FindValuesFile(sourceDir)
			if err != nil {
				return fmt.Errorf("finding values file in %s: %w", sourceDir, err)
			}

			if valuesFile != "" {
				valueFiles = []string{valuesFile}
				if verbose {
					fmt.Fprintf(os.Stderr, "Auto-detected values file: %s\n", valuesFile)
				}
			}
		}
	} else if manifestPath == "" && repoURL == "" && len(valueFiles) == 0 {
		// When using manifest, templates directory is optional (defaults to manifest directory + /templates)
		// Auto-detect values file only if no manifest, no repo, no sourceDir, and no values provided
		currentDir, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("getting current directory: %w", err)
		}

		valuesFile, err := values.FindValuesFile(currentDir)
		if err != nil {
			return fmt.Errorf("finding values file: %w", err)
		}

		if valuesFile != "" {
			valueFiles = []string{valuesFile}
			if verbose {
				fmt.Fprintf(os.Stderr, "Auto-detected values file: %s\n", valuesFile)
			}
		}
	}

	// If manifest is specified, ignore output path/dir (manifest defines outputs)
	if manifestPath != "" {
		outputPath = ""
		outputDir = ""
		// Templates dir becomes optional for manifest mode
		if templatesDir == "./templates" {
			templatesDir = "" // Let the renderer figure it out from manifest location
		}
	} else if outputDir != "" {
		// If output-dir is specified, don't use output path
		outputPath = ""
	}

	// Build render configuration
	config := &render.Config{
		TemplatesDir: templatesDir,
		ValueFiles:   valueFiles,
		OutputPath:   outputPath,
		OutputDir:    outputDir,
		ManifestPath: manifestPath,
		RepoURL:      repoURL,
		RepoRef:      repoRef,
		RepoPath:     repoPath,
		Clear:        clear,
		DryRun:       dryRun,
		Verbose:      verbose,
		Stdout:       os.Stdout,
		Stderr:       os.Stderr,
	}

	// Create and run renderer
	renderer, err := render.NewRenderer(config)
	if err != nil {
		return fmt.Errorf("initializing renderer: %w", err)
	}

	if err := renderer.Run(); err != nil {
		return fmt.Errorf("rendering: %w", err)
	}

	return nil
}