package brewlayer

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/y16ra/jubako/internal/model"
)

// StrayAppCollector walks the application directories and reports bundles
// that no cask and no App Store entry accounts for. These are the apps that
// were dragged out of a DMG and will silently vanish on the next machine.
//
// Matching is a heuristic: a cask token is compared against the bundle name
// with spaces and punctuation folded away. It will produce false positives
// for casks whose token differs from their display name. Resolving that
// properly needs `brew info --json=v2 --installed` artifact parsing, which
// is v0.2 work.
type StrayAppCollector struct {
	// Known is the set of installed items from InstalledCollector, used to
	// decide which bundles are already accounted for.
	Known []model.Item
	// Dirs defaults to /Applications and ~/Applications.
	Dirs []string
}

func (c *StrayAppCollector) Name() string { return "stray-apps" }

func (c *StrayAppCollector) Collect(ctx context.Context) ([]model.Item, error) {
	dirs := c.Dirs
	if len(dirs) == 0 {
		dirs = []string{"/Applications"}
		if home, err := os.UserHomeDir(); err == nil {
			dirs = append(dirs, filepath.Join(home, "Applications"))
		}
	}

	accounted := map[string]bool{}
	for _, it := range c.Known {
		if it.Manager == model.ManagerCask || it.Manager == model.ManagerMAS {
			accounted[fold(it.Name)] = true
		}
	}

	var items []model.Item
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if !strings.HasSuffix(name, ".app") {
				continue
			}
			base := strings.TrimSuffix(name, ".app")
			if accounted[fold(base)] {
				continue
			}
			items = append(items, model.Item{
				ID:       "app:" + fold(base),
				Layer:    model.LayerPackage,
				Manager:  model.ManagerApp,
				Name:     base,
				Present:  true,
				Explicit: true,
				Path:     filepath.Join(dir, name),
			})
		}
	}
	return items, nil
}

// fold normalizes a cask token or bundle name to a comparable key:
// "Visual Studio Code" and "visual-studio-code" both become
// "visualstudiocode".
func fold(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}
