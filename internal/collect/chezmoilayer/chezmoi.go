// Package chezmoilayer reconciles the dotfile layer. Both sides of the
// comparison come from chezmoi itself: `chezmoi managed` is the declaration
// and `chezmoi status` is the deviation.
//
// Untracked dotfiles are deliberately out of scope. Reporting every $HOME
// entry chezmoi does not manage would be thousands of items, so a status
// line with no matching managed entry is dropped rather than surfaced.
package chezmoilayer

import (
	"context"
	"encoding/json"
	"os"
	"strings"

	"github.com/y16ra/jubako/internal/collect"
	"github.com/y16ra/jubako/internal/model"
)

// A dotfile has no version to compare, so the drift signal has to travel
// through the same DeclaredSpec/ActualSpec pair every other layer uses:
// reconcile.classify only reports drift when both specs are non-empty and
// differ, and invariant 6 forbids teaching it what chezmoi is. These two
// constants are that shared vocabulary, not a version string.
const (
	specManaged  = "managed"
	specModified = "modified"
	// specOrphaned marks a target chezmoi wants removed but which is still
	// on disk. It is a deviation, so it must not compare equal to managed.
	specOrphaned = "orphaned"
)

// includeTypes keeps directories out of both calls. A managed directory is
// never interesting on its own — if it is absent, every file under it is
// already reported — and the two commands must agree or a status line will
// have no managed entry to join against.
var includeTypes = []string{"--include=files,symlinks"}

// managedEntry is one value of `chezmoi managed --path-style=all
// --format=json`, keyed by the target path relative to the destination.
type managedEntry struct {
	Absolute       string `json:"absolute"`
	SourceAbsolute string `json:"sourceAbsolute"`
}

// SourceDir reports chezmoi's source directory, and whether the dotfile
// layer is usable at all. The binary being installed is not enough: with no
// source directory every subsequent command fails, and a machine that has
// chezmoi but has not run `chezmoi init` must still get a working
// `jubako status`.
func SourceDir(ctx context.Context) (string, bool) {
	if !collect.Available("chezmoi") {
		return "", false
	}
	out, err := collect.Run(ctx, "chezmoi", "source-path")
	if err != nil {
		return "", false
	}
	dir := strings.TrimSpace(string(out))
	if dir == "" {
		return "", false
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return "", false
	}
	return dir, true
}

// ManagedCollector reports every target chezmoi owns. This is the declared
// side of the dotfile layer.
type ManagedCollector struct{}

func (c *ManagedCollector) Name() string { return "chezmoi-managed" }

func (c *ManagedCollector) Collect(ctx context.Context) ([]model.Item, error) {
	if _, ok := SourceDir(ctx); !ok {
		return nil, nil
	}

	args := append([]string{"managed", "--path-style=all", "--format=json"}, includeTypes...)
	out, err := collect.Run(ctx, "chezmoi", args...)
	if err == nil {
		if items, perr := parseManagedJSON(out); perr == nil {
			return items, nil
		}
	}

	// --path-style=all and --format=json are recent; older chezmoi still
	// answers the plain question, it just cannot tell us where the source
	// file lives, so those items lose their Origin.
	args = append([]string{"managed", "--path-style=absolute"}, includeTypes...)
	out, err = collect.Run(ctx, "chezmoi", args...)
	if err != nil {
		return nil, err
	}
	return parseManagedPaths(out), nil
}

func parseManagedJSON(raw []byte) ([]model.Item, error) {
	var entries map[string]managedEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, err
	}
	items := make([]model.Item, 0, len(entries))
	for _, e := range entries {
		if e.Absolute == "" {
			continue
		}
		it := declared(e.Absolute)
		if e.SourceAbsolute != "" {
			it.Origin = &model.Origin{File: e.SourceAbsolute}
		}
		items = append(items, it)
	}
	return items, nil
}

func parseManagedPaths(raw []byte) []model.Item {
	var items []model.Item
	for _, p := range nonEmptyLines(raw) {
		items = append(items, declared(p))
	}
	return items
}

func declared(target string) model.Item {
	home, _ := os.UserHomeDir()
	return model.Item{
		ID:           "chezmoi:" + target,
		Layer:        model.LayerDotfile,
		Manager:      model.ManagerChezmoi,
		Name:         display(target, home),
		Declared:     true,
		DeclaredSpec: specManaged,
		Explicit:     true,
		Path:         target,
	}
}

// StateCollector turns `chezmoi status` into the present side. It needs the
// managed set because chezmoi reports status for paths jubako has decided
// not to model, and because a target that is simply clean produces no
// status line at all.
type StateCollector struct {
	// Managed is ManagedCollector's output, wired in by the caller.
	Managed []model.Item
}

func (c *StateCollector) Name() string { return "chezmoi-status" }

func (c *StateCollector) Collect(ctx context.Context) ([]model.Item, error) {
	if len(c.Managed) == 0 {
		return nil, nil
	}
	if _, ok := SourceDir(ctx); !ok {
		return nil, nil
	}

	args := append([]string{"status", "--path-style=absolute"}, includeTypes...)
	out, err := collect.Run(ctx, "chezmoi", args...)
	if err != nil {
		return nil, err
	}
	return present(c.Managed, parseStatus(out)), nil
}

// present emits one item per managed target that actually exists on disk.
// Targets chezmoi would create are simply omitted, which leaves the
// declaration unmatched and lets the reconciler call it missing.
func present(managed []model.Item, states map[string]byte) []model.Item {
	var items []model.Item
	for _, m := range managed {
		spec := specManaged
		switch states[m.Path] {
		case 'A':
			// apply would create it, so the target is not there.
			continue
		case 'M':
			spec = specModified
		case 'D':
			// apply would delete it: still on disk, no longer wanted.
			spec = specOrphaned
		}
		items = append(items, model.Item{
			ID:         m.ID,
			Layer:      model.LayerDotfile,
			Manager:    model.ManagerChezmoi,
			Name:       m.Name,
			Present:    true,
			ActualSpec: spec,
			Explicit:   true,
			Path:       m.Path,
		})
	}
	return items
}

// parseStatus reads chezmoi's two-column, git-style output. The columns are
// fixed width: byte 0 is the source state, byte 1 is the destination state,
// and the path starts at byte 3. Splitting on whitespace instead would read
// the source column as the destination one whenever only the source has
// changed, inventing drift on a perfectly clean file.
//
// Only the destination column matters here: a source-side change means the
// user ran `chezmoi add`, which is not drift in the target.
func parseStatus(raw []byte) map[string]byte {
	states := map[string]byte{}
	for _, l := range strings.Split(string(raw), "\n") {
		if len(l) < 4 {
			continue
		}
		path := strings.TrimSpace(l[3:])
		if path == "" {
			continue
		}
		states[path] = l[1]
	}
	return states
}

// display shortens a target path for the terminal: $HOME/.zshrc reads
// better as ~/.zshrc.
//
// Name is presentation only and therefore environment dependent — the same
// dotfile is named differently under a different $HOME. ID and Path hold
// the absolute target, which is what makes `jubako export` snapshots
// comparable across machines.
func display(target, home string) string {
	if home == "" {
		return target
	}
	if rest, ok := strings.CutPrefix(target, home+"/"); ok {
		return "~/" + rest
	}
	return target
}

func nonEmptyLines(b []byte) []string {
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}
