// Package render turns reconciled items into terminal output. The web UI
// in v0.2 consumes the same structs, so nothing here is load bearing.
package render

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/y16ra/jubako/internal/model"
	"github.com/y16ra/jubako/internal/reconcile"
)

var stateOrder = []model.State{
	model.StateMissing,
	model.StateDrift,
	model.StateUntracked,
	model.StateOutdated,
	model.StateOK,
}

// Summary prints the per-state counts, then the same breakdown per layer
// so it is obvious which tier a problem lives in — and which tier is
// contributing nothing because its tool is absent.
func Summary(w io.Writer, items []model.Item) {
	counts := reconcile.Counts(items)
	fmt.Fprintf(w, "%d items\n", len(items))
	for _, s := range stateOrder {
		if n := counts[s]; n > 0 {
			fmt.Fprintf(w, "  %-10s %d\n", s, n)
		}
	}

	byLayer := map[model.Layer][]model.Item{}
	for _, it := range items {
		byLayer[it.Layer] = append(byLayer[it.Layer], it)
	}

	fmt.Fprintln(w, "\nby layer")
	for _, l := range model.Layers {
		in := byLayer[l]
		fmt.Fprintf(w, "  %-9s %4d", l, len(in))
		if detail := breakdown(in); detail != "" {
			fmt.Fprintf(w, "  (%s)", detail)
		}
		fmt.Fprintln(w)
	}
}

// breakdown renders the non-zero states of one layer on a single line.
func breakdown(items []model.Item) string {
	counts := reconcile.Counts(items)
	var parts []string
	for _, s := range stateOrder {
		if n := counts[s]; n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", s, n))
		}
	}
	return strings.Join(parts, ", ")
}

// Table prints one line per item.
func Table(w io.Writer, items []model.Item) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "STATE\tMANAGER\tNAME\tDECLARED\tACTUAL")
	for _, it := range items {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n",
			it.State, it.Manager, it.Name, dash(it.DeclaredSpec), dash(it.ActualSpec))
	}
	tw.Flush()
}

// Hints prints the command that would resolve each actionable item. It only
// prints; jubako never runs these itself at this level.
func Hints(w io.Writer, items []model.Item) {
	for _, it := range items {
		switch it.State {
		case model.StateMissing:
			switch it.Manager {
			case model.ManagerBrew:
				fmt.Fprintf(w, "brew install %s\n", it.Name)
			case model.ManagerCask:
				fmt.Fprintf(w, "brew install --cask %s\n", it.Name)
			case model.ManagerTap:
				fmt.Fprintf(w, "brew tap %s\n", it.Name)
			case model.ManagerChezmoi:
				fmt.Fprintf(w, "chezmoi apply %s\n", it.Path)
			case model.ManagerMise:
				fmt.Fprintf(w, "mise install %s\n", it.Name)
			}
		case model.StateDrift:
			switch it.Manager {
			case model.ManagerChezmoi:
				// diff, not apply: which side is stale is the user's call.
				fmt.Fprintf(w, "chezmoi diff %s\n", it.Path)
			}
		case model.StateUntracked:
			switch it.Manager {
			case model.ManagerBrew, model.ManagerCask, model.ManagerTap, model.ManagerMAS:
				fmt.Fprintf(w, "brew file init  # picks up %s\n", it.Name)
			case model.ManagerApp:
				fmt.Fprintf(w, "# %s is unmanaged: %s\n", it.Name, it.Path)
			case model.ManagerMise:
				fmt.Fprintf(w, "mise use %s@%s\n", it.Name, it.ActualSpec)
			}
		}
	}
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
