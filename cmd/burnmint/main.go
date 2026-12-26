// Command burnmint reports token usage from local AI coding assistant logs.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"burnmint/internal/provider"

	// Enabled log adapters.
	_ "burnmint/internal/provider/claude"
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
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stdout, usageText)
		return exitOK
	}
	if err != nil {
		fmt.Fprintf(stderr, "burnmint: %v\nRun 'burnmint --help' for usage.\n", err)
		return exitUsage
	}
	a := &app{config: cfg, providers: provider.Registry(), stdout: stdout, stderr: stderr}
	if err := a.run(ctx); err != nil {
		fmt.Fprintf(stderr, "burnmint: %v\n", err)
		return exitError
	}
	return exitOK
}
