package provider

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/dogukanoklu/burnmint/internal/model"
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

// Stat returns the modification time and size of a log. A SQLite database
// includes its write-ahead log, which receives all changes first.
func Stat(path string) (modTime time.Time, size int64, err error) {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}, 0, err
	}
	modTime, size = info.ModTime(), info.Size()
	if filepath.Ext(path) == ".db" {
		if log, err := os.Stat(path + "-wal"); err == nil && log.Size() > 0 {
			size += log.Size()
			if log.ModTime().After(modTime) {
				modTime = log.ModTime()
			}
		}
	}
	return modTime, size, nil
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
			modTime, size, err := Stat(path)
			if errors.Is(err, fs.ErrNotExist) {
				continue // deleted since it was listed
			}
			if err != nil {
				return nil, fmt.Errorf("stat session log: %w", err)
			}
			files = append(files, File{Provider: p, Path: path, ModTime: modTime, Size: size})
		}
	}
	slices.SortStableFunc(files, func(a, b File) int {
		return cmp.Or(b.ModTime.Compare(a.ModTime), cmp.Compare(a.Path, b.Path))
	})
	return files, nil
}
