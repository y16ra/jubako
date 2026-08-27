// Package reconcile joins the declared side against the present side and
// assigns each item one of the five states. It is deliberately layer
// agnostic: chezmoi and mise plug in here unchanged.
package reconcile

import (
	"sort"

	"github.com/y16ra/jubako/internal/model"
)

// Reconcile merges two item sets keyed on ID.
//
// Items appearing only in declared become StateMissing, items appearing
// only in present become StateUntracked, and items in both are compared on
// their specs. An empty DeclaredSpec means "any version", which is the
// common case for a Brewfile line and must not be reported as drift.
func Reconcile(declared, present []model.Item) []model.Item {
	byID := make(map[string]model.Item, len(declared)+len(present))
	order := make([]string, 0, len(declared)+len(present))

	for _, d := range declared {
		if _, seen := byID[d.ID]; !seen {
			order = append(order, d.ID)
		}
		byID[d.ID] = d
	}

	for _, p := range present {
		if existing, ok := byID[p.ID]; ok {
			existing.Present = true
			existing.ActualSpec = p.ActualSpec
			existing.Path = p.Path
			// The declared side already told us it was explicit; the
			// present side is only authoritative when nothing declared it.
			byID[p.ID] = existing
			continue
		}
		order = append(order, p.ID)
		byID[p.ID] = p
	}

	out := make([]model.Item, 0, len(order))
	for _, id := range order {
		it := byID[id]
		it.State = classify(it)
		out = append(out, it)
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Layer != out[j].Layer {
			return out[i].Layer < out[j].Layer
		}
		if out[i].Manager != out[j].Manager {
			return out[i].Manager < out[j].Manager
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func classify(it model.Item) model.State {
	switch {
	case it.Declared && !it.Present:
		return model.StateMissing
	case !it.Declared && it.Present:
		return model.StateUntracked
	case it.Declared && it.Present:
		if it.DeclaredSpec != "" && it.ActualSpec != "" && it.DeclaredSpec != it.ActualSpec {
			return model.StateDrift
		}
		return model.StateOK
	}
	return model.StateUnknown
}

// Counts summarizes a reconciled set for the overview screen.
func Counts(items []model.Item) map[model.State]int {
	m := map[model.State]int{}
	for _, it := range items {
		m[it.State]++
	}
	return m
}

// Actionable filters out the items that need no attention. Dependencies
// that arrived implicitly are dropped from the untracked list, which is the
// difference between a usable inbox and several hundred lines of noise.
func Actionable(items []model.Item) []model.Item {
	var out []model.Item
	for _, it := range items {
		if it.State == model.StateOK {
			continue
		}
		if it.State == model.StateUntracked && !it.Explicit {
			continue
		}
		out = append(out, it)
	}
	return out
}
