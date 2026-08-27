// Package collect defines the adapter boundary. Every layer implements
// Collector twice: once for what is declared, once for what is actually
// present. Nothing in this package or below it may mutate the machine.
package collect

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"

	"github.com/y16ra/jubako/internal/model"
)

// Collector reads one side of one layer.
type Collector interface {
	// Name is used in error messages and in --only filters.
	Name() string
	// Collect must be free of side effects.
	Collect(ctx context.Context) ([]model.Item, error)
}

// Run executes a read-only command and returns its stdout.
//
// Every external call in jubako goes through here so that a future
// --dry-run or audit log has exactly one place to hook into.
func Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s %v: %w: %s", name, args, err, stderr.String())
	}
	return stdout.Bytes(), nil
}

// Available reports whether a binary exists on PATH. Collectors skip
// themselves rather than failing the whole run when their tool is absent.
func Available(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
