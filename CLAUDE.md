# CLAUDE.md

## What this is

`jubako` reconciles a Mac's *declared* configuration against its *actual*
state, across three tools that each own one tier:

| Layer | Declared by | Actual state |
|---|---|---|
| package | homebrew-file `Brewfile` | `brew`, `mas`, `/Applications` |
| dotfile | chezmoi source dir | `$HOME` |
| runtime | mise `mise.toml` | installed toolchains |

All three layers are implemented, CLI only, strictly read only.

## Commands

```sh
make build      # -> ./jubako
make test       # go test ./...
make vet        # go vet ./...
make fmt        # gofmt -l -w .

./jubako status --hints
./jubako export | jq .
```

Always run `make vet test` before declaring a change done. CI runs on
`macos-latest` because most collectors shell out to macOS-only binaries.

## Architecture

```
cmd/jubako/main.go          flag parsing, collectAll(), output selection
internal/model/             Item, Layer, Manager, State, Snapshot
internal/collect/           Collector interface + Run() + Available()
internal/collect/brewlayer/ Brewfile parser, brew/mas reader, stray .app scan
internal/collect/chezmoilayer/ chezmoi managed + status
internal/collect/miselayer/ mise ls --json
internal/reconcile/         join on ID, assign State, Actionable() filter
internal/render/            tabwriter output, remediation hints
```

Data flows one direction: collectors emit `[]model.Item` -> `reconcile` joins
and classifies -> `render` displays. Collectors never see each other's output
except where explicitly wired (`StrayAppCollector.Known`).

### Brewfile dialects

`homebrew-file` writes two dialects and a manifest may mix them, so
`brewlayer` parses both: the quoted Homebrew Bundle DSL (`brew "git"`,
`mas "Xcode", id: N`) and homebrew-file's own unquoted native form
(`brew git`, `appstore 497799835 Xcode (26.6)`). Two consequences that are
easy to get wrong:

- The version in an `appstore` line is what was installed at dump time, not
  a pin. It must not become `DeclaredSpec` — see invariant 4.
- `tap homebrew/core` and `tap homebrew/cask` are section headers.
  Homebrew 4 built them in and no longer lists them in `brew tap`, so
  declaring them yields two permanent phantom `missing` taps.

`brew file set_repo` leaves a Brewfile containing only a `git <url>` line;
the real manifest lives in a clone beside it. `resolvePointer` globs
`<dir>/*/Brewfile` rather than reconstructing the clone's directory name,
which homebrew-file derives from the URL and does not guarantee.

## Invariants

These are load bearing. Changing any of them needs a deliberate decision, not
a drive-by edit.

**1. Read only.** Nothing under `internal/collect/` may mutate the machine.
Every external process goes through `collect.Run`, which exists so that a
future audit log or `--dry-run` has exactly one hook point. `--hints` prints
commands; it does not run them.

**2. No third-party modules.** `go.mod` has no `require` block and should stay
that way. A tool that inspects your runtime manager must not break on the day
you break your runtime manager. No cobra, no viper, no lipgloss. If you need
CLI subcommands, extend the `flag` handling in `main.go`.

**3. Item IDs are the join key.** They must be stable and globally unique:

```
brew:formula:<name>    brew:cask:<token>    brew:tap:<user/repo>
mas:<numeric-id>       app:<folded-name>
chezmoi:<absolute-target-path>
mise:<tool-name>
```

Two collectors describing the same thing must produce the same ID, or the
reconciler will emit a phantom `missing` + `untracked` pair.

**4. Empty `DeclaredSpec` is never drift.** `brew "git"` pins no version, so
comparing it against the installed version is a false positive. Only classify
`StateDrift` when both specs are non-empty and differ. There is a test for
this; do not "fix" it.

**5. Implicit dependencies never reach the inbox.** `Actionable()` drops
untracked items with `Explicit == false`. Without this, `brew list --formula`
floods the output with several hundred transitive dependencies and the tool
becomes useless. `brew leaves --installed-on-request` is what populates
`Explicit`.

