# Fork patches vs upstream v4.6.2

`plugin/godot_ai/` is a fork of [hi-godot/godot-ai](https://github.com/hi-godot/godot-ai)
**v4.6.2** (MIT, "Godot AI contributors" — see `UPSTREAM-LICENSE.txt`). This
is the complete list of divergences. The behavioral patches are
marked in the GDScript source with a `godot-ai-cli fork patch` comment —
`grep -rn "godot-ai-cli fork patch" plugin/godot_ai` audits them — and gated
behind `utils/fork_config.gd` so dormant upstream code keeps compiling and
upstream diffs stay reviewable. §1 is a whole-file rewrite (marked
"STRIPPED in the godot-ai-cli fork" instead) and §6 is comment-only
rewording, so neither shows up in that grep.

> §1–§15 are the running history written against the v3.2.x base (each entry
> names the fork release that introduced it). **§16 documents the v4.1.0
> rebase**: which patches were re-applied onto the new upstream architecture,
> which upstream deletions made v3-era patches obsolete, and the upgrade
> consequence for projects still on a 3.2.x plugin. **§21/§22 are the two
> beta.1-era requirement batches, §23 is the v4.3.0 upstream sync, §24 is the
> v4.4.1 upstream sync, and §25 is the v4.4.2 upstream sync plus repair batch.**
> **§26 is the v4.6.2 upstream sync and current base** (and supersedes every
> earlier current-base and version-number pointer).

## 1. `telemetry.gd` — rewritten as no-ops

Upstream relays plugin events (dock startup, self-update outcome, plugin
reload, dev-server toggle) to the Python server via
`send_event("plugin_event", …)`. The fork removes reporting entirely: no
event is buffered, sent or persisted, and no data ever leaves the editor.
The original public interface is kept as no-ops so callers (`plugin.gd`,
`mcp_dock.gd`, handlers, `update_reload_runner.gd`) need no changes;
`_drain_editor_setting_dict` is unchanged because it only touches local
EditorSettings. Rationale: the fork's hard rule is *no telemetry, ever*.

## 2. `utils/server_lifecycle.gd` — godot-ai-cli daemon spawn (~line 968)

Upstream spawns its own Python MCP server when the port is free. The fork
instead prefers the godot-ai-cli Go daemon: the startup walk resolves the
binary via `utils/cli_daemon.gd` (see §11) and, when one is found, spawns
`godot-ai-cli serve --http-port <port> --ws-port <ws_port>` in place of the
Python server (`_spawn_cli_daemon`, with its own `godot-ai-cli fork patch`
comment). A plugin-spawned daemon is adopted by a later CLI launch
(`EnsureRunning` matches version/ws_port), so a manually opened editor
session stays reusable — a spawned Python server would collide with that
launch as `FOREIGN_SERVER`. Only when no godot-ai-cli binary can be located
does the walk fall back to the upstream Python spawn below (unchanged). The
adoption branch above the patch stays intact — a running godot-ai-cli daemon
is adopted exactly like an upstream compatible server.

## 3. `mcp_dock.gd` — UI changes and client-config gating

- **Self-update removed** (~line 782): `_update_manager = null`. Plugin
  updates ship with the godot-ai-cli release instead of an in-editor
  self-updater; the update banner stays hidden and every other
  `_update_manager` reference is already null-guarded upstream.
- **MCP client-configuration UI hidden** (~lines 846, 855, 3614): the
  clients refresh button, the "Clients & Tools" button and the
  drift-reconfigure banner never show — client configuration is a CLI/skill
  concern in the fork.
- **Remaining MCP client-config paths gated off** (~lines 591, 2189, 2518,
  3117, 3293): `_dispatch_client_action` early-returns before any
  `ClientConfigurator.configure`/`remove` worker can spawn (defense in
  depth); `_on_open_clients_window` is a no-op; the "Configure an AI
  client ->" CTA is force-hidden; and both background probe paths —
  `_perform_initial_client_status_refresh` and the focus-in refresh via
  `_should_refresh_client_statuses_on_focus_in` — skip their per-client
  CLI probes. With `plugin.gd` not registering the wire commands (§4),
  every in-editor route into client configuration is closed.
- **Dev-mode toggle and Setup section hidden** (~lines 948, 1634): both only
  expose Python dev-server / uv controls, which are meaningless without a
  Python backend (`ForkConfig.external_daemon_mode()`).

## 4. `plugin.gd` — two guards

- **Client-config wire commands guarded off** (~lines 347, 419):
  `configure_client` / `remove_client` / `check_client_status` are not
  registered, and the `client` lazy handler is not declared either — the
  dispatcher's lazy-surface audit requires every declared handler to back at
  least one command. Gated on `ForkConfig.mcp_client_config_disabled()`.
- **Dev-server spawn disabled** (~lines 1956, 1980):
  `force_restart_or_start_dev_server()` and `start_dev_server()`
  early-return — the Go daemon owns the ports and must never be killed or
  replaced by the plugin. Gated on `ForkConfig.external_daemon_mode()`.

## 5. `utils/fork_config.gd` — new file

Centralizes every "disabled in the fork" decision behind two switches,
`external_daemon_mode()` and `mcp_client_config_disabled()` (both always
true). They are functions, not constants, so GDScript's analyzer does not
flag patched call sites as `UNREACHABLE_CODE`. Adding a fork deviation =
add a switch here + a marked guard at the call site.

## 6. Comment/copy touch-ups (no behavior change)

- `plugin/godot_ai/README.md`: a fork banner is prepended — the upstream
  usage flow it describes (MCP client configuration, auto-started Python
  server, uv requirement) cannot work in the fork. The upstream body is
  kept verbatim below the banner so sync diffs stay readable.
- `connection.gd`: four comments on the ACTIVE transport path said "the
  Python server" where the peer is now the Go daemon (file header, the
  `ws_port` reconnect note, the `server_version` doc, the fresh-peer
  reconnect note). Comment-only rewording; dormant spawn-path and
  upstream-attribution comments elsewhere keep upstream wording deliberately.

## 7. Output filtering, eval print echo, and SpriteFrames ops (beta.8)

Added for the CLI's output-shaping gaps; all spots carry `godot-ai-cli fork
patch` markers. Wire-compatible on both sides: new params/fields are
optional, older peers ignore/absent them.

- `handlers/editor_handler.gd` — `get_logs` accepts `level` (`warning`
  normalized to `warn`), `grep` (case-sensitive substring) and `tail`
  (last-N, wins over offset/count). Filtered reads add `matched_count`
  (post-filter, pre-window); unfiltered reads are byte-identical to before.
  `game_eval` passes the new `echo_prints` param through.
- `runtime/game_logger.gd` — a 256-entry ring of print()/printerr() texts
  with a monotonic seq (`message_seq`/`messages_since`), mirroring the
  script-error ring, so an eval can collect exactly its own output.
- `runtime/game_helper.gd` — `_handle_eval` reads the optional third
  `mcp:eval` payload element (echo flag), snapshots the print baseline, and
  `_reply_eval_response` sends captured lines as a third `mcp:eval_response`
  element. `_game_get_scene_tree`/`_game_get_node_info` accept `name`
  (glob) and `fields` (property whitelist + `unknown_fields`).
- `debugger/mcp_debugger_plugin.gd` — `echo_prints` is threaded
  request_game_eval → wait/probe → `_send_eval` (third `mcp:eval` element);
  `_on_eval_response` maps an optional third payload element to `prints`.
- `handlers/input_handler.gd` — `list_actions` accepts an `action` glob.
- `handlers/spriteframes_handler.gd` — NEW handler (not upstream):
  `spriteframes_add_animation`, `spriteframes_add_frame` (optional atlas
  region), `spriteframes_from_sheet` (idempotent row→animation batch build).
  Registered in `plugin.gd` as the lazy "spriteframes" handler; exposed by
  the CLI as `resource spriteframes-*` (see `internal/ops`).

## 8. Frame-aligned record, debug draw, and break recovery (beta.9)

- `runtime/game_helper.gd` — new game ops: `record_frames` (one viewport
  readback per process frame, 600-frame / 5 MiB payload caps, fail-fast when
  the main loop is stalled) and `debug_draw` (tri-state on/off toggles for
  the engine's debug_*_hint rendering flags).
- `handlers/editor_handler.gd` — `game_command` widens the deferred budget
  to 60s for `record_frames` (same pattern as `input_sequence`).
- `debugger/mcp_debugger_plugin.gd` — `continue_game()` resumes a
  debugger-broken game via the plain "continue" debugger message
  (remote_debugger.cpp); `_auto_continue_after_eval_error` auto-resumes the
  game after an eval-attributed compile/runtime error so a bad eval no
  longer parks the loop and silently kills later evals.
- `handlers/project_handler.gd` — `continue_run` delegates to the debugger
  plugin; registered in `plugin.gd` as `project_continue` (CLI
  `project continue`).
- CLI-only (no plugin change): `editor record` (WrapOp record_frames; local
  PNG/GIF post-processing), `editor screenshot --region` (local crop),
  `image grid-detect` (local sprite-sheet grid inference).

## 10. Tilemap file parsing, tile physics, and SpriteFrames/focus ops (beta.11)

- `plugin.gd` + handlers — five new registered commands: `project_focus`
  (CLI `project focus`; DisplayServer.window_move_to_foreground for a
  focus-stalled game loop), `tileset_add_physics_layer` /
  `tileset_set_tile_collision` (CLI `tileset add-physics-layer` /
  `set-tile-collision`; TileSet physics layer + per-tile collision polygon),
  `resource_spriteframes_list_frames` / `resource_spriteframes_swap_frames`
  (CLI `resource spriteframes-list-frames` / `spriteframes-swap-frames`).
- Plugin fix: `game_eval --echo-prints` now captures the lines of plain
  `print(expr)` statements into `prints` (previously omitted), so the eval
  DocNote example reflects real behavior. `plugin.cfg` version 3.2.5 → 3.2.6.
- CLI-only (no plugin change): `tilemap dump` / `tilemap render`
  (`internal/tilemapfile` — decodes TileMapLayer `tile_map_data`
  PackedByteArray straight from the .tscn text and composites a map PNG from
  the TileSet atlas, no editor needed), `image view`
  (`internal/image.UpscaleNearest` — nearest-neighbor zoom for inspecting
  saved frames).

## 9. Machine-regenerable docs surface (beta.10)

CLI-only (no plugin change). Makes the skill's `references/commands.md` a
generated artifact so a CLI update can never silently drift from the docs:

- `internal/ops` — `OpSpec` gains `CLIFlags` (CLI-side-only flags declared
  in the op table instead of hardcoded `cmd.Flags()` blocks in
  `internal/cli/ops.go`) and `DocNote` (catalog-only prose: worked examples,
  usage constraints; not part of `-h`). Cobra registration, `commands
  --json`, and `commands --format md` all read the same table.
- `internal/cli/commands.go` — `commands --json` adds `cli_flags` (flag,
  kind, default, usage — always an array) and `response` per op; new
  `--format text|json|md` flag (`--json` kept as a shorthand; contradictory
  combos are a `USAGE_ERROR`).
- `internal/cli/commands_md.go` — NEW: `--format md` emits the complete
  op-catalog markdown (preamble constants + mechanically derived long-ops /
  CLI-extras bullets + per-op entries with CLI-side flag lines, Response
  notes, and DocNotes). The committed `references/commands.md` is a
  byte-identical copy of this output; the workspace doc-coverage gate diffs
  them, so prose edits go into the generator constants / op table, never
  into the generated file.
- `internal/update` — a successful `update` diffs the old binary's op table
  against the new binary's `commands --json` and adds a `docs_hint` field
  (`ops_added` / `ops_removed` + regeneration instructions) to the result
  when the surface changed; an unqueryable new binary still yields the hint
  with `ops_diff_error`. Version bumps without op changes stay silent.

## 11. Session origin tracking and stop protection (beta.13)

`plugin.cfg` version 3.2.6 → 3.2.7. Lets the CLI tell editors it spawned
apart from ones the user opened manually, so a full `stop` no longer quits
the user's own editor out from under them.

- Plugin side: the handshake gains `launched_by` — `"cli"` when the editor
  process carries the `GODOT_AI_CLI_LAUNCHED=1` environment marker (the
  CLI's `launch` exports it on the editor spawn), `"user"` otherwise.
- Daemon side (`internal/bridge`, `internal/daemon`): the handshake
  envelope accepts the field; the session registry normalizes a missing
  (pre-3.2.7 plugin) or unrecognized value to `"user"` — conservative:
  unknown provenance is never treated as CLI-spawned — and
  `/godot-ai/cli/sessions` exposes `origin` per session.
- CLI side (`internal/cli/status_stop.go`, `internal/godot/launch.go`):
  `launch` injects `GODOT_AI_CLI_LAUNCHED=1` into the editor child env;
  `status` annotates user-origin sessions with a human-readable note; a
  full `stop` now sends `quit_editor` ONLY to `origin == "cli"` sessions,
  keeps the rest, and reports both groups as `quit_sessions` /
  `kept_sessions` in the payload. `stop --all` restores the old
  quit-everything behavior; `stop --session <id>` is unchanged (an explicit
  kill regardless of origin). The daemon still shuts down either way — the
  plugin's 60s reconnect adopts the next daemon, as before.
- Plugin spawn path (`utils/cli_daemon.gd` — NEW file, plus the §2 patch in
  `utils/server_lifecycle.gd`): when the startup walk finds the backend port
  free, the fork now spawns the Go daemon itself instead of just waiting for
  one. Binary lookup is two-tier, in order — `GODOT_AI_CLI_BIN` (explicit
  override, honored only when it names an existing file so a stale value can
  never shadow a working PATH), then a PATH scan for the platform exe name
  (`godot-ai-cli.exe` on Windows, `godot-ai-cli` elsewhere; plain
  `FileAccess` checks, no subprocess). The spawn is
  `godot-ai-cli serve --http-port <port> --ws-port <ws_port>` via
  `OS.create_process`, and only when no binary is found does the walk fall
  back to the upstream Python spawn. `_spawn_cli_daemon` intentionally
  diverges from the Python spawn in three places, all because the daemon is
  not the Python server:
  - **No env staging** — `GODOT_AI_OWNER_PID` / `GODOT_AI_PLUGIN_SPAWNED` /
    `GODOT_AI_NO_IDLE_EXIT` / `GODOT_AI_WS_TOKEN` are Python-server envs the
    daemon does not read, so the whole #691 mutation window is skipped.
  - **The WS auth token is scrubbed, not regenerated** — the daemon accepts
    token-less handshakes, and a stale staged token would 4003-loop (the
    same reason external adoption drops it). Scrubbed BEFORE the
    managed-server record write, which persists the token.
  - **The plugin writes the pid-file itself** with the spawned PID — the
    daemon has no `--pid-file` flag, and without a file the watch would end
    its cold window with the "never published a pid-file" warning on every
    healthy spawn (and a fast-exited daemon could misroute into the
    `uvx --refresh` retry, which keys on an absent pid-file).

## 12. Relaxed handshake version gate: major.minor compatibility + `plugin_stale` (beta.14)

`plugin.cfg` version 3.2.7 → 3.2.8. Replaces the plugin↔daemon **strict
equality** version check with a **major.minor compatibility** rule on both
sides, after a production incident: every patch-level bump (3.2.6 → 3.2.7)
instantly made every already-installed project incompatible — the plugin
dock hard-failed with "Incompatible server" and wedged.

- Compatibility rule (single Go source: `internal/pluginmeta.ParseSemver` /
  `Compatible`; mirrored in the plugin's
  `utils/server_lifecycle.gd::_server_version_compatibility`):
  `major == major && minor == minor`. Patch drifts freely in BOTH
  directions (3.2.6 plugin ↔ 3.2.7 daemon); a minor or major mismatch is
  still refused, and a malformed `plugin_version` is refused outright.
- Daemon side (`internal/bridge`): accepted-but-unequal handshakes set
  `Session.PluginStale = true`; the `handshake_ack` then carries
  `plugin_stale: true` + `bundled_plugin_version` (both omitted when
  aligned). Rejections close the socket with a policy-violation reason —
  kept under the 123-byte WebSocket close-payload limit, so the detailed
  guidance lives in docs/log lines, not the close frame. A server whose
  own version is not semver (tests/dev placeholders) skips the gate
  instead of rejecting everything.
- Surfacing (`internal/daemon`, `internal/cli`): `/godot-ai/cli/sessions`
  publishes `plugin_version` per session plus `plugin_stale: true` when
  drifted; `status` adds the per-session note "plugin vX < bundled vY —
  run `godot-ai-cli plugin install --project <dir>` and restart the editor
  to pick up new ops" (sign computed, so a NEWER plugin never reads as
  `<`); `launch` reusing a stale session emits the same warning.
- Why the beta.11 stale-plugin protection survives the relaxation: the
  drift window is now patch-only, and the two old failure modes each keep
  a net — ops the running plugin lacks still answer `UNKNOWN_COMMAND`
  (with a stale-plugin hint in troubleshooting), and `plugin_stale` makes
  the drift visible in status/launch instead of silent. A minor bump (new
  ops surface) still refuses the handshake, so a genuinely outdated plugin
  can never run unnoticed.
- Test matrix (`internal/bridge/bridge_test.go`,
  `internal/daemon/daemon_test.go`, `internal/cli/status_test.go`,
  `internal/pluginmeta`): equal / patch-older / patch-newer / minor /
  major / malformed handshakes, sessions+status `plugin_stale` exposure,
  and the note wording. Cross-version handshake coverage is now mandatory
  — the incident was precisely the untested case.

## v3.2.5 sync notes (historical — superseded by the §16 v4.1.0 rebase)

The vendored base was a post-v3.2.4 upstream snapshot that already carried
several fixes that shipped in v3.2.5: the batch rollback rewrite
(`handlers/batch_handler.gd`), the write-path normalization
(`utils/path_validator.gd`), the `blocks_client_health` doc update
(`utils/mcp_server_state.gd`), the #916 "skip interpretation" client-health
hunks (`mcp_dock.gd`) and the stale-server repair-message rewording
(`utils/server_lifecycle.gd`). The v3.2.5 sync therefore only merged the
remaining 9 files: 5 clean copies (`clients/_json_strategy.gd`,
`handlers/node_handler.gd`, `handlers/project_handler.gd`,
`handlers/script_handler.gd`, `plugin.cfg`) and 4 three-way merges around
the marked patches (`connection.gd`, `plugin.gd`, `mcp_dock.gd`,
`utils/server_lifecycle.gd`).

Upstream-side follow-ups landed outside the vendored tree:

- The new `set_main_scene` wire command is exposed by the CLI as
  `project set-main-scene` (see `internal/ops`).
- The Go daemon's status probe publishes `"telemetry_enabled": false` so the
  v3.2.5 dock tooltip reflects reality — the fork never phones home.

## Syncing with upstream

1. Diff `plugin/godot_ai/` against the upstream tag (current base:
   **v4.6.2** — see §26 for the sync that moved it there; §25 covers v4.4.2); every hunk that is
   not behind a `godot-ai-cli fork patch` marker is upstream drift to review.
2. Re-apply upstream changes **around** the marked patches; never remove a
   `ForkConfig` gate — extend `fork_config.gd` instead.
3. Keep dormant upstream code compiling (guards early-return, never delete),
   keep `plugin.cfg` `version` as the single version source (see
   `docs/architecture.md` → Handshake and version compatibility), and re-run
   the smoke suite (`script/smoke-e2e.sh`, needs the workspace-only `../demo`).

## 13. Multi-daemon coexistence: per-project port pinning, `--upgrade-daemon`, double-open guard (beta.16)

`plugin.cfg` version 3.2.8 → 3.2.9. Fixes the upgrade deadlock reported from
the field: with several daemons coexisting (different versions/ports), a
user-opened editor connected to an OLD daemon left `launch` with exactly one
documented way out — a full `stop`, which quits the user's editors — and a
custom-port relaunch instead DOUBLE-OPENED the same project because nothing
detected the already-running editor.

- Per-project port pinning (`internal/godot/project_ports.go` — NEW,
  `internal/cli/launch.go`): launch no longer writes `godot_ai/http_port` /
  `godot_ai/ws_port` / the managed-server record into the GLOBAL
  EditorSettings. Before spawning the editor it writes
  `<project>/.godot/godot_ai_ports.json` (`{"http_port":N,"ws_port":M}` —
  default ports too, for determinism); the plugin resolves ports as
  **project file > EditorSettings > default** (plugin-side patch in
  `utils/server_lifecycle.gd`). The global settings are never mutated, so
  parallel daemons on different ports no longer cross-wire projects, and
  `SETTINGS_OVERRIDE_ACTIVE` stops blocking new launches (the gate was the
  old "one shared override set" rule; two concurrent launches are still
  serialized by the global launch lock, and the same-project race is now
  caught by the double-open guard). The backup/restore machinery stays for
  LEGACY pre-3.2.9 leftovers: `stop` restores a pending backup exactly as
  before, and a launch that finds one warns instead of stacking.
- `--upgrade-daemon` (`internal/cli/launch.go`,
  `internal/cli/known_daemons.go` — NEW): on `DAEMON_MISMATCH`, the CLI POSTs
  the old daemon's `/godot-ai/cli/shutdown` DIRECTLY — deliberately skipping
  the `quit_editor` round a full `stop` performs — waits for the port to
  free, spawns the new daemon on the same ports, and continues the launch.
  Every editor process survives; the launch warning reports how many were
  kept and reminds that major.minor-compatible plugins reconnect by
  themselves while incompatible ones need `plugin install` + a restart.
- `DAEMON_MISMATCH` probe hint: before erroring, launch scans every known
  daemon (per-port pid files `daemon-<port>.json` + `last-daemon.json`,
  ~300ms probes) for a HEALTHY major.minor-compatible one and names it in
  `error.data.same_version_daemon` (`http_port`/`ws_port`/`version`) with a
  `use --http-port <p>` message hint.
- Double-open guard (`EDITOR_ALREADY_OPEN`): before spawning an editor —
  when the current daemon has no session for the project — launch queries
  every OTHER known daemon's `/godot-ai/cli/sessions` and refuses the spawn
  when another daemon already hosts this project, naming `editor_pid` /
  `daemon_http_port` / `daemon_version` / `session_id` and the join/migrate
  paths. `--force-spawn` is the explicit escape (help text names the
  scene-lock/save-overwrite risk). Probe failures never block the launch
  (best-effort, warning).
- Adoption gate relaxation (`internal/daemonctl`): `EnsureRunning` now
  adopts a daemon whose version is major.minor-COMPATIBLE (reusing
  `pluginmeta.ParseSemver`/`Compatible`) instead of demanding exact
  equality — a CLI patch update no longer hard-fails every launch while an
  old daemon runs. A patch drift is adopted with a stale launch warning;
  ws_port drift and minor/major drift still produce `DAEMON_MISMATCH`.
- `status` fleet view: the payload gains `known_daemons` — every recorded
  daemon probed live (running: version/pid/ports/session projects, marked
  `current` on the resolved one; dead record: `running:false` with the
  recorded identity). `ports_override_active` is now true when a per-project
  port file OR a legacy global override exists. `stop` removes each session
  project's port pin (only while it still points at the stopped daemon's
  port; reported as `project_ports_cleared`).
- **D2 fix (3.2.10 → 3.2.11)**: the `--upgrade-daemon` swap used to query
  `/godot-ai/cli/sessions` IMMEDIATELY after the new daemon came up — the
  kept editors' plugins reconnect asynchronously (backoff), so the query
  saw an empty list and launch SPAWNED A DUPLICATE editor for a project
  whose editor was alive (field-reproduced: the reconnected editor pid
  36816 and the freshly spawned pid 14748 coexisted — exactly the
  double-open `EDITOR_ALREADY_OPEN` exists to prevent). Both upgrade
  branches (the `DAEMON_MISMATCH` branch and the adopted-daemon patch-drift
  branch) now record the kept-editor count, and step 5 goes through
  `sessionsForSpawnDecision` (`internal/cli/launch.go`): with kept editors
  it re-polls the session list every 500ms until this project's session
  reappears or a 75s grace expires (both injectable package vars for
  tests). A hit within the window is the normal reuse path (no spawn);
  an expiry adds a "kept editors did not reconnect within Ns" warning and
  continues into the unchanged spawn / `EDITOR_ALREADY_OPEN` flow. Plain
  launches (no kept editors) pay no wait — one query, as before.
  Follow-up (same release line): the swap now also inherits the old
  daemon's ACTUAL WS port unless `--ws-port` was passed explicitly —
  previously the replacement daemon fell back to the flag default 9500,
  so kept editors pinned to a non-default port could never reconnect
  within the grace (double-spawning their editor) and the new daemon
  could hijack another project's daemon on 9500.
  Third-round follow-up (plugin 3.2.11 → 3.2.12): cold-start replays
  STILL intermittently double-spawned — instrumented replays (plugin
  timing probes + netstat/session samplers) showed the kept editor's
  redials hanging ~10-15s "before OPEN" while concurrent curl upgrades
  to the same port answered instantly, and the session reappearing only
  after the grace expired. Two compounding defects, both fixed:
  - plugin (`connection.gd`): `_reconnect_timer` was never reset once a
    connection reached OPEN, so the first redial after a drop waited out
    the leftover backoff of the last successful dial (up to the 60s
    cap). A drop from OPEN now zeroes the timer and redials on the same
    tick; deliberate `disconnect_from_server` closes keep the old
    scheduled behavior.
  - daemon (`internal/bridge/server.go`): the WS listener shared the 10s
    first-frame deadline as its `ReadHeaderTimeout`. The plugin's
    WebSocketPeer writes the upgrade request only from `_process` ticks,
    so an editor frame-loop stall past 10s got its TCP connection dropped
    pre-upgrade — every stall became a FAILED dial and burned a backoff
    slot. The pre-upgrade header wait is now a separate, generous 60s
    (`upgradeHeaderTimeout`); the 10s post-upgrade first-frame deadline
    is unchanged, and the listener stays loopback-only so idle-connection
    exposure is bounded. (The frame stalls themselves — 9-15s inter-frame
    gaps with a fully idle process — were also observed outside the bug
    path on the affected host and are environmental; the fixes make the
    reconnect path robust to them instead of racing them.)
  Regression coverage: `connection` suite
  (`test_post_open_drop_redials_immediately`,
  `test_deliberate_disconnect_keeps_scheduled_redial`), bridge
  `TestSlowUpgradeHeaderTolerated`, and an end-to-end replay that
  froze the editor process for 20s mid-upgrade and still got PID0 reuse
  with no grace-expiry warning.

## 14. Node-reference assignment in `set_property`, `open_scene` stale-disk warning (beta.18)

`plugin.cfg` version 3.2.9 → 3.2.10. Two editor-iteration gaps closed:
node-typed properties could not be assigned through `set_property` at all
(the editor-inspector "drag a node onto the slot" case), and `open_scene`
silently picked up on-disk content newer than the editor's in-memory state.

- `set_property` node-reference encoding (plugin-side,
  `handlers/node_handler.gd`): a value of `{"$node":"<path>"}` assigns a
  NODE reference instead of plain JSON. The path resolves RELATIVE TO THE
  TARGET NODE (the `path` param), so `{"$node":"../Sprite2D"}` on
  `/Root/Player` points at `/Root/Sprite2D`; scene-root-absolute
  `/Root/Sprite2D` works too. After `save_scene` the reference serializes
  exactly like a hand-dragged inspector assignment: NodePath-typed
  properties become a `NodePath("../Sprite2D")` plus a `node_paths` entry
  in the .tscn. An unresolvable reference fails with `NODE_NOT_FOUND`, a
  non-string/malformed `$node` payload with `INVALID_PARAMS`.
- CLI side (`internal/cli/ops.go`, `internal/ops/scene_node.go`): the
  `--value` JSON passthrough needed no change (a `{"$node":...}` object
  travels as-is). On top, `node set-property` gained the CLI-side flag
  `--node-ref <path>` (declared via the existing CLIFlagSpec mechanism,
  consumed in `collectParams`) which expands to the `{"$node":...}` wire
  value; an explicit `--value` still wins when both are given, matching the
  documented "--params base, flags override" semantics, and an explicitly
  empty `--node-ref` is an `INVALID_PARAMS` input error.
- `open_scene` stale-disk warning (plugin-side): the response data may now
  carry a `warning` string when the scene file on disk was NEWER than what
  the editor had loaded (external edit / another tool wrote it) —
  informational, not an error. Documented on the `scene open` DocNote.
- Docs: op DocNotes in `internal/ops/scene_node.go`, regenerated
  `references/commands.md`, SKILL.md procedure step 4, and
  `references/troubleshooting.md` cover the new surface; pinned Go-side
  version tests bumped to 3.2.10.

## 15. Eval compile-error attribution, prints on the error path, shell-quote-free code input (beta.23)

`plugin.cfg` version 3.2.12 → 3.2.13. Two field reports (`EVAL_COMPILE_ERROR`
carried no diagnostic; PowerShell 5.1 silently strips `"` from `--code`) plus
the launch/plugin control asks from the same project.

- **`EVAL_COMPILE_ERROR` now answers with the diagnostics** (`debugger/
  mcp_debugger_plugin.gd`): the pending entry records the code and two
  cursors (`editor_cursor`, `debugger_cursor`) at `_send_eval`; `_on_eval_grace`
  captures them BEFORE `_clear_pending` and replies
  `error.data.{code_echo, parse_errors, hint, game_status}` (+ `truncated`
  past `EVAL_PARSE_ERROR_MAX` = 5). `code_echo` is the code the plugin
  literally compiled — the fastest way to see a quote the shell stripped.
  `parse_errors` comes from `McpSurfacedErrorTracker.editor_entries_since`
  filtered to error-level rows containing "Parse Error".
- **The reply is deferred ~1s when no Parse Error row exists yet**
  (`EVAL_PARSE_ERROR_RESCAN_SEC`): measured live (RS-022), the engine row is
  promoted to the editor only AFTER the eval-attributed break is continued,
  so the first scrape at grace time is always empty. The deferred path sends
  the auto-continue first, then re-scrapes once and replies — the only way
  the new field is non-empty in practice. A synchronous
  `_compile_error_rescan_waiter` test seam mirrors `_eval_ready_frame_waiter`.
- **`prints` now rides in `error.data` too** (`_on_eval_error`,
  `_on_eval_runtime_error`): the CLI's bridge maps only `error.data` into
  `CommandError`, so the fork's `error.prints` never reached any CLI caller.
  The old key is kept (the GDScript assertions pin it).
- CLI-only (no further plugin change): `editor eval` gained `--code-file`
  (UTF-8, BOM tolerated), `--code-stdin` (terminal stdin refused instead of
  hanging) and `--code-b64`, exactly one source per call
  (`EVAL_CODE_SOURCE_CONFLICT` otherwise, `--params` code included), plus a
  `-h`-only `OpSpec.HelpNote` carrying the PowerShell 5.1 warning.
- CLI-only (launch/plugin control): `plugin.Preview`/`Plan`/`GitImpact` are a
  read-only preview shared by `launch --dry-run`,
  `launch --no-plugin-upgrade` (refuses with `PLUGIN_VERSION_MISMATCH` + the
  plan before any write), `plugin status` and `plugin install --dry-run`
  (`--version` is a guard: one plugin build is embedded,
  `PLUGIN_VERSION_UNSUPPORTED` otherwise). The launch preview/gate runs
  BEFORE the Godot probe, so both work fully offline; the ready payload adds a
  structured `plugin` object (`files_changed` / `files_created` /
  `git_dirty`). `Enable` was split into `enableContent` + `EnableDecision` so
  the preview and the write cannot diverge.

## 16. Full alignment to upstream v4.1.0 (beta.24)

`plugin.cfg` version 3.2.13 → **4.1.0**. Upstream v4 is a breaking line:
signed add-on tree, authenticated transport (capability record +
HMAC-proofed WS handshake, protocol version 2), a lifecycle-manager state
machine replacing `McpServerState`'s presentation logic, a new in-editor
updater, and the attach bridge. The fork re-based by mirroring the upstream
tree wholesale and re-applying every still-meaningful fork patch onto the
new architecture, then teaching the Go daemon the v4 transport.

**Upgrade consequence (accepted):** every project on a 3.2.x plugin must run
`godot-ai-cli plugin install` and restart the editor; v3 and v4 peers fail
closed against each other (close codes 4002 protocol mismatch / 4003 auth
failed). `plugin install` also clears a stale `addons/.godot_ai_update/`
directory left by the upstream self-updater so its restart barrier cannot
misfire.

### 16.1 Go daemon implements the v4 authenticated transport

`internal/bridge/auth.go` + `internal/capability/`: WS protocol version 2 —
`auth_hello` → `auth_challenge` → `auth_response` → `handshake_ack`, with
`server_proof`/`client_proof` = HMAC-SHA256 keyed by the 64-hex capability
over per-field `\n<utf8-byte-len>:<value>` transcripts (domains
`godot-ai-ws-v2/server-proof` / `…/client-proof`). Capability records live at
`%LOCALAPPDATA%\godot-ai\capabilities\http-<port>.json`
(`{version:1,http,websocket,instance_nonce}`); `/godot-ai/status` is
Bearer-only, CLI probes stay on unauthenticated `/godot-ai/cli/*`. The
handshake enforces the 4.7+/4.x Godot gate (mirror of upstream
`_supports_v4_editor`), close codes 4001/4002/4003/1008/1009, an 8 KB
pre-auth / 4 MB post-auth frame cap, and a 5 s handshake timeout.
`mockplugin` (`internal/testutil`) speaks the same v4 dance for tests.

### 16.2 Fork patches re-applied onto the v4 plugin

- **`launched_by` origin tracking** (`connection.gd`, §11): the fork appends
  its `launched_by` key to the v4 `auth_response` AND to the client-proof
  transcript; the daemon tries the fork transcript first, then the upstream
  one (origin `user`). `_launched_by()` returns `cli` only for
  `GODOT_AI_CLI_LAUNCHED=1`.
- **Relaxed version gate** (§12, now `utils/version_compat.gd` —
  `McpVersionCompat`): `utils/server_version_check.gd` delegates to it.
  Patch drift is a SOFT warning — `server_lifecycle.gd` carries
  `version_note` into `get_status_dict()` and the dock shows an amber label
  (`mcp_dock.gd::_refresh_server_version_label`); minor/major mismatch is a
  hard block with `McpVersionCompat.incompatible_align_hint()` in the copy.
