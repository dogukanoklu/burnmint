// Command burnmint reports token usage from local AI coding assistant logs.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	// Enabled log adapters.
	_ "github.com/dogukanoklu/burnmint/internal/provider/antigravity"
	_ "github.com/dogukanoklu/burnmint/internal/provider/claude"
)

// Exit codes.
const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	cfg, err := parseArgs(args)
	switch {
	case err != nil:
		fmt.Fprintf(stderr, "burnmint: %v\nRun 'burnmint help' for usage.\n", err)
		return exitUsage
	case cfg.help:
		fmt.Fprint(stdout, helpText(cfg.command))
		return exitOK
	case cfg.command == "version":
		fmt.Fprint(stdout, versionText())
		return exitOK
	}
	a := &app{config: cfg, providers: cfg.selectProviders(), stdout: stdout, stderr: stderr}
	if err := a.run(ctx); err != nil {
		fmt.Fprintf(stderr, "burnmint: %v\n", err)
		return exitError
	}
	return exitOK
}
