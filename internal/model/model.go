// Package model defines the unified representation that every layer of
// jubako normalizes into. Packages, dotfiles and runtimes all collapse to
// the same Item so that a single reconciler and a single UI can serve them.
package model

// Layer is one tier of the jubako — one 段 of the stacked box.
type Layer string

const (
	LayerPackage Layer = "package"
	LayerDotfile Layer = "dotfile"
	LayerRuntime Layer = "runtime"
)

// Layers is every tier, in the order the summary presents them. Consumers
// iterate this rather than hard-coding a list, so a new tier shows up
// everywhere at once.
var Layers = []Layer{LayerPackage, LayerDotfile, LayerRuntime}

// Manager is the concrete tool that owns an item.
type Manager string

const (
	ManagerTap     Manager = "tap"
	ManagerBrew    Manager = "brew"
	ManagerCask    Manager = "cask"
	ManagerMAS     Manager = "mas"
	ManagerApp     Manager = "app"
	ManagerChezmoi Manager = "chezmoi"
	ManagerMise    Manager = "mise"
)

// State is the result of reconciling a declaration against reality.
type State string

const (
	// StateUnknown means the reconciler has not run yet.
	StateUnknown State = ""
	// StateOK means declared, present, and matching.
	StateOK State = "ok"
	// StateDrift means declared and present, but the specs disagree.
	StateDrift State = "drift"
	// StateMissing means declared but not installed.
	StateMissing State = "missing"
	// StateUntracked means installed but absent from any declaration.
	StateUntracked State = "untracked"
	// StateOutdated means declared, present and matching, but a newer
	// version exists upstream.
	StateOutdated State = "outdated"
)

// Origin points back at the line of the manifest that declared an item, so
// the UI can offer a jump-to-source affordance.
type Origin struct {
	File string `json:"file"`
	Line int    `json:"line,omitempty"`
}

// Item is a single managed thing, in any layer.
//
// The ID must be stable and globally unique across collectors, because the
// reconciler joins declarations to reality on it. Convention:
//
//	brew:formula:git
//	brew:cask:visual-studio-code
//	chezmoi:~/.zshrc
//	mise:node
type Item struct {
	ID      string  `json:"id"`
	Layer   Layer   `json:"layer"`
	Manager Manager `json:"manager"`
	Name    string  `json:"name"`

	// Declared side.
	Declared     bool    `json:"declared"`
	DeclaredSpec string  `json:"declared_spec,omitempty"`
	Origin       *Origin `json:"origin,omitempty"`

	// Actual side.
	Present    bool   `json:"present"`
	ActualSpec string `json:"actual_spec,omitempty"`

	// Explicit distinguishes things the user asked for from things that
	// arrived as a dependency. Without this the untracked list is noise.
	Explicit bool `json:"explicit"`

	// Path is the on-disk location, when one is meaningful.
	Path string `json:"path,omitempty"`

	State State `json:"state"`
}

// Snapshot is one complete read of the machine at a point in time.
type Snapshot struct {
	TakenAt string `json:"taken_at"`
	Host    string `json:"host"`
	Items   []Item `json:"items"`
}
