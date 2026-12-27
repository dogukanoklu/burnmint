package provider

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"time"

	"burnmint/internal/model"
)

// File is a session log found by a provider.
type File struct {
	Provider Provider
	Path     string
	ModTime  time.Time
	Size     int64
}

// Parse normalizes the log.
func (f File) Parse(opts ParseOptions) (model.Session, error) {
	return f.Provider.ParseFile(f.Path, opts)
}

// Discover returns the session logs of all given providers, most recently
// modified first. If projectOnly is set but no provider has a log for the
// current directory, it returns all logs and reports that in allProjects.
func Discover(providers []Provider, projectOnly bool) (files []File, allProjects bool, err error) {
	files, err = discover(providers, projectOnly)
	if err != nil || !projectOnly || len(files) > 0 {
		return files, false, err
	}
	files, err = discover(providers, false)
	return files, len(files) > 0, err
}

func discover(providers []Provider, projectOnly bool) ([]File, error) {
	var files []File
	for _, p := range providers {
		paths, err := p.DiscoverFiles(projectOnly)
		if err != nil {
			return nil, err
		}
		for _, path := range paths {
			info, err := os.Stat(path)
			if errors.Is(err, fs.ErrNotExist) {
				continue // deleted since it was listed
			}
			if err != nil {
				return nil, fmt.Errorf("stat session log: %w", err)
			}
			files = append(files, File{Provider: p, Path: path, ModTime: info.ModTime(), Size: info.Size()})
		}
	}
	slices.SortStableFunc(files, func(a, b File) int {
		return cmp.Or(b.ModTime.Compare(a.ModTime), cmp.Compare(a.Path, b.Path))
	})
	return files, nil
}
