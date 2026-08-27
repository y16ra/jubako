package brewlayer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/y16ra/jubako/internal/model"
)

// writeBrewfile drops a manifest into a fresh directory and returns its path.
func writeBrewfile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "Brewfile")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func collectIDs(t *testing.T, path string) map[string]model.Item {
	t.Helper()
	c := &BrewfileCollector{Path: path}
	items, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]model.Item{}
	for _, it := range items {
		byID[it.ID] = it
	}
	return byID
}

func TestBrewfileCollectorDialects(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{
			name: "homebrew bundle dsl",
			body: `# managed by homebrew-file
tap "homebrew/cask"
tap "rcmdnk/file"
brew "git"
brew 'jq'
cask "visual-studio-code"
mas "Xcode", id: 497799835
# brew "commented-out"
`,
		},
		{
			name: "homebrew-file native",
			body: `
# tap repositories and their packages

tap homebrew/cask
tap rcmdnk/file
brew git
brew jq

cask visual-studio-code
appstore 497799835 Xcode (26.6)
# brew commented-out
`,
		},
	}

	want := []string{
		"brew:tap:rcmdnk/file",
		"brew:formula:git",
		"brew:formula:jq",
		"brew:cask:visual-studio-code",
		"mas:497799835",
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			byID := collectIDs(t, writeBrewfile(t, tc.body))
			if len(byID) != len(want) {
				t.Fatalf("expected %d entries, got %d: %+v", len(want), len(byID), byID)
			}
			for _, id := range want {
				if _, ok := byID[id]; !ok {
					t.Errorf("missing %q", id)
				}
			}
			if xcode := byID["mas:497799835"]; xcode.Name != "Xcode" {
				t.Errorf("mas name should be %q, got %q", "Xcode", xcode.Name)
			}
		})
	}
}

// homebrew/core and homebrew/cask are built into Homebrew and never appear
// in `brew tap`, so declaring them would report a permanent phantom missing.
func TestImplicitTapsAreNotDeclared(t *testing.T) {
	byID := collectIDs(t, writeBrewfile(t, "tap homebrew/core\ntap homebrew/cask\n"))
	if len(byID) != 0 {
		t.Fatalf("implicit taps should be skipped, got %+v", byID)
	}
}

// The version in an `appstore` line is what was installed when the manifest
// was dumped, not a pin. Recording it would drift on the next app update.
func TestAppstoreVersionIsNotAPin(t *testing.T) {
	byID := collectIDs(t, writeBrewfile(t, "appstore 497799835 Whisper Transcription (13.23.1)\n"))
	it := byID["mas:497799835"]
	if it.Name != "Whisper Transcription" {
		t.Errorf("name should keep its spaces, got %q", it.Name)
	}
	if it.DeclaredSpec != "" {
		t.Errorf("appstore version must not become a pin, got %q", it.DeclaredSpec)
	}
}

func TestOriginCarriesSourceLine(t *testing.T) {
	path := writeBrewfile(t, "tap rcmdnk/file\nbrew git\n")
	byID := collectIDs(t, path)
	git := byID["brew:formula:git"]
	if git.Origin == nil || git.Origin.File != path || git.Origin.Line != 2 {
		t.Errorf("git should carry its source line, got %+v", git.Origin)
	}
}

// `brew file set_repo` leaves a Brewfile holding nothing but a git URL; the
// real manifest is in a clone beside it.
func TestResolvePointerFollowsClone(t *testing.T) {
	dir := t.TempDir()
	pointer := filepath.Join(dir, "Brewfile")
	if err := os.WriteFile(pointer, []byte("git https://github.com/example/Brewfile.git\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(dir, "example_Brewfile")
	if err := os.MkdirAll(clone, 0o755); err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(clone, "Brewfile")
	if err := os.WriteFile(real, []byte("brew git\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := resolvePointer(pointer)
	if err != nil {
		t.Fatal(err)
	}
	if got != real {
		t.Fatalf("got %q, want %q", got, real)
	}

	byID := collectIDs(t, pointer)
	if _, ok := byID["brew:formula:git"]; !ok {
		t.Errorf("collector should read through the pointer, got %+v", byID)
	}
}

func TestResolvePointerLeavesOrdinaryFilesAlone(t *testing.T) {
	path := writeBrewfile(t, "brew git\n")
	got, err := resolvePointer(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != path {
		t.Fatalf("got %q, want %q", got, path)
	}
}

func TestFold(t *testing.T) {
	if fold("Visual Studio Code") != fold("visual-studio-code") {
		t.Error("display name and cask token should fold to the same key")
	}
}
