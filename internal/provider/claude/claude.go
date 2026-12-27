// Package claude adapts Claude Code session logs, stored as JSON Lines under
// ~/.claude/projects, to the normalized model.
package claude

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"burnmint/internal/provider"
)

const providerName = "claude"

func init() {
	provider.Register(New(""))
}

// Provider reads Claude Code session logs.
type Provider struct {
	root string
}

// New returns a Provider that reads logs under root. An empty root selects
// ~/.claude/projects.
func New(root string) *Provider {
	return &Provider{root: root}
}

// Name implements provider.Provider.
func (p *Provider) Name() string { return providerName }

func (p *Provider) rootDir() (string, error) {
	if p.root != "" {
		return p.root, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate Claude logs: %w", err)
	}
	return filepath.Join(home, ".claude", "projects"), nil
}

// DiscoverFiles implements provider.Provider. A missing log directory yields
// no files. If projectOnly is set, it returns only the logs of the current
// directory and its subdirectories.
func (p *Provider) DiscoverFiles(projectOnly bool) ([]string, error) {
	root, err := p.rootDir()
	if err != nil {
		return nil, err
	}

	type logFile struct {
		path    string
		modTime time.Time
	}
	var files []logFile
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		// Claude Code may delete logs while they are being listed.
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if d.IsDir() || filepath.Ext(path) != ".jsonl" {
			return nil
		}
		info, err := d.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		files = append(files, logFile{path, info.ModTime()})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("discover Claude logs: %w", err)
	}

	if projectOnly {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("discover Claude logs: %w", err)
		}
		key := encodePath(cwd)
		var matched []logFile
		for _, f := range files {
			folder := strings.ToLower(projectFolder(root, f.path))
			if folder == key || strings.HasPrefix(folder, key+"-") {
				matched = append(matched, f)
			}
		}
		files = matched
	}

	slices.SortFunc(files, func(a, b logFile) int {
		return cmp.Or(b.modTime.Compare(a.modTime), cmp.Compare(a.path, b.path))
	})
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.path
	}
	return paths, nil
}

// projectFolder returns the name of the project folder containing path. Logs
// may be nested deeper, as in <project>/<session>/subagents/<agent>.jsonl.
func projectFolder(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err == nil && filepath.IsLocal(rel) {
		if folder, _, nested := strings.Cut(filepath.ToSlash(rel), "/"); nested {
			return folder
		}
	}
	return filepath.Base(filepath.Dir(path))
}

var (
	nonAlphanumeric = regexp.MustCompile(`[^a-zA-Z0-9]`)
	driveFolder     = regexp.MustCompile(`^([a-zA-Z])--(.*)$`)
	drivePath       = regexp.MustCompile(`^[a-zA-Z]:[\\/]`)
)

// encodePath returns the lowercase form of the folder name that Claude Code
// derives from a working directory.
func encodePath(path string) string {
	return strings.ToLower(nonAlphanumeric.ReplaceAllString(path, "-"))
}

// decodeFolder approximates the working directory behind a project folder
// name. The encoding is lossy: every "-" is assumed to be a separator.
func decodeFolder(folder string) string {
	if m := driveFolder.FindStringSubmatch(folder); m != nil {
		return strings.ToUpper(m[1]) + ":/" + strings.ReplaceAll(m[2], "-", "/")
	}
	return strings.ReplaceAll(folder, "-", "/")
}

// guessProject names the project of a log that records no working directory.
// The home directory is taken as it is, because its name would otherwise fall
// apart at spaces, dots, and dashes, and then no longer be recognized as home.
func guessProject(folder string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return decodeFolder(folder)
	}
	home = normalizePath(filepath.Clean(home))
	key := encodePath(home)
	switch name := strings.ToLower(folder); {
	case name == key:
		return home
	case strings.HasPrefix(name, key+"-"):
		return home + "/" + strings.ReplaceAll(folder[len(key)+1:], "-", "/")
	default:
		return decodeFolder(folder)
	}
}

// normalizePath gives Windows paths an uppercase drive and forward slashes, so
// that one directory always yields one project name.
func normalizePath(path string) string {
	if !drivePath.MatchString(path) {
		return path
	}
	return strings.ToUpper(path[:1]) + strings.ReplaceAll(path[1:], `\`, "/")
}
