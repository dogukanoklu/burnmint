// Package antigravity adapts conversations of Google Antigravity, stored as
// SQLite databases under ~/.gemini/antigravity*, to the normalized model.
//
// Google does not document the format. FORMAT.md lists the fields this package
// relies on, their sources, and what is still unconfirmed.
package antigravity

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/dogukanoklu/burnmint/internal/provider"
	"github.com/dogukanoklu/burnmint/internal/sqlite"
)

const providerName = "antigravity"

func init() {
	provider.Register(New(""))
}

// Provider reads Antigravity conversations.
type Provider struct {
	root  string
	tools limitTools
}

// New returns a Provider that reads the application folders under root. An
// empty root selects ~/.gemini.
func New(root string) *Provider {
	return &Provider{root: root}
}

// Name implements provider.Provider.
func (p *Provider) Name() string { return providerName }

// Title implements provider.Provider.
func (p *Provider) Title() string { return "Antigravity" }

// At implements provider.Provider.
func (p *Provider) At(root string) provider.Provider { return New(root) }

func (p *Provider) rootDir() (string, error) {
	if p.root != "" {
		return p.root, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate Antigravity conversations: %w", err)
	}
	return filepath.Join(home, ".gemini"), nil
}

// DiscoverFiles implements provider.Provider. The app, the IDE, and the CLI
// have folders of their own and may hold copies of one conversation, of which
// it returns only the largest. Encrypted conversations of older versions, with
// the extension .pb, cannot be read and are left out.
func (p *Provider) DiscoverFiles(projectOnly bool) ([]string, error) {
	root, err := p.rootDir()
	if err != nil {
		return nil, err
	}
	apps, err := os.ReadDir(root)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("discover Antigravity conversations: %w", err)
	}

	type database struct {
		path    string
		modTime time.Time
		size    int64
	}
	found := make(map[string]database)
	for _, app := range apps {
		if name := app.Name(); !app.IsDir() || !strings.HasPrefix(name, "antigravity") || name == "antigravity-backup" {
			continue
		}
		for _, folder := range []string{"conversations", "implicit"} {
			dir := filepath.Join(root, app.Name(), folder)
			entries, err := os.ReadDir(dir)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, fmt.Errorf("discover Antigravity conversations: %w", err)
			}
			for _, entry := range entries {
				if entry.IsDir() || filepath.Ext(entry.Name()) != ".db" {
					continue
				}
				path := filepath.Join(dir, entry.Name())
				modTime, size, err := provider.Stat(path)
				if errors.Is(err, fs.ErrNotExist) {
					continue // deleted since it was listed
				}
				if err != nil {
					return nil, fmt.Errorf("discover Antigravity conversations: %w", err)
				}
				if known, ok := found[entry.Name()]; !ok || size > known.size {
					found[entry.Name()] = database{path, modTime, size}
				}
			}
		}
	}

	var files []database
	for _, f := range found {
		files = append(files, f)
	}
	if projectOnly {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("discover Antigravity conversations: %w", err)
		}
		cwd = provider.NormalizePath(cwd)
		files = slices.DeleteFunc(files, func(f database) bool { return !within(projectAt(f.path), cwd) })
	}
	slices.SortFunc(files, func(a, b database) int {
		return cmp.Or(b.modTime.Compare(a.modTime), cmp.Compare(a.path, b.path))
	})
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.path
	}
	return paths, nil
}

// within reports whether path is dir or below it. Case is ignored, because
// recorded paths may differ from the current one on Windows and macOS.
func within(path, dir string) bool {
	path, dir = strings.ToLower(path), strings.TrimSuffix(strings.ToLower(dir), "/")
	return path == dir || strings.HasPrefix(path, dir+"/")
}

// projectAt returns the project of the conversation at path, or "" if the
// database cannot be read.
func projectAt(path string) string {
	db, err := sqlite.Open(path)
	if err != nil {
		return ""
	}
	defer db.Close()
	return project(db, path)
}

// project returns the workspace of a conversation. The database normally
// records it. Otherwise it comes from the index next to the conversations,
// where the working directory follows any added folders.
func project(db *sqlite.DB, path string) string {
	found := ""
	_ = db.Scan("trajectory_metadata_blob", []string{"data"}, func(row []any) error {
		metadata := decode(blob(row[0]))
		workspace := metadata.message(1)
		for _, uri := range []string{workspace.text(1), workspace.text(2), metadata.text(7)} {
			if found == "" {
				found = pathOf(uri)
			}
		}
		return nil
	}) // without a readable workspace, fall back to the index
	if found != "" {
		return found
	}

	index, err := sqlite.Open(filepath.Join(filepath.Dir(filepath.Dir(path)), "conversation_summaries.db"))
	if err != nil {
		return unknownName
	}
	defer index.Close()
	_ = index.Scan("conversation_summaries", []string{"conversation_id", "workspace_uris"}, func(row []any) error {
		var uris []string
		if text(row[0]) == conversationID(path) && json.Unmarshal([]byte(text(row[1])), &uris) == nil && len(uris) > 0 {
			found = pathOf(uris[len(uris)-1])
		}
		return nil
	})
	return cmp.Or(found, unknownName)
}

// pathOf converts the URI of a folder to a path. It returns "" for anything
// that is not a URI with a path.
func pathOf(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme == "" || u.Path == "" {
		return ""
	}
	path := u.Path
	if trimmed := strings.TrimPrefix(path, "/"); provider.IsDrivePath(trimmed + "/") {
		path = trimmed
	}
	if len(path) > 1 && !strings.HasSuffix(path, ":/") {
		path = strings.TrimSuffix(path, "/")
	}
	return provider.NormalizePath(path)
}

func conversationID(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}
