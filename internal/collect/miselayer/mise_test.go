package miselayer

import (
	"testing"

	"github.com/y16ra/jubako/internal/model"
)

// Shape captured from mise 2026.8.14 (`mise ls --json` in a directory whose
// mise.toml requests node = "22" and jq = "1.7.1"). The installed/active
// booleans and the deno block are varied off that capture to cover the
// states a machine with tools actually on disk produces.
const listJSON = `{
  "deno": [
    {
      "version": "2.1.4",
      "requested_version": "",
      "install_path": "/home/u/.local/share/mise/installs/deno/2.1.4",
      "installed": true,
      "active": false
    }
  ],
  "jq": [
    {
      "version": "1.7.1",
      "requested_version": "1.7.1",
      "install_path": "/home/u/.local/share/mise/installs/jq/1.7.1",
      "source": { "type": "mise.toml", "path": "/work/mise.toml" },
      "installed": true,
      "active": true
    }
  ],
  "node": [
    {
      "version": "20.11.0",
      "requested_version": "",
      "install_path": "/home/u/.local/share/mise/installs/node/20.11.0",
      "installed": true,
      "active": false
    },
    {
      "version": "22.23.2",
      "requested_version": "22",
      "install_path": "/home/u/.local/share/mise/installs/node/22.23.2",
      "source": { "type": "mise.toml", "path": "/work/mise.toml" },
      "installed": false,
      "active": false
    }
  ]
}`

// collectBoth drives the same functions the collectors do, so a bug in
// the mapping is caught here rather than reimplemented alongside it.
func collectBoth(t *testing.T, raw string) (map[string]model.Item, map[string]model.Item) {
	t.Helper()
	tools, err := parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return byName(declaredItems(tools)), byName(presentItems(tools))
}

func byName(items []model.Item) map[string]model.Item {
	out := map[string]model.Item{}
	for _, it := range items {
		out[it.Name] = it
	}
	return out
}

func TestDeclaredAndPresentSides(t *testing.T) {
	declared, present := collectBoth(t, listJSON)

	if _, ok := declared["deno"]; ok {
		t.Error("deno is installed but nothing requests it; it is not declared")
	}
	if _, ok := present["deno"]; !ok {
		t.Error("deno is on disk and must reach the untracked side")
	}

	// node is requested but the resolved version is not installed. Another
	// version being present must not make it look satisfied.
	if _, ok := declared["node"]; !ok {
		t.Error("node is requested by mise.toml")
	}
	if _, ok := present["node"]; ok {
		t.Error("the requested node version is not installed, so node is missing")
	}

	if _, ok := present["jq"]; !ok {
		t.Error("jq is requested and installed")
	}
}

// A range resolves to a concrete version; comparing the two would report
// drift on nearly every tool. Only an exact request is a pin.
func TestRangeRequestIsNotAPin(t *testing.T) {
	declared, _ := collectBoth(t, listJSON)
	if got := declared["node"].DeclaredSpec; got != "" {
		t.Errorf(`node is requested as "22" and must declare no spec, got %q`, got)
	}
	if got := declared["jq"].DeclaredSpec; got != "1.7.1" {
		t.Errorf("jq is pinned exactly, got %q", got)
	}
}

func TestInstalledPrefersTheActiveEntry(t *testing.T) {
	tools, err := parse([]byte(`{"go":[
	  {"version":"1.22.0","requested_version":"","installed":true,"active":false},
	  {"version":"1.23.4","requested_version":"","installed":true,"active":true}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	e, ok := installed(tools["go"])
	if !ok || e.Version != "1.23.4" {
		t.Errorf("should pick the active version, got %+v", e)
	}
}

func TestInstalledSkipsUninstalledEntries(t *testing.T) {
	tools, err := parse([]byte(`{"go":[{"version":"1.23.4","requested_version":"","installed":false}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := installed(tools["go"]); ok {
		t.Error("nothing is on disk")
	}
}

func TestOriginPointsAtTheConfig(t *testing.T) {
	tools, err := parse([]byte(listJSON))
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range declaredItems(tools) {
		if it.Layer != model.LayerRuntime || it.Manager != model.ManagerMise {
			t.Errorf("wrong layer/manager: %+v", it)
		}
		if it.Origin == nil || it.Origin.File != "/work/mise.toml" {
			t.Errorf("%s should point at its config, got %+v", it.Name, it.Origin)
		}
	}
}