**6. Adding a layer means adding a collector and nothing else.**
`internal/reconcile` and `internal/render` must not learn what chezmoi or mise
are. If a change requires special-casing a manager in the reconciler, the
model is wrong — fix the model instead.

## Style

- Comments explain *why*, not *what*. The reconciler's comments about
  dependency noise and unpinned versions are the model to follow.
- Collectors degrade gracefully: if a binary is absent, `collect.Available`
  returns false and that collector contributes nothing. A missing `mas` must
  not fail the run.
- Errors wrap with `%w` and include the command that failed.
- Table-driven tests, `t.TempDir()` for fixtures, no network in tests.

## Layer notes

### chezmoi (`internal/collect/chezmoilayer/`)

`chezmoi managed --include=files,symlinks --path-style=all --format=json`
gives the target path *and* `sourceAbsolute` in one call, so `Origin` costs
no extra subprocesses. Never loop `chezmoi source-path` per item. Older
chezmoi lacks those flags; the collector falls back to
`managed --path-style=absolute` and loses only `Origin`.

`chezmoi status` is fixed-width, not whitespace-separated: byte 0 is the
source state, byte 1 the destination state, path from byte 3. Splitting on
`Fields` reads the source column as the destination one whenever only the
source changed, inventing drift on a clean file. There is a test for this.
Only the destination column matters — a source-side change means the user
ran `chezmoi add`.

Both commands must carry the same `--include`, and any status path with no
matching managed entry is dropped. Untracked dotfiles are out of scope:
reporting every unmanaged `$HOME` entry would be thousands of items.

**A dotfile has no version, so drift cannot travel through a version
comparison.** The collector emits synthetic specs — `managed` on the
declared side, `managed`/`modified`/`orphaned` on the present side — so that
`reconcile.classify` reaches the right state without learning what chezmoi
is. `classify` overwrites any `State` a collector pre-sets, so this is the
only route available under invariant 6.

The binary being on `PATH` is not enough: with no source directory every
command fails. `SourceDir` gates on the directory existing.

### mise (`internal/collect/miselayer/`)

`mise ls --json` answers both halves in one call: it resolves the whole
config hierarchy and reports `requested_version`, the resolved `version`,
and `installed`. Do not parse the TOML yourself — you will get the hierarchy
wrong.

**`requested_version` is usually a range** (`"22"`, `"lts"`), and `version`
is its resolution. Recording the range as `DeclaredSpec` would drift-flag
nearly every tool, so `pin()` records it only when it equals the resolution,
which is exactly invariant 4's unpinned case.

Only the entry that some config requested answers "is the declaration
satisfied". A different installed version of the same tool must not make it
look present, or a missing runtime reads as `ok`.

`mise ls` is relative to the working directory, so `jubako status` output
depends on where it was run. That is deliberate — it mirrors mise itself.

### Not yet emitted: `StateOutdated`

`mise outdated --json` is the intended source. It was left out because
capturing a fixture requires installing a toolchain.

## Not in scope yet

Do not implement these without discussion — they were deliberately deferred:

- **Any write path.** Staged as L0 read only (today) -> L1 generate commands
  -> L2 `--apply` with per-operation confirmation. `brew file clean` behind a
  UI button is not on the roadmap.
- **Cross-layer conflict detection** (v0.4). The interesting one: the same
  runtime installed by both brew and mise, resolved by `which -a`. Needs all
  three collectors landed first.
- **SQLite snapshot store** (v0.3). `model.Snapshot` already has the shape;
  `jubako export` writes it as JSON in the meantime.
- **Embedded web UI** (`jubako serve`, v0.2b). The three layers it needs now
  exist, so this is unblocked.

## Known weakness

`StrayAppCollector` matches casks to `.app` bundles by folding names to
alphanumerics, so a cask whose token differs sharply from its display name
shows up as untracked. Proper fix: parse the `artifacts` array from
`brew info --json=v2 --installed` and match on the actual app name the cask
installs.

`render.Hints` switches on `Manager`, which is the one place a manager name
leaks outside its collector — invariant 6 says it should not. Fixing it
properly means carrying remediation on the item, but the hint depends on
`State`, which is assigned after collection. Left as is rather than
reshaping the model by drive-by edit.
