# jubako

See every layer of your Mac's configuration at once.

`jubako` (重箱, a stacked lacquer box) reconciles what your machine *says* it
should have against what it *actually* has, across three tools that each
solve one tier of the problem:

| Layer | Declared by | Actual state |
|---|---|---|
| Packages | [homebrew-file](https://github.com/rcmdnk/homebrew-file) `Brewfile` | `brew`, `mas`, `/Applications` |
| Dotfiles | [chezmoi](https://www.chezmoi.io/) source | `$HOME` |
| Runtimes | [mise](https://mise.jdx.dev/) `mise.toml` | installed toolchains |

Each tool answers its own question well. None of them answers the question
you actually have at 11pm on a new laptop: *what is out of sync, anywhere?*

## What it finds

- Apps installed by dragging a DMG, which will silently not exist on your
  next machine
- Formulae you installed and forgot to write back to the Brewfile
- Dotfiles you edited in place instead of through `chezmoi edit`
- The same runtime installed by both Homebrew and mise, where only one of
  them is winning on `PATH`

## Install

```sh
brew install y16ra/tap/jubako   # once a tap exists
# or
go install github.com/y16ra/jubako/cmd/jubako@latest
```

## Usage

```sh
jubako status            # everything that needs attention
jubako status --all      # including items that are fine
jubako status --hints    # print the command that would fix each item
jubako export            # JSON snapshot, for diffing across machines
```

```
$ jubako status
42 items
  missing    3
  drift      1
  untracked  4
  ok         34

by layer
  package     36  (missing 2, untracked 4, ok 30)
  dotfile      4  (drift 1, ok 3)
  runtime      2  (missing 1, ok 1)

STATE      MANAGER  NAME           DECLARED  ACTUAL
missing    brew     jq             -         -
untracked  cask     raycast        -         1.83.2
untracked  app      Some Tool      -         -
drift      chezmoi  ~/.gitconfig   managed   modified
missing    mise     node           -         -
```

A layer whose tool is not installed — or, for chezmoi, not yet initialized —
contributes nothing and reports zero rather than failing the run.

## Design

Every layer normalizes into one `model.Item`, and the reconciler assigns one
of five states from the cross product of *declared* and *present*:

| declared | present | state |
|---|---|---|
| yes | yes, matching | `ok` |
| yes | yes, differing | `drift` |
| yes | no | `missing` |
| no | yes | `untracked` |
| yes | yes, but stale | `outdated` |

Because that vocabulary is shared, adding a layer means writing a collector
and nothing else. `internal/reconcile` and the UI never learn what chezmoi is.

### Read only by design

v0.1 executes nothing that mutates the machine. Every external call goes
through `collect.Run`, which is the single place a future audit log or
`--dry-run` hooks into. `--hints` prints remediation commands for you to run
yourself; it does not run them.

The eventual write support is staged deliberately:

- **L0** read only (today)
- **L1** generate commands, copy to clipboard
- **L2** `--apply`, one confirmation per operation, full log

Putting `brew file clean` behind a UI button is not on the roadmap.

### No runtime dependencies

`jubako` is a single static binary with no third-party modules. This is not
minimalism for its own sake: a tool that inspects your runtime manager must
not stop working on the day you break your runtime manager.

## Roadmap

- [x] v0.1 — package layer, CLI only
- [x] v0.2a — chezmoi and mise collectors
- [ ] v0.2b — embedded web UI (`jubako serve`)
- [ ] v0.3 — SQLite snapshot store, timeline of changes
- [ ] v0.4 — cross-layer conflict detection, `PATH` resolution order

## Known limitations

Cask-to-bundle matching in `StrayAppCollector` folds names heuristically, so
casks whose token differs sharply from their display name may show up as
untracked. Proper resolution needs artifact parsing from
`brew info --json=v2 --installed`.

Untracked dotfiles are out of scope by design. Every `$HOME` entry chezmoi
does not manage would be reported, which is thousands of items, so the
dotfile layer only reports drift on what chezmoi already owns.

`mise` resolves its config hierarchy relative to the working directory, so
the runtime layer reflects wherever you ran `jubako` from — the same
property `mise ls` has.

`StateOutdated` is defined but nothing emits it yet. `mise outdated --json`
is the intended source.

## License

MIT
