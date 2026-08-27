// Command jubako inspects a Mac's declared configuration against its actual
// state, across Homebrew, chezmoi and mise.
//
// v0.2 covers the package, dotfile and runtime layers, and is strictly
// read only.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/y16ra/jubako/internal/collect/brewlayer"
	"github.com/y16ra/jubako/internal/collect/chezmoilayer"
	"github.com/y16ra/jubako/internal/collect/miselayer"
	"github.com/y16ra/jubako/internal/model"
	"github.com/y16ra/jubako/internal/reconcile"
	"github.com/y16ra/jubako/internal/render"
)

var version = "dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "jubako:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `jubako - see every layer of your Mac at once

usage:
  jubako status [flags]   reconcile declarations against reality
  jubako export [flags]   write a snapshot as JSON
  jubako version

flags:
  --brewfile PATH   override Brewfile location
  --all             include items in the ok state
  --hints           print the command that would fix each item
  --json            machine readable output
`)
}

func run(args []string) error {
	if len(args) == 0 {
		usage()
		return fmt.Errorf("no command given")
	}

	fs := flag.NewFlagSet("jubako", flag.ExitOnError)
	brewfile := fs.String("brewfile", "", "path to Brewfile")
	all := fs.Bool("all", false, "include ok items")
	hints := fs.Bool("hints", false, "print remediation commands")
	asJSON := fs.Bool("json", false, "JSON output")

	cmd := args[0]
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}

	switch cmd {
	case "version":
		fmt.Println("jubako", version)
		return nil
	case "status", "export":
	default:
		usage()
		return fmt.Errorf("unknown command %q", cmd)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	items, err := collectAll(ctx, *brewfile)
	if err != nil {
		return err
	}

	if cmd == "export" || *asJSON {
		host, _ := os.Hostname()
		snap := model.Snapshot{
			TakenAt: time.Now().Format(time.RFC3339),
			Host:    host,
			Items:   items,
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(snap)
	}

	shown := items
	if !*all {
		shown = reconcile.Actionable(items)
	}

	render.Summary(os.Stdout, items)
	fmt.Println()
	if len(shown) == 0 {
		fmt.Println("nothing to do.")
		return nil
	}
	render.Table(os.Stdout, shown)
	if *hints {
		fmt.Println()
		render.Hints(os.Stdout, shown)
	}
	return nil
}

// collectAll runs every layer and hands both sides to the reconciler.
// Layers whose tool is not installed contribute nothing rather than
// failing the run.
func collectAll(ctx context.Context, brewfile string) ([]model.Item, error) {
	var declared, present []model.Item

	// Package layer.
	brewfileC := &brewlayer.BrewfileCollector{Path: brewfile}
	brewDeclared, err := brewfileC.Collect(ctx)
	if err != nil {
		return nil, err
	}
	declared = append(declared, brewDeclared...)

	installedC := &brewlayer.InstalledCollector{}
	brewPresent, err := installedC.Collect(ctx)
	if err != nil {
		return nil, err
	}

	strayC := &brewlayer.StrayAppCollector{Known: brewPresent}
	stray, err := strayC.Collect(ctx)
	if err != nil {
		return nil, err
	}
	present = append(present, brewPresent...)
	present = append(present, stray...)

	// Dotfile layer. The status side needs the managed set, because a
	// clean target produces no status line and an unmanaged one is out of
	// scope entirely.
	managedC := &chezmoilayer.ManagedCollector{}
	managed, err := managedC.Collect(ctx)
	if err != nil {
		return nil, err
	}
	declared = append(declared, managed...)

	stateC := &chezmoilayer.StateCollector{Managed: managed}
	dotfiles, err := stateC.Collect(ctx)
	if err != nil {
		return nil, err
	}
	present = append(present, dotfiles...)

	// Runtime layer.
	miseDeclaredC := &miselayer.DeclaredCollector{}
	miseDeclared, err := miseDeclaredC.Collect(ctx)
	if err != nil {
		return nil, err
	}
	declared = append(declared, miseDeclared...)

	miseInstalledC := &miselayer.InstalledCollector{}
	misePresent, err := miseInstalledC.Collect(ctx)
	if err != nil {
		return nil, err
	}
	present = append(present, misePresent...)

	return reconcile.Reconcile(declared, present), nil
}
