// Package repo provides functionality for cloning Git repositories in-memory
// and accessing their contents as a template source.
package repo

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-git/go-billy/v5"
	"github.com/go-git/go-billy/v5/memfs"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/plumbing/transport/ssh"
	"github.com/go-git/go-git/v5/storage/memory"
)

// Options configures repository cloning.
type Options struct {
	// URL is the Git repository URL (https:// or git@).
	URL string
	// Ref is the branch, tag, or commit to checkout (optional, default: HEAD).
	Ref string
	// SubPath is the subdirectory within the repo to use as templates (optional).
	SubPath string
	// Auth contains authentication credentials (optional).
	Auth *Auth
}

// Auth contains authentication credentials for Git operations.
type Auth struct {
	// Username for HTTPS authentication.
	Username string
	// Password or token for HTTPS authentication.
	Password string
	// SSHKey is the private key content for SSH authentication.
	SSHKey []byte
	// SSHKeyPassword is the passphrase for the SSH key (optional).
	SSHKeyPassword string
}

// Repository represents an in-memory cloned repository.
type Repository struct {
	filesystem billy.Filesystem
	subPath    string
	repo       *git.Repository
}

// Clone clones a repository into memory and returns a Repository.
func Clone(options *Options) (*Repository, error) {
	if options == nil {
		return nil, fmt.Errorf("options cannot be nil")
	}
	if options.URL == "" {
		return nil, fmt.Errorf("repository URL cannot be empty")
	}

	// Create in-memory storage and filesystem
	storage := memory.NewStorage()
	filesystem := memfs.New()

	// Prepare clone options
	cloneOptions := &git.CloneOptions{
		URL:      options.URL,
		Progress: nil, // Silent by default
	}

	// Set up authentication if provided
	if options.Auth != nil {
		auth, err := buildAuth(options.Auth, options.URL)
		if err != nil {
			return nil, fmt.Errorf("building authentication: %w", err)
		}
		cloneOptions.Auth = auth
	}

	// Handle ref (branch/tag/commit)
	if options.Ref != "" {
		cloneOptions.ReferenceName = plumbing.NewBranchReferenceName(options.Ref)
		cloneOptions.SingleBranch = true
	}

	// Clone the repository
	repo, err := git.Clone(storage, filesystem, cloneOptions)
	if err != nil {
		// If branch reference failed, try as a tag
		if options.Ref != "" && err != nil {
			cloneOptions.ReferenceName = plumbing.NewTagReferenceName(options.Ref)
			repo, err = git.Clone(storage, filesystem, cloneOptions)
		}
		if err != nil {
			return nil, fmt.Errorf("cloning repository: %w", err)
		}
	}

	// If a specific commit was requested and we couldn't find it as branch/tag,
	// try to checkout the commit directly
	if options.Ref != "" && repo != nil {
		worktree, err := repo.Worktree()
		if err == nil {
			hash := plumbing.NewHash(options.Ref)
			if hash.IsZero() == false {
				// Try to checkout as a commit hash
				checkoutErr := worktree.Checkout(&git.CheckoutOptions{
					Hash: hash,
				})
				if checkoutErr == nil {
					// Successfully checked out commit
				}
			}
		}
	}

	return &Repository{
		filesystem: filesystem,
		subPath:    options.SubPath,
		repo:       repo,
	}, nil
}

// buildAuth creates the appropriate transport.AuthMethod based on the Auth configuration.
func buildAuth(auth *Auth, url string) (transport.AuthMethod, error) {
	if auth == nil {
		return nil, nil
	}

	// Determine if SSH or HTTPS based on URL
	isSSH := strings.HasPrefix(url, "git@") || strings.Contains(url, "ssh://")

	if isSSH {
		if len(auth.SSHKey) > 0 {
			publicKeys, err := ssh.NewPublicKeys("git", auth.SSHKey, auth.SSHKeyPassword)
			if err != nil {
				return nil, fmt.Errorf("creating SSH auth: %w", err)
			}
			return publicKeys, nil
		}
		return nil, fmt.Errorf("SSH key required for SSH URLs")
	}

	// HTTPS authentication
	if auth.Username != "" || auth.Password != "" {
		return &http.BasicAuth{
			Username: auth.Username,
			Password: auth.Password,
		}, nil
	}

	return nil, nil
}

