package provider

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNormalizePath(t *testing.T) {
	for path, want := range map[string]string{
		`c:\Users\dev`: "C:/Users/dev", "D:/app": "D:/app", "/home/dev": "/home/dev", `/odd\name`: `/odd\name`,
	} {
		if got := NormalizePath(path); got != want {
			t.Errorf("NormalizePath(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestStatIncludesWriteAheadLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.db")
	old, recent := time.Unix(1000, 0), time.Unix(2000, 0)
	for file, at := range map[string]time.Time{path: old, path + "-wal": recent} {
		if err := os.WriteFile(file, []byte("12345"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file, at, at); err != nil {
			t.Fatal(err)
		}
	}
	if modTime, size, err := Stat(path); err != nil || size != 10 || !modTime.Equal(recent) {
		t.Errorf("Stat = %v, %d, %v; want the size and time with the log", modTime, size, err)
	}
}
