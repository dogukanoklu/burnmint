package provider

import (
	"os"
	"path/filepath"
	"testing"
)

type stubProvider struct {
	Provider
	all, project []string
}

func (p stubProvider) DiscoverFiles(projectOnly bool) ([]string, error) {
	if projectOnly {
		return p.project, nil
	}
	return p.all, nil
}

func TestDiscoverFallsBackToAllProjects(t *testing.T) {
	log := filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(log, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, tt := range map[string]struct {
		stub     stubProvider
		only     bool
		files    int
		fellBack bool
	}{
		"no logs here": {stubProvider{all: []string{log}}, true, 1, true},
		"logs here":    {stubProvider{all: []string{log}, project: []string{log}}, true, 1, false},
		"no filter":    {stubProvider{all: []string{log}}, false, 1, false},
		"no logs":      {stubProvider{}, true, 0, false},
	} {
		files, fellBack, err := Discover([]Provider{tt.stub}, tt.only)
		if err != nil || len(files) != tt.files || fellBack != tt.fellBack {
			t.Errorf("%s: %d files, fallback %v, error %v", name, len(files), fellBack, err)
		}
	}
}
