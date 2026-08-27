// Package miselayer reconciles the runtime layer.
//
// `mise ls --json` answers both halves of the question in one call: it
// resolves the whole config hierarchy, reports what each config requested,
// and says whether that resolution is installed. Parsing the TOML directly
// would mean reimplementing that hierarchy, and getting it wrong.
package miselayer

import (
	"context"
	"encoding/json"

	"github.com/y16ra/jubako/internal/collect"
	"github.com/y16ra/jubako/internal/model"
)

// entry is one element of the array `mise ls --json` keys by tool name.
type entry struct {
	Version          string `json:"version"`
	RequestedVersion string `json:"requested_version"`
	InstallPath      string `json:"install_path"`
	Installed        bool   `json:"installed"`
	Active           bool   `json:"active"`
	Source           *struct {
		Type string `json:"type"`
		Path string `json:"path"`
	} `json:"source"`
}

// list runs `mise ls --json`. Note that mise resolves its config hierarchy
// relative to the working directory, so what jubako reports depends on
// where it was run — the same property `mise ls` itself has.
func list(ctx context.Context) (map[string][]entry, error) {
	if !collect.Available("mise") {
		return nil, nil
	}
	out, err := collect.Run(ctx, "mise", "ls", "--json")
	if err != nil {
		return nil, err
	}
	return parse(out)
}

func parse(raw []byte) (map[string][]entry, error) {
	var tools map[string][]entry
	if err := json.Unmarshal(raw, &tools); err != nil {
		return nil, err
	}
	return tools, nil
}

// requested picks the entry that some config asked for, which is the one
// whose installed flag actually answers "is the declaration satisfied".
func requested(entries []entry) (entry, bool) {
	for _, e := range entries {
		if e.RequestedVersion != "" {
			return e, true
		}
	}
	return entry{}, false
}

// installed picks an entry that is on disk, preferring the one active here.
func installed(entries []entry) (entry, bool) {
	var fallback entry
	found := false
	for _, e := range entries {
		if !e.Installed {
			continue
		}
		if e.Active {
			return e, true
		}
		if !found {
			fallback, found = e, true
		}
	}
	return fallback, found
}

// pin returns the declared spec for an entry.
//
// mise's requested_version is usually a range — "22", "lts", "latest" — and
// version is what it resolved to. Reporting "22" against "22.23.2" would be
// drift on nearly every tool, so a range declares no spec at all, exactly
// as an unpinned `brew "git"` does. When the request is an exact version it
// equals the resolution, and recording it is harmless and informative.
func pin(e entry) string {
	if e.RequestedVersion == e.Version {
		return e.RequestedVersion
	}
	return ""
}

// DeclaredCollector reports the tools mise's configs ask for.
type DeclaredCollector struct{}

func (c *DeclaredCollector) Name() string { return "mise-config" }

func (c *DeclaredCollector) Collect(ctx context.Context) ([]model.Item, error) {
	tools, err := list(ctx)
	if err != nil {
		return nil, err
	}
	return declaredItems(tools), nil
}

func declaredItems(tools map[string][]entry) []model.Item {
	var items []model.Item
	for name, entries := range tools {
		e, ok := requested(entries)
		if !ok {
			continue
		}
		it := model.Item{
			ID:           "mise:" + name,
			Layer:        model.LayerRuntime,
			Manager:      model.ManagerMise,
			Name:         name,
			Declared:     true,
			DeclaredSpec: pin(e),
			Explicit:     true,
		}
		if e.Source != nil && e.Source.Path != "" {
			it.Origin = &model.Origin{File: e.Source.Path}
		}
		items = append(items, it)
	}
	return items
}

// InstalledCollector reports the toolchains actually on disk.
type InstalledCollector struct{}

func (c *InstalledCollector) Name() string { return "mise-installed" }

func (c *InstalledCollector) Collect(ctx context.Context) ([]model.Item, error) {
	tools, err := list(ctx)
	if err != nil {
		return nil, err
	}
	return presentItems(tools), nil
}

func presentItems(tools map[string][]entry) []model.Item {
	var items []model.Item
	for name, entries := range tools {
		// When a config asks for a tool, only that entry answers whether
		// the request is satisfied. Falling back to any other installed
		// version would report a tool as present when the requested
		// version is not there at all.
		e, ok := requested(entries)
		if ok {
			if !e.Installed {
				continue
			}
		} else if e, ok = installed(entries); !ok {
			continue
		}
		items = append(items, model.Item{
			ID:         "mise:" + name,
			Layer:      model.LayerRuntime,
			Manager:    model.ManagerMise,
			Name:       name,
			Present:    true,
			ActualSpec: e.Version,
			Explicit:   true,
			Path:       e.InstallPath,
		})
	}
	return items
}
