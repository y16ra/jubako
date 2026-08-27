package brewlayer

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/y16ra/jubako/internal/model"
)

// homebrew-file writes two different dialects depending on how it was
// configured, and a Brewfile in the wild may mix them. Both are parsed.
//
// The Homebrew Bundle DSL, quoted:
//
//	tap "homebrew/cask"
//	brew "git"
//	cask "visual-studio-code"
//	mas "Xcode", id: 497799835
//
// homebrew-file's own native dialect, unquoted, which is what `brew file
// init` produces by default:
//
//	tap homebrew/core
//	brew git
//	cask visual-studio-code
//	appstore 497799835 Xcode (26.6)
var (
	dslRe      = regexp.MustCompile(`^\s*(tap|brew|cask|mas)\s+['"]([^'"]+)['"](.*)$`)
	nativeRe   = regexp.MustCompile(`^\s*(tap|brew|cask)\s+([^\s'"]+)\s*(.*)$`)
	appstoreRe = regexp.MustCompile(`^\s*appstore\s+(\d+)\s+(.+?)\s*(?:\(([^()]*)\))?\s*$`)
	// masIDRe pulls the numeric id off a DSL mas line.
	masIDRe = regexp.MustCompile(`id:\s*(\d+)`)
	// pointerRe matches the `git <url>` line homebrew-file writes into the
	// Brewfile when the real manifest lives in a repository.
	pointerRe = regexp.MustCompile(`^\s*git\s+\S`)
)

// implicitTaps are built into Homebrew since 4.0 and never appear in
// `brew tap` output, but homebrew-file still writes them as section
// headers. Declaring them would report two permanent phantom missing taps.
var implicitTaps = map[string]bool{
	"homebrew/core": true,
	"homebrew/cask": true,
}

// BrewfileCollector reads the Brewfile that homebrew-file maintains.
type BrewfileCollector struct {
	// Path may be empty, in which case FindBrewfile is used.
	Path string
}

func (c *BrewfileCollector) Name() string { return "brewfile" }

// FindBrewfile resolves the Brewfile the same way homebrew-file does:
// $HOMEBREW_BREWFILE wins, then the conventional locations.
func FindBrewfile() (string, error) {
	if p := os.Getenv("HOMEBREW_BREWFILE"); p != "" {
		return p, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	candidates := []string{
		filepath.Join(home, ".brewfile", "Brewfile"),
		filepath.Join(home, ".config", "brewfile", "Brewfile"),
		filepath.Join(home, "Brewfile"),
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("no Brewfile found; set HOMEBREW_BREWFILE or pass --brewfile")
}

// resolvePointer follows homebrew-file's repository indirection. When the
// Brewfile's only content is a `git <url>` line, the real manifest is in a
// clone beside it. The clone's directory name is derived from the URL by
// homebrew-file, but that scheme is not a contract, so glob for it instead
// of reconstructing it.
func resolvePointer(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	pointer := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		pointer = pointerRe.MatchString(l)
		break
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	if !pointer {
		return path, nil
	}

	matches, err := filepath.Glob(filepath.Join(filepath.Dir(path), "*", "Brewfile"))
	if err != nil {
		return "", err
	}
	if len(matches) == 0 {
		return "", fmt.Errorf("%s points at a git repository, but no clone was found beside it; run `brew file pull`", path)
	}
	return matches[0], nil
}

func (c *BrewfileCollector) Collect(ctx context.Context) ([]model.Item, error) {
	path := c.Path
	if path == "" {
		var err error
		if path, err = FindBrewfile(); err != nil {
			return nil, err
		}
	}
	path, err := resolvePointer(path)
	if err != nil {
		return nil, err
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var items []model.Item
	sc := bufio.NewScanner(f)
	line := 0
	for sc.Scan() {
		line++
		text := sc.Text()
		if i := strings.Index(text, "#"); i >= 0 {
			text = text[:i]
		}
		it, ok := parseEntry(text)
		if !ok {
			continue
		}
		it.Layer = model.LayerPackage
		it.Declared = true
		it.Explicit = true
		it.Origin = &model.Origin{File: path, Line: line}
		items = append(items, it)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

// parseEntry turns one manifest line into an Item carrying only the fields
// the line itself determines. It reports false for blanks, comments and
// anything it does not recognise.
func parseEntry(text string) (model.Item, bool) {
	if m := appstoreRe.FindStringSubmatch(text); m != nil {
		// m[3] is the version installed when the manifest was dumped, not a
		// pin. Recording it as DeclaredSpec would make every App Store app
		// drift the moment it updates. See invariant 4.
		return model.Item{
			ID:      "mas:" + m[1],
			Manager: model.ManagerMAS,
			Name:    strings.TrimSpace(m[2]),
		}, true
	}

	var kind, name, rest string
	switch {
	case dslRe.MatchString(text):
		m := dslRe.FindStringSubmatch(text)
		kind, name, rest = m[1], m[2], m[3]
	case nativeRe.MatchString(text):
		m := nativeRe.FindStringSubmatch(text)
		kind, name, rest = m[1], m[2], m[3]
	default:
		return model.Item{}, false
	}

	it := model.Item{Name: name}
	switch kind {
	case "tap":
		if implicitTaps[name] {
			return model.Item{}, false
		}
		it.Manager, it.ID = model.ManagerTap, "brew:tap:"+name
	case "brew":
		it.Manager, it.ID = model.ManagerBrew, "brew:formula:"+name
	case "cask":
		it.Manager, it.ID = model.ManagerCask, "brew:cask:"+name
	case "mas":
		it.Manager = model.ManagerMAS
		if m := masIDRe.FindStringSubmatch(rest); m != nil {
			it.ID = "mas:" + m[1]
		} else {
			// Without an id we cannot join against `mas list`, so key on
			// the name and accept the weaker match.
			it.ID = "mas:name:" + name
		}
	}
	return it, true
}
