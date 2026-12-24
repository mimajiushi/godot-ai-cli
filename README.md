# godot-ai-cli

**English** | [简体中文](README.zh-CN.md)

[![CI](https://github.com/mimajiushi/godot-ai-cli/actions/workflows/ci.yml/badge.svg)](https://github.com/mimajiushi/godot-ai-cli/actions/workflows/ci.yml)
[![Release](https://github.com/mimajiushi/godot-ai-cli/actions/workflows/release.yml/badge.svg)](https://github.com/mimajiushi/godot-ai-cli/actions/workflows/release.yml)
[![Go version](https://img.shields.io/github/go-mod/go-version/mimajiushi/godot-ai-cli)](go.mod)
[![License: MIT](https://img.shields.io/github/license/mimajiushi/godot-ai-cli)](LICENSE)

Drive a live [Godot](https://godotengine.org/) editor from the command line — no MCP required.

`godot-ai-cli` is a single-binary Go CLI that talks to the bundled `godot_ai` editor
plugin (forked from [hi-godot/godot-ai](https://github.com/hi-godot/godot-ai), MIT).
It installs the plugin into your project, launches the editor itself (headed or
headless), and exposes every editor operation — scenes, nodes, scripts, signals,
UI, materials, animation, particles, cameras, environments, tilemaps, tests,
screenshots and more — as plain subcommands that print JSON. Any agent that can
run a shell command can drive Godot.

- **Supported Godot:** 4.7+ (the 4.x line only — 4.5/4.6 and 5.x are refused at launch), standard or .NET (Mono) builds
- **Platforms:** Windows, macOS, Linux (amd64 & arm64)

## Install

### Download a release (recommended)

Prebuilt binaries for Windows, macOS and Linux (amd64 & arm64) are attached to
every [GitHub release](https://github.com/mimajiushi/godot-ai-cli/releases).
Download `godot-ai-cli-<ver>-<os>-<arch>.zip` for your platform, verify it
against `godot-ai-cli-<ver>-checksums.txt` (`sha256sum -c`; when you only
downloaded one zip, `grep <os>-<arch> godot-ai-cli-<ver>-checksums.txt |
sha256sum -c -`), unzip it, and put
`godot-ai-cli` (`godot-ai-cli.exe` on Windows) on your PATH — or just invoke
the unpacked binary by its full path; no installation step is required.

### Skill install scripts

The bundled agent skill (`skill/`, also attached to every release as
`godot-ai-skill.zip`) ships platform install scripts that resolve the latest
release, download and checksum-verify the right zip, and install it for you:

```bash
bash scripts/install.sh                                       # Linux / macOS / Git Bash
powershell -ExecutionPolicy Bypass -File scripts/install.ps1  # Windows
```

### Build from source

Requires Go (the toolchain version is pinned in `go.mod`):

```bash
git clone https://github.com/mimajiushi/godot-ai-cli.git
cd godot-ai-cli
go build -o godot-ai-cli ./cmd/godot-ai-cli  # godot-ai-cli.exe on Windows
```

## Quick start

```bash
# Preview what a launch would write into the project (nothing is touched)
godot-ai-cli launch --project /path/to/project --dry-run

# Install the plugin into a project, launch the editor and wait until ready
godot-ai-cli launch --project /path/to/project

# Drive the editor
godot-ai-cli status
godot-ai-cli scene create --path res://main.tscn --root-type Node2D --root-name Main
# (or open an existing scene: godot-ai-cli scene open --path res://your_scene.tscn)
godot-ai-cli scene get-hierarchy
godot-ai-cli node create --type Camera2D --name MainCamera --parent-path /Main

# Run the project's GDScript test suites
godot-ai-cli test run
```

`launch --dry-run` prints the plugin write plan (files that would be created or
overwritten, whether `project.godot` would be enabled, and how much of that is
git-tracked) without probing Godot, starting the daemon or opening an editor.
`launch --no-plugin-upgrade` turns a version mismatch into a
`PLUGIN_VERSION_MISMATCH` error instead of rewriting a version-controlled
`addons/godot_ai`, and `plugin status --project <dir>` answers the same
questions read-only at any time.

`editor eval` takes its GDScript from exactly one of `--code`, `--code-file`,
`--code-stdin` or `--code-b64`; the file/stdin/base64 channels exist because
shells mangle quotes (`"` inside `--code` is stripped by Windows PowerShell
5.1). On a live game eval, syntax errors are now precompiled in the editor
process before anything is sent to the game (upstream v4.6.2
`EvalCompileProbe` sharing the runtime `EvalScript` wrapper, so `$Node`
references like `$Player.position` work in both): bad syntax returns
`EVAL_COMPILE_ERROR` fast (~0.069s measured) with `error.data.code_echo`,
`error.data.parse_errors` (`{text, path, line}` dicts, capped at 5),
`error.data.hint` and `error.data.game_status` — without breaking or
freezing the game (`project continue` is not needed on that path). Code
that passes precompile but throws at runtime (`EVAL_RUNTIME_ERROR`) is
auto-resumed on its bound debugger session; use `project continue` for
your own breakpoints. `--syntax-only` still compile-checks in the editor
without executing and works with no game running, and `--echo-prints`
returns captured print lines in `data.prints` (`error.data.prints` on
error paths when `--echo-prints` is passed).

Git Bash note: MSYS rewrites absolute node paths such as `/Main` into Windows
paths — prefix commands that take them with `MSYS_NO_PATHCONV=1`.

Every command and subcommand supports `-h` / `--help`. `godot-ai-cli -v` prints
the CLI version together with the supported Godot range and the bundled plugin
(godot-ai) version. `godot-ai-cli update`
checks GitHub Releases and offers to update in place.

## Using it in your own project

- **Prerequisite:** a Godot **4.7+** project (a directory containing
  `project.godot`). Run `godot-ai-cli -v` first — it prints the supported
  Godot range and the bundled plugin version the project will be aligned to.
- **Godot binary:** `launch` resolves the editor from `--godot`, then
  `GODOT_BIN`, then the default saved by `godot use`, then PATH, then the
  conventional per-OS install locations. If your Godot lives elsewhere,
  save it once with `godot-ai-cli godot use /path/to/godot` (persisted in
  the user config dir), or pass it per run:
  `launch --project . --godot /path/to/godot`.
- **Check before launching:** `godot-ai-cli godot detect` probes the same
  sources and prints each candidate binary's version and compatibility
  (`GODOT_BIN=/path/to/godot godot-ai-cli godot detect` when Godot is not
  on PATH).
- **What `launch` writes into your project:** the bundled plugin is copied
  to `addons/godot_ai/`, enabled in `project.godot`, and a small runtime
  autoload (`_mcp_game_helper`, used to drive the running game) is
  registered there. All of it is safe to commit; an export plugin strips
  the helper from exported packs, so none of it ships in your builds. If
  the project already has the upstream hi-godot/godot-ai plugin installed,
  `launch` upgrades it in place to the bundled fork (the Python backend is
  no longer used). To align a project's plugin version without launching,
  run `plugin install --project <dir>` on its own. `plugin status --project
  <dir>` reports the project and bundled versions, `compatible` (major.minor),
  `enabled`, and the pending write plan without writing anything, and
  `launch --no-plugin-upgrade` refuses the rewrite (failing with
  `PLUGIN_VERSION_MISMATCH`) when the addon tree is version-controlled and the
  project is not yours to dirty.
- **CI / no display:** add `--headless`. Viewport-dependent ops
  (screenshots) need a windowed editor.
- **Several projects at once:** launch each project against the SAME daemon
  (same ports). Every launch opens that project's editor as an additional
  session and pins it active; ops target the active session — pin another
  project with `session activate <id>` or an op's `--session` flag, and end
  one project with `stop --session <id>` (plain `stop` quits CLI-launched
  editors and stops the daemon while keeping editors you opened by hand,
  which are listed in `kept_sessions`; `stop --all` quits every session). Custom ports (`--http-port/--ws-port`) start an isolated second
  daemon; since 3.2.9 each launch pins its ports in the project's own
  `.godot/godot_ai_ports.json` (the plugin resolves project file >
  EditorSettings > default), so several custom-port daemons run side by
  side without touching the shared global EditorSettings. If an editor for
  the same project is already connected to ANOTHER daemon, launch fails
  with `EDITOR_ALREADY_OPEN` instead of double-opening — join it with
  `--http-port <port>`, or migrate the old daemon in place with
  `launch --upgrade-daemon` (shuts the old daemon down WITHOUT quitting any
  editor; compatible plugins reconnect automatically).
- **Shut down:** `godot-ai-cli stop` asks CLI-launched editors to quit and stops the
  daemon (`--session <id>` quits one editor; `--all` also quits
  manually opened editors).

### For agents: install the skill

Every release also attaches `godot-ai-skill.zip` — a ready-made agent skill
with the full command catalog, end-to-end recipes, an error-recovery
playbook, and the CLI install scripts. Unzip it into a new folder on the
agent's skill path so that `SKILL.md` lands at
`<skills-dir>/godot-ai-skill/SKILL.md` (e.g.
`~/.claude/skills/godot-ai-skill/SKILL.md`).

## How it works

```
agent / shell
    |  godot-ai-cli <subcommand>  ->  one JSON object on stdout
    v
+--------------+   HTTP 127.0.0.1:8000    +-------------------------+
|     CLI      | -----------------------> |  daemon (`serve`, the   |
+--------------+                          | backend `launch` spawns)|
                                          +-----------+-------------+
                                                      | WebSocket 127.0.0.1:9500
                                                      v
                                          +-------------------------+
                                          | godot_ai editor plugin  | --> live Godot editor
                                          +-------------------------+
```

One `godot-ai-cli launch` installs the bundled plugin into the project, spawns
the daemon, opens the editor, and waits for the plugin handshake. Afterwards
every subcommand is a thin HTTP call into the daemon, which routes it over the
WebSocket bridge to the plugin running inside the editor. Everything is
loopback-only. The topology, wire envelope and gating rules are documented in
[docs/architecture.md](docs/architecture.md).

## Command surface

The bundled fork plugin **4.6.3** (forked from upstream **v4.6.2**) pairs with
**235 typed editor operations (ops) across 29 op domains**: `editor`, `scene`,
`node`, `script`, `project`, `test`, `animation`, `material`, `audio`,
`particle`, `camera`, `signal`, `input-map`, `game`, `autoload`, `filesystem`,
`navigation`, `shader`, `visual-shader`, `theme`, `ui`, `resource`, `api`,
`tilemap`, `tileset`, `gridmap`, `csg`, `batch` and `logs`. Ask the binary for
the live catalog:

```bash
godot-ai-cli commands                    # text listing (29 ## <domain> groups)
godot-ai-cli commands --json --domain node
godot-ai-cli <domain> <op> -h            # per-op flags, timeouts, write gates
```

The same catalog with prose conventions and per-op `DocNote` / `ResponseNote`
contracts lives in [skill/references/commands.md](skill/references/commands.md)
(machine-generated by `godot-ai-cli commands --format md`). The root command
tree also has two CLI-only groups without typed plugin ops — `session list` /
`session activate` and `custom list` / `custom invoke` — so `godot-ai-cli -h`
lists 31 domain-like groups in total (29 op domains plus `session` and `custom`).

Core lifecycle and service commands (not in the op catalog, see `godot-ai-cli -h`
and the header of `commands.md`): `launch`, `status`, `stop`, `update`,
`godot detect`, `godot use`, `plugin install`, `plugin status`, `serve`,
`session list`, `session activate`, `custom list`, `custom invoke`, `version`,
`commands`, plus the `call <plugin_command> --params '<json>'` escape hatch for
any registered plugin command without a typed op. Typed ops map to **220**
distinct plugin commands (219 exclusive ops plus 16 ops wrapping the shared
`game_command` command); together with the 3 `InternalOnly` client-config
commands (`configure_client` / `remove_client` / `check_client_status`, gated
off at runtime in the fork) that is exactly the plugin's **223** distinct
`register_lazy` commands. All **11 fork-only ops** are retained (`project continue`,
`project focus`, `node reset-property`, `resource set-property`,
`resource spriteframes-from-sheet`, `resource spriteframes-add-animation`,
`resource spriteframes-add-frame`, `resource spriteframes-list-frames`,
`resource spriteframes-swap-frames`, `tileset add-physics-layer`,
`tileset set-tile-collision`).

`batch execute --file ops.json` runs several **synchronous** plugin commands
atomically (rollback on first error, max 500 entries, `command` keys use wire
names like `create_node`, not CLI kebab names). It refuses deferred and
`game_command` subcommands up front with `VALUE_OUT_OF_RANGE` — `game_command`
(all `game` input/UI/eval-less commands such as `input-key`/`type-text` plus
`editor record`), `inherit_scene`, `instantiate_scene`,
`multimesh_set_instances`, `csg_bake_mesh`, `run_tests`, `reload_plugin`, nested
`batch_execute`, `configure_client`/`remove_client` and deferred custom tools —
so run each of those as its own standalone command.

Local helpers that need no editor or daemon at all: `image palette` extracts a
texture's dominant colors (`--grid WxH` for per-tile TileSet analysis), `image probe`
samples pixels, `image grid-detect` / `image cells` / `image view` / `image find-color`
inspect sprite sheets and pixels (`image find-color` does RGB-euclidean reverse
lookup with mandatory `--tolerance`), `tilemap dump` / `tilemap render` /
`tilemap find-by-color` decode or render `.tscn` TileMapLayers from disk,
`filesystem snapshot` / `filesystem changed` diff whole-project content hashes,
and `script run` executes a standalone headless `--script` probe — texture and
scene verification without Python or a live editor (fully local commands such as
`image grid-detect` do not take `--http-port`).

### New commands and flags from the v4.6.2 sync

The CLI grew from 217 to **235** typed ops (**+18**: 17 new lazy plugin commands
plus `game type-text` on `game_command`). All 18 new ops are catalogued in
`skill/references/commands.md` with full parameter notes:

| Family | New typed ops | Key contract highlights |
|---|---|---|
| Scene inheritance & placement | `scene inherit`, `scene instantiate` | Both 30s CLI budget (`inherit` plugin deferred budget 11s). `scene inherit` creates a brand-new `.tscn` (never overwrites; parent directory must exist) and opens it as the active tab; refuses unsaved scene/undo-history edits and `playing`/`importing`. `scene instantiate` places into the currently edited scene in one undoable action; `--space` is `local` (default) or `world` (not `global`); transforms are JSON objects (`{"x":..,"y":..}` or `{"x":..,"y":..,"z":..}`), never `[x,y,z]` arrays. |
| MultiMesh & surface inspection | `resource multimesh-set-instances`, `resource mesh-surface-formats`, `material inspect-surfaces` | `multimesh-set-instances` (32s budget = 30s plugin + 2s) writes up to 4096 rows (`transform` required per row; `mesh-path` and `mesh-node-path` mutually exclusive; `use_colors`/`use_custom_data` derived from row keys). `mesh-surface-formats` reads `format` bitmasks and `channels` (`--limit` 1..32, default 16). `material inspect-surfaces` reports per-surface `mesh_material`, `surface_override`, `active_material` and `active_source` (`material_override` / `surface_override` / `mesh` / `none`). |
| Animation tracks | `animation add-bezier-track`, `animation add-audio-track` | Bezier `track_path` must resolve to a float component (`Player:position:x`, not bare Vector3 `position`); keys `time`/`value`/`in_handle`/`out_handle`. Audio track `--target-node-path` is relative to `AnimationPlayer.root_node` (no leading `/`, no `:`); keys `time`/`stream_path` (imported `AudioStream`)/`start_offset`/`end_offset` — no `volume` key. Both also refuse duplicate tracks on the same target. |
| Interactive audio | `audio interactive-create`, `audio interactive-get`, `audio interactive-switch` | `AudioStreamInteractive` `.tres` authoring (1..63 named clips, lowercase `.tres`, never overwrites; omit `--initial-clip` to default to the first clip). `interactive-switch` switches a player already preview-playing that stream (`Write: false`, preview-only, never serialized). |
| Camera & CSG | `camera check-framing`, `csg bake-mesh` | `check-framing` classifies 1..16 `MeshInstance3D` AABBs against a `Camera3D` frustum (`contained` / `outside` / `possible_overlap`; conservative AABB, no occlusion model). `csg bake-mesh` (32s budget) bakes a root `CSGShape3D` into a brand-new `.tres` or `.res` `ArrayMesh` (no overwrite; `.mesh` refused); response `data.resource_path` is the saved file while `data.path` is the CSG node's scene path. |
| Viewport overlays | `editor viewport-overlays` | Read-only `{"show_grid","show_gizmos","global_grid_enabled"}`; fails with `EDITOR_NOT_READY` / `sub_code` `EDITOR_VIEWPORT_UNAVAILABLE` when 3D overlay controls are unavailable. |
| Game text & profiler | `game type-text`, `game profiler-start`, `game profiler-stop`, `game profiler-status`, `game profiler-get` | `type-text` types up to 4096 characters into the focused Control (`--submit` adds Enter; CJK/emoji via IME-style unicode key events). Profiler ops drive the editor's `EditorDebuggerSession` profilers (`start` needs an attached debug session and refuses while the game is at a break; `stop` keeps data for `get` and is idempotent; `Write: false` so they run while playing). |

New flags and behavior on existing commands:

- **`editor screenshot`** adds four viewport-only flags — all four require
  `--source viewport` (the default) and `coverage=false` (or `--coverage=false`),
  and every temporary `cull_mask` / `debug_draw` change is restored immediately
  after the frame is drawn (editor View menu items are never persisted):
  - `--render-mode` (`normal` | `unshaded`): unshaded 3D render for this capture only.
  - `--orthographic-view` (`top` | `bottom` | `front` | `back` | `left` | `right` | `custom`):
    requires non-empty `--view-target` and NO `--fov` (not even via `--params`);
    named views forbid `--elevation`/`--azimuth`, `custom` requires both.
  - `--show-grid` / `--show-gizmos`: tri-state booleans — omit to keep the editor's
    setting, pass `--show-grid=false` (or `--show-grid false`) or `=true` to
    override. `--show-grid=true` also requires `global_grid_enabled=true` in the
    main 3D toolbar (check with `editor viewport-overlays` first). Overlay
    precondition refusals return `EDITOR_NOT_READY` with `sub_code`
    `"EDITOR_VIEWPORT_UNAVAILABLE"`, `retryable:false` and a `hint`.
  `--source game` is unchanged and still allowed while playing. Also `viewport_2d`
  screenshots with `--view-target` now frame a `Control`/`Sprite2D` even when the
  2D view is panned away, and coverage captures restore projection afterwards.
- **`game input-key`** adds `--unicode` and makes `--key` conditionally required:
  after merging `--params`/`--params-file`, at least one of non-empty `--key` or a
  non-zero `--unicode` must be present. `--unicode` accepts a single character
  (`中`, `A`, space) or a decimal codepoint (`65`, `20013` — integer strings are
  normalized to `int` on the wire). Passing neither, or `--unicode 0` alone,
  fails locally with exit 1 `INVALID_PARAMS` without calling the daemon. Legacy
  `--key Space` calls work unchanged (pass `--pressed=false` for release; legacy
  `--key` without `--unicode` sends `ev.unicode=0`, so use `--unicode` or
  `type-text` for text insertion into `LineEdit`). **`game input-key` and
  `game type-text` return exit 0 / `status:"ok"` for plugin content rejections**:
  always check `data.sent` (`false` carries `data.error`). Focus the target
  Control first (`data.focus_owner`), and after `type-text --submit` re-focus the
  `LineEdit` before typing more because Godot's `LineEdit.keep_editing_on_text_submit`
  defaults to `false`.
- **Readiness and `ScanSettleTracker`**: editor `importing` now holds until script
  classes finish registering after a filesystem scan (30s fail-open cap). The Go
  write gate fails closed on `importing`, holding a live-confirmed import for a
  bounded window (~8s, 500ms re-probes) before failing with `EDITOR_NOT_READY` /
  `sub_code` `EDITOR_IMPORTING` / `retryable:true`; `project run` on an already
  running game (`was_already_running`) is still the sole `playing` exception.
- **Finer error `sub_code` reasons and hints** (all inside `error.data`, passed
  through by the Go bridge, with top-level `error.code` unchanged):
  `FILESYSTEM_DISCOVERY_FAILED` adds `DISCOVERY_*` sub_codes, filesystem
  move/rename/remove `INVALID_PARAMS` refusals add `MUTATION_*` sub_codes (read
  `error.data.outcome` and `error.data.retry_safe` on these — not `retryable`),
  `EVAL_GAME_NOT_READY` adds `GAME_NOT_READY_*` sub_codes (e.g. `GAME_NOT_READY_BREAK`),
  and `INTERNAL_ERROR` game-command failures carry `GAME_*` failure sub_codes.
  Read `error.data.retryable` and `error.data.hint` when present before retrying.
  `node set-property` also returns `data.warnings` when a node has no `owner` or a
  property lacks `PROPERTY_USAGE_STORAGE` (so the edit may not serialize on save).
  (Upstream #1418's structured `next_call` MCP-tool payload is part of the
  unmerged Python server `src/`; the Go daemon path surfaces plugin/Go
  `error.data.hint` strings and `sub_code` instead — see `docs/fork-patches.md` §26.)
- **Other absorbed plugin improvements (upstream v4.5.0–v4.6.2)**:
  `test run` discovers `test_*.gd` suites **recursively** under `res://tests/`
  (skipping hidden, `.gdignore` and symlinked directories; broken/non-suite files
  and duplicate `suite_name()` values reported in `load_errors`);
  `script create`/`script patch`/`filesystem write-text` now refresh clean open
  Script Editor tabs immediately (`data.script_editor` reports the outcome, dirty
  tabs never clobbered); `animation add-property-track` / `create-simple` animate
  resource subproperties (`material_override:albedo_color[:a]`); undoing a signal
  disconnect restores original callable, bound arguments and flags; GridMap cell
  writes/fills reject `orientation` outside 0..23 before mutating; undoing `node delete`
  restores descendant ownership; editor state-proof probing (#1339) with legacy
  Bearer fallback only after OS same-user listener verification plus a 60s
  read-only server watch; bound-game debugger session routing so a second game
  session cannot steal replies or logs; symlink/junction write and content-read
  refusals and `scene save` link guards; `filesystem scan` surviving handler
  reloads; merge-frame `schedule_tick` command dispatch (`process_frame`) and
  `on_teardown` handler cleanup.

## Updating

### Upgrading all three parts together (CLI + skill + plugin)

The CLI binary, the agent skill and the `godot_ai` editor plugin ship as
ONE release unit. When upgrading an existing install to **v0.2.0-beta.4**
(a GitHub **prerelease**, bundled fork plugin **4.6.3**), update all three
in this order:

1. **CLI binary:** run `godot-ai-cli update --yes` (`update` includes
   prereleases in its version query; `--yes` is required on non-TTY
   pipes) — or download `godot-ai-cli-0.2.0-beta.4-<os>-<arch>.zip` and
   verify it against `godot-ai-cli-0.2.0-beta.4-checksums.txt`.
2. **Agent skill (if you use one):** download `godot-ai-skill.zip` from
   the SAME release tag, **delete old skill directory copies first**
   (so removed stale files cannot survive), and unpack so `SKILL.md` is
   at `<skills-dir>/godot-ai-skill/SKILL.md`. You do not need to re-run
   `scripts/install.sh` for upgrades — `update` is the upgrade path.
3. **Editor plugin (per project):** run
   `godot-ai-cli plugin install --project <dir>` (preview first with
   `plugin status --project <dir>` or `plugin install --dry-run`).

**Crossing `major.minor` (4.4.x → 4.6.x) requires a FULL editor restart.**
An editor still running a 4.4.x plugin in memory refuses the 4.6 daemon's
handshake, and the 4.6 plugin refuses a 4.4 daemon. Disk replacement alone
is not enough, and `editor reload-plugin` / `filesystem scan` do not
reliably swap in-memory plugin scripts. **Stop the game, quit Godot
completely, run `plugin install --project <dir>`, and launch Godot again**
— do the same for projects whose `addons/godot_ai` is a symlink/junction.
Patch-level `plugin_stale` tolerance applies only WITHIN one major.minor
(e.g. a `4.6.2` plugin with a `4.6.3` daemon connects and flags
`plugin_stale: true`); if `status` shows `recent_rejections` with
`probe_version_mismatch` or handshake mismatch, that editor still runs
old code and must be fully restarted.

Two install/probe bugs fixed in this bundle: `plugin install` / `launch`
now recognize the standard path entry `"res://addons/godot_ai/plugin.cfg"`
in `project.godot` instead of appending a duplicate `"godot_ai"` short
name (which caused Godot's duplicate-plugin `addon_name_to_plugin`
startup error), and the plugin status probe now recognizes the Go
daemon's Bearer-only HTTP 401 (`{"error":"capability required"}` without
a proof-version header) and falls back to Bearer only after the unchanged
OS same-user process ownership check (`port_listeners_are_own`), so
`launch` adopts or spawns the Go daemon cleanly instead of timing out.

`godot-ai-cli update` queries GitHub Releases for the newest version
(stable and prerelease tags both count), compares
it semantically against the running build, and — after a confirmation prompt —
downloads the platform zip, verifies its SHA256 against the release checksums
file, and swaps the executable in place (rename-aside on Windows; the leftover
`.old` binary is removed on the next startup). A restart is required afterwards.
Downloads retry with backoff and report machine-readable diagnostics
(`url`/`http_status`/`content_length`/`bytes_read`/`redirect_host`/`proxy_used`/
`attempts`) on failure, so a TUN/fake-ip proxy setup is diagnosable instead of
a bare `unexpected EOF`. `--proxy <url>` forces a proxy and `--proxy auto`
reads `HTTPS_PROXY`/`HTTP_PROXY` (then the Windows system proxy from the
registry) — the fix when the system stack works but Go's downloads die.
`--check` answers only the availability question (no download, no replace).
`--yes` skips the prompt; without a terminal (scripts, CI, agent pipes) the
update is NOT applied silently — the result is `"status":"cancelled"` plus the
release details and a hint, so the caller can re-run with `--yes` to apply.

## Development

```bash
go build ./...                 # build
go vet ./...                   # vet
gofmt -l .                     # format check (must print nothing)
go test ./... -count=1         # unit tests
```

Editor-backed testing uses the demo project at `../demo` — a sibling directory
in the development workspace that is **not shipped in this repository**. It
carries a GDScript test suite and fixture scenes, and the scripts under
`script/` (e.g. `script/smoke-e2e.sh`, `script/build-demo-scenes.sh`) drive a
real headless editor against it through the CLI itself.

Releases are fully automated: pushing a `vX.Y.Z` tag runs
[.github/workflows/release.yml](.github/workflows/release.yml). To rehearse a
release locally, run `bash script/sync-skill.sh` then `VERSION=x.y.z bash
script/build-release.sh` (see [CONTRIBUTING.md](CONTRIBUTING.md)).

## Relationship to hi-godot/godot-ai

The editor plugin under `plugin/godot_ai/` is a fork of upstream **v4.6.2**
(release tag commit `a41fa126cc115ce23837bbf26101751bc0d6924a`, 2026-12-15;
7 upstream releases after v4.4.2: 4.5.0, 4.5.1, 4.5.2, 4.5.3, 4.6.0, 4.6.1,
4.6.2) with telemetry stripped to no-ops, in-editor self-update and MCP
client configuration disabled, and Python server spawn disabled (the Go
daemon replaces the Python backend entirely and implements the v4
authenticated transport — capability-record discovery plus an HMAC proof
handshake, WS protocol **2** — itself). Upstream unreleased `main` commit
`2e4e5605e6d300d8b9ba4fdef4e965e299128f25` (PR #1440) is deliberately NOT
merged (its plugin delta is telemetry accounting which is no-op here, and
its filesystem mutex queue is in Python `src/`). Fork divergences are
marked `godot-ai-cli fork patch` in the GDScript source and enumerated in
[docs/fork-patches.md](docs/fork-patches.md) (current sync: **§26**; §1–§25
kept verbatim as history). Upstream license: MIT, "Godot AI contributors".
See `UPSTREAM-LICENSE.txt`.

The bundled fork plugin is version **4.6.3** (upstream v4.6.2 plus fork
patches; `plugin.cfg` keeps upstream `dependency_cutoff` and
`python_request` metadata). Supported Godot remains **4.7+** (4.5/4.6 and
5.x refused). Upgrading a project from a 4.4.x (or 4.3.x) plugin crosses
the major.minor compatibility boundary: run `plugin install --project <dir>`
and fully quit and restart the editor before connecting to the 4.6 daemon.
Replacing files without that restart leaves the editor running its old
in-memory plugin (see `docs/fork-patches.md` §26.3 for port defaults —
`launch` still pins 8000/9500 per project in `.godot/godot_ai_ports.json`
and never writes global EditorSettings, while the plugin's bare fallback
`DEFAULT_HTTP_PORT` for un-pinned manual launches follows upstream's 8642).

## License

MIT — see `LICENSE`.
