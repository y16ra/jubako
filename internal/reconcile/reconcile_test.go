package reconcile

import (
	"testing"

	"github.com/y16ra/jubako/internal/model"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		name string
		item model.Item
		want model.State
	}{
		{
			name: "declared but not installed",
			item: model.Item{Declared: true},
			want: model.StateMissing,
		},
		{
			name: "installed but not declared",
			item: model.Item{Present: true},
			want: model.StateUntracked,
		},
		{
			name: "declared with no version pin is never drift",
			item: model.Item{Declared: true, Present: true, ActualSpec: "2.47.0"},
			want: model.StateOK,
		},
		{
			name: "pinned version disagrees",
			item: model.Item{Declared: true, Present: true, DeclaredSpec: "1.0", ActualSpec: "2.0"},
			want: model.StateDrift,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := classify(tc.item); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestReconcileJoinsOnID(t *testing.T) {
	declared := []model.Item{
		{ID: "brew:formula:git", Name: "git", Declared: true},
		{ID: "brew:formula:jq", Name: "jq", Declared: true},
	}
	present := []model.Item{
		{ID: "brew:formula:git", Name: "git", Present: true, ActualSpec: "2.47.0"},
		{ID: "brew:cask:raycast", Name: "raycast", Present: true, Explicit: true},
	}

	got := Reconcile(declared, present)
	if len(got) != 3 {
		t.Fatalf("expected 3 merged items, got %d", len(got))
	}

	states := map[string]model.State{}
	for _, it := range got {
		states[it.ID] = it.State
	}
	if states["brew:formula:git"] != model.StateOK {
		t.Errorf("git should be ok, got %q", states["brew:formula:git"])
	}
	if states["brew:formula:jq"] != model.StateMissing {
		t.Errorf("jq should be missing, got %q", states["brew:formula:jq"])
	}
	if states["brew:cask:raycast"] != model.StateUntracked {
		t.Errorf("raycast should be untracked, got %q", states["brew:cask:raycast"])
	}
}

func TestActionableDropsImplicitDependencies(t *testing.T) {
	items := []model.Item{
		{ID: "a", State: model.StateUntracked, Explicit: false},
		{ID: "b", State: model.StateUntracked, Explicit: true},
		{ID: "c", State: model.StateOK},
	}
	got := Actionable(items)
	if len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("expected only the explicit untracked item, got %+v", got)
	}
}