- **`handshake_ack` fork keys** (`connection.gd`): `plugin_stale` /
  `bundled_plugin_version` are accepted via a new optional-keys parameter on
  `_has_exact_keys` (upstream demanded an exact key set and rejected the fork
  daemon's ack) and surfaced as `conn.server_plugin_stale` /
  `conn.bundled_plugin_version`.
- **D1 BLOCKED self-heal, redesigned for v4** (`utils/server_lifecycle.gd`):
  the v3 connection-level "keep redialing while blocked" loop is incoherent
  in v4 (blocked connections carry no auth token — redialing loops into
  4003). The v4 form is lifecycle-level: a BLOCKED episode whose reason is
  `incompatible`/`occupied` (and only with `automatic_effects` on) arms a
  5s/15s/30s backoff re-probe, then a 60 s steady-state re-probe
  (`BLOCKED_RECHECK_DELAYS_SECONDS`), each recheck starting a fresh tagged
  episode through `recover_blocked_episode` (stale-episode and state guards
  refuse superseded timers). When the occupant was meanwhile replaced by a
  compatible daemon the editor heals to READY without a restart. RS-021's
  old connection-suite assertions are superseded — see
  `tools/regression-scenarios.md`.
- **Port pinning** (§13): `PortPins` + `ClientConfigurator._resolved_ports()`
  keep 项目钉值 > EditorSettings (v4 endpoint override included) > 默认.
- **Go-daemon-first spawn** (§2): `_effect_launch` prefers
  `godot-ai-cli serve` via `utils/cli_daemon.gd`, with capability injection
  (`spawn_capability_process`), falling back to the upstream Python spawn
  only when no CLI binary exists.
- **No telemetry** (§1): `telemetry.gd` stays a whole-file no-op stub on the
  v4 interface (`OPT_OUT_EVENT` kept for parity; `assert_opt_out()` returns
  false — nothing is ever sent).
- **No in-editor self-update** (`ForkConfig.v4_self_update_disabled()`):
  `_update_manager` is never constructed, the update banner is forced hidden,
  `present_update_check` early-returns; plugin updates ride the CLI release
  and land via `plugin install`.
- **MCP client-config stays disabled** (§3):
  `ForkConfig.mcp_client_config_disabled()` gates the `client` lazy handler
  (3 wire commands), the dock rows/CTA/drift banner, and
  `client_job_owner.request_status_refresh` (defense in depth).
- **Fork-only commands**: `spriteframes` handler (+5 ops, now
  `extends command_handler.gd` like every v4 handler), tileset physics ops,
  `project continue`/`project focus`, input-map `list_actions` glob, the
  `$node` reference encoding in `set_property`, the open-scene stale-disk
  warning, the dispatcher's UNKNOWN_COMMAND stale-plugin hint
  (`unknown_command_error`), and the beta.8/9/23 game-side features
  (record_frames, debug_draw, eval print echo, break recovery,
  compile-error attribution) — all re-applied at their v4 locations.
- **Lazy-handler arithmetic**: upstream declares 30 handlers including
  `client`; the fork gates `client` off (−1) and adds `spriteframes` (+1) —
  the count stays 30 (`demo/tests/test_dispatcher.gd` pins it).

### 16.3 Test-suite rebase (`demo/tests`)

All 74 upstream v4.1.0 suites plus the `fixtures/` cross-language samples
were mirrored (CRLF→LF normalized); the five fork-only suites
(`cli_daemon`, `port_pins`, `spriteframes`, `tileset_physics`,
`version_compat`) are kept. Suites pinning fork-removed v3 mechanisms were
adapted rather than deleted so upstream refreshes stay diff-able:
`test_plugin_telemetry` was rewritten against the stub contract; `clients` /
`plugin_lifecycle` stash and clear the project port-pin file around their
upstream port assertions; `dock` / `plugin_lifecycle` fork-gate the four
tests that pin hidden UI; `server_lifecycle` gained the D1 re-probe block
(driven through a canned-effect subclass — `automatic_effects=true` would
otherwise run a REAL probe against the configured port). The old fork-only
`test_plugin_lifecycle` walk tests (resolved-port reuse, managed-record
pins, `McpStartupPath`, `handle_server_version_verified`) were NOT ported —
they pin v3 mechanisms the lifecycle manager deleted, and the mirrored v4
suite covers the same ground. Green baseline (Godot 4.7.2 headless):
79 suites / 2519 tests / 0 failed / 0 load errors (see
`../demo/tests/README.md`).

## 17. beta.24 requirement batch (8 user-requested features)

Landed after the v4.1.0 rebase, each with unit tests + a
`tools/regression-scenarios.md` entry (RS-024…RS-029):

- **`image cells`** (`internal/image/cells.go`, `internal/cli/image.go`):
  per-cell alpha occupancy + bbox for sprite sheets (partial edge cells
  counted, `--region` windowing, falls back to the best `grid-detect`
  candidate); `grid-detect` gained a forced-grid verification mode
  (`--cell WxH` / `--cols N --rows M` → `forced:true`, `GRID_MISMATCH` on
  inconsistency) and empty-candidate `reason`/`hints`/`factor_candidates`.
  (RS-024)
- **`script run`** (`internal/cli/script_run.go`): standalone engine
  `--script` probe with no editor session or daemon; resolves the Godot
  binary like `launch`, prefers the `<name>_console.exe` variant on Windows
  so stdout is capturable, returns exit_code + stdout/stderr + duration_ms.
  (RS-025)
- **`test run` play-state visibility** (`testing/test_runner.gd`,
  `handlers/test_handler.gd`): the result aggregates `assertions`;
  `game_status{active,status,readiness}` rides every response; failures
  during play carry `play_state_warning`; new `--require-idle-session` flag
  refuses with `EDITOR_NOT_READY`/`EDITOR_PLAYING` (retryable:false) instead
  of producing misleading results. (RS-026)
- **`editor eval --syntax-only`** (`handlers/editor_handler.gd`): an
  editor-process compile check (same wrapper template as the game side) that
  never executes, never breaks, and needs no running game — answers
  `{ok:true, source:"editor", checked_bytes}` or `EVAL_COMPILE_ERROR` with
  `code_echo` (+ PowerShell quote hint / headless no-Parse-Error fallback
  hint). (RS-027)
- **Eval break-snapshot + F2/F3** (`debugger/mcp_debugger_plugin.gd`,
  `runtime/game_helper.gd`): the rescan path of `EVAL_COMPILE_ERROR` keeps
  the pre-continue game state as `game_status_before_continue`
  (status `break` + `break.reason`); the game side now sends
  `EVAL_COMPILE_ERROR` as its `mcp:eval_error` code (whitelisted editor-side)
  so an external `project continue` inside the grace window no longer
  degrades the reply to a bare INTERNAL_ERROR; the stale head comment was
  corrected. (RS-028)
- **Mouse-aim input** (`runtime/game_helper.gd`): `game input-warp`
  (`--position` + `--space window|canvas|world`, real `Input.warp_mouse`,
  three-space echo, `clamped:true` + actual landing when the OS clamps),
  `game get-mouse` (window/canvas/world readback), and `input-mouse` now
  admits `affects_mouse_position:false` in its payload and help. (RS-029)

Also in beta.24: `game debug-control` (suspend/resume/next_frame/debug_status
through the debugger channel) and `resource physics-shape-generate`
(batch collision-shape generation for 3D scenes).

Regression fixes caught by the beta.24 cold-start replay (Agent Teams,
4 lanes, RS-001…RS-029):

- **Go-daemon brand equivalence** (`utils/port_resolver.gd`, RS-016 step 5):
  upstream's `commandline_is_godot_ai_server` demands `--pid-file` /
  `--transport` in the command line (the Python server's shape), so the
  fork-spawned Go daemon (`godot-ai-cli serve --http-port N --ws-port M`)
  failed the brand check and never got a kill grant (unbranded →
  launch_unproven — the daemon ran but the plugin could not authenticate).
  The brand check now also accepts the Go shape (brand + ` serve ` +
  `--http-port`); pinned by `test_brand_accepts_go_daemon_serve_shape`.
- **Plugin-written pid file for the Go daemon** (`utils/server_lifecycle.gd`,
  same RS-016 step 5 replay): `_effect_prove`'s pid_file gate waits on a
  file only the Python backend ever wrote, so the prove stage timed out
  even after the brand fix. `_effect_launch_cli_daemon` now pre-clears the
  pid file and publishes it itself after a successful spawn
  (`_publish_launch_pid_file`), keeping every downstream reader (prove
  gate, stop/replace `server_pid`) consistent.
- **Lane-artifact self-skip** (`demo/tests/test_clients.gd`):
  `test_addons_dir_is_symlink_detects_canonical_layout` now skips itself on
  replay-lane materialized addon copies (real directory, not junction)
  instead of failing there — it still runs and passes in the canonical
  checkout layout.
- **RS-018 adjudication**: the v3-era cross-version soft-warning +
  eval-roundtrip expectation is marked historical in the registry — v4
  peers fail closed (4002/4003) by design.



## 18. Full alignment to upstream v4.2.3 + CLI coverage of the v4.2.x tool surface (beta.25)

`plugin.cfg` version 4.1.0 → **4.2.3** (upstream v4.2.0…v4.2.3: navigation
baking/path queries, compile-validated shader authoring, VisualShader graph
authoring/editing, filesystem move/rename/remove, physics-collider refresh,
live native-resource inspection, theme font/icon slots + per-node stylebox
override + richtext, animation typed-property coercion, `.cs` text-only
script contract, omp/zcode clients, plus lifecycle/transport hardening the
fork already covered structurally). Re-based the same way as §16: mirror the
upstream tree wholesale, re-apply every fork patch via three-way merge
(`git merge-file` with upstream v4.1.0 as base — 26 files clean, the
server_lifecycle occupied-probe hunk and the connection buffer refactor
resolved by hand), then re-verify with the sentinel strip. The Go daemon's
protocol is unchanged (auth handshake, capability record, error surface all
identical), so this sync is plugin-side plus version pins.

- **Protocol verification**: `connection.gd`'s v4.2.x change only refactors
  peer-buffer setup into `_configure_peer_buffers` (#1050-class 8 KiB→4 MiB
  fix); the auth transcript, close codes, and capability record format are
  byte-identical in behaviour. `pluginmeta`'s pinned tests move to 4.2.3.
- **19 new CLI ops** (`internal/ops/navigation_shader.go`,
  `script_project_test_fs_batch.go`, `theme_ui_resource_api.go`):
  `navigation bake|path-get`, `shader create|get|patch|validate`,
  `visual-shader create-graph|get|edit|node-catalog`,
  `filesystem move|rename|remove`, `resource inspect`,
  `theme set-font|set-icon|set-stylebox-texture|stylebox-override`,
  `ui set-richtext`, plus `resource physics-shape-generate --overwrite`
  (undoable refresh). `TestPluginCommandParity` keeps the CLI surface equal
  to the plugin's registered command set (182 ops).
- **INFERRED_DECLARATION hardening**: the demo project's warning config
  treats inferred-Variant declarations as errors; 37 upstream lines across
  `client_configurator.gd`, `node_handler.gd`, `shader_handler.gd`,
  `visual_shader_handler.gd`, `spriteframes_handler.gd` gained explicit
  `: Variant` annotations (fork-marked).
- **Upstream test absorption**: five new upstream suites copied verbatim
  into `demo/tests/` (`navigation`, `shader`, `visual_shader`,
  `physics_refresh`, `resource_inspect`) plus refreshed `netstat_parser` and
  `physics_shape` (the beta.24 copies targeted the v4.1.0 internal APIs —
  `PortResolver.windows_listener_*` and `PhysicsShapeHandler._plan_generate_mesh`
  signatures moved in v4.2.x, so both failed to load with Parse errors and
  silently skipped entire suites under a green `failed:0`) — all pass
  unmodified; baseline moves to 84 suites / 2689 tests / 0 failed /
  0 load_errors. Adaptations elsewhere:
  `test_dock.gd` seeds the port picker's occupancy snapshot explicitly
  (Windows now consults the real listener snapshot instead of the mock
  probe), `test_client_attach_config.gd` gains #838 shape expectations for
  the new `zcode`/`omp` clients, `test_dispatcher.gd` re-pins the lazy
  handler count at 33.
- **Install-path test** (`plugin/install_test.go`):
  `TestInstallUpgrades41xTo42x` pins the minor-crossing upgrade detection
  (4.1.0 → 4.2.3 reports `Upgraded` and rewrites the addon).
- **D1 self-heal widened to launch-failure BLOCKED reasons**
  (`utils/server_lifecycle.gd`, RS-035): runner-3's slow-replacement replay
  caught the plugin parking at `BLOCKED(no_command)` forever — the fork's
  default environment cannot spawn a Go daemon from the editor (the
  fallback finds no server command), and the recheck whitelist only covered
  `incompatible`/`occupied`. `BLOCKED_RECHECK_REASONS` now also arms
  `no_command` / `launch_failed` / `launch_unproven` /
  `capability_dir_unwritable`, so a CLI/manually started compatible daemon
  arriving later is adopted on the next recheck (5/15/30 s, then 60 s)
  instead of the editor wedging until Restart. Pinned by two new
  `server_lifecycle` suite tests.
- **Known upstream limitation (not forked)**: v4.2.x `filesystem_mutation`
  refuses any move/rename/remove when a single owner-extension file under
  `res://` exceeds 256 KiB (`MAX_FILE_BYTES` — the reference scan reads
  every `.gd/.cs/.gdshader/.tres/...` to find uid/path references, and the
  bounded-read guard fails the whole order). Upstream's own
  `test_project/tests/test_clients.gd` is 329 KiB, so live mutations are
  unusable there too; the RS-030/032/033 scenarios park the oversized file
  out of `res://` for the duration of the mutation steps.
  **Update — partially fixed upstream in v4.3.0 (§23, `#1131` /
  `39ce72f7`).** The blanket refusal is gone for **oversized packed-binary
  owners**: a `.res` / `.scn` above `MAX_FILE_BYTES` is no longer read
  byte-wise at all — its references are enumerated from the engine's own
  dependency records (`ResourceLoader.get_dependencies()` +
  `ResourceUID`), so a move/rename/remove whose only oversized owner is a
  packed binary now goes through. What is **not** fixed: an oversized
  **script or text owner** (`.gd` / `.cs` / `.gdshader` / `.gdshaderinc` /
  `.tscn` / `.tres`) still fails the whole order closed, because such a file
  can name a target in an ordinary string the dependency graph never
  reports. The refusal is at least honest about itself now: it carries the
  new structured code `FILESYSTEM_DISCOVERY_FAILED` (declared in
  `utils/error_codes.gd`, mirrored in upstream's Python
  `protocol/errors.py`) instead of surfacing as an undifferentiated
  `unchanged` / `INVALID_PARAMS`, and the reference scan is paced by the
  observed frame interval (`#1137`), so a large tree no longer stalls the
  editor. The byte bound also moved to where it belongs for a compressed
  container: an `RSCC`-magic `.res`/`.scn` is expanded first
  (`COMPRESSED_MAGIC`) and `MAX_FILE_BYTES` applies to the **expanded**
  payload, not the on-disk bytes. ⇒ **RS-030/032/033 must keep parking the
  file**: the parked `tests/test_clients.gd` is a script owner, not a
  packed binary, so it still trips the fail-closed branch.

## 19. beta.25 requirement batch (6 user requirement docs)

`plugin.cfg` 4.2.3 → **4.2.4**. Six requirement docs landed, each with unit
tests + a `tools/regression-scenarios.md` entry (RS-036…RS-041):

- **`resource create --properties-file`** (`internal/ops/theme_ui_resource_api.go`,
  `internal/cli/ops.go`, RS-037): the `properties` JSON object can come from a
  UTF-8 file (BOM tolerated) — PowerShell 5.1 strips embedded quotes from
  native-program arguments, so the `--properties '{...}'` form was unusable on
  Windows; an explicit `--properties` flag still wins over the file.
- **Non-@tool script Resources instantiate via the placeholder path**
  (`handlers/resource_handler.gd`, same RS): `_instantiate_resource` no longer
  rejects a concrete non-@tool `class_name` Resource with WRONG_TYPE — it
  instantiates the script's native base via ClassDB and `set_script()`s it
  (the editor "create resource" dialog's own path; the PlaceHolderScriptInstance
  holds exported vars and survives ResourceSaver.save). Live-verified in a real
  editor: write → save → reload roundtrip preserves properties and the script
  reference. The required-arg `_init` static guard stays on the real
  (`scr.new()`) path only — placeholders never run `_init`.
- **Editor discovery / attach** (`internal/godot/editors_scan*.go`,
  `internal/cli/status_stop.go`, `internal/cli/launch.go`, RS-036/038/039):
  `status` prints `known_daemons`/`live_daemons` on the failure path too, and
  the hint only suggests `launch` when NO daemon on the machine is alive;
  every known-daemon entry carries `version_relation` (same/newer/older vs the
  bundled plugin); `status --project <dir>` detects an editor that is open but
  connected to no daemon and fails with `EDITOR_OPEN_UNCONNECTED`
  (editor pid + running game + live daemons + a `--attach` suggestion);
  `launch --attach` pins the daemon ports for the project and waits for the
  already-open editor's plugin to connect — spawning nothing, timing out
  loudly with `EDITOR_NOT_CONNECTED`; plain `launch` refuses to double-open
  against such an editor (scan: `--editor` + absolute `--path`, or a
  `--remote-debug`/`--editor-pid` game process backfilling the project for
  `--path ./` forms); `status --prune` deletes dead `daemon-*.json` records.
- **Handshake-rejection visibility** (`internal/bridge/server.go`,
  `internal/daemon/daemon.go`, `internal/cli/rejections.go`, `internal/cli/plugin.go`,
  RS-040): the bridge records every refused v4 handshake (version gate,
  malformed frames, nonce/proof failures, godot-version gate, duplicate
  session) into an 8-entry ring — with peer version, expected version, editor
  pid and project path — and exposes it as `GET /godot-ai/cli/rejections`;
  a v3-era first frame (`type:"handshake"`, the original incident's shape) is
  refused with the peer identity best-effort extracted into the record
  (`legacy_v3_handshake`, `legacyRejectionFrom`) — a beta.18 live replay showed
  peer 3.2.10/pid/project in all three CLI surfaces;
  `PLUGIN_DISCONNECTED(no_active_session)` carries `recent_rejections` +
  a full-editor-restart hint; `status` merges rejections from every live known
  daemon (newest 5) with a hint; `launch`'s timeout envelopes
  (`LAUNCH_TIMEOUT` / `EDITOR_NOT_CONNECTED`) include them; `plugin install`
  probes the daemon and, when a connected session or rejected handshake for
  the project reports an in-memory plugin version different from the freshly
  installed disk version, answers with a `PROJECT_PLUGIN_MISMATCH` warning and
  `next_steps` — installing files never replaces code an already-open editor
  loaded.
- **`update` proxy/diagnostics** (`internal/update/update.go`,
  `internal/cli/update.go`, RS-041): `--proxy <url>` and `--proxy auto`
  (HTTPS_PROXY/HTTP_PROXY env, then the Windows registry system proxy);
  downloads retry 3× with exponential backoff (not on 4xx) and failures carry
  `url`/`http_status`/`content_length`/`bytes_read`/`redirect_host`/
  `proxy_used`/`attempts` plus actionable guidance (explicit-proxy retry or
  manual install); `unexpected EOF` is rendered as an interrupted-at-X/Y-bytes
  message naming the TUN/proxy suspect; `--check` answers availability only;
  a failed download never performs the `.old` rename.
- **Eval single-line loop semantics** (`internal/ops/editor.go`, SKILL.md,
  RS-036): the docs now state the verified GDScript inline-suite behaviour —
  `for i in range(5): k += 1; return k` COMPILES but returns after the first
  iteration (the return is inside the loop body) — and point loops at
  `--code-file`; the previous "fails to parse" claim was wrong. A GDScript
  wrap test pins multi-line loop indentation through
  `_build_eval_script_source`.

- **Attach port re-resolution** (`utils/server_lifecycle.gd`, `plugin.gd`,
  same RS-039): the lifecycle plan captures its http/ws ports once at editor
  startup (`configure()` is one-shot), so a pin written later by
  `launch --attach` was invisible to BLOCKED rechecks — the recheck re-probed
  the stale port forever. A fork patch adds `endpoint_policy_refresher`: before
  `_begin_start_episode` (fresh starts AND rechecks) the plugin re-reads the
  project pin (project file > EditorSettings > default) and merges the
  endpoint fields. Live-verified: a blocked windowed editor adopted the daemon
  minutes after startup (`adopted external server` in the editor log).
  Companion lessons pinned in RS-039: the plugin self-disables in headless
  editors, and WMI quotes argument values which the CLI scan must strip.

Test-hermeticity fixes that landed in the same batch: `resolveDaemonPort`
gained a `daemonReachableFn` seam (the recorded-then-dead-port test used to
fail whenever ANY daemon occupied the real default port — e.g. the user's own
session), and the CLI's record path plumbing (`daemonRecordPath`) goes through
the same `userCacheDir` seam as enumeration (`daemon.PIDFilePath` reads the
real `os.UserCacheDir` directly, so `--prune` testing and the stale-pid
diagnostic were unstubbable).

## 20. beta.26 replay-findings batch (3 requirement docs from the beta.25 replay)

`plugin.cfg` 4.2.4 → **4.2.5**. Three requirement docs produced by the
beta.25 full-registry replay landed, each with unit tests + a
`tools/regression-scenarios.md` entry:

- **Probe-rejection self-report** (`utils/server_lifecycle.gd`,
  `internal/daemon/daemon.go`, `internal/bridge/server.go`, RS-042): a v4
  plugin that judges the daemon major/minor-incompatible at the HTTP probe
  stage self-blocks and NEVER dials the WebSocket, so the daemon's rejection
  ring stayed empty on exactly the live path it was built for ("editor alive,
  daemon alive, `sessions: []` forever"). The plugin now POSTs once per
  (port, daemon instance+version fingerprint) to the new Bearer-authenticated
  `POST /godot-ai/probe-rejection`; the daemon re-judges the version with the
  handshake gate's semantics and records a `probe_version_mismatch` rejection
  (consecutive identical reports deduped so BLOCKED rechecks cannot flush the
  8-entry ring). `recent_rejections`, `status`, `plugin install` and the
  `PLUGIN_DISCONNECTED` error consume it unchanged; the latter two's
  `in_memory_plugin` distinguishes `source:"probe_rejection"` from
  `rejected_handshake`. Only a NEW plugin self-reports — daemons cannot learn
  a peer's version from the bare probe, which is why the report is
  plugin-side and why the beta.24/25 plugin still has to be restarted blind.
- **`--upgrade-daemon` pre/post-upgrade guard split**
  (`internal/cli/launch.go`, `internal/cli/known_daemons.go`, RS-043):
  `shutdownDaemonKeepEditors` now returns the kept sessions' identities, not
  just a count. When THIS project's editor was connected before the swap but
  cannot re-attach within the 75s grace (incompatible in-memory plugin),
  launch no longer fails with EDITOR_OPEN_UNCONNECTED after the fact — the
  daemon replacement already happened, so it reports `status:ok` with
  `daemon_upgraded:true`, `editor_reconnected:false`, the new daemon's
  identity, `kept_editors` and editor-restart `next_steps` (plus
  `recent_rejections` when present). Only a never-connected third-party
  editor still fails closed, and that error now carries `daemon_upgraded` /
  `daemon` / `kept_editors` so "command errored but the side effect landed"
  is self-explanatory.
- **`PLUGIN_DISCONNECTED` carries `in_memory_plugin`**
  (`internal/bridge/server.go`, same RS-042): the no_active_session error
  derives the in-memory plugin versions from the rejection ring (sessions
  are empty by definition in that state), closing the last path where the
  scene was unexplainable from the CLI.

Test-suite hermeticity fix in the same batch (demo/tests, no product code):
the `get_logs` counting tests passed `debugger_errors_root=null`, so the
surfaced-error tracker fell through to the LIVE editor's Debugger Errors tab
— errors promoted during a live game session stayed there past
`project stop` and polluted every absolute-count assertion (+2). The
affected tests now inject an empty synthetic root; the two unguarded
`entry.code` / `entry.run_id` accesses use `.get()` so future residue fails
cleanly instead of aborting the case with a SCRIPT ERROR.

One REAL product bug surfaced by that replay (`utils/surfaced_error_tracker.gd`,
pinned by the strengthened
`test_surfaced_error_tracker_deferred_scan_survives_freed_root`): the #641
freed-root guard `root != null and not is_instance_valid(root)` could never
fire — under Godot 4.7 a freed instance reads as `== null` even through an
untyped Variant (and a typed member read yields null outright), so a tracker
whose injected debugger root was freed silently fell through to the LIVE
editor UI and promoted real errors into test-scoped state. The tracker now
remembers whether a root was ever injected (`_debugger_errors_root_set`) and
treats an injected-but-invalid root as "scan nothing".

## 21. Inline materials, screenshot coordinates and update fallbacks (v0.2.0-beta.1)

`plugin.cfg` 4.2.5 → **4.3.0** (minor). The 2026-09-26 shoot-2d submission
(R-1…R-6) landed as one batch; the plugin-side fork patches are:

- **Inline shader materials** (`handlers/material_handler.gd`,
  `handlers/resource_handler.gd`, `plugin.gd`, RS-046/047/048):
  `material apply-to-node` reads `shader_path` for `type=shader` (a missing
  parameter is `MISSING_REQUIRED_PARAM` with the same wording constant as
  `material create`, instead of silently attaching a `ShaderMaterial` whose
  shader is null), binds the shader BEFORE applying `--props` so
  `shader_parameter/*` and `resource_local_to_scene` resolve through
  `get_property_list()`, and defaults to an inline (never saved to disk)
  material; `material assign --from-node-path` shares the SAME instance with a
  second node (no duplicate; mutually exclusive with `--resource-path`);
  `material set-shader-param` / `material get` accept `--node-path` (an inline
  material has no `resource_path`), with `get` returning the full
  `shader_parameter_values` dict; and the new `resource_set_property` op
  (registered in `plugin.gd`) writes a field on the resource already sitting in
  a node slot, reporting `old_value`/`new_value`.
- **`resource create` snapshot re-query** (`handlers/resource_handler.gd`,
  RS-056): `_apply_resource_properties` re-reads `get_property_list()` once
  when a key is missing from the entry snapshot — applying the shader first is
  what puts `shader_parameter/*` there — and only then falls through to the
  original `PROPERTY_NOT_ON_CLASS` path. The error contract and its
  `valid_properties` list are unchanged; without the re-query the same call
  failed 5/5 while `valid_properties` listed the very key it rejected.
- **Reload diagnostic grading** (`handlers/script_handler.gd`, RS-050):
  editor-async reload jitter is no longer reported as `parse_error`; it is
  downgraded to `level:"info"` + `reload_jitter:true` with
  `reload_pending:true` / `reload_reason:"reload_pending"`, while a CONFIRMED
  parse failure keeps the error level and `parse_error`. The classification is
  a retestable predicate (`_gdscript_parse_failure_confirmed`), and the log
  capture path was split into a static method so the suite can substitute it.
- **`scene open --force-reload`** (`handlers/scene_handler.gd`, RS-051): the
  current scene goes through `EditorInterface.reload_scene_from_path()` (a
  hand-edited .tscn is really re-read on the first call, with no
  `filesystem scan` detour), and the two loading channels became injectable
  seams (`_editor_open_scene` / `_editor_reload_scene`); when the target is not
  the current scene the reply carries a `hint` naming `filesystem scan` and the
  retry instead of a silent `reloaded_from_disk:false`.
- **Screenshot coordinate metadata + node rects**
  (`handlers/editor_handler.gd`, `runtime/game_helper.gd`,
  `debugger/mcp_debugger_plugin.gd`, RS-052): screenshot replies carry
  `canvas_size`/`canvas_scale`/`note` (the game source computes the real window
  ratio inside the game process and sends it over the 9th debugger field;
  editor sources have no window stretch and truthfully report `[1,1]`), and the
  new `game node-screen-rect` read-only game command reports
  `canvas_rect`/`image_rect`/`scale` through a capability dispatch —
  `rect_kind:"bounds"` when the node implements `get_rect` (Control /
  Sprite2D), `origin_only` (transform origin + zero size) otherwise — never a
  fabricated rectangle and never a SCRIPT ERROR. One limit of the new update
  fallback channels is registered in `references/troubleshooting.md` rather
  than papered over: a GitHub secondary rate limit (403 + `Retry-After`, no
  `X-RateLimit-Remaining: 0` header) still reports `UPDATE_CHECK_FAILED`,
  `--tag` only installs a NEWER release (no rollback), and `--zip` verifies the
  file name + SHA256 but not the archive's OS/arch.

## 22. Merged R-1…R-9 requirement batch (unreleased worktree)

`plugin.cfg` 4.3.0 → **4.3.1** (patch). The merged nine-requirement
submission (`godot-ai-cli-requirements-merged-2026-09-27.md`, R-1…R-9)
landed as one batch; the plugin-side fork patches are:

- **`theme stylebox-override --fresh`** (`handlers/theme_handler.gd`, R-2):
  without the flag the node's RESOLVED stylebox for the slot stays the base
  and the patch is applied on top of it, so every visual parameter the patch
  does not mention is inherited silently — that is how a 48x7 pixel-art bar
  ends up with the theme's 6 px corner radius. `fresh: true` starts from a
  blank `StyleBoxFlat` instead (all parameters zeroed, the theme is not
  consulted at all — an unknown/typo'd slot is not an error on either path,
  because without the flag `Control.get_theme_stylebox()` falls back to
  ThemeDB's engine fallback stylebox instead of returning null). The reply
  carries `fresh` next to `overrode_existing`, and the undo action now
  restores the override the node ACTUALLY had before the call (read through
  the portable `theme_override_styles/<slot>` channel) instead of the resolved
  base — undoing a fresh override that had replaced a non-fresh one used to
  land back on the theme's stylebox.
- **`node reset-property`** (`handlers/node_handler.gd`, `plugin.gd`, R-3):
  the inverse of `node set-property` — instead of writing another override it
  writes the property's serialization default, so the NEXT `scene save` drops
  that line from the .tscn and the node falls back to the default the packer
  itself would use (the value stored by the scene's inheritance or instancing
  stack, or the script/class default; `default_source` in the reply names
  which of `inheritance_stack` / `instance_stack` / `script` / `class` was
  resolved). The reply also reports `is_default` / `removed_override` and
  flags a property the inspector has pinned (`_edit_pinned_properties_`,
  which the packer stores no matter the value); a property whose usage lacks
  PROPERTY_USAGE_STORAGE has no serialized override to drop and is refused
  with INVALID_PARAMS rather than corrupting the scene. So "the override is
  really gone" is checkable without re-reading the .tscn. Registered in
  `plugin.gd` as `reset_property`.
- **`game ui-activate`** (`runtime/game_helper.gd`, R-4②): the UI counterpart
  of `game input-action`, which only ever reaches `Input.is_action_*`
  consumers and therefore cannot press a button. The new game command emits
  the target Button's OWN `pressed` signal (and flips `button_pressed` +
  emits `toggled` when `toggle_mode` is on), so a paused `AcceptDialog`'s OK
  button can be exercised in one call — the connected handler runs whatever
  the dialog's process mode is, because no event is synthesized. `node_path`
  names the Control (default: the current GUI focus owner), and a refusal is
  a structured `activated:false` + `reason` in not_found / not_a_control /
  no_focus_owner / disabled / not_visible / unsupported_control rather than a
  signal emission that pretends to be a click (`game input-key` /
  `game input-mouse` stay the paths for a Control that is not a BaseButton).
- **Save/autosave write receipts** (`handlers/scene_handler.gd`,
  `handlers/project_handler.gd`, `utils/resource_io.gd`, R-6 4.2): saving is
  never a single-file write — the editor re-serializes every resource it has
  loaded, which is how hand-written comments vanish from an unrelated
  `.tres`. Both write paths now snapshot the tracked resource-ish files
  (`.tscn`/`.scn`/`.tres`/`.res`/`.material`/`.theme`) immediately before and
  after the write and report `written_paths` (the files the call wrote on
  purpose: the edited scene, or the OPEN scenes for `project run`'s autosave
  window) plus `resaved_resources` (the ones re-serialized or newly created as
  a side effect, with the explicit list removed), and
  `write_track_truncated: true` when the walk hit its entry cap, which makes
  `resaved_resources` a partial result (`written_paths` stays exact).
  `--autosave=false` reports both empty, because nothing was written.
  Detection is size+mtime based (second-granular
  `FileAccess.get_modified_time`), so a same-second
  same-size rewrite is not detected — `filesystem snapshot` /
  `filesystem changed` is the byte-provable channel for that case.

A 4.3.0 project still connects to this build: the plugin↔daemon handshake
tolerates a patch-level drift and flags the session `plugin_stale` (§12) until
`plugin install --project <dir>` plus a full editor restart. The new hunks are
tagged in-source with their requirement — R-2/R-3/R-4② carry the standard
`godot-ai-cli fork patch` marker (so the header's grep still audits them), and
the R-6 4.2 write-tracking helpers use the `需求 R-6 4.2` tag.

The rest of the batch adds no `plugin/godot_ai/` divergence and is listed here
only so this entry stays auditable against the submission: `--content-file`
(R-1), the local `image find-color` / `tilemap find-by-color` reverse lookups
and `tilemap render`'s `origin` / `cell_px_size` metadata (R-5), the `update`
stale-`.old` fallback with `locked_by` / `next_steps` error data (R-7), the
release-time skill ops-count rendering (R-8) and the `status` rejection
lifecycle fields with hint gating (R-9) all live in the Go CLI/daemon or in
the skill docs — none of them touches a file under `plugin/godot_ai/`.

## 23. Upstream v4.3.0 sync (unreleased worktree)

`plugin.cfg` 4.3.1 → **4.3.2** (patch). This is the entry that supersedes every
version number above: the fork's base is now upstream **v4.3.0**, the page
title and `## Syncing with upstream` step 1 name it, and §18's "known upstream
limitation" note carries an update because v4.3.0 changed part of that
behaviour. §21/§22 are left exactly as written — they record what those two
batches did at the time and are not statements about the current tree, so the
`4.3.0` / `4.3.1` inside them stays.

Sync shape: a per-file three-way merge with `base` = upstream **v4.2.3**
(`f58314d`, the tree the fork was last synced to), `ours` = fork HEAD,
`theirs` = upstream **v4.3.0** (`b82b5c5`, upstream CHANGELOG dated
2026-10-03). 17 upstream commits (`#1121`…`#1145`) touch **26 files under
`plugin/godot_ai/`, all `M`** — no additions, deletions or renames — so the
whole sync is line-level, and the sentinel pass could classify every file:
`SENTINEL-OK A=7 B=18 C=1`, 109 fork hunks of which 103 sit behind a marker
and 6 were proven fork-private by grepping both upstream trees.

State on disk: **nothing is committed.** The fork repository is `godot-ai-cli/`
(its own `.git`, branch `main`); this round made no commit, tag or push, so
`HEAD` is still `d41426d` (untagged) and every path `git status --porcelain`
reports there is an unstaged ` M`. Read that list by *scope*, not as a running
total: the **merge + review-fix set is 29 paths** — the 26 `plugin/godot_ai/**`
files, this document, and the two smoke scripts `script/smoke-e2e.sh` /
`script/smoke-concurrent.sh` — while the same round's release-notes rewrite adds
`RELEASE_NOTES.md` as a **30th** uncommitted path (a separate deliverable, not
part of the merge). The tree held exactly those 30 paths when this paragraph was
written (2026-10-12), and any later edit moves the number — which is why the
anchor here is the set's scope rather than a count to re-check.
(`script/smoke-concurrent.sh` joined the set in the post-review fix round, which
corrected the same stale `settings_restored` stop-phase expectation there as in
the e2e script; the 26 / A=7 / B=18 / C=1 figures above describe the merge itself
and are unaffected.) One trap worth recording: the
*workspace root* is a separate repository whose `.gitignore` is `*` (everything
ignored), so a `git status` run from there prints nothing and proves nothing —
`cd godot-ai-cli` first.

### 23.1 A/B/C — how each of the 26 files was handled

- **A (7) — fork-marked, three-way merged**: `runtime/game_helper.gd` (40
  markers), `utils/server_lifecycle.gd` (25), `handlers/node_handler.gd` (16),
  `mcp_dock.gd` (15), `client_configurator.gd` (4),
  `runtime/game_logger.gd` (3), `utils/port_resolver.gd` (1).
- **B (18) — byte-identical to upstream v4.2.3, so mirrored verbatim from
  v4.3.0**: `clients/_base.gd`, `_cli_finder.gd`, `_cli_strategy.gd`,
  `_dsh_strategy.gd`, `_json_strategy.gd`, `_path_template.gd`,
  `_toml_strategy.gd`, `_yaml_strategy.gd`, the shims `cline.gd`,
  `kilo_code.gd`, `roo_code.gd`, `vscode.gd`, `zed.gd`, `zoo_code.gd`, plus
  `handlers/filesystem_mutation.gd`, `utils/client_mutation_lock.gd`,
  `utils/error_codes.gd` and `utils/transport_capability.gd`. That the fork
  has never forked this half of the tree is what makes the merge cheap — and
  it is also why the Flatpak divergence in §23.6 is a *new* gap rather than a
  merge artifact.
- **C (1) — `plugin.cfg`**: fork-owned; only `version` moved (C4).

### 23.2 The four conflicts, and how each was decided

Four files conflicted in the dry run; the other 22 merged clean.

- **C1 — `handlers/node_handler.gd`, 9 lines (mechanical).** Both sides wrote
  `var prop_hint: int = PROPERTY_HINT_NONE` plus a hint-string slot: ours
  inferred it (`var prop_hint_string := ""`), upstream made it explicit
  (`var prop_hint_string: String = ""`) via `#1132`. Decision: keep the fork's
  marker comment, take upstream's explicit type — identical semantics, and the
  next sync stops conflicting at that line.
- **C2 — `handlers/node_handler.gd`, 434 lines (both sides appended at the
  same point).** Not a real overlap: the fork's `reset-property` /
  `_node_ref_display` additions and upstream's Node-typed value work
  (`_resolve_node_value`, `_node_matches_hint`, `_serialize_slot`, `#1144`)
  live in different functions. Decision: keep **both** sets.
- **C3 — `runtime/game_helper.gd`, 13 lines, the one blocking conflict.**
  v4.2.3 built the eval script source from inline concatenation; the fork and
  upstream (`#1129`) independently extracted it into a function with the same
  name but a different shape — instance vs `static`, `(code, run_fn)` vs
  `(run_fn, code)`, `"func execute():"` vs `"func execute() -> Variant:"`, no
  annotation vs `@warning_ignore("untyped_declaration")` on the user function
  header. A naive merge leaves **two definitions of
  `_build_eval_script_source`**, which GDScript rejects at parse time, so the
  plugin would not load and every gate would fail. Decision: fuse into ONE
  `static func _build_eval_script_source(run_fn: String, code: String) ->
  String` that keeps upstream's signature and body shape while retaining the
  fork's `_rewrite_dollar_refs` rewrite and `_SN_HELPER_SOURCE` injection; the
  single call site in `_handle_eval` passes `(run_fn, code)`. A whole-tree
  duplicate-definition scan confirms no other same-name collision.
- **C4 — `plugin.cfg`.** Fork-owned version, no other key: 4.3.1 → **4.3.2**.

### 23.3 What landed

- **Flatpak / sandbox support — the round's dominant theme** (`#1138` start the
  server inside a Flatpak/Steam sandbox, `#1139` configure clients from and for
  Flatpak, `#1140` refuse to configure an unreachable client from a Flatpak
  editor, `#1133` launcher-lookup diagnostics): `client_configurator.gd`, the
  whole `clients/` layer including `_path_template.gd`'s environment
  passthrough list, and `utils/transport_capability.gd`.
- **Server lifecycle and process identity** (`#1134`): `utils/server_lifecycle.gd`
  and `utils/port_resolver.gd` now report process-identity diagnostics instead
  of guessing at a stale port.
- **Node editing** (`#1132` reparent instanced owners, `#1144` Node-typed value
  resolution, `#1145` Node-typed export assignment): `handlers/node_handler.gd`
  resolves a `Node`-typed property to and from a scene path, so an agent sets
  and reads `/Main/Player` rather than Godot's object repr.
- **Runtime eval and logging** (`#1129` the extracted
  `_build_eval_script_source` with `-> Variant` and the untyped-declaration
  suppression, `#1130` a bounded queue for the detached game logger):
  `runtime/game_helper.gd`, `runtime/game_logger.gd`.
- **Filesystem discovery** (`#1120` the new `FILESYSTEM_DISCOVERY_FAILED` code
  plus a frame-count deadline, `#1131` no more blanket binary refusals, `#1137`
  pacing by the observed frame interval): `handlers/filesystem_mutation.gd` and
  `utils/error_codes.gd` (+5/−0). The behavioural half of this is annotated at
  §18 — it **partially** fixes the 256 KiB limitation recorded there.
- **Dock** (`#1121`/`#1122` server-version label restyle, writing only what
  changed): `mcp_dock.gd`.
- **Nothing behavioural in `plugin/godot_ai/`** from `#1135` (telemetry
  batching — telemetry is stripped in this fork, §1), `#1136` (dependency
  bump), `#1141` (`Tool.input_schema` test fix), `#1142` (nightly CI log
  retention) and `#1143` (prepare 4.3.0).

### 23.4 Re-audit of the four brittle interfaces

Checked before merging, because each one would have turned the sync into a
breaking change rather than a patch:

- **(a) WebSocket handshake frames — unchanged.** The files that carry the
  format, `plugin/godot_ai/connection.gd` and `plugin.gd`, are byte-identical
  between upstream v4.2.3 and v4.3.0, and none of the 26 changed files is a
  handshake file. No adapter needed.
- **(b) capability record format — unchanged.** The GDScript key list
  (`version`, `http`, `websocket`, `instance_nonce`) appears in the diff as
  context lines only, and no added or removed Python line touches the record
  schema. Both sides keep reading each other's record. What *did* change is
  where Linux looks for the file — see §23.6.
- **(c) error codes — one addition, no renames.** Exactly one new member,
  `FILESYSTEM_DISCOVERY_FAILED`, with the same literal and the same 4-line
  comment on both sides (`utils/error_codes.gd`, upstream
  `protocol/errors.py`); no code was renamed, removed or reused. The Go side
  passes codes through without enumerating them, and
  `internal/ops/parity_test.go`'s `TestErrorCodeParity` is one-directional
  (bridge→plugin, via `cliSideOnly`), so a plugin-side addition cannot fail it.
  RS-067 pins that the new code is not swallowed into `INTERNAL_ERROR`.
- **(d) Godot version gate — unchanged.** `MIN_GODOT_MAJOR := 4`,
  `MIN_GODOT_MINOR := 7` and the predicate
  `major == MIN_GODOT_MAJOR and minor >= MIN_GODOT_MINOR` are untouched
  (upstream `plugin.gd` is byte-identical between the two tags), so the
  "Godot 4.7+" documentation stays correct.

### 23.5 Why the plugin pin is 4.3.2, and what a stale plugin sees

§21 took the plugin to 4.3.0 and §22 to 4.3.1 for *fork* batches, and then
upstream shipped its own 4.3.0 — three trees would have claimed the same patch
line. The merge therefore lands one patch above the tag it absorbed:
**4.3.2**, taken from the `plugin.cfg` that the CLI reads for `-v` and
`status`.

A project still carrying a 4.3.0 or 4.3.1 plugin connects to this daemon: the
handshake tolerates patch-level drift and flags the session `plugin_stale`
(§12) until `plugin install --project <dir>` plus a full editor restart. A
4.2.x or 3.2.x plugin is still refused as a `minor` / `major` mismatch
(`internal/bridge`), and the same `plugin.cfg` is what the install path uses
to detect the upgrade.

### 23.6 Known divergence — Linux/Flatpak capability directory (Go side not aligned)

Upstream v4.3.0 taught the plugin, inside a Flatpak sandbox, to look for the
capability record where the *host* would see it. Fork side, now mirrored
verbatim: `utils/transport_capability.gd`'s `path_for_http_port()` resolves
Linux through `linux_config_home(_flatpak_info())`, and
`linux_config_home_variable()` returns `HOST_XDG_CONFIG_HOME` when the sandbox
shares the host config directory (`flatpak_shares_config_home()`, reading
`/.flatpak-info`), otherwise `XDG_CONFIG_HOME`, otherwise `$HOME/.config`.

The fork's own Go daemon does not know that rule:
`internal/capability/capability.go` reads the sandbox-local
`XDG_CONFIG_HOME`, and `HOST_XDG_CONFIG_HOME` appears nowhere on the Go side.
So under a Flatpak editor that shares the host config directory the plugin
publishes and looks for
`HOST_XDG_CONFIG_HOME/godot-ai/capabilities/http-<port>.json` while the daemon
writes `XDG_CONFIG_HOME/godot-ai/capabilities/...` — the two sides can miss
each other's record even though the record itself is byte-compatible. Windows
is unaffected (both sides use `%LOCALAPPDATA%\godot-ai\capabilities`, and an
override is refused by each), which is why this did not block the sync.

**Status: registered, not fixed.** Aligning the Go side is a separate
requirement, deliberately out of scope for a plugin sync — RS-068 carries the
repro and the acceptance criteria.

### 23.7 Known gap — marker coverage of the untouched files

The promise in the header ("the behavioral patches are marked … `grep -rn
"godot-ai-cli fork patch" plugin/godot_ai` audits them") holds for the 7 files
this round merged, but not across the whole tree. 23 `.gd` files differ from
upstream v4.3.0, are not part of this sync, and are unevenly attributed:

- 9 files are fully attributed — every diff hunk sits behind a marker; 7 of
  them use only the canonical `godot-ai-cli fork patch` form
  (`handlers/shader_handler.gd`, `handlers/tileset_handler.gd`,
  `handlers/visual_shader_handler.gd`, `testing/test_runner.gd`,
  `utils/client_job_owner.gd`, `utils/mcp_server_state.gd`,
  `utils/server_version_check.gd`) and 2 more (`plugin.gd`,
  `debugger/mcp_debugger_plugin.gd`) also rely on short-form markers.
- 14 files carry at least one hunk with no marker in any form: 43 hunks under
  the looser rule (canonical or short-form), 48 under the strict canonical-only
  rule.
- 3 files have no marker anywhere despite real fork content:
  `handlers/material_handler.gd` (16 unattributed hunks — the §21
  inline-material work), `handlers/script_handler.gd` (3) and
  `utils/resource_io.gd` (1). `telemetry.gd` is *not* a counterexample: it is
  the §1 whole-file rewrite, whose body says "STRIPPED in the godot-ai-cli
  fork" — the exception the header already documents.
- Short-form markers (`# fork 补丁（需求 …）`) still exist in
  `handlers/editor_handler.gd`, `debugger/mcp_debugger_plugin.gd` and
  `plugin.gd`, and the merge deliberately did **not** normalize them: touching
  untouched files to restyle comments would bloat a diff whose whole value is
  being reviewable. Five fork-only additions are worth naming too, because they
  can never appear in an upstream diff at all:
  `handlers/spriteframes_handler.gd` and
  `utils/{cli_daemon,fork_config,port_pins,version_compat}.gd`.

**Status: registered, not fixed.** This is historical legacy from §16–§22, not
something this sync introduced; normalizing it is its own TODO with its own
review — RS-069.

### 23.8 Deliberately not synced

Upstream v4.3.0 also changed files outside the plugin: `docs/**`, `AGENTS.md`,
`CHANGELOG.md`, `README.md`, `.github/workflows/nightly-diagnostics.yml`,
`pyproject.toml`, `script/runtime_qualification.py`, `src/godot_ai/` (protocol,
transport, telemetry, runtime dependency and node tool modules) and both test
trees. None of it is in the fork's scope — the fork ships a Go CLI/daemon and
an in-editor plugin, not the upstream Python server — so nothing there was
merged, and the audit's Linux/Flatpak finding only reaches the fork through
§23.6.

### 23.9 Version-reference audit

`grep -rn '4\.3\.[012]' godot-ai-cli godot-ai-skill` was run after the merge; every
surviving `4.3.0` / `4.3.1` hit is one of the following, and none of them is a
stale *current-version* pointer:

- `plugin/godot_ai/plugin.cfg` — `4.3.2` (C4); no `4.3.0` / `4.3.1` remains.
- `docs/fork-patches.md` — §21 (`4.2.5 → 4.3.0`) and §22 (`4.3.0 → 4.3.1`) are
  per-batch history and keep their numbers verbatim; §23 declares 4.3.2 current.
  The page title, the base-version line, the opening blockquote and
  `Syncing with upstream` step 1 now say upstream **v4.3.0** — that is the *base*
  axis, which moves independently of the plugin's own patch level.
- `RELEASE_NOTES.md` — a release body, never a version pointer, and it differs
  by copy: the **committed** copy is the released `v0.2.0-beta.1` body (tag
  `v0.2.0-beta.1` → `65d1b5e`), which records plugin 4.3.0 as shipped; the
  **worktree** copy is the still-unreleased `v0.2.0-beta.2` body (this round is
  uncommitted, no tag at `HEAD`) and pins **4.3.2** — its `4.3.0` / `4.3.1`
  occurrences are the upstream base axis and the 4.3.0 → 4.3.1 → 4.3.2 upgrade
  path, not a current-version claim. (An earlier revision of this bullet read
  the file as the released 4.3.0 body: true of the committed copy, stale for the
  rewritten one.) The audit verdict is unchanged.
- `internal/bridge/bridge_test.go` and `bridge_rejections_test.go` —
  `"plugin_version": "4.3.0"` is a deliberate fixture that *must* differ from
  `testVersion` (`4.2.5`) to exercise the minor-mismatch rejection path; changing
  it to 4.3.2 would silently disarm that test.
- `script/smoke-e2e.sh` — one comment naming v4.3.0 as the sync that absorbed
  suites; the counts beside it are live values owned by the suite refresh.
- `godot-ai-skill/` — zero occurrences of `4.3.0`, `4.3.1` or `4.3.2`, so no edit
  was needed there.

## 24. Upstream v4.4.1 sync (unreleased worktree)

`plugin.cfg` 4.3.2 → **4.4.2**. This entry supersedes §23's current-version
pointers without rewriting its history. The merge axes are `base` = upstream
**v4.3.0** (`b82b5c519b1b17228f70d8effce1626f391bd1dd`), `ours` = fork HEAD
`45406aa7ed5deed98754351e203c856d0d0babbe`, and `theirs` = upstream
**v4.4.1** (`643c64f3edf984a9668b3043f4d20ebb2bbec6b6`). The final upstream
compare contains 91 commits and 218 files; the plugin subset is 61 paths:
**A=17, B=31, new=12, C=1, deleted=0**. No commit, tag, push or release is part
of this worktree.

### 24.1 A/B/C — exact merge classification

- **A (17) — fork and upstream both changed; three-way merged:**
  `client_configurator.gd`; `debugger/mcp_debugger_plugin.gd`;
  `handlers/{editor_handler,material_handler,node_handler,project_handler,resource_handler,scene_handler,script_handler,theme_handler,tileset_handler}.gd`;
  `mcp_dock.gd`; `plugin.gd`; `runtime/game_helper.gd`;
  `testing/test_runner.gd`; `utils/{client_job_owner,resource_io}.gd`.
- **B (31) — ours still matched upstream v4.3.0 byte-for-byte, so the v4.4.1
  file was mirrored:** `clients/{_base,_json_strategy,_registry,pi}.gd`;
  `handlers/{_node_validator,animation_handler,animation_values,audio_handler,autoload_handler,camera_handler,control_draw_recipe_handler,csg_handler,curve_handler,environment_handler,filesystem_handler,filesystem_mutation,gridmap_handler,material_presets,navigation_handler,particle_handler,physics_shape_handler,physics_shape_refresh,signal_handler,texture_handler,tilemap_handler,ui_handler}.gd`;
  `runtime/validation_logger.gd`;
  `utils/{path_validator,screenshot_encode,update_activation_runner,uv_resolution_policy}.gd`.
  B is a per-file classification, not permission to ignore dependencies:
  `_registry.gd` needs the new Qoder descriptors, `filesystem_handler.gd` needs
  the staged helpers in `resource_io.gd`, and `uv_resolution_policy.gd` needs
  the new `plugin.cfg` cutoff.
- **New (12) — six upstream `.gd` files plus their six `.uid` sidecars:**
  `clients/{qoder,qoder_cn}.gd`, `handlers/{animation_tree_handler,audio_bus_handler}.gd`,
  and `utils/{client_repair_ownership,resource_builders}.gd`. There were no
  same-path fork files to displace.
- **C (1) — `plugin.cfg`:** fork-owned version 4.4.2 plus upstream
  `dependency_cutoff="2026-11-03T00:46:44Z"`.
- The ten fork-only files (`handlers/spriteframes_handler.gd` and
  `utils/{cli_daemon,fork_config,port_pins,version_compat}.gd`, with their
  sidecars) stayed byte-identical. Upstream deleted or renamed nothing, so the
  installer's known no-deletion limitation is not triggered by this delta.

### 24.2 Nine conflicts across seven files

Ten A files merged without a conflict. The other seven contained nine conflict
hunks; each resolution preserves both sides rather than selecting a whole file:

- `material_handler.gd`: kept the fork's inline `shader_path` behavior while
  taking upstream's non-editable-instance write refusal.
- `resource_handler.gd`: upstream now refreshes property metadata between
  setters; that loop subsumes the fork's missing-key re-query without dropping
  nested-constructor or overwrite protections.
- `scene_handler.gd`: kept fork `force_reload`/disk-mtime behavior and added
  upstream `SceneTabs` plus non-undoable, explicit-discard `close_scene`.
- `script_handler.gd`: both registered-script validation calls pass the real
  source path, while the fork's diagnostics and reload handling remain.
- `tileset_handler.gd`: exactly one `_connection` field and one `_init`; the
  fork physics-write guard and upstream atlas builder share that connection.
- `plugin.gd`: both fork `reset_property` and upstream
  `set_editable_children` are registered, with no duplicate lazy command.
- `game_helper.gd`: upstream held-mouse `buttons` state is fused with the
  fork's coordinate/eval/input patches; both mouse paths still report
  `affects_mouse_position:false` where synthetic motion does not move the OS
  cursor.

The merged tree has zero conflict markers, zero duplicate command
registrations, 206 wire commands, and 35 actual `register_lazy_handler` calls
(36 text occurrences including the parser-test comment). The 11 fork-only ops remain
registered once each. Four new ForkConfig markers keep upstream automatic
client repair's UI, setting key, worker and `_process` driver disabled in the
fork; the upstream descriptors and repair code remain present and compilable.

### 24.3 Go CLI surface and behavior landed with the plugin

All **31 new upstream plugin commands** have one typed CLI op each. The binary
now reports **217 ops**, with `InternalOnly=3` and all 11 fork-only CLI ops
retained. The new surface covers scene close, editable children, import
settings, resource patching/SpriteFrames, AnimationTree/libraries, audio buses
and TileSet atlas creation. `game input-mouse` adds `buttons`; cinematic
screenshots add paired `width`/`height`, `save_to` and `overwrite`;
`filesystem import-set` and `reimport` have 120-second wait budgets. A timeout
does not cancel native Godot import work.

The Go readiness gate mirrors the single upstream exception: only
`run_project` may pass a successfully re-probed live `playing` state to reach
its already-running no-op. Failed probes, `importing`, and every other playing
write still fail closed; playing errors can carry fresh `game_status`. The
authenticated transport remains protocol v2. No connection, capability,
handshake or error-code-constant migration was introduced by this sync.

### 24.4 Why 4.4.2, and the required editor migration

The fork continues §23.5's rule of landing one patch above the absorbed
upstream tag: **fork plugin 4.4.2 contains upstream v4.4.1 plus fork patches**.
It must not be described as byte-identical upstream 4.4.1. The cutoff key is
upstream metadata and stays verbatim even though the normal fork runtime is
the Go daemon rather than uv/Python.

Moving an existing project from 4.3.x to 4.4.2 crosses the major.minor
handshake boundary. Install the bundled plugin, then fully restart the editor;
patch-level `plugin_stale` tolerance does not make a running 4.3 plugin
compatible with a 4.4 daemon. A running editor keeps its old in-memory scripts
until that restart even after the on-disk files are replaced.

Upstream's 4.3.0→4.3.1 self-update workaround for projects that treat untyped
declarations as errors is not a fork migration step: the fork has no in-editor
self-updater. The typed-loop runner fix itself is nevertheless included.

### 24.5 Tests absorbed during the v4.4.1 stage

The workspace-only `demo/tests` absorbed all 48 upstream additions and 35
refresh/merge files. Static counting at that stage gave **102 suites / 3183
tests**. The subsequent t11 isolated run measured the same discovery, with 14
failures, 71 skips and 20143 assertions; those failures drove the repair batch,
not a weakened test baseline.

Fork-specific coverage remained intentional: dispatcher 35, no duplicated
editor rename, handoff coverage from both histories, and five conditional
client-repair skips (four worker plus one UI). The t23 run later verified the
repaired v4.4.2 tree with **102 suites / 3186 tests and zero failures**; §25.4
holds the final headless and windowed evidence.

### 24.6 Known divergences and deliberately unsynced Python surface

- **Linux/Flatpak remains registered, not fixed.** §23.6 and RS-068 still
  apply: the plugin can use host `HOST_XDG_CONFIG_HOME` while the Go daemon
  reads sandbox `XDG_CONFIG_HOME`. This sync does not claim to close that gap.
- **The historical marker-coverage gap remains.** §23.7 and RS-069 are still
  the ownership audit for files outside this merge; this round did not reword
  untouched history merely to improve marker counts.
- **Upstream Python/server/release machinery was not merged.** `pyproject.toml`,
  `src/godot_ai/**`, upstream workflows, dependency-cutoff scripts, release
  qualification and Python package pins do not become fork runtime
  dependencies. The fork still ships the Go daemon and removes telemetry.
  Upstream GDScript suites were ported to the workspace demo instead of
  importing the Python test runner.
- **Generator wording resolved and reviewed:** t16 updated the op-table source
  and mechanically regenerated both catalogs; t18 reviewed the result. The
  generated prose now says `--full-res` / `max_resolution=0` removes only the
  requested longest-edge cap, while inline PNGs can still be downscaled to the
  MCP/SSE byte budget. Use cinematic `save_to` for the full-size file.

### 24.7 Version and release-boundary audit

At the end of that stage, active pointers named upstream **v4.4.1** and fork plugin **4.4.2**. Historical
sections keep their original 4.1/4.2/4.3 numbers. `RELEASE_NOTES.md` was not
changed and no release is authorized by this sync. Installed skill copies are
not replaced; only the source skill and its repository snapshot are updated.
The remaining release gate is the isolated real-editor replay, followed by a
measured baseline update and independent review—not a static file count alone.

## 25. Upstream v4.4.2 sync and repair batch (unreleased worktree)

`plugin.cfg` 4.4.2 → **4.4.3**. The upstream axes are **v4.4.1**
(`643c64f3edf984a9668b3043f4d20ebb2bbec6b6`) → **v4.4.2**
(`423954f4314e250fa2602525d461debc91b1a173`). The release compare has 16
commits and 22 modified files, with no additions, deletions or renames. Only
six files are in the plugin; there are **no new ops**, wire-protocol changes,
error-code changes or Go dependency changes.

### 25.1 A/B/C — the six plugin files

- **A (3) — three-way merged around fork patches:**
  `client_configurator.gd`, `mcp_dock.gd`, and `utils/port_resolver.gd`.
  The dock's ForkConfig early exits still precede the new uv UI decisions;
  client repair and the external-daemon path remain gated.
- **B (2) — mirrored exactly from upstream v4.4.2:**
  `clients/_json_strategy.gd` (commented OpenCode JSONC tiers are readable but
  never rewritten when that would drop comments) and
  `utils/uv_resolution_policy.gd` (explicit interpreter range, uv version
  parser/minimum, and previous-launch policy migration).
- **C (1) — `plugin.cfg`:** fork-owned **4.4.3**, upstream
  `dependency_cutoff="2026-11-16T18:00:00Z"`, and new
  `python_request=">=3.11,<3.15"`. The one-patch-above rule avoids claiming
  that this tree is byte-identical to upstream 4.4.2.

The normal fork runtime is still the Go daemon. The Python interpreter range,
uv 0.9.25 minimum warning, FastMCP/Pydantic/websockets pins and release
qualification changes do not become new Go runtime dependencies. Dormant
upstream launch/client code remains compilable without enabling the fork's
closed client UI or workers.

### 25.2 #1249 ancestry fix plus the Windows listener repair

Upstream #1249 changes `_windows_process_snapshot_script`: a CIM parent created
later than its child is treated as a reused PID and the parent link is cut; the
same rule applies when CIM lacks the row and Get-Process supplies StartTime.
This only shortens ancestry and cannot add a brand match. A same-age cycle still
fails as `lineage_cycle`.

That fix does **not** address t24's listener evidence. The separate t29 repair
keeps netstat as the first query, but when a known snapshot omits the target it
uses `can_bind_local_port`: a successful bind proves the fast free path, while a
failed bind invokes the shared Get-NetTCPConnection fallback. Visible listeners
(including wildcard rows) return before binding; supplied UNKNOWN snapshots stay
UNKNOWN and do not trigger another global query. Lifecycle probes alone request
the bind-gated path, so port selection over a shared snapshot does not spawn a
PowerShell query per candidate. The two independent fixes are both present in
`port_resolver.gd`; neither was used to overwrite the other.

### 25.3 Approved fixes retained in the final tree

- **Node ownership:** `writable_error` now applies the Editable Children refusal
  only when an owner has a non-empty `scene_file_path`, i.e. a real PackedScene
  instance. Ordinary local owner chains remain writable; ancestor walking and
  `structure_error` are unchanged. Existing node-reference cases and the real
  instance suite are the two sides of the regression boundary.
- **Readiness probe shape:** the internal `get_editor_state` probe sends an
  explicit empty `map[string]any{}`, not nil/`params:null`. The only playing
  exception remains `run_project` after a successful live playing probe. Strict
  bridge and daemon mocks now reject nil params, closing the former false-green
  seam; failed probes and other playing writes still fail closed.
- **Handoff test synchronization:** the fork retry test invokes the production
  `_reprobe_after_update` callback directly instead of awaiting real timers. It
  still checks episode consumption, a fresh PROBE, amber/red presentation, and
  that a stale episode after stop cannot resurrect the run. Production timer
  wiring was not removed.
- **Full-res wording:** §24.6 records the completed t16/t18 fix. `max_resolution=0`
  removes only the requested longest-edge cap; inline PNGs remain subject to the
  MCP/SSE byte budget, and cinematic `save_to` preserves the full-size file.

### 25.4 Test absorption and evidence boundary

The v4.4.2 test increment has no new suite, UID or fixture path. Four files were
mirrored (the two attach fixtures, `test_client_attach_config.gd`, and
`test_uv_resolution_policy.gd`); `test_plugin_lifecycle.gd` was three-way merged
so the new `python:""` previous-policy expectation did not overwrite the fork's
synchronous handoff test.

Static counting and the t23 pristine headless run both measured **102 suites /
3186 tests**: client-attach 56→57 and uv-policy 9→11. The full run passed 3115,
failed **0**, skipped 71, reported 20263 assertions and 35587 ms, and had no
load errors. The five conditional client-repair skips (four worker + one UI)
are included in those 71 skips. RS-070…RS-080 now carry the measured replay
results rather than unrun placeholders.

The same t23 evidence separates headless repair checks from windowed proof:
node 230/230 and instance 20/20, handoff three stable runs, the four Windows
listener cases three times each, and v4.4.2 ancestry/uv/attach all passed;
windowed readiness no-op, ordinary-write refusal, real PNG dimensions,
projection and held-mouse behavior also passed. Evidence root:
`.replay-lanes/lane-1/out/t23-final-v442/`. The old t11 14 failures are resolved
in that scope, not merely hidden by skips.

The smoke baseline was updated to 102/3186 after that run. The post-update t34
smoke then passed with exit 0 and **PASS=11 / FAIL=0**. Its full run measured
102/3186, 3116 passed and 70 skipped in 34858 ms, with no failures/load errors
and byte-identical EditorSettings. The one-skip difference from t23 pristine
(70 vs 71) is environment drift, not a new fixed skip baseline. Evidence:
`.replay-lanes/lane-1/out/t34-smoke-baseline/`.

### 25.5 Version/migration boundary and excluded main work

Active pointers are upstream **v4.4.2** and fork plugin **4.4.3**; §24 remains
the v4.4.1/4.4.2 history. This is still the 4.4 major.minor line, so patch drift
is accepted and marked `plugin_stale`, but replacing files does not reload the
running editor's scripts. Run `plugin install --project <dir>` and fully restart
the editor to load the new plugin. No new Python/uv installation requirement is
imposed on the ordinary Go-daemon path.

Main's #1260 (re-adopting a running game from the activity beacon after a plugin
reload) is not in the v4.4.2 release compare and is deliberately excluded from
this batch. Release preparation now includes the beta.3 `RELEASE_NOTES.md` body
and the measured demo/smoke baseline. No commit, tag, push, release or
installed-skill replacement is part of this worktree.

## 26. Upstream v4.6.2 sync (v0.2.0-beta.4)

`plugin.cfg` 4.4.3 → **4.6.3** (upstream **v4.6.2** + 1 patch on the fork side).
Release tag for the CLI/daemon/skill release carrying this tree: **v0.2.0-beta.4**
(GitHub prerelease — `release.yml` sets `prerelease` from the `-` in the tag name).
This entry supersedes every earlier current-base and current-plugin pointer while
leaving §1–§25 verbatim as history. Authenticated transport stays WS **protocol
2** (`auth_hello` → `auth_challenge` → `auth_response` → `handshake_ack`, HMAC
capability proofs) and engine support stays **Godot 4.7+** (`MIN_GODOT_MAJOR=4`,
`MIN_GODOT_MINOR=7` — 4.5/4.6 and 5.x fail closed on both ends).

### 26.1 Baseline, release span and excluded `main` work (#1440)

- **Merge axes**: `base` = upstream **v4.4.2** (`423954f4314e250fa2602525d461debc91b1a173`);
  `ours` = fork HEAD `8df863d9e7f38c3bc03d31b3f243f89c008d8e81` (`v0.2.0-beta.3`,
  plugin 4.4.3); `theirs` = upstream **v4.6.2** release tag (lightweight tag per
  upstream tag object), commit **`a41fa126cc115ce23837bbf26101751bc0d6924a`**
  (released **2026-12-15**). Reference trees were fetched file-by-file at exact
  tree SHAs (`.replay-lanes/_upstream/{v4.4.2,v4.6.2,main}`).
- **Span**: 7 upstream releases after v4.4.2 — **4.5.0, 4.5.1, 4.5.2, 4.5.3,
  4.6.0, 4.6.1, 4.6.2** (2026-11-16 → 2026-12-15). Upstream plugin file count went
  325 (v4.4.2) → 345 (v4.6.2): **+20 added, 0 deleted, 0 renamed away** — so the
  installer's known no-deletion limitation is not triggered by this sync.
- **Excluded unreleased upstream `main`**: HEAD `2e4e5605e6d300d8b9ba4fdef4e965e299128f25`
  (2026-12-19, PR **#1440**) is deliberately **not** merged:
  - Compared with tag `v4.6.2`, `plugin/addons/godot_ai/` differs in only **two**
    files: `plugin.gd` and `telemetry.gd` — blocking-start auto-recovery telemetry
    accounting (`_report_lifecycle_block` telemetry parameters gaining a `details`
    dict and `_auto_recovery_episode` accounting, plus a two-argument
    `record_pending_server_start_blocked(state_name, {...})` call). Fork telemetry
    is disabled as a whole-file no-op (§26.3), so that plugin delta has zero
    user-visible effect in this fork; taking `main` would forfeit release-tag
    qualification for telemetry-only churn.
  - PR #1440's other half — the filesystem mutex queue — lives in upstream's
    **Python server** `src/` (`src/godot_ai/`), which the fork never ships or runs
    (the Go daemon replaces it). Our `telemetry.gd` `record_pending_server_start_blocked`
    signature still accepts an optional second `Dictionary = {}` parameter so it
    compiles and stays a no-op against either arity.

### 26.2 Exact file classification, totals and the 30 conflict hunks

Merged plugin tree has **355 files** = **176 `.gd` + 176 `.gd.uid` + `LICENSE` +
`plugin.cfg` + `README.md`** (345 upstream v4.6.2 files + 10 fork-only files, 0
upstream files deleted). `A` is 24 three-way-merged files and `C` is `plugin.cfg`
counted separately (do not conflate A=24 with the 25 tracked non-B changed files):
the 25 tracked changed files that are not B plus B's 38 equal the **63** tracked
content-modified files vs HEAD, and adding the **20** untracked `New` files gives
**83** content-changed files under `plugin/godot_ai/`. (`handlers/spriteframes_handler.gd`
was also normalized from CRLF to LF on disk, which is 0 content diff.)

- **A (24) — changed on both sides, three-way merged**: merge inputs were
  normalized CRLF→LF in scratch before `git merge-file -p --diff3` because the old
  worktree had four CRLF files (`plugin.cfg`, `shader_handler.gd`,
  `visual_shader_handler.gd` and fork-only `spriteframes_handler.gd`) that otherwise
  manufacture false whole-file conflicts. All output files were written back LF
  (`i/lf w/lf`), with 0 conflict markers (`<<<<<<<` / `=======` / `>>>>>>>` /
  `|||||||` all 0). 10 files had **30 textual conflict hunks** (resolved per hunk
  below); the other **14** A files merged with 0 text conflicts and were still
  audited three ways (function-body attribution: ours-only-changed functions
  byte-equal to `ours` and upstream-changed functions byte-equal to `theirs`;
  two-way inclusion of every added line relative to base; top-level `const`/`var`/
  `static var`/`signal`/`preload` declaration diff). All 24:
  `README.md`, `client_configurator.gd`, `connection.gd`
  `debugger/mcp_debugger_plugin.gd`, `dispatcher.gd`, `handlers/editor_handler.gd`
  `handlers/material_handler.gd`, `handlers/node_handler.gd`, `handlers/project_handler.gd`
  `handlers/resource_handler.gd`, `handlers/scene_handler.gd`, `handlers/script_handler.gd`
  `handlers/shader_handler.gd`, `handlers/test_handler.gd`, `handlers/visual_shader_handler.gd`
  `mcp_dock.gd`, `plugin.gd`, `runtime/game_helper.gd`
  `telemetry.gd`, `testing/test_runner.gd`, `utils/client_job_owner.gd`
  `utils/port_resolver.gd`, `utils/resource_io.gd`, `utils/server_lifecycle.gd`
  (23 non-`telemetry.gd` A files passed the function-level attribution audit with
  `ours_only_differs_in_stage=[]` and `u46_new_funcs_missing=[]` except the
  blueprint-sanctioned removals — `_indent_eval_code` moved into `EvalScript` and
  upstream-deleted `_on_configure_all_clients` / `_client_configure_all_btn`;
  `telemetry.gd` was rewritten wholesale per §26.3 rather than line-merged.)
- **B (38) — upstream-only change, mirrored from v4.6.2**: every one of the 38 files
  is **SHA-256 byte-identical to upstream v4.6.2** (0 exceptions), so no fork patch
  was lost on B by construction. B also absorbed upstream's settings change that
  replaced `mcp_logging` with `dev_mode`: `McpSettings.mcp_logging_enabled()` now
  reads `SETTING_DEV_MODE` (default `false`), keeping fork console detail echo
  quiet by default, and `SETTING_MCP_LOGGING` / `set_mcp_logging_enabled` have
  **0 references** across the entire plugin after the merge. Full 38 list:
  `clients/_base.gd`, `clients/_cli_exec.gd`, `clients/_cli_strategy.gd`
  `clients/_dsh_strategy.gd`, `clients/_json_strategy.gd`, `clients/_manual_command.gd`
  `clients/_registry.gd`, `clients/_toml_strategy.gd`, `clients/_yaml_strategy.gd`
  `clients/claude_desktop.gd`, `clients/opencode.gd`, `custom_tools/custom_tool_wrapper.gd`
  `dock_panels/log_viewer.gd`, `dock_panels/port_picker_panel.gd`, `handlers/animation_handler.gd`
  `handlers/animation_presets.gd`, `handlers/animation_values.gd`, `handlers/audio_handler.gd`
  `handlers/batch_handler.gd`, `handlers/camera_handler.gd`, `handlers/csg_handler.gd`
  `handlers/environment_handler.gd`, `handlers/filesystem_handler.gd`, `handlers/filesystem_mutation.gd`
  `handlers/gridmap_handler.gd`, `handlers/signal_handler.gd`, `utils/error_codes.gd`
  `utils/json_values.gd`, `utils/linux_proc.gd`, `utils/log_buffer.gd`
  `utils/mcp_client_refresh_state.gd`, `utils/path_validator.gd`, `utils/screenshot_encode.gd`
  `utils/settings.gd`, `utils/transport_capability.gd`, `utils/update_activation_runner.gd`
  `utils/update_manager.gd`, `vision_routing.gd`
- **New (20) — 10 upstream new `.gd` + their 10 `.uid` sidecars** (every `.uid`
  present and matching u46): **19 of 20** files are byte-identical to u46; the sole
  exception is `utils/eval_script.gd`, which received the fork `$`/`__sn` single-point
  closure (§26.4). Both `utils/eval_script.gd` and `utils/eval_compile_probe.gd`
  intentionally have **no `class_name`** (path-`preload` only, matching upstream).
  The 10 `.gd` files (plus identical basenames `.gd.uid`):
  `clients/_version_gate.gd`, `dock_panels/dock_palette.gd`, `dock_panels/status_dot.gd`
  `handlers/animation_bezier.gd`, `handlers/audio_interactive.gd`, `handlers/multimesh_handler.gd`
  `handlers/profiler_handler.gd`, `handlers/scene_instance_placement.gd`, `utils/eval_compile_probe.gd`
  `utils/eval_script.gd`
  - `discovery` note on the test side (§26.7): `discovery/test_nested_suite.gd` in
    `demo/tests` IS an intentional real nested suite (`suite_name()` = `nested_suite`,
    1 test) counted in `suite_count` — do not add a `.gdignore` to skip it.
- **keep (8) — fork changed, upstream unchanged from v4.4.2 to v4.6.2**: all 8 kept
  **byte-identical to `ours`** (SHA-256 verified):
  `handlers/_node_validator.gd`, `handlers/input_handler.gd`, `handlers/theme_handler.gd`, `handlers/tileset_handler.gd`
  `runtime/game_logger.gd`, `utils/mcp_server_state.gd`, `utils/server_version_check.gd`, `utils/surfaced_error_tracker.gd`
  In particular `handlers/_node_validator.gd` keeps §25.3's `scene_file_path`
  non-empty guard (`writable_error` refuses Editable Children edits only for a real
  PackedScene instance owner, plus the instance root exception).
- **untouched (254)** — changed by neither fork nor upstream: all 254 files
  byte-identical across `base`, `ours` and `u46` (`254 = 325 − 24 A − 38 B − 8 keep − 1 C`).
- **fork_only (10) — fork-only files, none exist upstream**: all 10 kept
  (`fork_config.gd` byte-unchanged — **no new switches**; 9 byte-identical to
  `ours` and `spriteframes_handler.gd` identical after CRLF→LF normalization only,
  `git diff --numstat` 0): `handlers/spriteframes_handler.gd(.uid)` and
  `utils/{cli_daemon,fork_config,port_pins,version_compat}.gd(.uid)`.
- **C (1) — `plugin.cfg`**: upstream v4.6.2 `plugin.cfg` with ONLY `version="4.6.2"`
  replaced by `version="4.6.3"` (asserted by exact string replacement equality).
  `dependency_cutoff="2026-12-15T14:25:37Z"` and `python_request=">=3.11,<3.15"`
  are verbatim upstream v4.6.2 values. Upstream 4.6.0's new-install default HTTP port
  constant (`ClientConfigurator.DEFAULT_HTTP_PORT` = `8642`) is discussed in §26.3/§26.8.
- **Merged tree vs pure upstream v4.6.2 `diff -rq`**: **34** common files differ in
  content + **10** fork-only files exist only in our tree + **0** files exist only
  in u46 = **44** diff entries, each accounted for (fork `README.md` 9-line blockquote
  banner above upstream-verbatim v4.6.2 body = 1; A-fork-patch files = 22; keep 8;
  `utils/eval_script.gd` = 1; fork-only 10; `plugin.cfg` version = 1; `telemetry.gd`
  no-op rewrite = 1). 34 + 10 = 44, **0 unclassified**. B (38/38), New excluding
  `eval_script.gd` (19/20) and untouched (254/254) have **zero drift from u46**.
- **Fork patch markers and lazy registration counts**:
  - Exact string `godot-ai-cli fork patch` count went **241 → 267** (+26), with
    **0 files decreasing** per file. Changes: `mcp_debugger_plugin.gd` 40→50 (new
    delay-a-frame `sub_code` wrappers, `_break_probe_session`, precompile rich
    `parse_errors`/`_probe_error_line_number`, `_eval_break_not_ready_error`
    `sub_code`, `_recover_game_after_eval_error` coordination comments);
    `mcp_dock.gd` 16→19 (defense-in-depth `configure_btn`/`remove_btn` hiding and
    `dev_mode` visibility enforcement); `telemetry.gd` 0→7 (method doc comments on
    the rewritten no-op body; its top `STRIPPED in the godot-ai-cli fork` banner is
    also preserved); `utils/eval_script.gd` 0→5 (the relocated fork `$`/`__sn`
    closure; `game_helper.gd` itself stayed at 40→40), and
    `utils/server_lifecycle.gd` 26→27 (one fork patch comment in BUG-001
    `is_pre_proof_refusal` recognition of the Go daemon's Bearer-only 401).
    `ForkConfig.` references went
    **24 → 27** (+3, all defense-in-depth gates in `mcp_dock.gd`; **0 files decrease**).
  - `plugin.gd` `register_lazy("...")` distinct command names = **223** (u46 **212**
    + fork-only **11**, **0 duplicates**). All 212 u46 commands are present
    (`u46 − merged = []`). The 3 client commands (`configure_client`, `remove_client`,
    `check_client_status`) sit inside an `if not ForkConfig.mcp_client_config_disabled():`
    source block so runtime registration skips them while `parity_test.go`'s regex
    still sees all 223 lines.
  - `register_lazy_handler` distinct keys = **38** in `plugin.gd` source (upstream
    37 — now including `multimesh` and `profiler` — plus fork `spriteframes`; the
    `client` handler declaration is inside its `ForkConfig` guard). At runtime in
    the fork `client` is not declared, so dispatcher lazy specs = `37 − 1 + 1 = 37`
    (`test_dispatcher.gd::test_live_dispatcher_materializes_every_lazy_command`
    pins 37 runtime specs and 223 assertions and passed non-skipped).

#### The 10 conflict files and their 30 hunks

Hunk counts sum 3 + 7 + 1 + 1 + 1 + 4 + 4 + 4 + 2 + 3 = **30** (verified against
`analysis/plugin-classification.json` `conflict_hunks`):

- **`client_configurator.gd` (3)**: (1) keep upstream `SESSION_PORTS_META` +
  `session_ports` `Engine`-meta getter/setter (never persisted to EditorSettings)
  beside the fork port-priority comment and `http_port()`. (2) keep fork
  `http_port()` returning `_resolved_ports()["http_port"]` and sink `session_ports`
  priority into `_resolved_ports()` so resolution logic is not duplicated. (3)
  single clean `_resolved_ports()` implementing the order: **upstream `session_ports`
  (if non-empty) > fork project pins `.godot/godot_ai_ports.json` via
  `PortPins.resolve_ports` > v4 endpoint override / EditorSettings `godot_ai/http_port`
  (`es_http` from `v4_endpoint_ports_status()` override when valid, else legacy key)
  > fallback `DEFAULT_HTTP_PORT`/`DEFAULT_WS_PORT`**. (`session_ports` is only set by
  `_apply_update_port_check` in the self-update flow, which is unreachable in fork —
  see §26.3/§26.8.)
- **`debugger/mcp_debugger_plugin.gd` (7)**: (1) keep all four helper families —
  fork `_send_error_next_frame` (via `_eval_ready_frame_waiter` or `tree.process_frame`),
  upstream `_send_game_failure`/`_send_game_not_ready`/`_run_gone_sub_code`, plus fork
  `_send_game_not_ready_next_frame` (next-frame `make_game_not_ready` carrying
  `sub_code`), `_first_active_session()` compat helper and `_break_probe_session()`
  (bound `_game_session()` first, fallback `_first_active_session()` when unbound).
  (2) `_probe_then_eval` run-token-changed branch uses
  `_send_game_not_ready_next_frame(..., _run_gone_sub_code(run_token), ...)` — avoids
  same-frame reply before deferred registration (pitfall #13) while carrying
  upstream `sub_code`. (3) session-gone branch likewise via
  `_send_game_not_ready_next_frame(..., GAME_NOT_READY_SUB_SESSION_GONE, ...)` (wire
  value `GAME_NOT_READY_SESSION_GONE`), compatible with the fork
  `_eval_ready_frame_waiter` test seam. (4) `_on_eval_liveness_timeout`: upstream
  `run_token` change branch first; break branch checks `_is_game_breaked()`
  (`_break_active` OR `session.is_breaked()` headless synchronous fallback) and
  returns `_eval_break_not_ready_error()` (`project continue` guidance + wire
  `sub_code` `GAME_NOT_READY_BREAK`); otherwise `_send_game_not_ready(...,
  GAME_NOT_READY_SUB_LIVENESS_TIMEOUT, ...)` (wire `GAME_NOT_READY_LIVENESS_TIMEOUT`)
  with upstream focus-window hint. (5) `_on_eval_liveness_response` `not loop_live`
  branch uses the same `_is_game_breaked()` split (`GAME_NOT_READY_BREAK` vs
  `GAME_NOT_READY_LOOP_STALLED`) and passes `echo_prints` into `_send_eval`. (6)+(7)
  `_on_eval_grace` through `_arm_eval_probe` and `_on_eval_runtime_error` tail to
  recovery helpers rewritten as one coherent block: keep fork `_send_compile_error`
  (extended optional 5th param `extra_message: String = ""`) and
  `_send_compile_error_after_rescan` (`game_status_before_continue`), F2
  `_GAME_EVAL_ERROR_CODES` whitelist including `ErrorCodes.EVAL_COMPILE_ERROR`, and
  `prints` in both `error.prints` and `error.data.prints`; combine upstream
  `_resume_game_after_eval_error(session_id)` / `_eval_session` /
  `resume_breaked_session(session)` (`continue` + `servers:foreground`) with fork
  `_auto_continue_after_eval_error` / `_cancel_eval_break_recovery` /
  `_on_eval_break_recovery_timeout` under one `_recover_game_after_eval_error`
  coordinator so they never double-send `continue`. All former fork
  `_first_active_session()` calls on the break path go through `_break_probe_session()`
  (upstream #1318 bound-session semantics + fork unbound unit-test compatibility);
  `_on_eval_runtime_error` calls `_resume_game_after_eval_error` even when the WS
  `connection` is invalid (upstream contract).
- **`handlers/node_handler.gd` (1)**: keep both `var prop_usage: int = PROPERTY_USAGE_DEFAULT`
  (used by upstream's `PROPERTY_USAGE_STORAGE` check and `data.warnings` below) and
  fork `$node` `prop_hint` comment/hint variables. Fork `_set_node_reference`
  (8-arg call) + `$node` support (16 `fork patch` markers unchanged) coexist with
  upstream `ScenePlacement` and `McpNodeValidator.writable_error` `scene_file_path`
  guard. Upstream 4.6.2's save-survival `warnings` on `set_property` (`node.owner == null`
  and `PROPERTY_USAGE_STORAGE` missing → `result_data["warnings"]`) are active.
- **`handlers/scene_handler.gd` (1)**: pure insertion-point collision (base empty):
  keep fork `_editor_open_scene(path)` / `_editor_reload_scene(path)` test-callable
  seams (7 `fork patch` markers unchanged, `force_reload`, `_record_scene_mtime`,
  `_disk_stale_warning` intact) side-by-side with upstream 347-line `inherit_scene`
  implementation (external `SceneTabs` reference, `_INHERIT_TIMEOUT_MSEC=10000` +
  `_deferred_timeout_ms = _INHERIT_TIMEOUT_MSEC + 1000` = 11s budget, `ScriptWork`).
- **`handlers/script_handler.gd` (1)**: pure insertion-point collision (base empty):
  keep fork `_gdscript_parse_failure_confirmed` / `_downgrade_gdscript_diagnostics`
  (R-4 flaky-diagnostic downgrade) alongside upstream #1272 `refresh_open_script_tab`
  and its 6 helper functions. `_refresh_loaded_gdscript` retains fork diagnostics
  recheck and `_validate_gdscript_source` real-source-path check (`script.set_path_cache(path)`
  validate then restore), and both upstream `refresh_open_script_tab` call sites on
  the write/patch paths are present (open tabs get `data.script_editor` outcome
  without clobbering dirty tabs). Zero duplicate functions.
- **`mcp_dock.gd` (4)**: (1) use upstream `_clients_refresh_btn` member with
  `_REFRESH_TEXT`/`_wrap_tooltip` and keep `if ForkConfig.mcp_client_config_disabled():
  _clients_refresh_btn.visible = false` (upstream `_update_refresh_button` only touches
  `disabled`/`text`, never `visible`). (2) `_refresh_server_version_label` patch-drift
  branch uses upstream `role = Palette.ROLE_ERROR if is_incompatible else Palette.ROLE_WARNING`
  (Palette.tint and #1121 no-redraw-tint behavior; legacy `COLOR_AMBER`/`COLOR_GREEN`
  removed constants have 0 remaining references) followed by fork `McpVersionCompat.versions_compatible`
  / `compatible_mismatch_note` soft-warning text override. (3) `_build_settings_tab`:
  keep upstream Server Ports panel (`_settings_port_panel`) and dividers; put
  `_repair_toggle` (with upstream `REPAIR_SWITCH_TEXT`) and `repair_hint` inside
  `if not ForkConfig.mcp_client_config_disabled():` (stays `null` in fork;
  `_load_repair_setting` null-guards); keep upstream `_telemetry_toggle` and
  `_telemetry_hint` so upstream unit tests referencing `_telemetry_toggle` do not hit
  a null instance — they live inside `_clients_window` which fork never opens, and
  toggling only writes local setting + calls fork no-op `_telemetry.refresh_enabled()`/
  `assert_opt_out()` (zero network traffic). (4) `_refresh_clients_summary` CTA block:
  upstream moved it below `_refresh_drift_banner(mismatched_ids)` — adopt upstream's
  new location and single post-init `visible` assignment
  `false if ForkConfig.mcp_client_config_disabled() else (configured == 0 and mismatched_ids.is_empty() and _client_status_refresh_has_completed())`,
  deleting the stale old-position block so fork CTA is always hidden.
- **`plugin.gd` (4)**: (1) handler declarations: `csg` uses upstream `[undo, _connection]`
  (u46 passes `_connection` to `csg_handler`), keep `profiler` (`[_debugger_plugin]`)
  and fork `spriteframes` (`[undo, _connection]`) — all three `_init` signatures
  verified against their scripts. (2) `register_lazy` tail: keep both fork 7 lines
  (5 `spriteframes_*` + 2 `tileset_*`) and upstream `csg_bake_mesh` (plus other
  non-conflict fork `reset_property`/`project_continue`/`project_focus`/`resource_set_property`
  lines) → 223 distinct `register_lazy` lines. (3) `_process` `_client_jobs.set_repair_allowed`:
  adopt upstream removal of unused `var settings` (avoids `UNUSED_VARIABLE` error in
  strict demo project) and keep fork Chinese comment next to the condition.
  (4) `set_repair_allowed` condition: keep fork `not ForkConfig.mcp_client_config_disabled()`
  AND `ClientConfigurator.session_ports.is_empty() and ClientConfigurator.auto_repair_enabled()`
  with normal-start release / connection checks (`utils/client_job_owner.gd` also
  keeps its `ForkConfig` gate — defense in depth).
- **`runtime/game_helper.gd` (4)**: (1) `_on_debug_message` match keeps both fork
  `"focus"` (`DisplayServer.window_move_to_foreground()`) and upstream `"monitor_names"`
  (`_reply_monitor_names()`). (2) insertion-point conflict keeps both fork
  `_eval_parent()` (eval temp node parented to current scene root, fallback self)
  and upstream `MAX_TYPE_TEXT_LENGTH := 4096`; u46 `_game_type_text` /
  `_build_type_text_events` / `_build_key_event` / `_resolve_unicode_param` and the
  `type_text` dispatch branch are all present. (3) `_inflight_evals[request_id]`
  dict literal holds all **6** keys: fork `"prints_baseline"` and `"echo_prints"` plus
  upstream `"node"`, `"token"`, `"baseline"` and `"holder"` (upstream `holder` declared
  early for abandoned-eval protection; `holder["abandoned"]` set before loop exit to
  prevent double replies). (4) template and `$`/`__sn` helper block resolved per §2.2
  closure — `game_helper.gd` keeps one `const EvalScript := preload("res://addons/godot_ai/utils/eval_script.gd")`
  and three thin `godot-ai-cli fork patch` delegating entry points (`_SN_HELPER_SOURCE`,
  `_build_eval_script_source`, `_rewrite_dollar_refs`) for existing unit tests; real
  implementation lives in `utils/eval_script.gd` and old `_indent_eval_code` is 0
  occurrences in `game_helper.gd`. `game_helper.gd` markers 40→40. Also kept:
  `_handle_eval` `echo_prints` (`data.size() > 2` back-compat), `_eval_parent().add_child(temp_node)`
  and timeout removal by actual parent, `_reply_eval_response` 3-element
  `mcp:eval_response` with prints JSON (2-element when not echoing), `_reply_eval_error`
  `EVAL_COMPILE_ERROR` 3rd-element code + 4th-element `prints` + `_last_eval_reply["prints"]`,
  `EVAL_HUNG` carrying prints, and fork `input_warp`/`get_mouse`/`node_screen_rect`/
  `ui_activate`/`debug_draw`/`record_frames`/`focus` game_command branches alongside
  upstream `type_text`/`monitor_names`.
- **`telemetry.gd` (2)** and **`utils/server_lifecycle.gd` (3)**: `telemetry.gd`
  both hunks resolved by whole-file 21-method no-op rewrite (§26.3).
  `server_lifecycle.gd`: (1) top constants keep both fork `PROBE_REJECTION_PATH` /
  `PROBE_REJECTION_TIMEOUT_MS` and upstream #1339 status-proof constants
  (`STATUS_PROOF_SCHEME`, `STATUS_CHALLENGE_HEADER` etc.). (2) member vars keep
  fork `_blocked_recheck_attempts` / `_blocked_recheck_pending_episode` /
  `_server_version_note` plus upstream `_adoption_watch_episode`. (3) static helpers
  keep both fork `_probe_rejection_reported` / `_probe_rejection_fingerprint` /
  `_claim_probe_rejection_report` / `_report_probe_version_mismatch` and upstream
  `_status_hmac` / `status_request_proof` / `status_response_proof` /
  `status_response_proves` / `is_pre_proof_refusal` / `_header_value` (disjoint
  symbol sets, all kept; then t5 added the fork Go-401 branch inside
  `is_pre_proof_refusal`, §26.3). All 26 `fork patch` markers in `server_lifecycle.gd`
  preserved (26→26).

### 26.3 ForkConfig switches, fork patches and fork bug fixes re-applied

**No new `ForkConfig` switch was added.** `utils/fork_config.gd` is unchanged with
its existing three switches — `external_daemon_mode()`, `mcp_client_config_disabled()`,
`v4_self_update_disabled()` — and `ForkConfig.` reference count across the plugin
rose 24 → 27 purely from extra defense-in-depth gates in `mcp_dock.gd`:

1. **`v4_self_update_disabled()`**: `_update_manager` is constructed only when
   `not ForkConfig.v4_self_update_disabled()` → stays `null` in fork.
   `mcp_dock.gd` `present_update_check` early-returns, `present_update_state` forces
   `_update_banner.visible = false`, and all upstream null-guards on `_update_manager`
   remain valid. Upstream 4.6.x multi-editor temporary-port update logic
   (`_update_port_thread` / `_apply_update_port_check` writing `ClientConfigurator.session_ports`)
   is therefore unreachable, so `session_ports` stays empty (`{}`) in normal fork
   sessions and never overrides project port pins. Fork's synchronous handoff test
   seam (`_reprobe_after_update` body byte-identical to `ours`) is preserved.
2. **`mcp_client_config_disabled()`**: gates both `client` lazy-handler declaration
   and the 3 client `register_lazy` lines in `plugin.gd` (source text present for
   parity regex, skipped at runtime). In `mcp_dock.gd` after the 4.6 dock rework
   (Clients & Tools window, per-client rows, `Use With This Editor`/`_version_gate`,
   palette/status-dot styling): `_dispatch_client_action` early-returns (`-> void`,
   matching upstream signature), `_on_open_clients_window` no-ops, `_clients_window`
   is never shown, `_request_client_status_refresh` returns `false` at its first line
   so initial refresh, focus-in refresh and manual refresh never spawn per-client CLI
   status probes (`_perform_initial_client_status_refresh` skipped), `_clients_refresh_btn`
   is hidden at creation, per-client `configure_btn` and `remove_btn` are hidden at
   creation AND forced `visible = false` at the end of row status refresh, drift
   banner (`_refresh_drift_banner`) forced hidden, and `_client_empty_cta_btn.visible`
   forced `false` at its single new post-init write site. Settings-tab repair toggle
   and hint are only built inside `if not ForkConfig.mcp_client_config_disabled():`.
   `plugin.gd` `set_repair_allowed` and `utils/client_job_owner.gd`
   (`set_repair_allowed` forced `allowed = false`, `request_status_refresh` early
   `return false`) keep their `ForkConfig` gates, and `plugin.gd` `_on_dock_settings_apply_requested` erases `auto_reconfigure_clients` from incoming settings changes under this switch. Upstream 4.6.0 deleted
   `_on_configure_all_clients` / `_client_configure_all_btn` ("Configure All" removed
   upstream); fork did not reintroduce them. All upstream client descriptor/parser
   code (`clients/*`, `_version_gate.gd`, `client_env_overrides`, OpenCode 2.x shape
   #1241, Hermes YAML #1258, Claude Desktop `Claude-Data` MSIX #1379, env override
   reporting #1321) stays present, compilable and unit-tested as pure logic, without
   enabling client writes from the fork UI/workers. (Upstream `.claude` / MCP client
   configs on disk are never touched by normal fork runtime.)
3. **`external_daemon_mode()`**: `plugin.gd` `_on_dock_dev_server_action_requested`
   early-returns on `ForkConfig.external_daemon_mode()` (guarding the managed-server calls
   `restart_or_start_managed_server()` and `stop_managed_server()`); dock Setup / dev-mode
   sections (`_dev_section`,
   `_log_viewer`, `_setup_section`, `dev_toggle_row.visible = false`) stay hidden and
   `_apply_dev_mode_visibility` forces `dev = false` under `external_daemon_mode()`.
   With `mcp_logging_enabled()` now reading `dev_mode` (default `false`),
   `_log_buffer.detail_echo` stays quiet by default so lifecycle events do not flood
   the editor console (ring-buffer records still work).

Other fork patches verified in place after merge:

- **`telemetry.gd` — 21-method whole-file no-op**: line 1 keeps
  `## Plugin-side telemetry helper — STRIPPED in the godot-ai-cli fork.` Public
  method name set equals upstream v4.6.2's **21** methods (u4.4.2 had 14 — 7 new u46
  methods added so u46 `plugin.gd`/dock/tests compile and run): including
  `flush_pending_server_start_blocked`, `_clear_pending_server_start_blocked`,
  `has_pending_opt_out` (`false`), `is_disabled` (`true`), `refresh_enabled` (forces
  `_disabled = true` and clears local `_pending`, never re-enables reporting) and
  `retry_pending_opt_out(_now_msec: int = -1) -> bool` (`false` — matches u46's
  actual `-> bool` return type). `record_pending_server_start_blocked` is
  `static func record_pending_server_start_blocked(_state_name: String, _details: Dictionary = {}) -> void:`
  (compatible with both u46 1-arg and main #1440 2-arg calls). Non-void returns give
  type-correct values: `is_disabled()` → `true`, `has_pending_opt_out()` → `false`,
  `assert_opt_out()` → `false` (fork contract pinned by `test_plugin_telemetry.gd:57`),
  `_test_pending_count()` → `0` (`_pending` always empty). `_drain_editor_setting_dict`
  keeps fork's local-only cleanup byte-for-byte; `flush_pending_plugin_reload` and
  `_clear_pending_server_start_blocked`/`flush_pending_server_start_blocked` only
  clear local leftover EditorSettings keys and never send. Non-comment code contains
  **0** `send_event(`, `OS.execute`, `HTTPClient`, `HTTPRequest` or `create_timer`
  calls. Constants `PENDING_SERVER_START_BLOCKED_KEY` and `SERVER_START_BLOCKED_STATES`
  are defined for interface parity. Upstream 4.6.2's new telemetry events (blocked
  server starts, update attempts, HTTP port, attach startup failures) are all no-op.
- **`server_lifecycle.gd` — Go-daemon-first launch & lifecycle**: `_effect_launch`
  still prefers `_effect_launch_cli_daemon(payload, port)` (comment contains
  `godot-ai-cli daemon first`, finding `godot-ai-cli` via `utils/cli_daemon.gd` and
  spawning `serve --http-port ... --ws-port ...` with capability env injection) and
  only falls back to upstream Python spawn if CLI is missing or version-mismatched
  (in ordinary fork `external_daemon_mode()` paths Python spawn is never invoked;
  plugin self-spawn of Go daemon verified live — §26.7). Port-pin `endpoint_policy_refresher`
  re-reads pins before `_begin_start_episode` refreshes `_plan` http/ws/capability_path.
  Fork BLOCKED self-heal (`recover_blocked_episode` / `_recheck_blocked_after` /
  `_arm_blocked_recheck` — reference counts 2 each, matching `ours`) is kept alongside
  upstream `adoption_watch_episode` (#1294 read-only watch after backoff budget is
  spent — never launches/stops/replaces a process), upstream uv isolation policy and
  `STALE_PRE_V4` handling, and fork `_report_probe_version_mismatch` in `_effect_probe`
  (works with upstream #1339 `status_request_proof` HMAC status probes via
  `_probe_with_capability` / `project_status_payload` field projection).
- **Port resolution and Windows listener bind-gate (§25.2 retained + #1339/#1292)**:
  `utils/port_resolver.gd` `windows_listener_snapshot_for_port`, `can_bind_local_port`
  and `windows_port_occupancy(port, snapshot = {}, bind_gate := false)` are
  **byte-identical to fork's pre-merge file**: netstat first; on `known == false`
  respect caller's failed snapshot (UNKNOWN fail-closed, no repeat global query) or
  fresh-failure PowerShell fallback; visible listeners return immediately; `can_bind_local_port(port)`
  proves free fast path without spawning PowerShell; only netstat-known-but-port-absent
  and bind-failed queries call shared `_windows_listener_snapshot_via_powershell`.
  Lifecycle `_effect_probe` still calls `windows_port_occupancy(..., true)` (`bind_gate=true`)
  on both HTTP and expected WS port checks, plus `_report_probe_version_mismatch`.
  Upstream u46's additive `unattributed` map (`pid <= 0` listener rows recorded in
  `snapshot["unattributed"][port]` rather than fake empty-PID listener entries, and
  `windows_attributed_listener_pids` returning empty `Array[int]` fail-closed when
  `unattributed` has the port) is absorbed and composes cleanly with fork's functions
  (both return/keep the `unattributed` and `listeners` keys).
- **Origin, handshake tolerance and misc patches**: `connection.gd` `launched_by`
  (`GODOT_AI_CLI_LAUNCHED=="1"` → `"cli"`, else `"user"`) appended to `auth_response`
  AND `_client_proof` transcript (Go bridge tries fork transcript then upstream
  `user` transcript), `handshake_ack` optional `plugin_stale`/`bundled_plugin_version`
  keys via `_has_exact_keys` 3rd optional param, RS-021 immediate reconnect backoff
  reset on OPEN drop, `_clear_on_disconnect` soft-flag cleanup, Python-server→Go-daemon
  comment wording; `utils/version_compat.gd` (`McpVersionCompat`) and
  `utils/server_version_check.gd` retained (soft `plugin_stale` / `version_note` patch
  drift within same major.minor, hard major.minor mismatch block); `dispatcher.gd`
  `unknown_command_error` stale-plugin hint on all 3 `UNKNOWN_COMMAND` branches;
  `resource_handler.gd` non-`@tool` placeholder `_instantiate_resource` patch and
  fork `set_property`/`_apply_resource_property`; `project_handler.gd` fork
  `_run_project_write_tracking` autosave mtime write-tracking merged with upstream
  `ScriptWork`/`sub_code` and fork `continue_run`/`focus_game`; `test_handler.gd` fork
  `require_idle_session` pre-refusal (`EDITOR_NOT_READY`/`EDITOR_PLAYING`) and
  `_annotate_game_status` on all 4 reply branches merged with upstream #1233
  recursive `collect_suite_paths`; `testing/test_runner.gd` fork `assertions` sum and
  `total`/`suites_run` aggregation contract; `editor_handler.gd` fork `_finalize_image`
  (`canvas_size`/`canvas_scale`/`note`, exact 5-arg signature compatible with all 6
  upstream call sites), fork `get_logs` filters (`level`/`grep`/`tail`/`matched_count`)
  and `game_command`/`get_selection` branches; `resource_io.gd` fork write-tracking
  functions (`TRACKED_RESOURCE_EXTENSIONS`, `resource_mtime_snapshot`,
  `changed_resources`, `snapshot_truncated`) + upstream `import_pending` tail;
  `shader_handler.gd`/`visual_shader_handler.gd` explicit `Variant` type annotations
  for strict `INFERRED_DECLARATION` demo settings; `client_configurator.gd` session
  ports merged into `PortPins` order; `game_helper.gd` `_eval_parent`, `$` rewrite
  and eval print echo. `plugin/README.md` keeps fork's 9-line top blockquote banner
  byte-identical with upstream v4.6.2 `plugin/addons/godot_ai/README.md` verbatim below it.

**Two product bugs found during T4 integration and fixed inside this repo before release:**

- **BUG-001 — plugin status probe vs Go daemon's Bearer-only 401 (`server_lifecycle.gd` fork patch)**:
  upstream #1339 `_probe_with_capability` first sends `Authorization: GodotAI-Status-Proof <HMAC>`
  and only falls back to `legacy_bearer` when `pre_proof_server == true`. Upstream
  `is_pre_proof_refusal` only returned true when HTTP status is 401, response has no
  `x-godot-ai-status-proof-version` header and JSON `error` is a Dictionary with
  `code == "TRANSPORT_AUTH_REQUIRED"`. Fork's Go daemon `handleStatus` is Bearer-only
  (`internal/daemon/daemon.go`): it answers `401` with **no proof-version header** and
  body `{"error":"capability required","hint":"..."}` where `error` is a **String**.
  Unpatched, `_probe_with_capability` treated this as a foreign port occupant →
  `http_401` blocked loop → `launch` `LAUNCH_TIMEOUT`. Fork patch in
  `is_pre_proof_refusal()` adds one exact branch (401 and absent proof-version header
  preconditions unchanged):
  `if refusal is String and str(refusal) == "capability required": return true`
  alongside the original Dictionary branch. `is_pre_proof_refusal` returning true
  only sets `pre_proof_server`; before sending Bearer, `_probe_with_capability` still
  enforces the unchanged `PortResolver.port_listeners_are_own(port)` OS same-user
  listener ownership gate (that OS user can already read the capability file), so
  the security model is not relaxed and Go daemon auth code is unchanged. Exact match
  rejects `capability required_extra`, `Unauthorized`, string `"TRANSPORT_AUTH_REQUIRED"`,
  `{}`, non-string/non-dict values, HTTP 403, and any response carrying
  `X-Godot-AI-Status-Proof-Version` (case-insensitive header check). Coverage:
  GDScript `test_is_pre_proof_refusal_recognizes_go_daemon_bearer_only_401` (10
  assertions: 2 positive, 8 negative/case-insensitive checks, executed non-skipped),
  Go `internal/daemon/status_probe_contract_test.go`
  `TestHandleStatusBearerOnlyContractForPluginProbe` (4 subtests pinning Go 401 shape
  for proof/no-auth/wrong-Bearer and 200 Bearer fields `name`/`instance_id`/`ws_port`/
  `server_version`/`package_path`/`telemetry_enabled=false`, with `t.TempDir()` +
  `t.Setenv` isolation and ephemeral non-reserved ports), RS-092 live adoption test,
  and live launch proving pre-started lane daemon adopted (`status.daemon.pid` equal).
- **BUG-002 — `plugin.Enable` duplicating path-form `enabled` (`plugin/install.go`, Go installer)**:
  `enableContent` checked only `strings.Contains(match[1], ""godot_ai"")`, which does
  not match `"res://addons/godot_ai/plugin.cfg"` (followed by `/`, not closing quote).
  For projects already enabled by standard path (Godot 4.4+ / upstream v4 form),
  `plugin install` and `launch` appended a second `"godot_ai"` entry producing
  `enabled=PackedStringArray("res://addons/godot_ai/plugin.cfg", "godot_ai")` and
  engine startup `Condition "p_enabled && addon_name_to_plugin.has(addon_path)" is true`
  ERROR. Fix (`+2` comment lines, `+1/-1` condition line in `plugin/install.go`, all
  other branches untouched, atomic temp+rename write unchanged): match exact quoted
  element `"res://addons/godot_ai/plugin.cfg"` OR `"godot_ai"` → already enabled
  (`changed=false`, file bytes untouched). Exact closing-quote element literal avoids
  matching `godot_ai_other`. `demo/project.godot` was aligned to canonical single entry
  `enabled=PackedStringArray("res://addons/godot_ai/plugin.cfg")`. Coverage:
  `plugin/install_enable_path_test.go` `TestEnablePathForm` (6 subtests covering
  standard path, path alongside other plugins, CRLF preservation, similar-prefix
  `godot_ai_other` still enables, bare `"godot_ai"` no-op, and pre-existing dirty
  double entry left byte-untouched without further growth — each checks `EnableDecision`
  consistency, first `Enable` exact bytes, and second `Enable` idempotence; red before
  fix with 3 failing subtests, green after; original `install_test.go` untouched),
  RS-093 live idempotence (two consecutive `plugin install` runs byte-identical,
  `plugin status` `enabled`/`compatible`/`installed` all true). `TestEnablePathForm`
  intentionally does not rewrite pre-existing dirty double entries (no scope creep).

### 26.4 Eval stack alignment: `EvalScript` single source, precompile and fork `error.data`

- **`EvalScript` single-source wrapper (`utils/eval_script.gd`, §2.2 plan)**:
  `CALLER_FIRST_LINE := 6` unchanged. Fork's `_rewrite_dollar_refs`, `_is_ident_start`,
  `_is_dollar_path_char` and `const _SN_HELPER_SOURCE` were moved **byte-for-byte**
  (verified string equality) from `game_helper.gd` into `EvalScript`, which does NOT
  preload `game_helper` (zero circular preload dependency). `EvalScript._build_eval_script_source(run_fn, code)`
  builds the upstream template (`extends Node\n`, `func execute() -> Variant:\n`,
  `\treturn await %s()\n\n`, `@warning_ignore("untyped_declaration") func %s():\n`,
  `_indent_eval_code(...)`) with the two fork pieces applied inside:
  `_indent_eval_code(_rewrite_dollar_refs(code)) + "\n" + _SN_HELPER_SOURCE`. The
  resulting string is **byte-identical** to fork's pre-merge
  `game_helper._build_eval_script_source` (compared string-for-string), so user code
  still starts on line 6 (`CALLER_FIRST_LINE`) and appended `__sn` helper code sits
  after all user lines (never shifting user line numbers). `$Foo` outside strings,
  comments and `$"..."`/`%Unique` forms rewrites on the same line to `__sn("Foo")`.
  Both the game runtime (`game_helper.gd::_handle_eval`) and the editor precompile
  (`mcp_debugger_plugin.gd` preloading `utils/eval_compile_probe.gd`, which preloads
  the same `EvalScript`) call this one builder — eliminating the failure mode where
  `$Player` works at runtime but fails editor precompile. `game_helper.gd` keeps one
  `const EvalScript := preload(...)` (no duplicate const) plus three thin fork-marked
  delegates (`_SN_HELPER_SOURCE`, `_build_eval_script_source`, `_rewrite_dollar_refs`)
  because `test_game_helper.gd` calls them directly (20 calls to `_rewrite_dollar_refs`,
  1 `_SN_HELPER_SOURCE`, 2 `_build_eval_script_source`); `game_helper` `_indent_eval_code`
  is removed (only `EvalScript._indent_eval_code` remains).
- **Editor precompile in `_send_eval` with fork rich error envelope**: upstream's
  precompile block at the start of `_send_eval` runs `EvalCompileProbe.compile(code,
  "_mcp_run_editor_probe")`. Upstream sent bare `EVAL_COMPILE_ERROR` with only
  `message` on probe failure, which would break fork's documented `error.data`
  contract (`code_echo`/`parse_errors`/`hint`/`game_status`). Instead, on probe failure
  fork builds:
  - `parse_errors: Array[Dictionary]` — each entry `{"text": raw_text, "path": "", "line": _probe_error_line_number(raw_text)}`
    (`_probe_error_line_number` extracts leading `line N:` as int or `0`, using
    `text.substr(j, 1)` char comparisons so GDScript int char codes never compare
    against String; `text` preserves full raw string including `<path>` detail).
    Capped at `EVAL_PARSE_ERROR_MAX = 5` entries with `data["truncated"] = true` when
    exceeded. Kept typed `Array[Dictionary]` so typed GDScript tests do not fail on
    `Array[String]`.
  - `pre_data` = `{"code_echo": code, "parse_errors": parse_errors, "game_status": get_game_status(-1, EVAL_READY_WAIT_SEC)}`,
    plus `data["hint"]` when `_eval_quote_hint(code, parse_errors.is_empty())` is
    non-empty (passing `parse_errors.is_empty()` as second arg ensures that when
    `ErrorTap` already captured parser lines, fork does NOT append the spurious
    "no Parse Error line was captured" hint; when code contains `"` the hint warns
    about Windows PowerShell 5.1 quote stripping and recommends `--code-file`/`--code-stdin`).
  - Sent via extended fork `_send_compile_error(connection, request_id, code, pre_data, "Parser: " + detail)`
    (added optional 5th param `extra_message: String = ""` defaulting to old behavior
    for existing callers). On precompile failure fork does **not** send `continue`,
    does **not** wait `EVAL_PARSE_ERROR_RESCAN_SEC` (saves the old ~4s break-rescan
    path), and does **not** arm `_pending` — the game never received `mcp:eval` and
    never entered a debugger break.
- **Deferred registration timing safety (pitfall #13)**:
  `editor_handler.game_eval` calls `request_game_eval(...)` then returns
  `McpDispatcher.DEFERRED_RESPONSE`, and `dispatcher` registers the deferred request
  only AFTER the handler returns. Therefore `request_game_eval` never calls `_send_eval`
  synchronously (static audit asserts no `_send_eval(` inside `request_game_eval`):
  it always enters `_probe_then_eval` (sends async `mcp:eval_liveness` and waits for
  reply) or `_wait_then_eval` (`ScriptWork.begin("game_eval_ready")` + `await
  _settle_eval_ready(...)` which awaits frames first). `_send_eval` (and its
  precompile error reply) only runs on a later frame / liveness callback after
  registration. All synchronous early-return error branches in `_probe_then_eval`
  (run changed, session gone, break) go through next-frame senders
  (`_send_error_next_frame` / `_send_game_not_ready_next_frame` / next-frame break
  error), never replying on the handler's synchronous call stack — so an eval
  syntax error returns a structured `EVAL_COMPILE_ERROR`, never `TRANSPORT_TIMEOUT`.
  `_on_eval_liveness_timeout` and `not loop_live` absorb upstream `run_token` change
  attribution and upstream liveness/loop-stalled `sub_code` and focus hints while
  routing breaks through fork `_is_game_breaked()` (`_break_active` or headless
  `session.is_breaked()`) and `_eval_break_not_ready_error()` (with `sub_code`
  `GAME_NOT_READY_BREAK`).
- **Residual game-side compile and runtime errors**: if code passes editor precompile
  but fails in the game process — game-context `reload()` failure (`_on_eval_grace`)
  or runtime throw (`_on_eval_runtime_error` / `_try_report_eval_runtime_error`) —
  fork recovery stays active: `continue` + 1s rescan on game compile error with
  `game_status_before_continue`, `_GAME_EVAL_ERROR_CODES` F2 whitelist including
  `ErrorCodes.EVAL_COMPILE_ERROR` on `reload()` failure, and a single coordinated
  `_recover_game_after_eval_error` combining upstream's per-request session resume
  (`_resume_game_after_eval_error(session_id)` / `_eval_session` /
  `resume_breaked_session(session)` sending `continue` + `servers:foreground` to the
  session that received the request — upstream 4.6.2 fix so switching editors mid-eval
  resumes the original debugger session, and #1355 not resuming other game instances)
  with fork's `_auto_continue_after_eval_error` / `_cancel_eval_break_recovery` /
  `_on_eval_break_recovery_timeout` / `note_debug_break` consumption chain. All break
  probes use `_break_probe_session()` (bound `_game_session()` when `_game_session_id != -1`,
  else `_first_active_session()` for fork unit tests) and `_is_game_breaked()` (with
  headless `session.is_breaked()` fallback). User-set breakpoints off the eval path
  stay parked (upstream #1349 semantics; manual recovery `project continue`, which is
  also fork's registered `project_continue` op via `project_handler` `continue_run` →
  `_debugger_plugin.continue_game()`). `focus_game` / `project focus` also retained.
- **`echo_prints` full-chain parameter threading (every call site verified)**:
  `request_game_eval(code, request_id, connection, timeout_sec=10.0, echo_prints: bool = false)`
  passes `echo_prints` into `_probe_then_eval(..., echo_prints)` and
  `_wait_then_eval(..., echo_prints)` → `await _settle_eval_ready(tree, code, request_id, connection, timeout_sec, run_token, echo_prints)`
  → `_probe_then_eval` (both initial and post-settle call sites pass `echo_prints`) →
  `_pending[request_id]["echo_prints"] = echo_prints` in both `_probe_then_eval` and
  `_settle_eval_ready` → `_on_eval_liveness_response` reads
  `var echo_prints := bool(pending_entry.get("echo_prints", false))` BEFORE
  `_clear_pending` and calls `_send_eval(current_tree, code, request_id, connection, timeout_sec, echo_prints)`.
  `_send_eval` sends `session.send_message("mcp:eval", [request_id, code, echo_prints])`
  (fixed 3-element format kept for tests). In `game_helper.gd`, `_handle_eval` reads
  `echo_prints` from `data.size() > 2` (back-compatible with 2-element test sends),
  captures `prints_baseline` only when enabled, stores all 6 `_inflight_evals` keys,
  replies `mcp:eval_response` with 3 elements when `echo_prints` (2 when off), and on
  errors attaches `prints` 4th element / `_last_eval_reply["prints"]` and timeout
  `EVAL_HUNG` prints. Debugger side `_on_eval_response` uses `_parse_eval_prints(data, 2)`
  into `data_payload["prints"]` (inside `data` so Go bridge keeps it — custom keys on
  `error` top-level would be dropped by Go `ErrorDetail`), and `_on_eval_error` /
  `_on_eval_runtime_error` put `prints` in both `error.prints` and `error.data.prints`.
- **`--syntax-only` and `$` line references preserved**: `handlers/editor_handler.gd`
  `syntax_only` branch stays **byte-identical to fork `ours`** — runs before the
  `is_playing_scene()` check (works with game stopped), calls fork
  `build_syntax_check_source` / `_syntax_check_response` / `syntax_check_error`
  (pinned byte-for-byte by `demo/tests/test_editor.gd` template test; deliberately
  NOT switched to `EvalCompileProbe` per blueprint §2.2), returns `ok:true` or
  `EVAL_COMPILE_ERROR` with `code_echo`/`parse_errors`/`hint` (on headless `--syntax-only`
  `parse_errors` can be empty when EditorLogger does not surface reload rows, and
  `hint` states that explicitly — distinct from live precompile which captured rows
  in T4 headless runs). Live `$Node` references (e.g. `$Camera3D.name`) and
  `CALLER_FIRST_LINE=6` line numbers were verified in T4 live runs.

### 26.5 `ScanSettleTracker` readiness, `schedule_tick` and `on_teardown` vs Go write gate

- **`ScanSettleTracker` wiring (`connection.gd` + `plugin.gd`)**: `connection.gd`
  absorbed upstream `class ScanSettleTracker extends RefCounted` (`FAIL_OPEN_MSEC := 30_000`
  — 30s fail-open ceiling so a missing completion event cannot strand readiness in
  `importing` forever; emits `push_warning` and releases if no scan completion after
  30s idle), its `is_holding(scanning, importing, root_id, now_msec)` / `note_requested`
  / `note_request_accepted` / `note_sources_changed` methods, static/instance tracker
  pointers (`_scan_tracker` / `_owned_scan_tracker`), `start_scan_tracking()` /
  `_start_scan_tracking(filesystem)` / `_stop_scan_tracking()` /
  `_on_scan_sources_changed` / `observe_scan` / static `note_scan_requested()` /
  static `note_scan_accepted()`. Wiring verified:
  - `plugin.gd` calls `_connection.start_scan_tracking()` immediately after
    `add_child(_connection)`.
  - `connection.gd::_process` calls `observe_scan(EditorInterface.get_resource_filesystem())`
    at the top of each frame.
  - B-mirrored `filesystem_handler.gd` calls `McpConnection.note_scan_requested()`
    and `McpConnection.note_scan_accepted()` (static 0-arg signatures match).
  - `connection.gd::_notification(NOTIFICATION_PREDELETE)` and `teardown()` call
    `_stop_scan_tracking()` so filesystem signal connections are disconnected and
    never dangle across disconnect/teardown/reload.
  - Effect: after a scan is requested/accepted and finishes walking files, `readiness`
    stays `importing` until `EditorFileSystem` finishes `sources_changed` (script class
    registration window) — fixing upstream #1296's writes/`project_run` starting
    against half-registered classes.
- **Alignment with unmodified Go `RequireWritable` (`internal/bridge/readiness.go`)**:
  Go bridge readiness logic was NOT changed by this sync and matches the new plugin
  behavior end-to-end: cached `ready`/`no_scene` passes without probe; cached
  `importing`/`playing` is live-re-probed (`get_editor_state`, 2s probe timeout) with
  explicit **non-nil empty map `{}` params** (never `params:null`, §25.3 contract);
  a live-confirmed `importing` holds the write for a bounded window (probe every 500ms,
  cap 8s) before failing with `EDITOR_NOT_READY` (`error.data.sub_code = "EDITOR_IMPORTING"`,
  `retryable:true`, plus `editor_state` and `hint`); a live-confirmed `playing` fails
  non-retryable (`sub_code = "EDITOR_PLAYING"`, `retryable:false`) with `hint` and fresh
  `game_status` in `error.data` when available. `run_project` is still the SOLE
  `playing` exception: only after a successful live `playing` probe does it pass
  through to the plugin's idempotent already-running no-op (`was_already_running:true`,
  unchanged `run_token`); a failed probe, `importing`, or any other write fails closed.
  Live T4 evidence (`RS-091`, `RS-077`, Stage 3A): fast HTTP probes observed `importing`
  samples in 25ms–300ms (55 samples / 324) and 7ms–226ms (44 samples / 308) windows
  after `scan_filesystem`, then `scan_completed:true` and return to `ready`; pure
  concurrent `$CLI editor state` polling (8 threads) observed `importing` in 25/104
  samples while a concurrent `node set-property` was held by Go bridge `RequireWritable`
  for ~0.571s and then succeeded (`exit 0`) after settle without racing import.
  Longer-than-8s continuous imports refuse with `EDITOR_IMPORTING` (`retryable:true`).
  RS-077 windowed run confirmed second `project run` no-op keeps `run_token=1` while
  `scene save` fails `EDITOR_NOT_READY` / `sub_code="EDITOR_PLAYING"` with fresh
  `elapsed_msec` and `game_status.run_token=1`.
- **`dispatcher.schedule_tick` and `on_teardown`**: `connection.gd::_process` now calls
  `dispatcher.schedule_tick(Callable(self, "_send_json"))` instead of looping
  `dispatcher.tick()` and sending directly (`_send_json(data: Dictionary, allow_pre_auth := false)`
  signature is compatible with the single-arg Callable). `dispatcher.gd` absorbed
  upstream `schedule_tick` / `_flush_scheduled_tick` / `_tick_scheduled` (coalesces
  pending commands onto `process_frame` with `CONNECT_ONE_SHOT` so commands run on the
  frame after arrival outside native message-queue flush — avoids losing command
  replies or breaking stack frames when native work like `save_scene` refreshes plugin
  scripts, upstream #1334, and avoids opening native progress dialogs inside nested
  message-queue flush, Godot engine #119505) plus `_tick_active` and
  `PluginReload.is_reload_pending()` gates. `dispatcher.gd` also gained `on_teardown`
  hooks: `release_lazy_handler` calls handler `on_teardown()` where implemented plus
  `release_after_teardown`, and `quiesce_for_script_swap` quiesces on reload; fork's
  `unknown_command_error` patch is unchanged (1→1 marker). `profiler_handler.gd` (New
  from u46) uses `on_teardown` to call `_stop_untracked_profilers()` so profilers turned
  on by an AI capture are switched off on plugin unload while profilers owned by the
  editor's own panels are left alone (`untracked_profilers_stopped` on `profiler_stop`
  also cleans leftovers from an earlier plugin instance). Upstream 4.5.3+ helper
  resilience while plugin reloads mid-game — the once-per-second helper activity beacon
  substituting for the one-time boot hello — also lands via `game_helper.gd` / connection
  keep-alive paths and is covered by existing suites.


### 26.6 Go CLI surface: 235 typed ops, 29 typed op domains, flags, timeouts and `sub_code`

- **Exact arithmetic (verified by `TestUpstreamV462CountsDomainsAndInternalOnly` and
  fresh `dist/godot-ai-cli.exe` output)**:
  - `plugin.gd` `register_lazy` distinct names = **223** (212 upstream v4.6.2 + 11 fork-only).
  - `InternalOnly = 3` (`configure_client`, `remove_client`, `check_client_status`,
    each with non-empty `Reason`, never exposed by any typed op) is unchanged →
    `ops.All()` covers `223 − 3 = 220` distinct `PluginCommand` values.
  - `parity_test.go` forbids any non-`game_command` `PluginCommand` from being shared
    by more than one op → **219** single-command ops + **16** `game_command` `WrapOp`
    ops (`game` domain 15 = previous 14 + new `game type-text`, plus `editor record`
    1 with `WrapOp: "record_frames"`) = **235 typed ops** (`len(ops.All()) = 235`,
    distinct `plugin_command` = **220** because `game_command` appears 16 times and
    all other 219 `plugin_command` values appear once).
  - `commands --json` on fresh `dist/godot-ai-cli.exe` measured `len(ops)=235`,
    distinct `domain=29`, `distinct plugin_command=220`, 0 `InternalOnly` leakage.
    `plugin command coverage: 235 ops` and `bundled plugin: godot-ai v4.6.3` appear
    in `-v`. `commands --format md` title line is `Generated from ... (235 ops).`
  - **Domain count precision**: `ops.Domains()` / `domainOrder` contains **31** entries
    because it also lists `session` and `custom` (`domainOps` returns nil for both —
    they are pure CLI hand-wired groups, and `godot-ai-cli -h` lists them as root
    groups). Domains that actually carry typed ops (`ops.ByDomain()` /
    `SortedDomainsWithOps()` / distinct `domain` in `commands --json` and `##` headers
    in `commands` text output) = **29**, unchanged from the 217-op build because all
    18 new ops fall in existing 29 domains. The 29 typed domains in catalog order are:
    `editor`, `scene`, `node`, `script`, `project`, `test`, `animation`, `material`,
    `audio`, `particle`, `camera`, `signal`, `input-map`, `game`, `autoload`,
    `filesystem`, `navigation`, `shader`, `visual-shader`, `theme`, `ui`, `resource`,
    `api`, `tilemap`, `tileset`, `gridmap`, `csg`, `batch`, `logs`.
  - **Non-op (non-OpSpec) command leaves — 28 total**:
    - 17 in `ops.HandWiredLeaves` (`internal/ops/table.go`): 11 under non-op root names
      (`session list`, `session activate`, `custom list`, `custom invoke`, `call`,
      and the 6 `image` local helpers `image palette`, `image probe`,
      `image grid-detect`, `image cells`, `image view`, `image find-color`) plus **6
      under op-named domain groups** (`script run`, `tilemap dump`, `tilemap render`,
      `tilemap find-by-color`, `filesystem snapshot`, `filesystem changed`).
    - 11 root lifecycle/service leaves outside `HandWiredLeaves` and outside op specs:
      `launch`, `stop`, `status`, `serve`, `godot detect`, `godot use`,
      `plugin install`, `plugin status`, `update`, `version`, `commands`.
    - Total = 17 + 11 = **28 non-op leaves**. `tools/check-doc-coverage.sh` walks the
      cobra tree stopping at the 29 op-domain roots and finds **22 non-op leaves**
      (`17 − 6 + 11 = 22`) and requires every one to be mentioned in `SKILL.md` —
      all 22 are mentioned, and all 6 hand-wired local leaves under op-domain roots
      are ALSO mentioned in `SKILL.md` (28/28). The generator constant
      `mdNonOpLeaves` in `internal/cli/commands_md.go` already lists all 28 non-op
      leaves (`HandWiredLeaves` comment says keep in sync — verified in sync); that
      constant and all `.go` files were left **unchanged** by docs task T8.
  - **`InternalOnly = 3` and 11 fork-only ops**: `InternalOnly` unchanged; all 11
    fork-only wire commands remain registered and have typed ops:
    `project continue` (`project_continue`), `project focus` (`project_focus`),
    `node reset-property` (`reset_property`), `resource set-property` (`resource_set_property`),
    `resource spriteframes-from-sheet` (`spriteframes_from_sheet`),
    `resource spriteframes-add-animation` (`spriteframes_add_animation`),
    `resource spriteframes-add-frame` (`spriteframes_add_frame`),
    `resource spriteframes-list-frames` (`resource_spriteframes_list_frames`),
    `resource spriteframes-swap-frames` (`resource_spriteframes_swap_frames`),
    `tileset add-physics-layer` (`tileset_add_physics_layer`),
    `tileset set-tile-collision` (`tileset_set_tile_collision`).
  - Hardcoded count assertions updated by T3 only where needed: `internal/ops/parity_test.go:166`
    `got != 217` → `got != 235` and `internal/ops/upstream_v441_test.go:65` `217` → `235`
    (original file/test names kept with Chinese comment explaining v4.6.2 bump);
    `TestPluginCommandParity` and `TestErrorCodeParity` were NOT relaxed and pass.

#### 26.6.1 The 18 new typed ops — exact wire mapping from fresh `commands --json`

All 18 rows below are extracted programmatically from fresh `dist/godot-ai-cli.exe commands --json`
(`domain`, `name`, `plugin_command`, `timeout_sec`, `write`, `params`) — `Write` and
`timeout_sec` match the table's OpSpec fields. `WrapOp` is non-empty only for
`game type-text` (`"type_text"` on `game_command`, wrapping wire params as
`{"op":"type_text","params":{...}}`); the other 17 are direct plugin commands.
None of the 18 has CLI-side-only flags (`cli_flags` is `[]` for all 18 — `--params`,
`--session`, `--http-port`, `--pretty` are standard common flags). Parameter notation:
`--flag (kind, req, ...)` marks `Required: true`; `def` shows `Default` string when
non-empty. Remember zero-value optional flags are omitted from the wire unless
explicitly passed (`flag.Changed`) or supplied via `--params` — `KindString` with a
non-empty default (`space="local"`, `sort-by="self"`, `max-functions`/`top-n` ints)
sends its default when not explicitly overridden.

| # | CLI op | PluginCommand | WrapOp | Write | Timeout | Params (`flag` / `kind` / `req` / `default`) |
|---|---|---|---|---|---|---|
| 1 | `scene inherit` | `inherit_scene` | — | true | 30s | `--base-path` (string, req); `--path` (string, req) |
| 2 | `scene instantiate` | `instantiate_scene` | — | true | 30s | `--scene-path` (string, req); `--parent-path` (string); `--name` (string); `--scene-file` (string); `--space` (string, def `local`); `--position` (json); `--rotation-degrees` (json); `--scale` (json) |
| 3 | `resource multimesh-set-instances` | `multimesh_set_instances` | — | true | 32s | `--path` (string, req); `--instances` (json, req); `--mesh-path` (string); `--mesh-node-path` (string); `--scene-file` (string) |
| 4 | `resource mesh-surface-formats` | `mesh_surface_formats` | — | false | 8s | `--node-path` (string, req); `--scene-file` (string); `--offset` (int, def `0`); `--limit` (int, def `16`) |
| 5 | `animation add-bezier-track` | `animation_add_bezier_track` | — | true | 8s | `--player-path` (string, req); `--animation-name` (string, req); `--track-path` (string, req); `--keyframes` (json, req) |
| 6 | `animation add-audio-track` | `animation_add_audio_track` | — | true | 8s | `--player-path` (string, req); `--animation-name` (string, req); `--target-node-path` (string, req); `--keyframes` (json, req) |
| 7 | `audio interactive-create` | `audio_interactive_create` | — | true | 8s | `--path` (string, req); `--clips` (json, req); `--initial-clip` (string) |
| 8 | `audio interactive-get` | `audio_interactive_get` | — | false | 8s | `--path` (string, req) |
| 9 | `audio interactive-switch` | `audio_interactive_switch` | — | false | 8s | `--player-path` (string, req); `--clip` (string, req) |
| 10 | `camera check-framing` | `camera_check_framing` | — | false | 8s | `--camera-path` (string, req); `--target-paths` (json, req); `--scene-file` (string) |
| 11 | `csg bake-mesh` | `csg_bake_mesh` | — | true | 32s | `--path` (string, req); `--resource-path` (string, req); `--scene-file` (string); `--apply-material-override` (bool) |
| 12 | `editor viewport-overlays` | `get_viewport_overlays` | — | false | 8s | no flags |
| 13 | `material inspect-surfaces` | `material_inspect_surfaces` | — | false | 8s | `--node-path` (string, req); `--scene-file` (string) |
| 14 | `game profiler-start` | `profiler_start` | — | false | 15s | `--profilers` (json); `--max-functions` (int, def `128`); `--include-native` (bool) |
| 15 | `game profiler-stop` | `profiler_stop` | — | false | 15s | no flags |
| 16 | `game profiler-status` | `profiler_status` | — | false | 8s | no flags |
| 17 | `game profiler-get` | `profiler_get` | — | false | 8s | `--top-n` (int, def `20`); `--sort-by` (string, def `self`); `--last-frames` (int, def `0`); `--per-frame` (bool); `--per-frame-offset` (int, def `0`); `--per-frame-limit` (int, def `500`); `--custom-monitors-offset` (int, def `0`) |
| 18 | `game type-text` | `game_command` | `type_text` | false | 15s | `--text` (string, req); `--submit` (bool) |

Cross-check against plugin registration and batch rules:

- The **17 non-`game_command`** wire commands above (`inherit_scene`, `instantiate_scene`,
  `multimesh_set_instances`, `mesh_surface_formats`, `animation_add_bezier_track`,
  `animation_add_audio_track`, `audio_interactive_create`, `audio_interactive_get`,
  `audio_interactive_switch`, `camera_check_framing`, `csg_bake_mesh`,
  `get_viewport_overlays`, `material_inspect_surfaces`, `profiler_start`,
  `profiler_stop`, `profiler_status`, `profiler_get`) are each one of u46's 17 new
  `register_lazy` commands in `plugin.gd`, and 17 + `type_text` (handled by the existing
  `game_command` `type_text` branch in `game_helper.gd`) = **18 new typed ops**.
  `plugin.gd` also registers lazy handlers `multimesh` and `profiler` (new files
  `handlers/multimesh_handler.gd` and `handlers/profiler_handler.gd`).
- **`Write` rationale verified against upstream Python and GDScript**:
  - `audio interactive-switch` is `Write: false` on purpose: upstream `audio.py`
    deliberately omits `require_writable_async` because it switches live preview
    playback (`switch_to_clip`) without modifying the scene or `.tres` resource.
  - All 4 `game profiler-*` ops are `Write: false` so they work while `playing` (and
    require an attached editor debugger session rather than merely `is_playing_scene()`).
  - `game type-text` is `Write: false` like the other 14 `game` `WrapOp` commands.
  - `editor screenshot` kept `Write: false` (not changed to `true`) so `--source game`
    continues to work while `playing`; its `--save-to` branch behavior is unchanged.
- **Timeout chain and exact budgets**:
  - Two new constants in `internal/ops/table.go` with Chinese comments:
    `ScenePlacementTimeout = 30 * time.Second` (`scene inherit`, `scene instantiate`)
    and `BulkBakeTimeout = 32 * time.Second` (`resource multimesh-set-instances`,
    `csg bake-mesh` — 30s plugin deferred budget + 2s margin so the plugin's own
    timeout/result envelope arrives first; plugin constants `_DEFERRED_TIMEOUT_MS=30000`
    in `multimesh_handler.gd`, `_BAKE_DEFERRED_TIMEOUT_MS=30000` in `csg_handler.gd`,
    and `_INHERIT_TIMEOUT_MSEC=10000` + 1000 = 11s deferred budget for `inherit_scene`).
    `game profiler-start`/`profiler-stop` use `GameTimeout` (15s; plugin handlers return
    synchronously with async 2s `START_MARKER_TIMEOUT_MSEC` marker/drain timers on
    later frames); `profiler-status`/`profiler-get` use `DefaultTimeout` (8s).
  - End-to-end budget verification (T3 source check): CLI `executeOpRaw` sends
    `"timeout_sec": timeout.Seconds()` and sets HTTP client timeout `timeout + 15s`;
    daemon `handleExecute` (`maxExecuteTimeoutSec = 600.0`) sets `ctx` deadline
    `timeout + 5s` and passes `timeout` to bridge `SendCommand`, which uses
    `context.WithTimeout(ctx, timeout)` with no 8s/30s cap. So 30s/32s budgets are
    not prematurely cut by a default 8s timeout anywhere on the path.
  - New wire param semantics of note (all documented in each op's `Usage`/`DocNote`):
    - `scene instantiate` `position`/`rotation_degrees`/`scale` use `KindJSON` (`pj`) so
      both JSON objects and (for Node2D `rotation_degrees`) numbers pass through; arrays
      `[x,y,z]` reach plugin `parse_fields` and fail `WRONG_TYPE`. `space` default
      `"local"` is sent by default (`global` refused). `--scene-file` is an expected
      edited-scene guard (`require_edited_scene` — mismatch → `EDITED_SCENE_MISMATCH`),
      never placement into an unopened scene file. Same expected-scene guard convention
      applies to `multimesh-set-instances`, `mesh-surface-formats`,
      `material inspect-surfaces`, `camera check-framing` and `csg bake-mesh`.
    - `audio interactive-create` `initial_clip` has `Default: ""` → omitted when flag
      not passed so plugin defaults to `clips[0].name` (explicit `--initial-clip ""`
      sends empty string and fails plugin validation — documented). `clips` allows
      only `{name, stream_path}` keys, 1..63 items.
    - `resource multimesh-set-instances` always builds a new candidate MultiMesh:
      `use_colors`/`use_custom_data` enabled iff any row has that key (omitting on
      every row resets old `use_colors=true` to false — noted in DocNote); rows only
      allow `transform`/`color`/`custom_data`; `MAX_INSTANCES=4096` (`[]` allowed to
      clear); scripted or `TRANSFORM_2D` MultiMeshes refused.
    - `game profiler-get`: all 5 int params are validated unconditionally by plugin
      `_int_param` (`per_frame_limit` must be `1..2000` even when `per_frame=false`),
      so `per-frame-limit` `Default` is `"500"` (equals plugin `DEFAULT_PER_FRAME_LIMIT`,
      sent every call — never sends invalid 0); `top-n` `"20"` (1..200) and `sort-by`
      `"self"` (`self|total|calls`) are sent at default; `per-frame-offset > 0` while
      `capturing && per_frame` is refused (`VALUE_OUT_OF_RANGE`). `profiler-get` does
      NOT fail when no capture was started (returns current `capturing:false` and
      empty/zero summaries — DocNote corrected from blueprint's initial guess to
      actual source). `profiler-start` `--profilers` omitted → plugin default
      `VALID_PROFILERS` (`scripts`, `visual`, `monitors`); `max-functions` 16..512
      default 128 sent; capture caps `MAX_FRAMES=36000` (scripts/visual) and
      `MAX_MONITOR_FRAMES=3600` with `truncated:true` auto-stop. Profiler ops are NOT
      in `batch_handler.gd` `FORBIDDEN_SUBCOMMANDS` (synchronous replies).

#### 26.6.3 Error `sub_code` constants, Go pass-through and `batch execute` limits

- **`utils/error_codes.gd` (B-class, byte-identical to u46)**: adds sub-code constant
  families — **12** `DISCOVERY_SUB_*`, **26** `MUTATION_SUB_*` (including 8
  `MUTATION_PATH_REWRITE_*`), **10** `GAME_NOT_READY_SUB_*` and **5**
  `GAME_FAILURE_SUB_*` (53 constants total; all string values start with
  `DISCOVERY_` / `MUTATION_` / `GAME_NOT_READY_` / `GAME_`). All `error.data.sub_code`
  values on the wire are the string literals from `error_codes.gd`, such as
  `"GAME_NOT_READY_BREAK"` and `"EDITOR_VIEWPORT_UNAVAILABLE"`. Every CLI
  DocNote, ResponseNote and prose doc lists these exact wire string values
  (enforced by `TestDocStringsDoNotEmitSubCodeConstantNames`, §26.6.4).
  `TestErrorCodeParity` regex `:=\s*"([A-Z_0-9]+)"` collects all of them into
  `pluginCodes` (only enlarges the legal set; every bridge `Code:` string still
  lies in `pluginCodes ∪ cliSideOnly`; parity test green unrelaxed).
- **Top-level codes and `error.data` shapes (Go bridge forwards `error.data`
  verbatim via `ErrorDetail.Data map[string]any` in `internal/bridge/envelope.go`)**:
  - `EDITOR_NOT_READY`: `sub_code` wire values `"EDITOR_IMPORTING"`,
    `"EDITOR_PLAYING"`, `"EDITOR_NO_SCENE"`, `"EDITOR_GAME_NOT_RUNNING"`,
    `"EDITOR_VIEWPORT_EMPTY"`, `"EDITOR_VIEWPORT_NOT_3D"`,
    `"EDITOR_VIEWPORT_UNAVAILABLE"`, `"EDITOR_UNAVAILABLE"`, `"EDITOR_TEST_RUNNING"`
    plus `retryable` (bool) and `hint` (non-empty hint strings; `make_not_ready` and
    Go `internal/bridge/readiness.go`), `editor_state`, and fresh `game_status` on
    `EDITOR_PLAYING` where available.
  - `EVAL_GAME_NOT_READY`: `sub_code` from the 10 `GAME_NOT_READY_*` wire values
    (`make_game_not_ready` sets `data = {"sub_code": ...}`; top-level code stays
    `EVAL_GAME_NOT_READY`; note `make_game_not_ready` does NOT set `retryable`, so
    read `sub_code` to decide what to do).
  - `INTERNAL_ERROR` game-command failures via `_send_game_failure`: `sub_code`
    from the 5 `GAME_FAILURE_*` wire values (`GAME_COMMAND_TIMEOUT`,
    `GAME_CONTROL_TIMEOUT`, `GAME_REPORTED_ERROR`, `GAME_CONTROL_UNAVAILABLE`,
    `GAME_CONTROL_VERIFICATION_FAILED`; `data = {"sub_code": ...}`).
  - Filesystem operations (`filesystem_mutation.gd`):
    - Pre-commit refusal faults via `_fault_result` / `_unchanged`: top-level
      `error.code` is `INVALID_PARAMS` for `MUTATION_*` refusals and
      `FILESYSTEM_DISCOVERY_FAILED` for `DISCOVERY_*` discovery faults, and
      `error.data` carries `sub_code`, `outcome` (both refusal paths pass
      `"unchanged"`) and `retry_safe` (`true` for `"unchanged"` / `"rolled_back"`).
      `DISCOVERY_CANCELLED` is local to a cancelled job and never returned to its
      caller (`_fault_result` comment; only `DISCOVERY_EXPIRED` is reported from
      `_expiry_fault`). `referenced_by` entries carry `via` for literal-reference
      hits; UID refusals carry `uid` and `target` (plus `mapped_path` when the UID is
      mapped to another path and `owner` on discovery refusals per upstream 4.5.2
      contract).
    - Mid-execution move/remove failures call `_failure(...)` with its DEFAULT
      top-level code (`Errors.INTERNAL_ERROR`), NOT `INVALID_PARAMS`: move failure
      passes `outcome` (`"unchanged"` if nothing applied, `"rolled_back"` if every
      applied rename was restored, `"partial"` if rollback left `unrestored` items)
      and `{"applied": ..., "unrestored": ...}`; remove failure passes `outcome`
      (`"unchanged"` if `removed` is empty, else `"partial"`) and
      `{"removed": ..., "remaining": ..., "trashed": ...}`. `error.data.retry_safe`
      is always computed by `_failure` (`true` iff `outcome` is `unchanged` or
      `rolled_back`). So on filesystem move/rename/remove errors branch on
      `error.data.retry_safe` and `error.data.outcome`, NOT `retryable` and not a
      single assumed top-level code. (Success replies on move/remove also carry
      `data.outcome = "committed"`.)
  - `EVAL_COMPILE_ERROR`: `error.data` `code_echo` / `parse_errors` / `hint` /
    `game_status` (and `prints` on error paths when `--echo-prints` was set,
    `truncated:true` when >5 parse errors dropped), per §26.4.
- **`hint` vs upstream #1418 `next_call` boundary (verified in both source trees)**:
  upstream #1418's structured `next_call` read-only recovery suggestions
  (`data["next_call"] = {"tool": "scene_get_hierarchy"|"node_get_properties", "arguments": {...}, "reason": "..."}`)
  are added in **upstream Python `src/` only** — `src/godot_ai/godot_client/client.py:279-296`
  (on `set_property` `NODE_NOT_FOUND` / `PROPERTY_NOT_ON_CLASS` with a non-blank
  bound `session_id` and `next_call` not already in `data`) and
  `src/godot_ai/handlers/_readiness.py:231` — with **0 occurrences** of `next_call`
  anywhere in upstream `plugin/addons/godot_ai/`. Because the fork's Go daemon
  replaces the Python server, Go does not synthesize `next_call`. What IS active on
  the fork Go-daemon path: `error.data.hint` strings from plugin
  `ErrorCodes.make_not_ready` and `scene_path.gd` (`EDITOR_NO_SCENE` hint) and
  `EVAL_COMPILE_ERROR` PowerShell-5.1 `--code-file` hint, Go `readiness.go`
  importing/playing `hint` strings and `server.go` connection-rejection restart
  `hint`, `sub_code` and `retryable` above, plus plugin `node set-property`
  `data.warnings` (ownerless node / non-`PROPERTY_USAGE_STORAGE` property). Also
  Python `client.py`'s Python-side circuit-breaker / `PendingCommandLimitError`
  (`TRANSPORT_OVERLOADED`) envelopes and `new_errors_hint`/`new_warnings_hint`
  diagnostic-count injection live in Python `src/` and are not part of the Go
  daemon path. `SKILL.md` Failure handling and `references/troubleshooting.md`
  document `sub_code` + `retryable`/`outcome`/`retry_safe` + `hint` accurately
  without claiming Python-only `next_call` exists.

- **`batch execute` (`batch_handler.gd`, B-mirrored u46)**: runs synchronously in
  one dispatcher tick (`MAX_BATCH_COMMANDS = 500`), outside the 4ms frame budget.
  Pre-validation happens before executing any sub-command: each entry must be a
  dict with non-empty `command` and Dictionary `params` (malformed shape →
  `WRONG_TYPE` before earlier mutations could commit), command must be registered
  (`UNKNOWN_COMMAND` with fuzzy `suggestions` — wire names like `create_node`, not
  CLI kebab names), and `FORBIDDEN_SUBCOMMANDS` hits fail with `VALUE_OUT_OF_RANGE`.
  The **10** `FORBIDDEN_SUBCOMMANDS` keys are: `reload_plugin`, `batch_execute`,
  `run_tests`, `game_command` (covers ALL 16 `WrapOp` ops — `input_key`,
  `type_text`, etc., plus `editor record` — because `dispatch_direct` strips
  `_request_id` so out-of-band replies have no completion channel in batch),
  `csg_bake_mesh`, `inherit_scene`, `multimesh_set_instances`, `configure_client`,
  `remove_client`, `instantiate_scene`. Deferred `custom_tool:*` specs
  (`spec.deferred`) are also rejected with `VALUE_OUT_OF_RANGE` (and
  `CUSTOM_TOOL_NOT_UNDOABLE` when `undo=true` and tool is not undoable). Inside a
  batch, `take_screenshot` with `source="viewport_2d"` and non-empty `view_target`
  is refused (`VALUE_OUT_OF_RANGE`). Synchronous `profiler_*` ops are NOT in
  `FORBIDDEN_SUBCOMMANDS`. Catalog `DocNote`s and `SKILL.md` direct agents to call
  forbidden entries standalone.

#### 26.6.4 Documentation sync mechanism and DocNote contract alignment

- `godot-ai-skill/references/commands.md` is generated mechanically by running the
  frozen fresh `dist/godot-ai-cli.exe commands --format md` (never hand-edited); repo
  snapshot `godot-ai-cli/skill/` is produced by `script/sync-skill.sh` after running
  `script/skill-ops-count.sh --render` against that same binary (`~235 editor ops`
  and `for any of the 235 ops`, each exactly once). `tools/check-doc-coverage.sh`
  check 4b diffs `skill/references/commands.md` against generator output
  byte-for-byte. `internal/cli/commands_md.go` was not modified (non-op
  `mdNonOpLeaves` already lists all 28 non-op leaves, and all 22 non-op-domain cobra
  leaves plus all 6 local leaves under op-domain roots are mentioned in `SKILL.md` —
  28/28 non-op leaf coverage).
- **DocNote contract alignment (landed in `internal/ops` and reflected in the
  regenerated catalog)**: this sync's final documentation pass also corrected the
  op-table DocNotes/ResponseNotes at their Go source, so generated
  `references/commands.md` and the prose docs now state the identical contract with
  no residual wording drift. `editor eval`'s `DocNote` in `internal/ops/editor.go`
  now states editor-side pre-compilation semantics (`EvalCompileProbe` over the
  exact `EvalScript` wrapper — parse errors return `EVAL_COMPILE_ERROR` immediately
  with `data.code_echo`, `data.parse_errors`, `data.hint` and `data.game_status`
  WITHOUT breaking or interrupting the running game and with no `project continue`
  needed for pre-compiled syntax errors; game-side runtime errors still use the fork
  break-recovery auto-continue path with `project continue` manual fallback;
  `--syntax-only` checks compilation in the editor process without a running game).
  All `sub_code` values written in DocNote, ResponseNote and parameter `Usage`
  strings now use the real wire string literals from
  `plugin/godot_ai/utils/error_codes.gd` — `"EDITOR_VIEWPORT_UNAVAILABLE"`,
  `"EDITOR_PLAYING"`, `"EDITOR_IMPORTING"`, `"EDITOR_GAME_NOT_RUNNING"`,
  `"GAME_REPORTED_ERROR"` and `"GAME_NOT_READY_BREAK"` (with top-level codes
  `EDITOR_NOT_READY`, `EVAL_GAME_NOT_READY` and `INTERNAL_ERROR` respectively) —
  rather than GDScript constant identifiers. To keep this invariant enforced in CI,
  `internal/ops/docstring_contract_test.go` adds
  `TestDocStringsDoNotEmitSubCodeConstantNames` (name taken directly from that
  file), which parses `error_codes.gd` into constant-name→wire-value maps and scans
  every op's `DocNote`, `ResponseNote`, `HelpNote` and parameter `Usage` for
  constant identifiers whose name differs from their value, checks every extracted
  `sub_code=` value against defined `wireValues`, and pins `editor eval` DocNote to
  pre-compilation wording without the old break-auto-resume sentence. It went red
  before the string fixes (19 expected assertion failures, 0 compile errors) and
  green after; full `go test ./... -count=1` on the frozen tree passes (12 packages
  `ok` + 5 `[no test files]`), and the docs task re-ran the focused test with exit 0.
  That DocNote-only intermediate pass changed 9 `commands.md` lines relative to
  the initial T8 catalog (params, summaries, timeouts, flags and `(235 ops)` counts
  unchanged, 0 sub-code constant identifiers, 0 old break-auto-resume phrases).
- **Current final frozen binary and catalog SHA-256 (after all cold-start replay
  fixes in §26.6.5 landed)**: following the replay follow-up fixes, `dist` was
  rebuilt **exactly once** in the fix window and frozen thereafter. The **current
  frozen `dist/godot-ai-cli.exe` SHA-256 is
  `5147c41549adb273eb6ba28fabe1f12e372eefc7fd5636c50d58382571b62d3a`** (matches
  `.replay-lanes/_upstream/frozen-dist-sha.txt` byte-for-byte modulo the trailing
  LF; verified unchanged immediately before and after this documentation backfill
  and never rebuilt during or after follow-up replays). `godot-ai-skill/references/commands.md`
  and the synced `godot-ai-cli/skill/references/commands.md` both have SHA-256
  `8904448b5dbfc9dfce2a58e11c19e9680874921ba66486047072a9ad6562bc44` (897 lines LF)
  and are byte-identical to the final frozen `dist` `commands --format md` output.
  Why `commands.md` SHA did not change on the final rebuild: the follow-up
  `--patch` `Usage` string edit affects only Cobra `-h` flag-usage text and the
  domain `RunE` edit affects only unknown-subcommand handling, whereas
  `commands --format md` renders parameter flag names/kinds/defaults, `DocNote`,
  `ResponseNote` and `CLIFlags` — neither `ParamSpec.Usage` nor `RunE`. Verified
  byte-for-byte (`added=0 / removed=0` lines) and synced via `sync-skill.sh` in
  the fix task, and re-verified byte-for-byte in this docs pass **without**
  re-running `--render` or `sync-skill.sh` and **without** touching source
  `godot-ai-skill/`. Source `godot-ai-skill/` and repo `godot-ai-cli/skill/` retain
  identical 6-file SHA-256 sets. `SKILL.md`, `references/troubleshooting.md`, both
  READMEs and `RELEASE_NOTES.md` all agree with this final catalog.

#### 26.6.5 Cold-start multi-agent RS replay and follow-up fixes

This section records the completed cold-start replay of the local regression
scenario registry, the bugs it surfaced, the single rebuild/freeze window that
fixed them, the registry corrections, and the follow-up re-verification results
on the final frozen `dist`.

##### 26.6.5.1 Six cold-start members, 94 identifiers / 93 chapters, full audit of `verdict`s

- **Independent cold-start execution**: 6 mutually distinct fresh cold-start replay
  members (`R-OFF` offline host group, `R-DUAL` dual-lane concurrency scenario, and
  lane groups `R-L1` (Lane 1), `R-L2` (Lane 2), `R-L3` (Lane 3), `R-L4` (Lane 4)) —
  fresh contexts with zero shared implementation memory — replayed the full local
  registry `tools/regression-scenarios.md` (`Parallel replay protocol`, waves of at
  most 2 concurrently active workers, Lane 0 and 8000/9500 never used, `-Purge`
  never used, Prereq rebuild-to-`dist` instructions skipped per frozen-`dist` rule).
- **Registry scope and coverage proof**: the local registry has **93** unique
  top-level `## RS-NNN` chapter headings covering **RS-001..RS-094** (`RS-006` lives
  inside the `RS-005` chapter). `R-L3` reported `RS-005` and `RS-006` as separate
  verdict items (`basis`: "20 个报告判定项（19 个顶层章节 + 拆列的 RS-006）"), so the
  six JSONs contain **94 verdict items** in total. Programmatic union of their
  top-level IDs equals **`{RS-001..RS-094}` with 94 distinct IDs, `missing = []`,
  `duplicates = []`** (re-computed independently in this docs backfill).
- **Where numbers come from**: each group's JSON top-level `sections[].verdict` (or
  `entries[].verdict` for `R-OFF`, single top-level `verdict` for `R-DUAL`) is that
  group's final recorded verdict **after** its in-protocol clean-lane isolated
  retries for initial failures and any captain registry currentization performed
  between waves. Earlier pre-currentization and first-attempt results are preserved
  in nested fields (`pre_currentization`, `initial_result`, `isolated_retry_result`,
  `attempt1_non_blocking_env_failure`) and are **not** overwritten or deleted.
  Reports: `.replay-lanes/_upstream/reports/rs-replay-{R-OFF,R-DUAL,R-L1,R-L2,R-L3,R-L4}.{json,md}`.

Per-group recorded tally (from the 6 JSON files read directly):

| Group | Verdict items (top-level chapters) | Stored top-level PASS | Stored top-level FAIL | Audited notes on initial / nested / currentized results |
|---|---|---:|---:|---|
| `R-OFF` | 15 | 15 | 0 | 15/15 PASS including `RS-068` (`verdict: "PASS"` per its own Pass criteria on a Windows non-Flatpak host: Step 1 Windows static `HOST_XDG_CONFIG_HOME` assertions pass (`internal/` Go files with `HOST_XDG_CONFIG_HOME` = 0; `transport_capability.gd` has 2 hits); Steps 2–4 are Flatpak-only branches marked `environment_na: true` printing `N/A (Flatpak-only)` and explicitly non-failing per Pass criteria; `na_entry_count` summary field is 0 because entry verdict is `PASS`). |
| `R-DUAL` | 1 (`RS-023`) | 1 | 0 | `RS-023` dual-lane concurrent replay PASS (72.42s): two editors concurrently `ready` with distinct PIDs and session IDs (lane 1 `8110/9610`, lane 2 `8210/9710`), materialized addons 4.6.3, distinct pins, `known_daemons` lane-local, zero `EDITOR_ALREADY_OPEN`, workspace root `demo/.godot/godot_ai_ports.json` absent throughout. First shell attempt failed on a non-product console codepage issue (default CP936/GBK console made PowerShell emit GBK bytes that Steps Python decoded as UTF-8); switching console to UTF-8 (`chcp 65001`) passed the verbatim Steps block. |
| `R-L1` | 19 | 17 | 2 | Top-level FAILs: `RS-050` and `RS-054` — both failed identically on initial run and clean `clean+provision` isolated retry, both audited as stale scenario assertion / fixture-order expectations (not product bugs; closure below). `RS-082` top-level PASS: Steps bash block exited 0 in initial and isolated retry and in the verbatim pass-criteria clean run; a harness-only extra supplement probe derived from the `Unit test` parenthetical short name `(multimesh)` used wrong suite name `multimesh`, while real suite `suite_name()` = `multimesh_instances` passed 17/17 and `mesh_surface_formats` tests 3/3. |
| `R-L2` | 20 | 18 | 2 | Top-level FAILs: `RS-040` and `RS-052` — **both are real product bugs** (fixed below). `RS-028` and `RS-043` have stored top-level `verdict = PASS` after running captain-currentized Steps: `RS-028` currentized initial 10/10 checks PASS vs `pre_currentization` 7/9 initial (2 FAIL checks on beta.24 `game_status_before_continue` break literals); `RS-043` currentized initial 7/7 PASS vs `pre_currentization` 10/13 initial (3 FAIL checks on beta.26 literal `"4.2.5"` strings). All pre-currentization data is preserved in `sections[].pre_currentization`. (`t15` also re-ran currentized `RS-028` in its JSON/MD — reflected in top-level `RS-028` PASS.) |
| `R-L3` | 20 items across 19 chapters | 20 items (`top_level_19_chapter_PASS = 19`) | 0 | All 20 items PASS, top-level chapters 19/19 PASS (`fail_ids = []`, `missing = []`, `extra = []`, exact 20-ID set check passed; `RS-005` and `RS-006` both individually PASS). Harness preflight generator bugs encountered during its runs were archived separately in `harness-bug-archive/` and disclosed in `harness_preflight_transparency_note`, none left as top-level FAIL. |
| `R-L4` | 19 | 18 | 1 | Top-level FAIL: `RS-058` (closure below). Three items whose initial runs failed on replay-harness issues turned PASS on clean isolated retry and are stored top-level `PASS`: `RS-021` (driver pre-flight before any lane launch checked single-space literal `'bundled plugin: godot-ai v4.6.2'` against column-padded `-v` text `'  bundled plugin:      godot-ai v4.6.2 (forked, ...)'`; clean retry PASS 147.33s with `4.6.2` patch-drift `serve` D2 PID0 `43924` reused, WS `9910` inherited, `plugin_stale:true`, D1 111/3677 `failed=0` + 5 named cases non-skip); `RS-022` (Step 8 same single-space `-v` literal mismatch after Steps 1–7 all passed; clean isolated retry PASS 113.1s using field/regex match `bundled plugin:\s+godot-ai v4\.6\.3\b` — literal single-space check explicitly recorded `false`); `RS-030` (harness Python path-containment check compared forward-slash `lane_demo` with backslash `abspath` before Steps 2–6; clean isolated retry PASS 24.78s — `outcome='committed'`, `filesystem` suite 40/40 `failed=0`). `initial_counts` for `R-L4` initial first pass: 15 PASS / 4 initial FAIL (`RS-021`, `RS-022`, `RS-030`, `RS-058`) → 3 PASS on clean retry + 1 remaining FAIL (`RS-058`). |

- **Aggregate stored top-level verdict across the 6 JSONs**: **89 PASS / 5 FAIL**
  out of **94** items (`15 + 1 + 17 + 18 + 20 + 18 = 89` PASS; FAILs are `RS-050`,
  `RS-054` (`R-L1`), `RS-040`, `RS-052` (`R-L2`), `RS-058` (`R-L4)`). No unrun or
  blocked top-level sections exist (`missing = []`, `extra = []` in `R-L2`, exact
  set checks in `R-L1`/`R-L3`/`R-L4`/`t29`).
- **Captain's audited 7-ID whitelist check (Step 0 gate for this docs task)**:
  captain's authoritative 7-ID initial-FAIL whitelist is
  **`{RS-050, RS-054, RS-028, RS-052, RS-040, RS-043, RS-058}`** (`RS-028` and `RS-043`
  are in it because their *initial* runs failed before currentization even though
  their stored top-level `verdict` is already `PASS`; nested `initial_result` or
  `pre_currentization` FAILs on `RS-021`/`RS-022`/`RS-030` and pre-currentization
  fields are disclosed history, never counted as extra top-level FAILs). Every
  stored top-level non-PASS item (`RS-050`, `RS-054`, `RS-040`, `RS-052`, `RS-058`)
  lies inside this 7-ID set — **0 extra/un-audited FAIL or missing/blocked scenarios
  outside the whitelist**, so no audit-hold pause was required and this backfill
  proceeded.

##### 26.6.5.2 Four bugs fixed in one single `dist` rebuild window (all RED → GREEN, then frozen)

All four fixes below landed in **one single** `go build -o dist/godot-ai-cli.exe ./cmd/godot-ai-cli`
window (`build_count_for_dist: 1`, build exit 0). Since that build, `dist` has never
been rebuilt again: SHA-256 `5147c41549adb273eb6ba28fabe1f12e372eefc7fd5636c50d58382571b62d3a`
(written to `.replay-lanes/_upstream/frozen-dist-sha.txt` with trailing LF and verified
identical before and after every subsequent replay and this docs task). `dist -v`
still reports `protocol version: 2`, `bundled plugin: godot-ai v4.6.3 (forked, major.minor must match)`,
`plugin command coverage: 235 ops`.

1. **Product bug 1 (`RS-052`) — `game node-screen-rect` doubled non-origin `Control` position**:
   - Root cause: `plugin/godot_ai/runtime/game_helper.gd::_game_node_screen_rect` took
     `item.get_rect()` into `local_rect` and then multiplied `xform`
     (`get_global_transform_with_canvas()`) onto `local_rect.position`. For `Control`,
     `get_rect().position` is already in parent space while `xform` also contains
     translation, adding the position twice (authored `[100,50]` reported as
     `[200,100]`). The previous unit probe had `_probe.position=(0,0)`, hiding the
     offset bug; CLI `editor screenshot --coords canvas` mapping itself was correct.
   - Fix (`game_helper.gd`, exact **+4/-0** diff, Chinese `##` comment): inside
     `if item.has_method("get_rect"):` right after `var local_rect: Rect2 = item.get_rect()`,
     for `item is Control` set `local_rect = Rect2(Vector2.ZERO, local_rect.size)` so
     `xform` multiplies a zero-origin local rect (`position` is then solely from `xform`).
     `canvas_rect_to_image_rect`, `corner_a`/`corner_b`/`expand` and non-`Control`
     (e.g. `Sprite2D`) branches untouched.
   - Regression test (`demo/tests/test_screenshot_coords.gd`): appended inside the
     **existing** function `test_node_screen_rect_control_maps_canvas_to_image_space`
     (no new `func test_`: file count **15 → 15**, whole-project `func test_` count
     stays **3693**, suites **111**, general result rows **3677** all unchanged).
     **18 new assertions per execution**: block A (`_probe.position=(100,50)`,
     `size=(80,60)` — `found:true`, `canvas_rect` position equals independent
     `get_global_transform_with_canvas().origin` within `<0.01`, absolute pins
     `x≈100`/`y≈50` and anti-regression `|x-200| >= 1.0`, size `80/60`, float unrounded
     `image_rect == canvas_rect*scale`); block B (child `ChildBox(30,20)` size `50x40`
     under parent `ParentBox(70,30)` — position equals `child_origin` and not
     `child_origin + child.position`); block C (`remove_child` + `free()` and restore
     `_probe.position=Vector2.ZERO`, `_probe.size=Vector2(60,60)`).
   - **RED** (before `game_helper.gd` fix, Lane 3 lane `game_helper.gd` verified
     unfixed): `total=15, passed=14, failed=1, skipped=0, assertions=118`,
     `load_errors` empty — sole failure `test_node_screen_rect_control_maps_canvas_to_image_space`
     with message `非原点 canvas_rect.x = 200.000000，应等于全局画布原点 100.000000`
     (pure value assertion failure, not parse/load error; evidence
     `.replay-lanes/_upstream/bugfix-both-work/bugA-red.json`).
   - **GREEN** (after fix, lane `game_helper.gd` verified containing fix marker):
     `total=15, passed=15, failed=0, skipped=0, assertions=118` (`bugA-green.json`).

2. **Product bug 2 (`RS-040`) — `plugin install` false `PROJECT_PLUGIN_MISMATCH` restart loop from dead/superseded rejection records**:
   - Root cause: `internal/cli/rejections.go::inMemoryPluginVersions` appended all
     matching rejection entries from the daemon's `recent_rejections` ring buffer
     without checking `rejectionPIDAlive(pid)` (which `status` already used for its
     `recent_rejections` view) and without filtering rejections superseded by a live
     `ready` session for the same project. Consequently, after the user killed an
     old 3.2.10 editor and started a new 4.6.3 editor to `ready`, `plugin install`
     still emitted a present-tense `PROJECT_PLUGIN_MISMATCH` ("内存中仍是 3.2.10")
     from an already-dead PID's historical `rejected_handshake` ring entry and told
     the user to quit/reopen the editor again — a restart loop that restarting cannot fix.
   - Fix (`internal/cli/rejections.go`, 3 diff hunks **only** inside
     `inMemoryPluginVersions`): save `sessionsList` from the already-fetched
     `/godot-ai/cli/sessions` snapshot (shared with `connected_session` collection
     and `readySessionIDForProject` — no extra HTTP request); `connected_session`
     handling unchanged; for project-matching rejection entries with numeric
     `editor_pid` (accepts `int`/`float64`): if `pid > 0`, include only when
     `rejectionPIDAlive(pid)` is true; if `pid <= 0` (or missing/0), include
     conservatively only when `readySessionIDForProject(sessionsList, projectDir) == ""`
     (no ready session for that project has superseded it). Chinese comment added.
     `editorRestartWarning`, `renderedRecentRejections`, `rejectionLifecycle` untouched.
   - Regression tests: new `internal/cli/rejections_install_filter_test.go` (uses
     real `startRecordedDaemon`, `mockplugin.DialRejected` / `Dial`, real
     `/godot-ai/probe-rejection` POST and end-to-end `plugin install`) with **4 test
     functions** (names verified in JSON): `TestPluginInstallStaleRejectionDeadPidSupersededByReadySession`,
     `TestPluginInstallStaleRejectionDeadPidNoSessionAlsoNoRestartLoop`,
     `TestPluginInstallStaleRejectionAlivePidStillWarns` (subtests `rejected_handshake`
     and `probe_rejection`), `TestPluginInstallStaleRejectionMissingPidNotSupersededFallback`
     (subtests `no_ready_session_keeps_fallback` and `superseded_by_ready_session`).
     Existing `plugin_local_test.go::TestPluginInstallWarnsOnInMemoryMismatch` received
     **+5/-0** lines only (save/override `rejectionPIDAlive` stub returning
     `pid == 5020` with `defer` restore and Chinese comment) — all its subsequent
     warning/`next_steps`/version assertions are byte-identical; 0 other existing
     test functions changed. End-to-end fixture uses `rejectionPIDAlive` seam so
     unit tests never touch real user caches/processes unsafely.
   - **RED** (`rejections.go` unfixed): `go test` **exit 1**, 0 compile errors — pure
     behavior assertion failures on exactly
     `TestPluginInstallStaleRejectionDeadPidSupersededByReadySession`,
     `TestPluginInstallStaleRejectionDeadPidNoSessionAlsoNoRestartLoop`, and
     `TestPluginInstallStaleRejectionMissingPidNotSupersededFallback/superseded_by_ready_session`;
     alive-PID warning subtests, `no_ready_session_keeps_fallback`,
     `TestPluginInstallWarnsOnInMemoryMismatch` and `TestPluginInstallCleanDaemonNoWarning`
     all still PASS (`bugB-red.log`).
   - **GREEN** (after fix): focused **exit 0** and full package
     `go test ./internal/cli -count=1` **exit 0** (`bugB-green.log`, `bugB-pkg-green.log`).

3. **CLI behavior bug 3 (`FB-5`) — unknown/misspelled subcommand under a domain exited 0 with help text**:
   - Root cause: `internal/cli/ops.go::newDomainCommands` `parent` had
     `Args: cobra.NoArgs` but no `Run`/`RunE` (non-runnable). Cobra evaluates
     `!c.Runnable()` before `Args` and returns `flag.ErrHelp`, so typing a wrong
     subcommand such as `godot-ai-cli script list` or `script totally-bogus-cmd-xyz`
     printed domain help and exited **0** (a false success in `set -e` scripts).
   - Fix (`internal/cli/ops.go`, single hunk on the `parent` command definition):
     add `RunE` — `if len(args) == 0 { return cmd.Help() }` (bare `<domain>` with zero
     args still prints help and exits 0), otherwise
     `return fmt.Errorf("unknown command %q for %q", args[0], cmd.CommandPath())`.
     Root `execute()` wraps that error into standard
     `{"status":"error","error":{"code":"USAGE_ERROR","data":{},"message":"unknown command ..."}}`
     JSON on stdout with **exit code 1**, consistent with root-level unknown commands.
   - Regression test: new `internal/cli/domain_unknown_cmd_test.go` with test
     function **`TestDomainParentUnknownSubcommandExitCode`** (function name read
     directly from source line via regex) verifying unknown subcommand → exit 1 +
     `USAGE_ERROR` JSON, and bare `script` / `script --help` / `-h` / `script create -h`
     → exit 0 help.
   - **RED**: `go test` **exit 1** (`script totally-bogus-cmd-xyz` and `editor bogus-subcmd`
     measured `exit code = 0, want 1`; log `bugD-red.log`). **GREEN**: **exit 0** PASS
     (`bugD-green.log`).
   - Offline checks on the final frozen `dist` (`fb5-dist-checks.json`):
     - `dist script totally-bogus-cmd-xyz` → **rc 1**, stdout
       `{"error":{"code":"USAGE_ERROR","data":{},"message":"unknown command \"totally-bogus-cmd-xyz\" for \"godot-ai-cli script\""},"status":"error"}` (raw JSON line per `fb5-dist-checks.json`; message value `unknown command "totally-bogus-cmd-xyz" for "godot-ai-cli script"`).
     - `dist script list` → **rc 1**, `USAGE_ERROR` with message
       `unknown command "list" for "godot-ai-cli script"`.
     - bare `dist script` → **rc 0** help text containing `Usage:` / `Available Commands:`;
       `dist script create -h` → **rc 0**.

4. **Help `Usage` example bug 4 — `theme stylebox-override --patch` example used an invalid flat key**:
   - Root cause: `--patch` `Usage` in `internal/ops/theme_ui_resource_api.go` was
     `StyleBoxFlat property patch, e.g. {"bg_color":..,"corner_radius_top_left":..} (unknown keys rejected)`,
     but plugin `_FLAT_PATCH_KEYS` only accepts nested `corners` (and keys
     `bg_color`, `border_color`, `border`, `corners`, `margins`, `shadow`,
     `anti_aliasing`), so copying the example failed with `INVALID_PARAMS`
     (`Unknown patch key(s): corner_radius_top_left`).
   - Fix: exact 1-line string literal change to
     `StyleBoxFlat property patch, e.g. {"corners":{"top_left":0},"anti_aliasing":false} (valid keys: bg_color, border_color, border, corners, margins, shadow, anti_aliasing; corners/margins are nested objects; unknown keys rejected)`.
     Verified verbatim in final frozen `dist` `theme stylebox-override -h` flag line
     (contains `"corners":{"top_left":0}`, no `corner_radius_top_left`), and live
     executed in `RS-058` Step 5c by extracting the example JSON directly from `-h`
     and running `theme stylebox-override --path ./Bar --slot background --patch '<example>' --fresh`
     → **exit 0, `stylebox_class:"StyleBoxFlat"`, no `INVALID_PARAMS`** (`s5c-execute-help-example-json.json`).
   - Why `commands.md` hash stayed unchanged: `commands --format md` renders parameter
     flag names/kinds/required/defaults (e.g. `--patch json (required)`) plus `DocNote`,
     `ResponseNote` and `CLIFlags`, **not** `ParamSpec.Usage` strings and not `RunE`.
     So `commands.md` output is byte-identical to its pre-fix hash (`8904448b…`,
     `added=0/removed=0` lines, already verified and synced in the fix task).

- **Final static/docs gates on the final frozen `dist` (all exit 0)**:
  `gofmt -l .` 0 lines; `go test ./... -count=1` **exit 0** (isolated `APPDATA`/`LOCALAPPDATA`:
  **12 packages `ok` + 5 `[no test files]`, 0 `FAIL`**); four-direction `go vet ./...`
  (native windows, linux, darwin, explicit windows) **all exit 0**; `CGO_ENABLED=0`
  six-target cross-compile (windows/linux/darwin × amd64/arm64) **all exit 0** with
  outputs only in scratch `.replay-lanes/_upstream/bugfix-both-work/cross-bin/` (repo
  root and `dist` untouched); `skill-ops-count.sh --render` and `sync-skill.sh` exit 0
  (done inside the fix task, content SHA unchanged) and double `skill-ops-count.sh --check`
  exit 0; `tools/check-doc-coverage.sh` **exit 0, 11 `ok`, 0 `FAIL`**. Local non-repo
  `tools/check-doc-coverage.sh` also had its missing tail `failures`-exit summary fixed
  locally (its original 179 lines verified byte-identical; pure LF, executable; local
  `.gitignore`-ignored only, never committed). Its negative test ran both isolated
  `bash -c` tail cases and a **full-script sandbox copy test** (plain copies, zero
  symlinks): on an injected sandbox-only `commands.md` drift, the old script printed
  2 `FAIL:` lines and exited **0** while the fixed script printed the same 2 `FAIL:`
  lines, continued through check 6, and exited **1** (`check-doc-coverage: FAILED
  (2 shell failure(s))`), all without touching real skill files.
  Docs tasks never claimed `go test -race` locally (`CGO_ENABLED=0`, no gcc).

##### 26.6.5.3 Local registry corrections and closure of every audited item on the final frozen `dist`

Local uncommitted `tools/regression-scenarios.md` updates (workspace-local file,
never committed to `godot-ai-cli` git — updated between waves by captain or in T9,
never edited during an in-flight replay run; replay members verified registry SHA
unchanged during their own runs):

- **`RS-028`**: title/Steps currentized to v4.6.2 precompile contract — syntax/parse
  error returns `EVAL_COMPILE_ERROR` fast (~0.07–0.15s, Steps check no-break),
  `parse_errors` contains `Parse Error`, `game_status.status=='live'`, no
  `game_status_before_continue` on the precompile path, immediate next `return 1+1`
  returns `2` without `project continue`; unit-test references updated to the
  actual precompile and retained rescan/F2 unit tests (`game_eval_errors` 80/80 `failed:0`).
- **`RS-050`**: Pass criteria and Step 3 cross-check clarified — real syntax failure
  is proven by `Godot --check-only --script` exiting non-zero and printing `Parse Error`,
  while `script find-symbols` is verified as a line-prefix outline scanner that still
  lists `probe` (not treated as a syntax compiler).
- **`RS-054`**: Steps updated to run clean baseline `plugin status` check **3a before**
  rewriting lane `plugin.cfg` versions and post-edit check **3b after** (eliminating
  the fixture-order conflict where Step 3 expected `installed_version==bundled_version`
  after `plugin.cfg` had already been changed to `VP`); lane-only `clean` (never
  `-Purge`) specified.
- **`RS-043`**: currentized from beta.26 hardcoded `"4.2.5"` literal version strings
  to dynamic `VNEW` extracted from `"$CLI" -v` (`4.6.3`), with `$OLD24` checked by
  absolute path (`$LANE_ROOT/demo/tmp/godot-ai-cli-beta24.exe`).
- **`RS-058`**: Pass criteria / Unit test / Steps prose corrected — `-h` checks
  assert presence of `--fresh` and `--patch` flags and valid `--patch` example while
  the theme-base explanation is verified in `commands --format md` `DocNote` (which
  is where `DocNote` is rendered; `-h` `Long` renders Summary/ResponseNote/HelpNote);
  Step 6 explicitly runs `scene open res://main.tscn` first so `theme` suite runs on
  `main.tscn` `Main` (`Node3D` root) clean scene, with current suite size `58/58`
  (`33/33` noted as historical and not hardcoded).
- **`RS-082`**: T9 parameterized `-Lane "$LANE"` and removed Prereq `go build` dist
  instructions (Steps business assertions unchanged); parenthetical unit-test
  short name clarified against real `suite_name()` `multimesh_instances` (Steps
  themselves passed verbatim).
- **Global replay hygiene (T9)**: `-Lane "$LANE"` parameterized across 27 Steps bash
  blocks, `go build` Prereq removed (0 `go build` in Steps code), 0 literal `:8000`
  occurrences in Steps, 0 `shoot-2d` / host overrides; steps fenced-block and
  heading structure verified (93 unique chapters, fences balanced).
- **`RS-021` and `RS-022` Pass-criteria prose supplements** (verified on disk lines
  1050 and 1090): explicitly explain `-v` `bundled plugin:` line is column-aligned
  with multiple spaces and a ` (forked, ...)` suffix
  (`  bundled plugin:      godot-ai v4.6.3 (forked, ...)`), **forbid** single-space
  literal `'bundled plugin: godot-ai v...'` `in` matching, and direct field value or
  regex `bundled plugin:\s+godot-ai v<版本>` comparison.
- **`RS-042` Step 2 stub supplement and Steps 3–4 version prose** (supplement verified
  on disk line 1835 `【v4.6.2 探针契约补充（R-L4 实测）】`, Steps 3–4 adaptation recorded
  in `R-L4` JSON): stub `/godot-ai/status` must account for #1339 keyed status proof
  (either verify `Authorization: GodotAI-Status-Proof <HMAC>` + challenge and return
  valid `x-godot-ai-status-proof` response header, or simpler return `401` JSON
  `{"error":"capability required"}` with no `x-godot-ai-status-proof-version` header
  to trigger plugin `pre_proof_server` and `port_listeners_are_own`-gated legacy
  Bearer fallback — R-L4 measured ~7s to complete self-report); expected
  `plugin_version` aligned to current lane `plugin.cfg` (`4.6.3`, asserted against
  `plugin.cfg`) with stub `server_version='4.9.0'` minor mismatch. `RS-042` initial
  and top-level verdict both PASS.
- **`RS-051` Step 1 prose correction** (verified on disk line 1985): instruct checking
  real domain subcommands via `$CLI script -h` and explicitly state `script` domain
  has **no `list` subcommand** (`script list` was a historical prose typo; `R-L2` JSON
  also recorded real `script read` verification for the script bridge while Pass
  criteria Steps 3/4/5 passed). Under FB-5 `script list` now cleanly returns
  `USAGE_ERROR` + exit 1 rather than silent help + exit 0.

Closure table for captain's 7 audited IDs (all closed PASS on final `dist` or
currentized Steps; initial FAIL evidence paths retained in group JSONs):

| RS ID | Initial failure & audit classification | Final re-verification on final frozen `dist` / currentized Steps |
|---|---|---|
| `RS-052` | `R-L2` initial & isolated retry **FAIL** (12/13 checks each): non-origin Control `canvas_rect` returned `[200,100,80,60]` instead of true `[100,50,80,60]`, so Step 5 `--coords canvas` crop mapped to wrong region / `#333333` background (`#FF00FF` assert `PIXEL_ASSERT_FAILED`). **Real product bug** (Bug 1 above). Evidence: `.replay-lanes/_upstream/rs-l2-work/evidence/RS-052/{initial,isolated-retry}/` (and `rs-l2-work/runs/RS-052-*.log`). | **PASS — fixed and live re-verified on final `dist`** (**14/14 checks**): windowed scratch project with real non-unit `canvas_scale ≈ 1.6666666` (1152×648 canvas → 1920×1080 window); Step 4 `canvas_rect = [100, 50, 80, 60]` matching independent eval `origin=[100.0, 50.0]`, float unrounded `image_rect ≈ [166.6667, 83.3333, 133.3333, 100]`; Step 5 `image_region=[166,83,133,99]` exact `canvasToImageRect` formula and crop main color `#FF00FF`; `--coords canvas --assert '#FF00FF@140,80'` passes while `--coords image` same-point assert fails `PIXEL_ASSERT_FAILED` with background `#333333`; `screenshot_coords` suite `15/15 failed:0` (118 assertions). Evidence `.replay-lanes/_upstream/bugfix-both-work/rs052-evidence/summary.json` (and sibling `.json` files). |
| `RS-040` | `R-L2` initial & isolated retry **FAIL** (9/10 checks each): Step 5 `s5_plugin_install_no_warning_after_restart` emitted present-tense `PROJECT_PLUGIN_MISMATCH` ("内存中仍是 3.2.10") from already-dead old PID `12668` historical `rejected_handshake` ring entry even though new live session PID `43980` was already `4.6.3` (`status` had 0 new rejections). **Real product bug** (Bug 2 above). Evidence `rs-l2-work/runs/RS-040-{initial,isolated-retry}.log` and `rs-l2-work/evidence/RS-040/`. | **PASS — fixed and live re-verified on final `dist`** (**12/12 checks**): Step 4 while old 3.2.10 editor PID `35960` is still alive, `plugin install` **correctly still warns** (`warning` contains `PROJECT_PLUGIN_MISMATCH` and `3.2.10`, `next_steps` length 2, `in_memory_plugin` contains `source=="rejected_handshake"` — live-old-version alerts NOT weakened). Step 5 after killing exactly that old PID (`35960` verified `lane-3` cmdline before `Stop-Process -Id`) and `$CLI launch` ready (`plugin_version="4.6.3"`, `status` `new_rejections=0`, ready session pid `40520`), `plugin install` response **omits both `warning` and `in_memory_plugin` keys** (`version="4.6.3"`). Evidence `.replay-lanes/_upstream/bugfix-both-work/rs040-evidence/{s4-plugin-install-mismatch.json,s5-plugin-install-clean.json,summary.json}`. |
| `RS-028` | `R-L2` **pre-currentization FAIL** (`pre_currentization` 7/9 initial checks, initial & isolated retry FAIL): expected beta.24 `game_status_before_continue.status == 'break'`, but v4.6.2 editor precompile returns `EVAL_COMPILE_ERROR` in ~0.066s without breaking the game (`error.data` keys `code_echo`/`game_status`/`hint`/`parse_errors`, `game_status_before_continue` absent), `game_eval_errors` 80/80 `failed=0` and `return 1+1` returns `2`. **Stale scenario expectation, not a regression.** | **PASS** twice over: (a) `R-L2` stored top-level `verdict` **PASS** on captain-currentized Steps (`currentized_initial_passed/total` = **10/10**, `game_eval_errors` `total=80, passed=80, failed=0`, 208 assertions); (b) re-verified on final frozen `dist` (**9/9 checks PASS**): live bad-bracket `editor eval --code-file` exit 1 `EVAL_COMPILE_ERROR` in **0.075s**, `parse_errors` contains `line 1: Parse Error: Expected closing ")" after call arguments.`, no `game_status_before_continue`, `game_status.status=="live"`, `code_echo`/`hint` present, and without `project continue` immediate `return 1+1` returns `result==2`. Evidence `bugfix-both-work/rs028-evidence/summary.json` and `rs-replay-R-L2.json` `RS-028`. |
| `RS-043` | `R-L2` **pre-currentization FAIL** (`10/13` initial checks): Steps held beta.26 literal `"4.2.5"` version strings while actual bundled/current version is `4.6.3`. **Stale literal version expectation, not a regression.** | **PASS** twice over: (a) `R-L2` stored top-level **PASS** on currentized dynamic `$VNEW` Steps (`currentized_initial_passed/total` = **7/7**, `VNEW` dynamically extracted = `4.6.3`); (b) re-verified on final frozen `dist` on Lane 1 (**16/16 assertions PASS**; `$OLD24` absolute path verified, dynamic `VNEW="4.6.3"`; also live-exercised the non-reconnect `upgradeKeptEditorPayload` branch — see `RS-019` note below). Evidence `rs-replay-R-L2.json` `RS-043` and `rs-reverify-r1-followup.{json,md}` (`RS-043`). |
| `RS-050` | `R-L1` initial & isolated retry **FAIL** (18/19 checks each): Step 3 expected `script find-symbols` to fail (`rc != 0`) after patching body to `return if`, but `find-symbols` is a source-outline scanner that returned `rc=0`, `function_count:1` (`{"line":3,"name":"probe"}`). Patch itself already correctly returned `reload_reason:"parse_error"`, `reloaded:false`, `level:"error"` diagnostics and no `reload_pending`; Pass criteria core checks passed. **Stale Steps expectation (outline scanner ≠ compiler).** Evidence `rs-l1-work/evidence/RS-050/{initial,isolated-retry}/`. | **PASS — registry updated and re-verified on final `dist`** (**16/16 assertions PASS** plus **3 named GDScript unit tests non-skip PASS**): Step 2 good patch `replacements:1`, `diagnostics:[]`, `reload_reason:"not_loaded"`, no fake error `parse_error`; Step 3 bad `return if` patch returns `reload_reason:"parse_error"`, `reloaded:false`, `level:"error"`, no `reload_pending`; independent cross-check `"$LANE_GODOT" --headless --path <lane_demo> --check-only --script res://tests/_t2_probe.gd` measured **rc=1** with `Parse Error`; `script find-symbols` exit 0 `function_count:1` containing `probe` line 3; jitter 3-field co-occurrence/absence check passes; editor `logs read` checked before deliberately injecting error shows no false error. Evidence `rs-reverify-r1-followup.json` / `.md` `RS-050`. |
| `RS-054` | `R-L1` initial & isolated retry **FAIL** (22/23 checks each): Step 3 idle control expected `plugin status` `installed_version==bundled_version` (`4.6.3`) and `would_update:[]` **after** earlier Steps had already changed lane `plugin.cfg` version to `VP=4.2.5` — measured `installed_version=4.2.5`, `bundled_version=4.6.3`, `version_match:false`, `would_update` length 1. All 4 core direction/`cli_version` regressions passed. **Fixture step-order / version-precondition conflict.** Evidence `rs-l1-work/evidence/RS-054/{initial,isolated-retry}/`. | **PASS — registry updated (3a before edit, 3b after edit) and re-verified windowed on final `dist`** (**25/25 assertions PASS**, plus 11 focused Go tests run under isolated temp `APPDATA`/`LOCALAPPDATA` all exit 0): 3a before touching `plugin.cfg` gives `installed_version==bundled_version=4.6.3`, `version_match:true`, `compatible:true`, `would_update:[]`; Setup A (`VOLD=4.2.4`, `VP=4.2.5`) Step 2 `plugin_stale:true`, `stale_side:"daemon"`, `daemon_bundled_version=4.2.4`, note contains `plugin v4.2.5 > bundled v4.2.4` and `launch --project <dir> --upgrade-daemon`, `suggested_commands` exactly `["godot-ai-cli launch --project <dir> --upgrade-daemon"]` with no `plugin install`; 3b after edit `installed_version=4.2.5`, `would_update` list; Step 4 old daemon `known_daemons`/`daemon` block has no `cli_version`; Setup B (`VN=4.6.4`) Step 6 `cli_version` surfaced both ways (`version_relation:"same"`); Step 7 `launch --attach` `status:"ready"`, `spawned_editor:false`, warning contains `--upgrade-daemon` and not `plugin install --project`; Step 8 `patch-1` (`4.2.3`) `stale_side:"plugin"` two-step `suggested_commands` and zero `--upgrade-daemon` anywhere. Cleanup restored lane `plugin.cfg` to `4.6.3` and `clean -Lane 1` (no `-Purge`), `$LANE_OLD4` fixture preserved. Evidence `rs-reverify-r1-followup.{json,md}` (`RS-054`). |
| `RS-058` | `R-L4` initial & clean isolated retry **FAIL**: (A) Step 5 expected `theme stylebox-override -h` `Long` to state theme-base inheritance (that wording is in `DocNote`/`commands --format md`, not `-h`), and investigation also found the broken `--patch` `Usage` example key (`corner_radius_top_left` → `INVALID_PARAMS`); (B) retry Step 6 ran `theme` suite without reopening `main.tscn` after Steps 1 created `r2_theme.tscn` (`Control` root `ThemeProof`), failing 4/58 on hardcoded `/Main/...` expectations. **Product `--fresh` core Steps 2 and 3 passed both runs**, `theme` suite on clean `main.tscn` already passed 58/58, and `check-doc-coverage.sh` passed (11 ok). **Scenario prose/order issues plus 1 real help-Usage bug** (Bug 4 above). Evidence `rs-l4-work/logs/RS-058-{initial,retry}.log` and `rs-l4-work/evidence/RS-058/`. | **PASS — `--patch` Usage fixed and registry Steps/prose corrected, re-verified on final `dist`** (**9/9 checks PASS**): Step 2 non-`--fresh` base preserved (`.tscn` has 4 `content_margin_* = 2.0`, 4 `corner_radius_* = 6`, `corner_detail = 6`, `bg_color = Color(0.1, 0.1, 0.1, 0.3)`, `fresh:false`, `overrode_existing:false`); Step 3 `--fresh` bare `StyleBoxFlat` (empty sub-resource body, `fresh:true`); Step 5 `-h` contains `--fresh` and `--patch` with `"corners":{"top_left"` and no `corner_radius_top_left`, `commands.md` `DocNote` contains `default theme`, copy-pasted `-h` example JSON runs **exit 0**; Step 6 `scene open res://main.tscn` (`switched:true`, root verified `Main`/`Node3D`) then `test run --suite theme --require-idle-session` → **`total=58, passed=58, failed=0, skipped=0`** (320 assertions); `check-doc-coverage.sh` exit 0 (11 ok / 0 FAIL). Evidence `bugfix-both-work/rs058-evidence/{summary.json,s5c-execute-help-example-json.json,s6-test-suite-theme.json}`. |

Additional `RS-019` `4.6.2` patch-neighbor live coverage on the final frozen `dist`
(recorded in `.replay-lanes/_upstream/reports/rs-reverify-r1-followup.{json,md}`):
`R-L1` `RS-019` already passed top-level **25/25** checks on `4.2.4` daemon mismatch
paths; because `R-L1`'s old binary fixtures were `<= 4.2.5` (minor-mismatched to
4.6), follow-up re-verification built a **pure scratch `4.6.2` neighbor CLI binary**
using `go build -overlay` (`CGO_ENABLED=0`) into `.replay-lanes/_upstream/rs-l1-followup/bin/godot-ai-cli-4.6.2.exe`
(mapping ONLY `plugin.cfg` `version="4.6.3"` → `version="4.6.2"` in the overlay JSON —
repository `plugin.cfg` SHA unchanged, **never written to `dist`**). Both live items PASS:

- **`RS-019-P-A` (patch-drift adopt + warning) — PASS (`10/10` assertions)**:
  Started the scratch `4.6.2` binary (`daemon_version` and `plugin.cfg` `4.6.2`,
  daemon PID `38884`) so an editor session connected (`session_plugin_version` `4.6.2`,
  editor PID `18640`), then ran the final frozen `4.6.3` `$CLI launch`: exit 0
  `status:"ready"` (NOT `DAEMON_MISMATCH`), **adopts the `4.6.2` daemon without killing
  or swapping it** (`daemon_pid` `38884 → 38884`, `daemon_version` stays `4.6.2`),
  **reuses the existing editor session** (same session ID and editor PID `18640`,
  `spawned_editor:false`, exactly 1 session — verified by passed assertion #5), and
  `warnings` contains the exact patch-drift adopt string:
  `"adopted daemon runs version 4.6.2 (this CLI bundles 4.6.3) — major.minor compatible, but the daemon keeps its OLD code; relaunch with --upgrade-daemon to switch it to the bundled build"`.
  Raw launch response `.replay-lanes/_upstream/rs-l1-followup/evidence/RS-019-P-A/pa-step1-current-cli-launch.json`.
- **`RS-019-P-B` (compatible plugin `--upgrade-daemon` auto-reconnect) — PASS (`12/12` assertions)**
  with exact response schema recorded honestly:
  - Live setup: windowed (headed) editor with `4.6.2` plugin connected to `4.6.2` daemon
    (PID `10316`), then final frozen `$CLI launch --upgrade-daemon`: **exit 0** and
    **success-reconnect payload `status:"ready"`** (NOT the `status:"ok"` fallback).
  - **Process identity & readiness**: editor process **PID unchanged** (`41764 → 41764`,
    kept editor, no new editor spawned — `spawned_editor:false` in payload, `editor_pid` `41764`
    echoed), daemon replaced (`daemon_pid` `10316 → 43660`, `daemon_version` `4.6.2 → 4.6.3`,
    `daemon.http_port` `8110` / `ws_port` `9610` kept), `plugin_version` in payload `"4.6.3"`
    (`plugin.to` `"4.6.3"`, `plugin.from` `"4.6.2"`, `files_changed` `1`), and follow-up
    `editor state` confirms `readiness: "ready"` (`editor_state_readiness_after: "ready"`).
  - `warnings` includes exact kept-editor notice:
    `"old daemon (version 4.6.2) on http port 8110 shut down; 1 editor(s) kept running — major.minor-compatible plugins reconnect to the new daemon automatically, incompatible ones need `godot-ai-cli plugin install --project <dir>` plus an editor restart"`.
  - **Exact field presence (do NOT misstate as `editor_reconnected:true`)**:
    in the successful `status:"ready"` reconnect response **both `editor_reconnected`
    and `daemon_upgraded` keys are OMITTED** (`key_observed.editor_reconnected_present_in_response = false`,
    `daemon_upgraded_present_in_response = false`). Source grep in `internal/cli/launch.go`
    (verified in `RS-019-P-B` assertion #1: `has_false_literal: true`, `has_true_literal: false`)
    confirms `editor_reconnected` is emitted **only** in `upgradeKeptEditorPayload`
    (the non-reconnect fallback payload with `status:"ok"`, `daemon_upgraded:true`,
    `editor_reconnected:false`); **no `editor_reconnected: true` literal exists in Go source**.
    That non-reconnect branch was ALSO live-observed in the same follow-up report's
    `RS-043` Step 2 (`step2_upgrade_response`): `status: "ok"`, `daemon_upgraded: true`,
    `editor_reconnected: false`, `kept_editors: [{pid: 40176, ...}]` and two-step Chinese
    `next_steps` restart instructions (`完全退出 Godot 编辑器…`, `重新打开…`). Raw response
    `.replay-lanes/_upstream/rs-l1-followup/evidence/RS-019-P-B/pb-step1-upgrade-daemon.json`.
    The `editor_reconnected` schema asymmetry (omitted on success vs `false` on fallback)
    is recorded here for maintainers; an external CLI improvement note for schema
    symmetry is tracked separately outside this release's repo files.
- Follow-up summary: `t28` live replays **4/4 PASS** (`RS-052`, `RS-040`, `RS-028`, `RS-058`)
  and `t29` Lane 1 follow-up items **5/5 PASS / 0 FAIL**
  (`RS-050`, `RS-054`, `RS-043`, `RS-019-P-A`, `RS-019-P-B`, `counts = {pass:5, fail:0, total:5}`,
  `fail_ids = []`, `redline_all_ok = true`, `dist_sha_before_after.all_equal_and_unchanged = true`).
  Together with `R-L2` currentized top-level PASS for `RS-028`/`RS-043` (also re-verified
  in `t28`/`t29`), **all 7 captain-whitelist IDs and all 94 registry items have no
  unclosed scenario failure on the final verification pass**.

##### 26.6.5.4 Final frozen `dist` smoke re-run, pristine summary and red lines

- **Isolated `script/smoke-e2e.sh` after fixes on final frozen `dist`**: **exit 0,
  `== summary: PASS=11 FAIL=0 ==`** (`log`: `.replay-lanes/_upstream/bugfix-both-work/smoke-e2e.log`,
  `smoke_e2e.PASS = 11`, `smoke_e2e.FAIL = 0`). Inside smoke `test run` measured
  `OK suites=111 total=3677 passed=3605 skipped=72` (0 failed), headless screenshot
  probe expected `EDITOR_NOT_READY` SKIP, `stop` `status:"stopped"`, and
  `settings byte-identical` passed. Transparency note on `settings byte-identical`
  (from `bugfix-both-followup.md` §9): with a brand-new blank isolated `APPDATA`,
  Godot itself writes `export/android/debug_keystore` containing an absolute
  `$APPDATA` path on first boot and the plugin's first `test run` inserts default
  `mode_override`/`pending_plugin_reload_event` keys, which would cause byte diffs
  on an un-warmed directory. The verifier therefore warmed Godot on the same isolated
  `$TD/appdata` to steady state first (before/after copies `smoke-final-es-before.tres`
  and `smoke-final-es-after.tres` kept in `bugfix-both-work/`) and then ran `smoke-e2e.sh`
  unmodified — real byte-identical equality held (SHA before and after both
  `82a613218b64088df04f0b99bcb6b2aa207a2e91e0d76639e49a2875d1166439`), and **the real
  global EditorSettings file was never written** (its SHA-256 stayed
  `65f8863f317e2dae9870ab138418ed9860641f741d3e58abe553af21c3066fdc`). Isolation used
  scratch project `$TD/smoke-demo` (materialized fixed addon), isolated
  `APPDATA`/`LOCALAPPDATA` under `$TD`, ports `18403/19903` (verified free before,
  released and zero leftover processes after, `$TD` deleted). Smoke's own gitignored
  `./godot-ai-cli.exe` build never touched `dist` (`dist` SHA stayed `5147c415…`).
  `script/smoke-concurrent.sh` remains T4's measured **`PASS=16 FAIL=0`** (exit 0 on
  isolated second-lane ports `8120/9620`, see §26.7.6 — not re-run in this fix pass).
- **Final pristine summary on final frozen `dist`** (details and full skip ledger
  in §26.7.3): Run A clean-scene `instance_placement` `17/17` passed (`0` failed,
  `0` skipped, `688` assertions); Run B general `suite_count=111`, `total=3677`,
  `passed=3605`, **`failed=0`**, `skipped=72` (`71` per-test skips + `1` `<suite_setup>`
  summary row), **`assertions=25471`** (previous `25453` + exactly `18` new non-origin
  assertions, `duration_ms=44571`), `load_errors` empty, `len(results)=3677`, and
  **3693/3693** declared `func test_` methods covered by the two-run union
  (`never_executed=[]`, `unexpected_executed=[]`), with the 71 per-test skip set
  identical to T4 (`missing=[]`, `extra=[]`).
- **Red lines across T28/T29/T30**: global `editor_settings-4.7.tres` SHA-256 stayed
  `65f8863f317e2dae9870ab138418ed9860641f741d3e58abe553af21c3066fdc`; port `8000`
  LISTENING owner remained `Feishu` PID `23960` (never connected or stopped by us),
  port `9500` never contacted; no `-Purge`, no `Lane 0`, no real workspace `demo`
  editor launch; lanes cleaned with `clean` and ports verified released with zero
  leftover lane processes; Clash proxy never stopped; zero git write commands;
  frozen `dist` SHA unchanged (`5147c415…`).
- **Explicitly not claimed as run**: local `go test -race` (machine has `CGO_ENABLED=0`
  and no gcc) and GitHub Actions CI (`-race` and platform matrix) and the GitHub
  `release.yml` release packaging/publishing workflow (including R-8a/R-8b skill
  zip assertions on GitHub runners and publishing the 8 prerelease assets). All of
  those run only after `push` / tag push and are **not** claimed as passed here.

### 26.7 Test absorption and measured evidence (real runs only, no placeholders)

Evidence dates: static merge audits on 2026-12-24, integration runs on **2026-12-24**
(Asia/Shanghai), Godot **`4.7.2-stable (official)`** (`$LANE_GODOT`) in isolated
Lane 1 / Lane 2 replay lanes (never Lane 0, never real workspace `demo/` opened by
an editor — lane `demo` holds a materialized addon copy and lane-isolated
`APPDATA`/`LOCALAPPDATA`).

#### 26.7.1 Go static gates and unit tests

- **T3 Go op-table work (red-before → green-after)**: before adding the 18 ops and
  new params (only count assertions and tests written first), focused `go test`
  failed with **exit 1, 0 compile errors, 10 top-level test assertion failures**
  (`red-before-table.log`); after implementation focused and full `go test ./... -count=1`
  both exited 0 (`parity_test.go:166` and `upstream_v441_test.go:65` updated 217→235;
  0 existing test files under `internal/cli` modified). New tests:
  - `internal/ops/docstring_contract_test.go` `TestDocStringsDoNotEmitSubCodeConstantNames`
    (added in the pre-release DocNote alignment pass, red before string fixes
    with 19 expected assertion failures and green after, re-verified PASS in
    T10b): parses `error_codes.gd` constants into name→value maps, scans every
    op's `DocNote`/`ResponseNote`/`HelpNote` and parameter `Usage` for GDScript
    constant identifiers whose names differ from their values and for
    `sub_code=` values not in `wireValues`, and asserts `editor eval` DocNote
    contains pre-compilation semantics with no legacy break-auto-resume phrase.
  - `internal/ops/upstream_v462_test.go` (`package ops_test`): pins total 235, 29
    typed domains exact ordered list, `domainOrder` 31 entries, `InternalOnly` = 3
    named commands with non-empty `Reason` and no typed exposure, distinct
    `plugin_command` = 220, 16 `WrapOp` ops (`game` 15 + `editor record` 1 all on
    `game_command`), all 18 new ops' `Domain`/`Name`/`PluginCommand`/`WrapOp`/`Write`/
    `Timeout`/every `Param` (`Flag`/`Param`/`Kind`/`Required`/`Default`/`Usage` non-empty)
    and `Validate()`, key DocNote/ResponseNote tokens, and `editor screenshot` /
    `game input-key` modified-op contracts.
  - `internal/cli/upstream_v462_params_test.go` (`package cli`, all offline):
    screenshot 4 tri-state flags (omitted all off wire, `--show-grid=false` sends
    real `bool(false)`, `=` and space-separated forms via `ParseFlags`/`ValidateArgs`),
    `interactive-create` `initial-clip` omission/`--params` merge, `input-key`
    18 case-table rows + bool spacing (`--unicode 中` string, `"A"` string, `65` →
    `int(65)`, `" 20013 "` → `int(20013)`, pair failures on empty/`0`/`-5`/`""` with
    and without `--params` numeric `0`, `--params` numeric/string unicode and `key`
    passing, explicit typed flag overriding only its own key, `--pressed false` →
    `bool(false)`), `type-text` WrapOp inner map and `submit` omission, and
    `profiler`/`instantiate` default send-vs-omit rules.
  - `plugin/install_enable_path_test.go` `TestEnablePathForm` (6 subtests; red
    before fix with 3 expected subtest failures, exit 1, log `red-before-fix.log`;
    green after, 16 top-level tests in `./plugin` all PASS, original `install_test.go`
    SHA unchanged).
  - `internal/daemon/status_probe_contract_test.go`
    `TestHandleStatusBearerOnlyContractForPluginProbe` (4 subtests, real `net/http`
    client against ephemeral-port test daemon with isolated temp capability/PID
    dirs, exit 0, 3-platform `go vet` clean).
- **Fresh T8 first-hand re-run on the final frozen tree (before writing docs)**:
  - `go test ./... -count=1` → **exit 0**: **12** packages `ok` (`internal/bridge`,
    `internal/capability`, `internal/cli`, `internal/daemon`, `internal/daemonctl`,
    `internal/godot`, `internal/image`, `internal/ops`, `internal/pluginmeta`,
    `internal/tilemapfile`, `internal/update`, `plugin`) + **5** packages
    `[no test files]` (`cmd/godot-ai-cli`, `internal/fssnapshot`,
    `internal/testutil/fakegithub`, `internal/testutil/mockplugin`,
    `internal/version`).
  - `gofmt -l .` → **exit 0, 0 lines** of output.
  - `go vet ./...` (windows default, `CGO_ENABLED=0` on this host), `GOOS=linux go vet ./...`,
    `GOOS=darwin go vet ./...`, `GOOS=windows go vet ./...` → **all exit 0**.
  - Six-target cross-compile `CGO_ENABLED=0` for `{windows,linux,darwin} × {amd64,arm64}`
    `go build` → **all 6 exit 0**, output binaries written to T8 scratch
    `.replay-lanes/_upstream/docs-work/bin/` only (repo `dist/godot-ai-cli.exe`
    rebuilt separately for windows/amd64 and used for catalog generation).
  - **Explicitly NOT run / NOT claimed here**: `go test ./... -race` cannot run on
    this machine (`CGO_ENABLED=0` and no `gcc` on PATH → `go: -race requires cgo`,
    exit 2 in T3); `-race` is left to GitHub CI after push and is **not** claimed
    as passed in these notes or in `RELEASE_NOTES.md`. `git diff --check` reports
    only Git `core.autocrlf=true` LF→CRLF warnings on LF files plus **1** pre-existing
    upstream-blank-line-at-EOF notice on B-mirrored `plugin/godot_ai/dock_panels/log_viewer.gd:66`
    (byte-identical to upstream v4.6.2 `log_viewer.gd` — not a fork-introduced edit
    and outside docs scope, so left byte-identical to u46).

#### 26.7.2 Workspace `demo/tests` absorption (`demo/tests` is workspace-local, not in repo git)

- **Directory mapping**: upstream v4.4.2 `test_project/tests/` ↔ upstream v4.6.2
  `tests/godot/tests/` ↔ workspace `demo/tests/` (`res://tests/...` unchanged).
  Non-`tests/` root files of upstream `tests/godot` (`main.tscn`, `project.godot`,
  `animation_showcase.tscn`, `capture_smoke.*`, `snowman.tscn`) have **0 diff**
  between v4.4.2 and v4.6.2; `demo/project.godot` already had `_mcp_game_helper`
  autoload and was later aligned by T5 to single-path `enabled`.
- **Static T2 merge ledger** (CRLF→LF normalized for comparison and `git merge-file`):
  on-disk files **288 → 312** (**+24 New, 0 deleted**, 39 existing files modified):
  - **A_test (16)** three-way merged: `test_client_repair.gd`, `test_clients.gd`,
    `test_dispatcher.gd`, `test_dock.gd`, `test_editor.gd`, `test_game_eval_errors.gd`,
    `test_game_helper.gd`, `test_material.gd`, `test_node.gd`, `test_plugin_lifecycle.gd`,
    `test_plugin_telemetry.gd`, `test_port_resolver.gd`, `test_resource.gd`,
    `test_scene.gd`, `test_script.gd`, `test_server_lifecycle.gd`. Raw conflicts
    12 hunks across 10 files (`test_plugin_telemetry.gd` had 3 raw conflicts but was
    based on fork's no-op suite rather than line-stitching so 13 real-telemetry
    tests deleted by fork are not resurrected; its 3 raw conflict notes retained in
    report). Final files have **0** conflict markers. Fork-only `test_` functions
    preserved **147/147**; upstream u46 new `test_` functions missing **0**.
  - **B_test (23)** mirrored from u46: 22 pure + `test_telemetry_toggle.gd` with **1**
    fork no-op contract adaptation on `after_opt_in` assertion (not skipped).
  - **New (24)** copied byte-identical (SHA-256) from u46 including `.uid` and
    `.tscn`/`.tres` fixtures (`_mcp_nonstorage_fixture.gd` non-`test_` fixture loaded
    by `test_node.gd`, `fixtures/{csg_bake_source.tscn,csg_bake_surface.tres,multimesh_instances.tscn}`,
    `mcp_audio_load_probe.gd`, `discovery/test_nested_suite.gd` (+`.uid`), and suites
    `test_animation_bezier`, `test_client_env_overrides`, `test_csg_bake`,
    `test_instance_placement`, `test_interactive_music`, `test_multimesh_instances`,
    `test_profiler`, `test_suite_discovery` (+`.uid`s)).
  - **keep (5)** (`mcp_non_tool_resource_fixture.gd`, `test_connection.gd`,
    `test_input.gd`, `test_runner.gd`, `test_theme.gd`), **untouched (189)** and
    **fork_only (55)** — total **249** files byte-identical to pre-merge snapshot
    (SHA-256 manifest in `t2-static-audit.json`). Historical `_mcp_test*` residual
    files in `fork_only` were intentionally NOT deleted. Line endings kept uniform
    per file (37 CRLF, 2 LF in A/B; `test_game_eval_errors.gd` mixed line endings
    normalized to its dominant CRLF; all New files LF as in u46). `preload`/`load`
    literal targets missing = 0; static references from 140 `.gd` files to merged
    plugin members unresolved = 0 (cross-checked with plugin-merger).
- **Post-merge test repairs and additions before final T4 pristine**:
  - **T5** added `test_is_pre_proof_refusal_recognizes_go_daemon_bearer_only_401`
    (+1 test, 10 assertions) to `test_server_lifecycle.gd`; fixed 3 parse-error lines
    (`(McpDebuggerPlugin as Script).get_script_method_list()` in
    `test_game_eval_errors.gd:1327`, `(Telemetry as Script).get_script_constant_map()`
    in `test_plugin_telemetry.gd:138,188`, captain-approved 3 lines) eliminating the
    only 2 `load_errors` files; normalized `demo/project.godot` `enabled` to canonical
    single path entry (verified in lane `launch` after BUG-002 fix that `launch` did
    not rewrite it back to double entries, and clean startup `logs read` editor
    `error` lines had `matched_count=0` — no `addon_name_to_plugin`, `http_401`,
    `server start blocked` or `process_authority_mismatch`).
  - **T7** added 4 pure-seam unit tests for `_build_type_text_events` / `_build_key_event`
    in `test_game_helper.gd` (+4 tests, no real input injected — upstream v4.6.2 tag
    shipped no GDScript tests for `type_text`/unicode `input_key`).
  - **T4** captain-authorized minimal adaptations (no assertion weakened, no test
    count change from these 4 files): `test_plugin_lifecycle.gd` 2 lines
    `Color.RED` → `Dock.Palette.error` (u46 `StatusDot` uses theme semantic `Palette.error`
    role color; fixes T5's lone full-run red `test_post_update_handoff_retry_is_amber_only_while_scheduled`
    message `Expected (1,0,0,1), got (1.0, 0.47, 0.42, 1.0)`); `test_game_eval_errors.gd`
    and `test_editor.gd` fixed T2's inverted boolean helper `_no_active_debugger_session`
    (returning `== null`) placed under `if ...: skip(...)` into
    `_has_active_debugger_session` (`plugin.call("_game_session") != null` with
    `_first_active_session()` fallback), updating 4 call sites — un-skipping **4**
    real tests that now execute and pass (`game_eval_errors` 80/80 with 0 skips).
    Also `test_dock.gd` `COLOR_AMBER` → `Palette.warning` from T2, and `test_dock.gd`
    upstream-deleted `_on_configure_all_clients` tests removed per upstream deletion.
  - `ForkConfig` conditional skip classification: T2 statically listed **13**
    `ForkConfig` skip sites (5 `test_dock` under `mcp_client_config_disabled()`, 7
    `test_plugin_lifecycle` under `v4_self_update_disabled()`, 1 `test_dock` external
    daemon mode). Measured T4 pristine ledger shows **12 net-new per-test skips**
    from fork gates because the 13th site (`dock.test_dev_buttons_visibility_follows_dev_mode_toggle`)
    replaces a pre-existing t23 skip (`only meaningful in dev checkout` → now
    `external_daemon_mode`), net delta 0. Exact T4 pristine ledger below.

#### 26.7.3 Pristine two-step CI protocol run (formal baseline, Lane 1)

**Final measured values on the frozen release `dist` (`5147c415…`, after the
follow-up fixes in §26.6.5)**: fresh `clean -Lane 3` (no `-Purge`) + `provision -Lane 3`
+ `check -Lane 3` + `launch --headless` (`ready`, lane `game_helper.gd` verified to
contain the non-origin fix before and after launch) + `scene open res://main.tscn`,
following upstream `script/ci-godot-tests` two-step protocol (clean scene
placement suite first, then general run on `main.tscn` with no game playing):

| Metric | Clean-scene `instance_placement` standalone (Run A) | General run (Run B) |
|---|---:|---:|
| `suite_count` | 1 | **111** |
| `total` (result rows) | 17 | **3677** |
| `passed` | 17 | **3605** |
| `failed` | **0** | **0** |
| `skipped` | 0 | **72** |
| `assertions` | 688 | **25471** |
| `duration_ms` | 372 | 44571 |
| `load_errors` | none (empty/omitted) | **empty (omitted when empty per `test run -h`)** |

Final raw JSON: `.replay-lanes/_upstream/bugfix-both-work/final-instance-placement.json`
and `final-general.json`; final consolidated check JSON:
`.replay-lanes/_upstream/bugfix-both-work/pristine-final-analysis.json`
(`all_passed: true`). The 71 per-test `(suite, test)` skip pairs in final Run B are
**set-identical to the initial T4 skip set** (`missing=[]`, `extra=[]`), plus the
same 1 `<suite_setup>` summary row = `skipped=72`. (Initial T4 baseline before
adding the 18 non-origin regression assertions had `assertions=25453` and
`duration_ms=47656`, raw JSON `.replay-lanes/lane-1/out/t4-placement-clean-final.json`
and `t4-pristine-final.json` — all other baseline metrics were identical.)
`.replay-lanes` paths are workspace-local evidence, same convention as §25.4.

- **Exact 3693 → 3677 reconciliation and 100% declared-method coverage**: static
  discovery matching `test_handler.gd::collect_suite_paths` finds **111** `test_*.gd`
  suite files (110 root-level + `discovery/test_nested_suite.gd`) with **111**
  unique `suite_name()` values and **3693** `func test_` declarations. Upstream
  `test_instance_placement.gd` `suite_setup` calls `skip_suite` unless the current
  scene is clean with empty undo/redo history; alphabetical suites before it in a
  general run create undo entries on `main.tscn`, so general run emits exactly **1**
  `<suite_setup>` summary result row (`passed:true, skipped:true`) in place of its
  17 test rows (`total = _results.size()` in `test_runner.gd`):
  `total = (3693 − 17) + 1 = 3677 == len(results)`. Suite names match static 1:1
  (`missing_suites=[]`, `unexpected_suites=[]`, non-pseudo per-suite test names
  1:1). Union of general non-pseudo executed tests (3676 rows, including the 71
  skipped test rows and 3605 passed) with the 17 clean-scene placement tests covers
  **3693 / 3693** declared methods (`never_executed=[]`, `unexpected_executed=[]`) —
  verified in the initial T4 analysis, in RS-070 self-run, and again on the final
  frozen `dist` (`bugfix-both-work/pristine-final-analysis.json`, `all_passed: true`,
  static count 111 suite files / 111 unique `suite_name()` / 3693 `func test_` —
  unchanged because Bug A's regression assertions were added inside an existing
  test function rather than a new `func test_`).
- **Exact skip ledger (nothing weakened to skip)**:
  - General `skipped = 72` = **71 per-test skips** + **1 `<suite_setup>` summary row**.
    The **71 per-test skips** equal the t23 v4.4.2 baseline of 71 per-test skips via:
    `71 + 12 + 1 − 13 = 71`.
    - **`+12` net-new ForkConfig-gated skips** (each with Chinese reason):
      `dock` ×5 (`mcp_client_config_disabled()`): `test_another_programs_client_is_shown_apart_and_not_as_drift`,
      `test_drift_banner_names_the_version_that_set_clients_up`,
      `test_reconfigure_moves_only_what_the_last_sweep_could_place`,
      `test_reconfigure_with_nothing_held_back_says_nothing`,
      `test_remove_dispatches_at_once`; `plugin_lifecycle` ×7 (`v4_self_update_disabled()`):
      `test_configuring_a_deferred_client_drops_it_from_the_post_update_banner`,
      `test_post_update_banner_withdraws_once_nothing_is_left_and_the_server_is_ready`,
      `test_post_update_banner_waits_for_a_ready_server_and_a_readable_moment`,
      `test_post_update_banner_withdraws_when_its_readable_minimum_ends`,
      `test_post_update_banner_never_withdraws_a_newer_update_offer`,
      `test_post_update_banner_minimum_starts_on_first_editor_focus`,
      `test_another_banner_shown_meanwhile_is_never_withdrawn` (7 names total).
    - **`+1` new upstream environment skip**: `path_validator.test_scene_create_validates_the_path_it_writes`
      (`file symlinks need Developer Mode on Windows`).
    - **`−13` old upstream headless skips removed by u46 and replaced with real
      assertions** (verified all 13 actually executed and passed, `now_passed_unskipped=True`):
      11 `editor` screenshot cases now asserting structured headless errors via
      `_assert_headless_capture_error`, plus `game_helper` 2 cases
      `test_capture_and_reply_flags_stale_when_no_new_frame` and
      `test_capture_and_reply_fresh_when_frame_advanced`.
    - Breakdown of the 71 per-test skips by cause: **22 explicit fork-gate skips**
      (`client_repair` 5 + `dock` 9 + `plugin_lifecycle` 8) + **49 platform/environment
      conditional skips** = **71**. `client_repair` standalone measured **37 total /
      32 passed / 0 failed / 5 skipped / 690 assertions** (4 worker cancel/reconnect
      + 1 settings UI toggle, all `ForkConfig.mcp_client_config_disabled()`-gated;
      historical 5-skip list preserved exactly).

#### 26.7.4 Focused suites, RS-078 / RS-079, live eval and self-spawn daemon

- **Focused suites (`--verbose --require-idle-session` or per-scenario flags in
  isolated lanes; all `failed=0` and `load_errors` empty)**:
  `node` 236/236 (0 skip, 1001 assertions); `instance_editing` 20/20 (0 skip, 245
  assertions — locked-instance guards unweakened); `game_eval_errors` 80/80 (0 skip
  after T4 helper fix); `game_helper` 83/83 (0 skip, 300 assertions, includes T7's
  4 new type-text/key builders); `editor` 252 total / 249 passed / 0 failed / 3
  render-scene conditional skips (cinematic projection needs rendered editor, no
  camera / <2 Camera3D preconditions); `client_repair` 37 total / 32 pass / 5
  fork-gate skip (690 assertions); `client_job_owner` 12/12 (97 assertions);
  `clients` 380 total / 363 pass / 17 skip / 0 failed (4773 assertions — all pure
  strategy/descriptor/version-gate/env-override logic runs unskipped);
  `client_attach_config` 58/58 (723 assertions); `dispatcher` 55/55 (384 assertions —
  including lazy materialization of 37 runtime specs with 223 assertions); `server_lifecycle`
  102/102 (700 assertions on T5 run; T4 focused also 102/102, 0 failed, 0 skip);
  `port_resolver` 57 total / 55 pass / 2 environment skips / 0 failed (346 assertions);
  `connection` 62/62; `plugin_telemetry` 16/16 (35 assertions, 0 skip).
  - Cross-suite timing note (documented in RS-073, not a product failure): placing
    `dispatcher` immediately after `editor` with no drain let 24 `debugger_break_scrape`
    `ScriptWork` items (`BREAK_FRAME_SCRAPE_DELAYS_SEC = [0.5, 2.0]`) still be
    pending and fail 6 clear/quiescence cases; with a 4s drain (or clean-session
    fallback per Steps) `dispatcher` passes 55/55 in the same session
    (`dispatcher_clean_session_used=false` on T4's RS-073 run).
- **RS-078 (Windows listener repair regression, 3 rounds)**: `port_resolver` +
  `server_lifecycle` run 3 rounds (`rs078-verbose-analysis.json` `all_ok: True`) —
  all 4 target cases **3/3 executed non-skipped and passed**:
  `test_find_all_pids_sees_live_listener_via_netstat_windows` (2 assertions/round),
  `test_scrape_held_port_reports_in_use_windows` (2/round),
  `test_probe_blocks_on_a_held_websocket_port_before_launch` (10/round),
  `test_stop_of_a_gone_process_succeeds_even_while_a_foreign_listener_remains` (9/round);
  free-port skip-PowerShell, UNKNOWN fail-closed, wildcard, malformed TCP row and
  unattributed-listener ownership control tests also non-skipped pass. RS-078
  six-iteration script also passed in RS self-runs.
- **RS-079 (fork handoff retry ×3)**: `plugin_lifecycle` `--verbose` 3 consecutive
  rounds all measured **`total=52, passed=44, failed=0, skipped=8, assertions=221`**;
  target `test_post_update_handoff_retry_is_amber_only_while_scheduled` ran 3/3
  non-skipped with **17 assertions** each round.
- **Live game `editor eval` contract (Lane 1 headless, `eval-live-analysis.json` `passed:true`, `failures:[]`)**:
  `return 1+1` → `2`; `$Camera3D.name` (real `/Main` child from `game get-scene-tree`)
  → `"Camera3D"` (proves `$` rewrite works identically in precompile and runtime);
  `print("hello_f"); return 7` with `--echo-prints` → `result:7` and `prints`
  containing `"hello_f\n"`. Bad syntax containing double quotes passed via `--code-file`
  → exit 1 `EVAL_COMPILE_ERROR` in **`0.069s`**, `error.data` all four fields present:
  `code_echo` byte-identical to file content, `parse_errors` non-empty list of dicts
  with `text`/`line`/`path` (e.g. `line 2: Parse Error: Expected identifier after "." for attribute access.`),
  non-empty PowerShell 5.1 `hint`, `game_status` (`active:true, status:"live", helper_live:true`).
  **Game stayed `playing` and never broke** — next eval `return 42` immediately
  returned `42`. With game stopped, `--syntax-only` returned `ok:true` for valid
  code and `EVAL_COMPILE_ERROR` for bad syntax. Runtime error `var x = null; return x.foo`
  → `EVAL_RUNTIME_ERROR` reported at `gdscript://...gd:6` (runtime backtrace reports wrapper line; `CALLER_FIRST_LINE=6` means user line 1 is
  wrapper line 6 — only precompile parse_errors subtract the offset), then auto-resumed — next eval `return 3` returned `3`
  immediately. With `--echo-prints` and no prints, `prints:[]` stays present;
  `--echo-prints` runtime error carries pre-crash prints in `error.data.prints`
  (without `--echo-prints`, runtime-error `data` is `{}` per plugin `echo_prints`
  gating). RS-012 original syntax snippet against live game also returned precompile
  `EVAL_COMPILE_ERROR` without break, next `1+1` → `2`, and `project continue`
  answered `{"continued":false,"was_breaked":false}`. RS-090 self-run PASS covers
  this full combination.
- **Plugin self-spawn of Go daemon (without `launch` pre-starting daemon)**: on a
  cleaned lane with `res://.godot/godot_ai_ports.json` pinned to `8110/9610` and
  `GODOT_AI_ALLOW_HEADLESS=1` + `GODOT_AI_CLI_BIN` set, launching `Godot --headless --editor`
  directly let the plugin spawn its own Go daemon and connect to `ready` in **~11s**;
  editor and daemon logs had **0** `stop grant` / `process_authority_mismatch` /
  `server start blocked` lines (`self-spawn-summary.json` `passed:true`). Cleaned
  and re-provisioned before formal pristine run above.

#### 26.7.5 Stage 3 new ops / flags windowed & headless verification (all 18 new ops exercised)

Stage 3 analysis JSONs (all `passed:true` / `passed_all_checks:true`) under
`.replay-lanes/lane-2/out/t4-windowed/` (`stage3a-analysis.json` RS-077 + inherit;
`ops/stage3b-analysis.json`; `screenshots/stage3c-analysis.json`; `game-input-profiler/stage3d-analysis.json`):

- `scene inherit` positive (`res://snowman.tscn` → `res://_t4_tmp_inherit.tscn`):
  exit 0 `{base_path, path, reason, undoable:false}`, file written (~221 B) containing
  `instance=ExtResource` of base, `scene open` switched `current_scene` to it;
  unsaved/undo precondition (`editor_unsaved`) negative confirmed `INVALID_PARAMS`.
  (`scene inherit` also directly self-run in RS-081.)
- `scene instantiate` positive (`snowman.tscn` named `SnowInstT4`, `--position '{"x":1,"y":2,"z":3}' --space local`)
  exit 0 `undoable:true`, `node get-properties` read back `position={x:1,y:2,z:3}`;
  negatives: missing `--scene-path` → `INVALID_PARAMS`, array `--position '[1,2,3]'`
  → `WRONG_TYPE`, zero-axis scale → `VALUE_OUT_OF_RANGE`, `--space global` →
  `VALUE_OUT_OF_RANGE` (`space must be local or world`).
- `csg bake-mesh`: root `CSGBox3D` → `.tres` `ArrayMesh` written and `resource load`
  confirmed `ArrayMesh`, `resource_path` (file) vs `path` (node) separated correctly;
  duplicate `resource_path` → `INVALID_PARAMS` (`must be a NEW path`), `.png`
  extension → `VALUE_OUT_OF_RANGE` without writing junk.
- `resource mesh-surface-formats`: `surface_count=1`, `format` (`34359738391`) and
  `channels` (`vertex`/`normal`/`tangent`/`uv`), `primitive=3`; `--limit 0` and
  `--limit 33` both `VALUE_OUT_OF_RANGE`.
- `material inspect-surfaces`: `surface_count`/`surfaces`/`active_source` and
  `mesh.class="ArrayMesh"` structure verified.
- `resource multimesh-set-instances`: 3 `{transform:...}` rows → `instance_count=3`,
  `changed:true`, `node get-properties` read back a `MultiMesh` resource; both
  `--mesh-path` and `--mesh-node-path` together → `INVALID_PARAMS`, non-empty
  instances with no resolved mesh → `MISSING_REQUIRED_PARAM` (RS-082).
- `animation add-bezier-track` (`AnimTarget3D:position:x` 2 keys) → `track_type="bezier"`,
  `keyframe_count=2`, read back in `animation get`; bare `AnimT:position` Vector3
  target → `WRONG_TYPE`. `animation add-audio-track` (relative `AudioCue` target,
  2 distinct imported WAV `stream_path` keys) → `keyframe_count=2`, `audio` track
  present alongside `bezier` in `animation get`; absolute `/AudioCue` target →
  `VALUE_OUT_OF_RANGE`.
- `audio interactive-create` (2 clips, initial `b` in `.tres`) and `interactive-get`
  round-trip consistent (`initial_clip="b"`, clips order `["a","b"]`); duplicate
  create at same path → `VALUE_OUT_OF_RANGE`. `audio interactive-switch` positive:
  editor `AudioStreamPlayer` preview-playing (`audio play` → `playing:true`)
  `switch --clip a` → `previous_clip:"b", requested_clip:"a"`, then `b` back;
  bogus clip and switching while stopped → `VALUE_OUT_OF_RANGE` (with start-preview hint).
- `camera check-framing`: near target `(0,0,0)` from camera `(0,0,5)` → `contained`
  (`outside_planes:[]`), far target `(100,0,0)` → `outside` (`outside_planes:["right"]`);
  `--target-paths '[]'` and 17 targets → `VALUE_OUT_OF_RANGE` (RS-085).
- `editor viewport-overlays`: returned `{global_grid_enabled, show_gizmos, show_grid}`
  booleans; unavailable-viewport guard path returns `error.code = "EDITOR_NOT_READY"`
  with `sub_code` value `"EDITOR_VIEWPORT_UNAVAILABLE"` (`retryable:false`). Screenshot flags (windowed):
  - `--render-mode unshaded` PNG differed from normal PNG by **108150 / 196480**
    pixels (**55.04%**, pure Python PNG decode comparison) — real render-mode
    switch, not a cached image; `--render-mode unshaded --coverage true` →
    `VALUE_OUT_OF_RANGE`.
  - `--show-gizmos=false` / `true` both echoed matching `viewport_overlays.show_gizmos`;
    `--show-grid=false` echoed `show_grid:false` and `--show-grid=true` exercised the
    `global_grid_enabled=true` branch and succeeded with `show_grid:true`.
  - `--orthographic-view top --view-target ...` on a Mesh node (`orthographic_size=1.25`,
    `aabb_size=[1,1,1]`) and on a `Camera3D` path both exit 0; missing `--view-target`
    → `MISSING_REQUIRED_PARAM`; `--orthographic-view bogus` → `VALUE_OUT_OF_RANGE`.
  - After all override captures, `editor viewport-overlays` returned **identical**
    values to before capture (`{show_grid:true, show_gizmos:true, global_grid_enabled:true}`) —
    temporary `cull_mask`/`debug_draw` restoration proven live. (RS-087 self-run PASS.)
- `game type-text` and `game input-key --unicode` (windowed real `LineEdit`, inner
  `data.sent` asserted strictly `is True`): `type-text --text "Hello中文" --submit`
  → `data.sent=true`, `characters_typed=7`, `events_sent=16`, `submitted=true`,
  `focus_owner="/LERoot/InputBox"` and `LineEdit.text` read back exactly `"Hello中文"`.
  `input-key --unicode 65` appended `A`; `--unicode 中` normalized to codepoint `20013`
  and appended `中`. Legacy `--key A` and `--params '{"key":"Space"}'` returned
  `data.sent=true` (legacy `--key A` `ev.unicode=0` keycode-only behavior verified as
  expected). Plugin content rejections (multi-char `--unicode ab`, surrogate `55296`,
  out-of-range `1114112`, over-length text) all returned **exit 0** with inner
  `data.sent=false` and non-empty `data.error` (RS-094 four-class test PASS); CLI
  conditional-pair failures (no `--key`/`--unicode`, or `--unicode 0` alone with
  game running) returned exit 1 `INVALID_PARAMS` (not connection errors).
  Verified engine rule: after `--submit` Enter, `LineEdit` (`keep_editing_on_text_submit=false`)
  is still `gui_get_focus_owner()` but no longer in editing mode — `release_focus(); grab_focus()`
  restores immediate insertion. (RS-088 self-run PASS.)
- `game profiler-start` → `status` → `get` → `stop` (windowed running game):
  `start --profilers '["scripts"]'` `capturing:true` → `status` `capturing:true` →
  after 1.5s `get --top-n 5` returned `frame_times` stats and non-empty `functions`
  (5 rows incl. real `_process` stats) → `stop` `capturing:false, was_capturing:true`
  (~378 `scripts` frames) → `status` `capturing:false` → second `stop`
  `was_capturing:false` (idempotent). (RS-089 self-run PASS.)

#### 26.7.6 Smoke baselines and regression-scenario registry

- **`script/smoke-e2e.sh`**: T4 changed ONLY lines **23–28** (comments + `EXPECTED_SUITES=111`,
  `EXPECTED_TOTAL=3677` — full diff verified 1 hunk, nothing else touched; LF
  preserved). Run in isolated Lane 1 env (`HTTP_PORT=8110`, `WS_PORT=9610`, lane
  `APPDATA`/`LOCALAPPDATA`, inline `GODOT_BIN=$LANE_GODOT` — never global export):
  **exit code 0, summary `PASS=11 FAIL=0`**. Full test inside smoke measured
  `suites=111 total=3677 passed=3605 skipped=72 failed=0` (`duration_ms=45228`),
  headless screenshot probe expected `SKIP`, `stop` `status:"stopped"`, and
  EditorSettings file byte-identical before/after. Log:
  `.replay-lanes/_upstream/reports/t4-smoke-e2e.log`. `demo/tests/README.md`
  baseline table also updated by T4 to match (`demo/tests` local workspace file).
  **Post-fix re-run on the final frozen `dist`**: `script/smoke-e2e.sh` was re-run
  again after the follow-up fixes and again passed with **exit code 0,
  `PASS=11 FAIL=0`** (see §26.6.5 for exact numbers and isolated-APPDATA warmup
  notes; real global EditorSettings and frozen `dist` SHA both stayed unchanged).
- **`script/smoke-concurrent.sh`**: reviewed safe (`--http-port` explicit on all
  `stop` calls incl. trap cleanup; scratch under isolated `LOCALAPPDATA`); run on
  Lane 1's second daemon ports `HTTP_PORT=8120`, `WS_PORT=9620` (with a temporary
  `cygpath -m` Python shim placed in `t4-work/bin` on that subshell's `PATH` only
  because the lane's MSYS PATH lacked `cygpath`; standard Git Bash ships
  `/usr/bin/cygpath`; shim cleaned by lane clean, no repo/system change):
  **exit code 0, summary `PASS=16 FAIL=0`** (separate editor PIDs for A and B,
  session routing and pinned `scene create` disk isolation, `stop --session` stops
  only A, relaunch A, full stop `status:"stopped"` and zero leftover editors).
  Log: `.replay-lanes/_upstream/reports/t4-smoke-concurrent.log`.
- **`tools/regression-scenarios.md` (workspace-local, never committed to repo)**:
  added **14** new scenarios **RS-081 … RS-094** and updated **13** existing scenarios
  (**RS-012, RS-014, RS-070 … RS-080**) = **27** touched scenarios, all uniquely
  numbered (`## RS-NNN` headings 92 unique, max `094`), with `grep "217"` count = **0**.
  - **Self-run evidence**: **27 / 27** updated or new scenarios **self-run PASS**
    during T4 (Lane 1 or Lane 2 as specified; RS-071/RS-072/RS-075/RS-076 followed
    the Parallel replay protocol and self-ran with `-Lane 2` substitution, recorded
    in each entry). Published `- Steps:` `bash` code blocks were programmatically
    compared line-by-line against the self-run scripts: **27/27 identical** (RS-092
    additionally re-run verbatim after its final prose edit, PASS, log
    `RS-092-exact-published.log`). Every `Unit test:` Go `-run` regex in the touched
    entries was actually executed and verified exit 0 with non-empty matches (none
    `[no tests to run]`); this caught and fixed RS-072's stale Go regex (replaced
    with `TestUpstreamV462NewOps|TestPluginCommandParity`, matching 2 real tests).
    Summary JSON: `.replay-lanes/_upstream/t4-work/rs-selfrun-master.json` (`rs-self-runs/` logs).
  - New RS topics: RS-081 inherit/instantiate + negatives; RS-082 multimesh + mesh
    mutex + surface formats limits; RS-083 bezier/audio tracks + negatives;
    RS-084 interactive audio create/get/switch + preview gates; RS-085 check-framing
    + inspect-surfaces; RS-086 CSG bake + overwrite/extension negatives; RS-087
    viewport-overlays + screenshot 4 flags windowed (incl. pixel difference and
    post-capture overlay equality); RS-088 type-text/input-key unicode `data.sent`
    and CLI pair negatives; RS-089 profiler windowed loop and idempotent stop;
    RS-090 eval precompile rich contract + no-break + `$`/`echo-prints`/`syntax-only`/
    runtime self-heal; RS-091 ScanSettleTracker `importing` observable and write
    gate bounded hold/refusal; RS-092 BUG-001 pre-started Go daemon adopted by
    `launch` (`daemon.pid` identical) + GDScript 10-assertion Go-401 test; RS-093
    BUG-002 path-form `enabled` byte-idempotent across two `plugin install` runs;
    RS-094 `input-key`/`type-text` plugin refusals inside `status:ok` `data.sent:false`
    (exit 0 trap).
  - **Cold-start replay status (completed — supersedes the earlier pending note)**:
    independent cold-start RS replay by **6 distinct fresh cold-start replay
    members** has **completed** across all **94 RS identifiers / 93 top-level
    chapters** (`RS-001`..`RS-094`). Every product/CLI bug and every stale
    scenario expectation it surfaced has been audited by captain and re-verified
    PASS on the final frozen `dist` (see **§26.6.5** for per-group statistics,
    RED→GREEN details, registry updates and closure evidence). T4's original
    **self-runs** of all 27 T4-touched RS entries also remain on record above.
    GitHub CI (`go test -race`, platform matrix) and the GitHub `release.yml`
    pipeline run only after push/tag and are **not** claimed as run here.
    Code-level independent review / captain final release sign-off and git
    commit/tag/push execution follow the release workflow and are not claimed
    as completed in this file.

#### 26.7.7 Red lines and environment safety (T4/T5 measured and T8 re-checked)

- Global `C:\Users\chenwenjie\AppData\Roaming\Godot\editor_settings-4.7.tres`
  SHA-256 stayed **`65f8863f317e2dae9870ab138418ed9860641f741d3e58abe553af21c3066fdc`**
  throughout T4 and T5 and at T8's read-only re-check — never modified.
- Port **8000** remained owned by `Feishu.exe` **PID 23960** (never connected by
  CLI, never killed); port **9500** never touched. All lane ports (`8110/9610`,
  `8120/9620`, `8210/9710`, `8220/9720`) and legacy `8010/9510` etc. had **0**
  listeners after lane `clean`, and **0** leftover lane Godot/`godot-ai-cli` processes
  (`stage6-redline-and-cleanup.json` all checks true).
- Workspace source `demo/` non-`tests` files (395 regular files hashed before and
  after smoke) had **0 byte/hash differences**; `demo/project.godot` `enabled` stayed
  T5/T7's canonical single line `enabled=PackedStringArray("res://addons/godot_ai/plugin.cfg")`;
  0 stray `_t4_*` / `_rs08*` / `e2e_smoke*` temp files left in source `demo/`.
- No external `godot-ai-cli-req-*.md` requirement docs were needed for BUG-001/BUG-002
  because both were fixed inside the repository with unit tests and RS-092/RS-093.
  Non-blocking observations recorded in T4 were verified engine semantics or known
  timing (LineEdit submit focus re-entry, legacy `--key` `ev.unicode=0`, local
  `image grid-detect` not taking `--http-port`, 2s `debugger_break_scrape` drain),
  not product defects.

### 26.8 Known boundaries, deliberate non-merges and version audit

- **Upstream Python server / uv / release machinery not merged**: `src/godot_ai/**`,
  `pyproject.toml` and FastMCP/Pydantic/httpx/Uvicorn/websockets pins, uv dependency
  cutoff policy scripts, upstream `docs/**` outside `plugin/addons/godot_ai` (the
  plugin `README.md` body is synced verbatim under fork's banner), root `AGENTS.md`
  / `CHANGELOG.md`, upstream GitHub workflows and `script/runtime_qualification.py`,
  and Python pytest suites (`tests/unit`, `tests/integration` runner) are outside
  fork scope — the fork ships a **Go CLI + Go daemon + GDScript plugin + skill**.
  `plugin.cfg` `dependency_cutoff` (`2026-12-15T14:25:37Z`) and `python_request`
  (`>=3.11,<3.15`) are kept verbatim metadata and impose **no** Python or uv runtime
  dependency on the Go-daemon path. Upstream deleted `tests/integration/test_windows_snapshot_diagnostics.py`
  in v4.6.2 (verified by T4 `pytest` returning rc=4 file-not-found; those Windows
  snapshot/diagnostic tests moved into GDScript `test_port_resolver.gd`, which
  passes in T4 and RS-080 — RS-080's stale pytest step was replaced accordingly).
  Unreleased `main` `2e4e5605` (#1440 Python filesystem mutex queue and telemetry
  accounting) is excluded (§26.1).
- **Fork-disabled features stay disabled even though upstream expanded them**:
  - Telemetry: whole-file 21-method no-op (no network send, no buffering, `_pending`
    always empty; upstream 4.6.2's extra blocked-start/update/port telemetry and
    main #1440 accounting never report). `_telemetry_toggle` remains in the source
    inside never-opened `_clients_window` for upstream unit-test non-null compat,
    and only touches local setting + no-op calls.
  - MCP client configuration: gated off by `mcp_client_config_disabled()` (client
    lazy commands and `client` handler not registered at runtime, dock client UI /
    drift banner / CTA / repair toggle hidden or null-gated, background client
    status/CLI probes and repair writes disabled). Upstream 4.6.0 changed default
    new-install auto-repair to ON and port default to `8642`, reworked Clients &
    Tools with `Use With This Editor` and per-client buttons, and added OpenCode 2.x
    (#1241), Hermes YAML (#1258) and MSIX Claude Desktop (#1379) handling — those
    code paths are mirrored for compile/unit-test parity but cannot write user
    AI client configs from the fork runtime.
  - In-editor self-update: disabled by `v4_self_update_disabled()` (`_update_manager`
    null, update banner hidden); plugin updates ship only via `godot-ai-cli` releases
    and `plugin install`. Upstream update handoff banners and `session_ports`
    temporary-port assignment (`_apply_update_port_check`) are unreachable in fork.
  - Python dev-server / `uv` spawn: gated by `external_daemon_mode()`; runtime uses
    the fork Go daemon (`serve`) — self-spawn of Go daemon verified live (§26.7.4).
- **Port default nuance (upstream 4.6.0 `DEFAULT_HTTP_PORT = 8642`)**:
  `ClientConfigurator.DEFAULT_HTTP_PORT` changed from `8000` to `8642` (WS fallback
  `DEFAULT_WS_PORT` stays `9500`) for upstream new installs. In the fork:
  - Normal `godot-ai-cli launch` (and `plugin install`/pin path via launch) writes
    `<project>/.godot/godot_ai_ports.json` (`http_port` 8000 by default from CLI
    `launch`, or `--http-port`/`--ws-port` custom values) and the plugin's
    `PortPins.resolve_ports` gives a valid project pin pair priority over
    EditorSettings and `DEFAULT_HTTP_PORT` (after the non-empty `session_ports`
    check, which is empty in fork). So **`godot-ai-cli launch` default ports remain
    8000/9500** (and `last-daemon.json` resolution default stays 8000 on the Go CLI),
    and global EditorSettings is never written. `stop` removes the pin when it still
    points at the stopped daemon.
  - A **manually opened editor** in a project with **no** `.godot/godot_ai_ports.json`
    pin and no pre-existing `godot_ai/http_port` EditorSettings entry now falls back
    to plugin `DEFAULT_HTTP_PORT` **8642** (upstream 4.6.0 behavior) while the Go
    daemon's own default `--http-port` stays **8000**. Use `godot-ai-cli launch`
    (or pin/pass matching `--http-port` on both sides) so a manually opened editor
    and its daemon meet on the same port. Also if `session_ports` were somehow set
    non-empty (upstream multi-editor update flow, unreachable in fork), it would
    take precedence over project pins until cleared on settings change — noted for
    future syncs. T1 flagged this priority ordering for post-merge review; T4/T5
    verified `launch`, project-pin self-spawn and daemon-adoption all resolve to
    the expected ports in real lanes.
- **Python-only #1418 `next_call` suggestions and Python transport envelopes not in
  Go daemon**: as detailed in §26.6.3, upstream #1418's `data.next_call` structured
  read-only tool suggestions (and `client.py` Python `PendingCommandLimitError` /
  circuit-breaker envelopes and `new_errors_hint`/`new_warnings_hint` counters) live
  in `src/godot_ai/` Python code with zero counterpart in upstream GDScript plugin.
  The Go daemon path returns plugin/bridge `sub_code`, `retryable` (or filesystem
  `outcome`/`retry_safe`), `hint` strings and `node set-property` `data.warnings`,
  which `SKILL.md` and `troubleshooting.md` document. This is a deliberate
  Python-server exclusion, not a dropped GDScript patch.
- **Open historical boundaries (unchanged by this sync, still registered)**:
  - **Flatpak `HOST_XDG_CONFIG_HOME` divergence (§23.6, RS-068) — still open**:
    plugin `utils/transport_capability.gd` (`linux_config_home_variable` via
    `/.flatpak-info` `flatpak_shares_config_home()`) looks for capability records
    under `HOST_XDG_CONFIG_HOME/godot-ai/capabilities/` when a Flatpak sandbox shares
    the host config home, whereas fork Go `internal/capability/capability.go` reads
    sandbox-local `XDG_CONFIG_HOME` and never reads `HOST_XDG_CONFIG_HOME`. They can
    miss each other's otherwise byte-compatible record. Windows is unaffected
    (both sides `%LOCALAPPDATA%\godot-ai\capabilities`). Aligning Go capability
    directory resolution remains a separate requirement, deliberately not bundled
    into this upstream sync.
  - **Historical `godot-ai-cli fork patch` marker coverage gap (§23.7, RS-069)**:
    markers rose 241→267 with **0 per-file decreases** and function-level ownership
    audit passed for all 23 non-telemetry A files, but marker count alone is still
    not a whole-tree ownership proof: short-form Chinese fork comments (`# fork
    补丁（需求 …）`) remain in `editor_handler.gd`, `mcp_debugger_plugin.gd` and
    `plugin.gd` and were deliberately not restyled; some historical fork comments
    (e.g. material-handler inline-material functions, `resource_io.gd` write-tracking
    comments) do not all carry the canonical marker tag (T1 noted material_handler
    has 0 canonical markers while keeping all fork functions byte-identical).
    Continue auditing by file and hunk (and the explicit `keep`/`fork_only` lists in
    §26.2), never by bare marker count alone (RS-069).
  - **Windows and installer limits carried over**: §25.2's bind-gate fallback does
    not claim that a wildcard listener completely invisible to both netstat and bind
    probes cannot exist; UNKNOWN occupancy still fails closed and visible/unattributed
    listener PIDs are not guessed. Resource staged file replacement is still not
    crash-atomic on Windows. Pre-existing `update` fallback limits remain unchanged
    (GitHub secondary `Retry-After` rate limit without `X-RateLimit-Remaining: 0`
    stays `UPDATE_CHECK_FAILED` not `UPDATE_CHECK_RATE_LIMITED`; `--tag` is not a
    downgrade/rollback path to an equal-or-older version; `--zip` verifies checksum
    match but does not inspect archive OS/arch). Pre-existing dirty double entries
    in `project.godot` (`enabled` already containing BOTH path and short name before
    installing) are left byte-untouched by BUG-002's `enableContent` (it prevents
    adding duplicates, it does not rewrite/clean existing entries — clean manually
    if encountered; `demo/project.godot` itself is already clean single-path).
  - **Local run-environment notes (documented, non-blocking)**: T4 smoke-concurrent
    self-run in lane MSYS PATH used a temporary `cygpath` shim (outside repo, cleaned
    afterwards); `dispatcher` suite immediately after `editor` without a 4s drain of
    `BREAK_FRAME_SCRAPE_DELAYS_SEC=[0.5,2.0]` timers can see transient `ScriptWork`
    clear/quiescence failures (RS-073 Steps include the drain and clean-session
    fallback; pristine general run itself passes 0 failed). Known untested local
    gate: `-race` requires cgo/gcc (CI covers it after push — not claimed here).
- **Version-reference and pointer audit**:
  - Active pointers now say: upstream base **v4.6.2** (commit `a41fa126…`), bundled
    fork plugin **4.6.3**, CLI **235** typed ops across **29** typed op domains
    (`domainOrder` 31 incl. `session`/`custom`, `InternalOnly` 3, `register_lazy` 223,
    lazy handler declarations 38 / runtime materialized lazy specs 37), release tag
    **v0.2.0-beta.4**. Updated locations: this file's title, intro base paragraph,
    top blockquote and `## Syncing with upstream` item 1 + §26; `README.md` and
    `README.zh-CN.md` (command surface 235/29, fork 4.6.3, upstream v4.6.2,
    Relationship section and 4.4→4.6 restart instructions); `SKILL.md` (`~235 editor ops`
    and `for any of the 235 ops` rendered by script, plus 4.6.3/v4.6.2 version note
    and precompile/new-op prose); `skill/references/troubleshooting.md` and
    `workflows.md`; generated `skill/references/commands.md` (`(235 ops)` title from
    generator) and identical repo snapshot under `godot-ai-cli/skill/`;
    `RELEASE_NOTES.md` rewritten as `# godot-ai-cli v0.2.0-beta.4` Chinese human-readable
    body (no self-pasted compare link — `release.yml` `generate_release_notes: true`
    appends it after `body_path: RELEASE_NOTES.md`).
  - Historical sections §1–§25 in this file keep their original `4.1`/`4.2`/`4.3`/`4.4`
    numbers verbatim (verified byte-identical to pre-T8 `git diff` outside the 4
    targeted pointer hunks and appended §26). `docs/architecture.md` line 23's
    `Since the v4.1.0 rebase` is a historical sentence and carries no current
    version, op-count or lazy-count constant — left unchanged. `plugin/godot_ai/README.md`
    fork banner names no base version and was already kept byte-identical by T1.
    `script/smoke-e2e.sh` was updated by T4 (only lines 23–28) and T8 left it untouched.
    Deliberate `"4.3.0"`/`4.4.x` version strings inside Go test fixtures testing
    minor-mismatch rejection (`internal/bridge` tests etc.) are test inputs and were
    intentionally left alone. `SKILL.md`'s historical `4.1.0-plugin ↔ 4.1.1-daemon`
    example and `pre-3.2.9` / `3.2.6` historical notes are historical examples, kept.
  - **Repository commit / release boundary**: docs tasks (initial docs pass, DocNote
    resync and this final backfill) made NO `git add`/`git commit`/`git tag`/`git push`/
    `git restore`/`git checkout` calls — git commands run by docs tasks were
    read-only (`status`/`diff`/`log`/`show`/`rev-parse`/`check-ignore`/`ls-files`/
    `ls-files --error-unmatch`). Staging and committing in explicit-path batches,
    `push origin main`, pushing annotated `v0.2.0-beta.4`, running GitHub CI
    (`go test -race`, platform matrix) and `release.yml` (R-8a source `skill/`
    `--check` from the freshly built linux-amd64 binary, `--render` before zipping
    `godot-ai-skill.zip` from `cd skill && zip -r` so archive root has `SKILL.md`/
    `references/`/`scripts/` directly, and R-8b `--check` on unpacked zip; 8 release
    assets = 6 platform zips + checksums + `godot-ai-skill.zip`; `prerelease: true`
    because tag contains `-`; `body_path: RELEASE_NOTES.md` + `generate_release_notes: true`),
    and downloading published release zips to verify checksums and `-v` / `commands --json`
    are subsequent steps and are **not** claimed as done here. Cold-start multi-agent
    RS replay and its follow-up re-verifications **have** now completed (§26.6.5).
    Also the local-only non-repo `tools/check-doc-coverage.sh` now has an appended
    `failures`-count exit-code summary at its end (local script outside repo git,
    `.gitignore`-ignored in the outer workspace repo, 179-line prefix byte-identical
    to its original), so shell `fail()` failures now exit non-zero instead of 0. Local `skill-ops-count.sh --check` on both source and snapshot and
    workspace `tools/check-doc-coverage.sh` were run locally by T8 (results recorded
    in the T8 docs report and task evidence).
  - **Installed skills and other projects not touched**: per locked decision #5,
    this sync updates the workspace source `godot-ai-skill/`, repository snapshot
    `godot-ai-cli/skill/`, release `godot-ai-skill.zip` and workspace `demo/tests`.
    It does **not** replace the 7 installed skill directories on this machine
    (listed in global `AGENTS.md`) and does **not** modify other projects' plugins
    (e.g. `shoot-2d`) — installing skill bundles into all 7 directories is a
    separate explicit user opt-in step after a release exists.
