package provider

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// A tool that npm installed runs behind a command file on Windows. Stopping it
// must not leave the tool itself running.
func TestRunStopsWhatItStarted(t *testing.T) {
	if testing.Short() || runtime.GOOS != "windows" {
		t.Skip("only command files of Windows start a second process")
	}
	dir := t.TempDir()
	script, marker := filepath.Join(dir, "tool.cmd"), filepath.Join(dir, "marker")
	t.Setenv("MARKER", marker)
	content := "@cmd /c \"ping -n 4 127.0.0.1 >nul & echo x>\"%MARKER%\"\"\r\n"
	if err := os.WriteFile(script, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if _, err := Run(ctx, script); err == nil {
		t.Fatal("no error after the timeout")
	}
	time.Sleep(4 * time.Second) // longer than the tool would have needed
	if _, err := os.Stat(marker); err == nil {
		t.Error("the process behind the command file kept running")
	}
}