// ListFiles returns all files in the repository (or subpath).
func (r *Repository) ListFiles() ([]string, error) {
	basePath := "/"
	if r.subPath != "" {
		basePath = "/" + strings.TrimPrefix(r.subPath, "/")
	}

	var files []string
	err := r.walkDir(basePath, func(path string, isDir bool) error {
		if !isDir {
			// Return path relative to the subPath
			relativePath := strings.TrimPrefix(path, basePath)
			relativePath = strings.TrimPrefix(relativePath, "/")
			if relativePath != "" {
				files = append(files, relativePath)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("listing files: %w", err)
	}

	return files, nil
}

// walkDir recursively walks the directory tree.
func (r *Repository) walkDir(path string, callback func(path string, isDir bool) error) error {
	info, err := r.filesystem.Stat(path)
	if err != nil {
		return fmt.Errorf("stat %s: %w", path, err)
	}

	if err := callback(path, info.IsDir()); err != nil {
		return err
	}

	if info.IsDir() {
		entries, err := r.filesystem.ReadDir(path)
		if err != nil {
			return fmt.Errorf("reading directory %s: %w", path, err)
		}

		for _, entry := range entries {
			entryPath := filepath.Join(path, entry.Name())
			if err := r.walkDir(entryPath, callback); err != nil {
				return err
			}
		}
	}

	return nil
}

// ReadFile reads a file from the repository.
func (r *Repository) ReadFile(path string) ([]byte, error) {
	fullPath := path
	if r.subPath != "" {
		fullPath = filepath.Join(r.subPath, path)
	}

	file, err := r.filesystem.Open(fullPath)
	if err != nil {
		return nil, fmt.Errorf("opening file %s: %w", fullPath, err)
	}
	defer file.Close()

	content, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("reading file %s: %w", fullPath, err)
	}

	return content, nil
}

// TemplateFS returns a TemplateFilesystem interface compatible with the engine.
func (r *Repository) TemplateFS() *TemplateFilesystem {
	return &TemplateFilesystem{repo: r}
}

// TemplateFilesystem provides a filesystem interface for template loading.
type TemplateFilesystem struct {
	repo *Repository
}

// ReadFile reads a file from the repository filesystem.
func (t *TemplateFilesystem) ReadFile(path string) ([]byte, error) {
	return t.repo.ReadFile(path)
}

// ListFiles returns all files in the repository.
func (t *TemplateFilesystem) ListFiles() ([]string, error) {
	return t.repo.ListFiles()
}

// AuthFromEnv creates an Auth configuration from environment variables.
// It checks for TMPLTR_GIT_TOKEN, TMPLTR_GIT_USERNAME, TMPLTR_GIT_PASSWORD,
// TMPLTR_GIT_SSH_KEY, and TMPLTR_GIT_SSH_KEY_FILE.
func AuthFromEnv() *Auth {
	auth := &Auth{}

	// Check for token (GitHub, GitLab style)
	if token := os.Getenv("TMPLTR_GIT_TOKEN"); token != "" {
		auth.Username = "git" // or could be "oauth2" for GitLab
		auth.Password = token
		return auth
	}

	// Check for username/password
	if username := os.Getenv("TMPLTR_GIT_USERNAME"); username != "" {
		auth.Username = username
		auth.Password = os.Getenv("TMPLTR_GIT_PASSWORD")
		return auth
	}

	// Check for SSH key
	if sshKey := os.Getenv("TMPLTR_GIT_SSH_KEY"); sshKey != "" {
		auth.SSHKey = []byte(sshKey)
		auth.SSHKeyPassword = os.Getenv("TMPLTR_GIT_SSH_KEY_PASSWORD")
		return auth
	}

	// Check for SSH key file
	if sshKeyFile := os.Getenv("TMPLTR_GIT_SSH_KEY_FILE"); sshKeyFile != "" {
		keyData, err := os.ReadFile(sshKeyFile)
		if err == nil {
			auth.SSHKey = keyData
			auth.SSHKeyPassword = os.Getenv("TMPLTR_GIT_SSH_KEY_PASSWORD")
			return auth
		}
	}

	return nil
}