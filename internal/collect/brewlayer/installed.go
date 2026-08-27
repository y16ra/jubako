package brewlayer

import (
	"context"
	"regexp"
	"strings"

	"github.com/y16ra/jubako/internal/collect"
	"github.com/y16ra/jubako/internal/model"
)

// InstalledCollector reads what is actually on the machine.
type InstalledCollector struct{}

func (c *InstalledCollector) Name() string { return "brew-installed" }

// masLineRe matches `mas list` output: "497799835  Xcode  (15.0)".
var masLineRe = regexp.MustCompile(`^(\d+)\s+(.+?)\s+\(([^)]+)\)\s*$`)

func (c *InstalledCollector) Collect(ctx context.Context) ([]model.Item, error) {
	var items []model.Item

	if collect.Available("brew") {
		// Explicitly requested formulae. Everything else came in as a
		// dependency and must not surface as untracked noise.
		explicit := map[string]bool{}
		if out, err := collect.Run(ctx, "brew", "leaves", "--installed-on-request"); err == nil {
			for _, n := range lines(out) {
				explicit[n] = true
			}
		}

		if out, err := collect.Run(ctx, "brew", "list", "--formula", "--versions"); err == nil {
			for _, l := range lines(out) {
				name, version := splitNameVersion(l)
				items = append(items, model.Item{
					ID:         "brew:formula:" + name,
					Layer:      model.LayerPackage,
					Manager:    model.ManagerBrew,
					Name:       name,
					Present:    true,
					ActualSpec: version,
					Explicit:   explicit[name],
				})
			}
		}

		if out, err := collect.Run(ctx, "brew", "list", "--cask", "--versions"); err == nil {
			for _, l := range lines(out) {
				name, version := splitNameVersion(l)
				items = append(items, model.Item{
					ID:         "brew:cask:" + name,
					Layer:      model.LayerPackage,
					Manager:    model.ManagerCask,
					Name:       name,
					Present:    true,
					ActualSpec: version,
					Explicit:   true,
				})
			}
		}

		if out, err := collect.Run(ctx, "brew", "tap"); err == nil {
			for _, n := range lines(out) {
				items = append(items, model.Item{
					ID:       "brew:tap:" + n,
					Layer:    model.LayerPackage,
					Manager:  model.ManagerTap,
					Name:     n,
					Present:  true,
					Explicit: true,
				})
			}
		}
	}

	if collect.Available("mas") {
		if out, err := collect.Run(ctx, "mas", "list"); err == nil {
			for _, l := range lines(out) {
				m := masLineRe.FindStringSubmatch(l)
				if m == nil {
					continue
				}
				items = append(items, model.Item{
					ID:         "mas:" + m[1],
					Layer:      model.LayerPackage,
					Manager:    model.ManagerMAS,
					Name:       m[2],
					Present:    true,
					ActualSpec: m[3],
					Explicit:   true,
				})
			}
		}
	}

	return items, nil
}

func lines(b []byte) []string {
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// splitNameVersion handles `--versions` output: "git 2.47.0".
func splitNameVersion(l string) (string, string) {
	parts := strings.Fields(l)
	if len(parts) == 0 {
		return l, ""
	}
	if len(parts) == 1 {
		return parts[0], ""
	}
	return parts[0], strings.Join(parts[1:], " ")
}
