package chezmoilayer

import (
	"sort"
	"testing"

	"github.com/y16ra/jubako/internal/model"
)

// Captured from chezmoi v2.72.0 against a source directory holding a clean
// file, an edited file, an absent file and a nested one:
//
//	chezmoi managed --include=files,symlinks --path-style=all --format=json
const managedJSON = `{
  ".config/nvim/init.vim": {
    "absolute": "/home/u/.config/nvim/init.vim",
    "sourceAbsolute": "/home/u/.local/share/chezmoi/dot_config/nvim/init.vim",
    "sourceRelative": "dot_config/nvim/init.vim"
  },
  ".gitconfig": {
    "absolute": "/home/u/.gitconfig",
    "sourceAbsolute": "/home/u/.local/share/chezmoi/dot_gitconfig",
    "sourceRelative": "dot_gitconfig"
  },
  ".vimrc": {
    "absolute": "/home/u/.vimrc",
    "sourceAbsolute": "/home/u/.local/share/chezmoi/dot_vimrc",
    "sourceRelative": "dot_vimrc"
  },
  ".zshrc": {
    "absolute": "/home/u/.zshrc",
    "sourceAbsolute": "/home/u/.local/share/chezmoi/dot_zshrc",
    "sourceRelative": "dot_zshrc"
  }
}`

// chezmoi status --include=files,symlinks --path-style=absolute
// .zshrc is clean and so produces no line at all.
const statusOut = ` M /home/u/.gitconfig
 A /home/u/.vimrc
 A /home/u/.config/nvim/init.vim
`

func TestParseManagedJSON(t *testing.T) {
	items, err := parseManagedJSON([]byte(managedJSON))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 4 {
		t.Fatalf("expected 4 managed targets, got %d", len(items))
	}

	byID := map[string]model.Item{}
	for _, it := range items {
		byID[it.ID] = it
	}
	git, ok := byID["chezmoi:/home/u/.gitconfig"]
	if !ok {
		t.Fatalf("id should be chezmoi:<absolute target>, got %v", keys(byID))
	}
	if git.Layer != model.LayerDotfile || git.Manager != model.ManagerChezmoi {
		t.Errorf("wrong layer/manager: %+v", git)
	}
	if !git.Declared || git.DeclaredSpec != specManaged {
		t.Errorf("managed targets are declared: %+v", git)
	}
	if git.Origin == nil || git.Origin.File != "/home/u/.local/share/chezmoi/dot_gitconfig" {
		t.Errorf("origin should point at the source file, got %+v", git.Origin)
	}
}

func TestParseManagedPathsFallback(t *testing.T) {
	items := parseManagedPaths([]byte("/home/u/.zshrc\n/home/u/.gitconfig\n\n"))
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
	if items[0].ID != "chezmoi:/home/u/.zshrc" {
		t.Errorf("got %q", items[0].ID)
	}
	if items[0].Origin != nil {
		t.Errorf("the plain path listing carries no source location")
	}
}

func TestParseStatusReadsTheDestinationColumn(t *testing.T) {
	got := parseStatus([]byte(statusOut))
	want := map[string]byte{
		"/home/u/.gitconfig":            'M',
		"/home/u/.vimrc":                'A',
		"/home/u/.config/nvim/init.vim": 'A',
	}
	if len(got) != len(want) {
		t.Fatalf("got %d entries, want %d: %v", len(got), len(want), got)
	}
	for p, c := range want {
		if got[p] != c {
			t.Errorf("%s: got %q, want %q", p, got[p], c)
		}
	}
}

// A source-only change must not be mistaken for a modified target.
// Splitting on whitespace would read the first column as the second.
func TestParseStatusIgnoresTheSourceColumn(t *testing.T) {
	got := parseStatus([]byte("M  /home/u/.zshrc\nMM /home/u/.vimrc\n"))
	if got["/home/u/.zshrc"] != ' ' {
		t.Errorf("destination is clean, got %q", got["/home/u/.zshrc"])
	}
	if got["/home/u/.vimrc"] != 'M' {
		t.Errorf("destination is modified, got %q", got["/home/u/.vimrc"])
	}
}

func TestPresentReflectsStatus(t *testing.T) {
	managed, err := parseManagedJSON([]byte(managedJSON))
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(managed, func(i, j int) bool { return managed[i].ID < managed[j].ID })

	items := present(managed, parseStatus([]byte(statusOut)))
	specs := map[string]string{}
	for _, it := range items {
		specs[it.ID] = it.ActualSpec
		if !it.Present {
			t.Errorf("%s should be present", it.ID)
		}
	}

	// Targets chezmoi would create are absent from the present side, which
	// is what makes the reconciler call them missing.
	for _, absent := range []string{"chezmoi:/home/u/.vimrc", "chezmoi:/home/u/.config/nvim/init.vim"} {
		if _, ok := specs[absent]; ok {
			t.Errorf("%s is not on disk and must not be present", absent)
		}
	}
	if specs["chezmoi:/home/u/.zshrc"] != specManaged {
		t.Errorf("clean target should match its declaration, got %q", specs["chezmoi:/home/u/.zshrc"])
	}
	if specs["chezmoi:/home/u/.gitconfig"] != specModified {
		t.Errorf("edited target should differ from its declaration, got %q", specs["chezmoi:/home/u/.gitconfig"])
	}
}

// A status line for something outside the managed set is dropped: untracked
// dotfiles are out of scope and would otherwise flood the inbox.
func TestPresentIgnoresUnmanagedPaths(t *testing.T) {
	managed := []model.Item{declared("/home/u/.zshrc")}
	items := present(managed, parseStatus([]byte(" M /home/u/.bashrc\n")))
	if len(items) != 1 || items[0].ID != "chezmoi:/home/u/.zshrc" {
		t.Fatalf("unmanaged paths must not leak in, got %+v", items)
	}
}

// Name is shortened for the terminal and so depends on $HOME, while ID and
// Path stay absolute. Pin both halves of that.
func TestDisplayIsPresentationOnly(t *testing.T) {
	cases := []struct {
		target, home, want string
	}{
		{"/Users/u/.zshrc", "/Users/u", "~/.zshrc"},
		{"/home/u/.config/nvim/init.vim", "/home/u", "~/.config/nvim/init.vim"},
		{"/etc/hosts", "/Users/u", "/etc/hosts"},
		{"/Users/uu/.zshrc", "/Users/u", "/Users/uu/.zshrc"},
		{"/Users/u/.zshrc", "", "/Users/u/.zshrc"},
	}
	for _, tc := range cases {
		if got := display(tc.target, tc.home); got != tc.want {
			t.Errorf("display(%q, %q) = %q, want %q", tc.target, tc.home, got, tc.want)
		}
	}

	it := declared("/home/u/.zshrc")
	if it.ID != "chezmoi:/home/u/.zshrc" || it.Path != "/home/u/.zshrc" {
		t.Errorf("id and path must stay absolute: %+v", it)
	}
}

func keys(m map[string]model.Item) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
