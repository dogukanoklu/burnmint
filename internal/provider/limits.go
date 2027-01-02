package provider

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/dogukanoklu/burnmint/internal/model"
)

// Limiter is implemented by providers whose tool can tell how much of the
// usage limits of the subscription is used.
type Limiter interface {
	// Limits asks the installed tool. This starts the tool, which contacts its
	// vendor, but never calls a model and reads no credentials. The limits are
	// those of the account, whatever folder the logs are read from.
	//
	// Besides an error, it may return the values that the tool saved last.
	Limits(ctx context.Context) ([]model.LimitPool, error)
}

var (
	// ErrNoTool reports that the tool is not installed.
	ErrNoTool = errors.New("the tool is not installed")
	// ErrBilled reports that the tool took the request for its usage as a
	// prompt for a model. It must not be repeated.
	ErrBilled = errors.New("the usage command called a model, which counts against the limits; not asking again while burnmint runs")
)

// commandTimeout bounds a command of a tool, which may wait for its server.
const commandTimeout = time.Minute

// Runner runs the program at path and returns its standard output, also what it
// wrote before it failed.
type Runner func(ctx context.Context, path string, args ...string) ([]byte, error)

// Run is the Runner that starts a process. It works in a folder of burnmint, so
// that the settings and hooks of the current project do not apply.
func Run(ctx context.Context, path string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	dir, err := workDir()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir, cmd.Stderr = dir, &stderr
	cmd.WaitDelay = time.Second // children may keep the pipes open
	cmd.Cancel = func() error { return kill(cmd.Process) }
	out, err := cmd.Output()
	if err != nil {
		message, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
		if message != "" {
			err = fmt.Errorf("%w: %s", err, message)
		}
		return out, fmt.Errorf("run %s: %w", filepath.Base(path), err)
	}
	return out, nil
}

// kill ends p, and on Windows also what it started: a tool that npm installed
// runs behind a command file and would otherwise keep running.
func kill(p *os.Process) error {
	if runtime.GOOS == "windows" {
		if exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(p.Pid)).Run() == nil {
			return nil
		}
	}
	return p.Kill()
}

// workDir is one folder for all runs, as some tools remember every folder they
// ran in.
func workDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "burnmint", "limits")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create the folder for running tools: %w", err)
	}
	return dir, nil
}

// FindTool returns the program name of PATH, or else the most recently changed
// file that matches one of the patterns. It fails with ErrNoTool.
func FindTool(name string, patterns ...string) (string, error) {
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}
	var newest string
	var changed time.Time
	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return "", fmt.Errorf("find %s: %w", name, err)
		}
		for _, path := range matches {
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.ModTime().After(changed) {
				newest, changed = path, info.ModTime()
			}
		}
	}
	if newest == "" {
		return "", fmt.Errorf("%s: %w", name, ErrNoTool)
	}
	return newest, nil
}
