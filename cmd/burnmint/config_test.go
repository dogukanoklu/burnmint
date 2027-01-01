package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/dogukanoklu/burnmint/internal/provider"
	"github.com/dogukanoklu/burnmint/internal/provider/claude"
)

func TestConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	for _, step := range []struct{ args, want string }{
		{"config", "port = 5715,5787,8757,8715,1587,1557  (default)"},
		{"config set port 9000", "port = 9000\n"},
		{"config set port 5715,8080", "burnmint config set port 5715,8080\n"},
		{"config", "port = 5715,8080\n"},
		{"config unset port", "(default)"},
	} {
		cfg, err := parseArgs(strings.Fields(step.args))
		if err != nil {
			t.Fatal(err)
		}
		var stdout bytes.Buffer
		a := &app{config: cfg, settings: path, stdout: &stdout, stderr: io.Discard}
		if err := a.run(t.Context()); err != nil || !strings.Contains(stdout.String(), step.want) || !strings.Contains(stdout.String(), path) {
			t.Errorf("%s: error %v, output lacks %q or the path:\n%s", step.args, err, step.want, &stdout)
		}
	}
}

// A file damaged by hand must not need a repair by hand.
func TestConfigRepairsDamagedFile(t *testing.T) {
	const damaged = `{"port": 5715}`
	for args, want := range map[string]string{"config": "", "config set port 9000": "port = 9000\n", "config unset port": "(default)"} {
		path := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(path, []byte(damaged), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := parseArgs(strings.Fields(args))
		if err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		err = (&app{config: cfg, settings: path, stdout: &stdout, stderr: &stderr}).run(t.Context())
		if want == "" {
			if content, readErr := os.ReadFile(path); err == nil || !strings.Contains(err.Error(), "config unset port") || readErr != nil || string(content) != damaged {
				t.Errorf("%s: error %v, file %q; want a hint and the file untouched", args, err, content)
			}
			continue
		}
		backup, backupErr := os.ReadFile(path + ".bak")
		if err != nil || !strings.Contains(stdout.String(), want) || !strings.Contains(stderr.String(), ".bak") || backupErr != nil || string(backup) != damaged {
			t.Errorf("%s: error %v, output %q, warnings %q, backup %q", args, err, &stdout, &stderr, backup)
		}
	}
}

// startLive returns the address and the warnings of a live report.
func startLive(t *testing.T, settings, args string) (address, warnings string, err error) {
	t.Helper()
	cfg, err := parseArgs(strings.Fields("live " + args))
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	var stdout writerFunc = func(p []byte) (int, error) {
		if _, rest, ok := strings.Cut(string(p), "http://"); ok {
			address, _, _ = strings.Cut(rest, "\n")
			stop()
		}
		return len(p), nil
	}
	var stderr bytes.Buffer
	root := filepath.Join("..", "..", "testdata", "claude", "projects")
	a := &app{config: cfg, settings: settings, providers: []provider.Provider{claude.New(root)}, stdout: stdout, stderr: &stderr}
	err = a.run(ctx)
	return address, stderr.String(), err
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestLivePorts(t *testing.T) {
	port := func(l net.Listener) string { return strconv.Itoa(l.Addr().(*net.TCPAddr).Port) }
	listen := func() net.Listener {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	taken := listen()
	defer taken.Close()
	other := listen()
	free := port(other)
	other.Close()
	path := filepath.Join(t.TempDir(), "config.json")
	save := func(content string) {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	save(`{"port": [` + port(taken) + `, ` + free + `]}`)
	if address, warnings, err := startLive(t, path, ""); err != nil || address != "127.0.0.1:"+free+"/" || !strings.Contains(warnings, port(taken)+" is in use") {
		t.Errorf("saved ports: %q, %v, warnings %q; want port %s", address, err, warnings, free)
	}
	save(`{"port": [` + port(taken) + `]}`)
	if address, warnings, err := startLive(t, path, ""); err != nil || address == "" || !strings.Contains(warnings, "in use") {
		t.Errorf("all saved ports in use: %q, %v, warnings %q; want any free port", address, err, warnings)
	}
	if _, _, err := startLive(t, path, "--port "+port(taken)); err == nil || !strings.Contains(err.Error(), "in use") {
		t.Errorf("--port in use: error %v", err)
	}
	save(`{`)
	if _, _, err := startLive(t, path, ""); err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("damaged settings: error %v, want the path", err)
	}
	if address, _, err := startLive(t, path, "--port "+free); err != nil || address != "127.0.0.1:"+free+"/" {
		t.Errorf("--port with damaged settings: %q, %v", address, err)
	}
}
