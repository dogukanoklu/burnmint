package settings

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "config.json")
	if s, err := Load(path); err != nil || s.Ports != nil {
		t.Errorf("without a file: %+v, %v", s, err)
	}
	for _, ports := range [][]int{{5715, 8080}, {9000}, nil} { // also replaces the file
		if err := (Settings{Ports: ports}).Save(path); err != nil {
			t.Fatal(err)
		}
		if s, err := Load(path); err != nil || !slices.Equal(s.Ports, ports) {
			t.Errorf("loaded %v, %v; want %v", s.Ports, err, ports)
		}
	}
	if files, err := os.ReadDir(filepath.Dir(path)); err != nil || len(files) != 1 {
		t.Errorf("%d files, %v; want no temporary ones", len(files), err)
	}
}

func TestLoadEditedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	for content, want := range map[string]string{
		"\ufeff{\"port\": [5715]}\r\n": "",
		`{}`:                           "",
		``:                             "EOF",
		`{"port": 5715}`:               "cannot unmarshal",
		`{"prot": [5715]}`:             "unknown field",
		`{"port": [80]}`:               "between 1024 and 65535",
		`{"port": [5715]} x`:           "unexpected text",
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := Load(path)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), path)) {
			t.Errorf("%q: error %v, want %q and the path", content, err, want)
		}
	}
}

func TestParsePorts(t *testing.T) {
	for s, want := range map[string]string{
		"5715": "5715", "5715, 8080,5715": "5715,8080", "9000,0": "9000,0",
		"": "", "x": "", "5715,": "", "-1": "", "80": "", "65536": "", "6000": "",
	} {
		ports, err := ParsePorts(s)
		if want == "" && err == nil || want != "" && (err != nil || FormatPorts(ports) != want) {
			t.Errorf("ParsePorts(%q) = %v, %v; want %q", s, ports, err, want)
		}
	}
	if err := checkPorts(DefaultPorts); err != nil {
		t.Errorf("default ports: %v", err)
	}
}
