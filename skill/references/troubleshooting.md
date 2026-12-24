# godot-ai-cli troubleshooting

Every failure is one JSON object on stdout with exit 1:

```json
{"status":"error","error":{"code":"EDITOR_NOT_READY","message":"...","data":{"sub_code":"...","retryable":true,"hint":"..."}}}
```

Route on `error.code`, then `error.data.sub_code` when present (`sub_code` refines the cause with a concrete wire string such as `"EDITOR_VIEWPORT_UNAVAILABLE"` or `"GAME_NOT_READY_BREAK"`; branch on the exact `error.data.sub_code` string while `error.code` stays the top-level category). `error.data.retryable` tells you whether a blind retry can work, and `error.data.hint` (when present, non-empty string from the plugin or Go readiness gate) gives the concrete recovery step — read it before retrying. Two field-shape exceptions to know: ① filesystem `move`/`rename`/`remove` errors carry `error.data.outcome` + `error.data.retry_safe` (not `retryable`); ② `game input-key` / `game type-text` content rejections come back as **exit 0, `status:"ok"`** with `data.sent:false` (check `data.sent`, not only exit code). `status` (exit 1 + `{"status":"daemon_not_running","hint":"Run: godot-ai-cli launch --project <path>","ports_tried":[...]}`) means no daemon answers — launch first; `ports_tried` names every port probed (explicit flag > recorded last-daemon port > 8000 default). A `stale_pid_file` field there means a daemon died without cleanup; it is informational, not blocking.

`status`'s `recent_rejections` are HISTORY, not a verdict on the current state. Every entry carries `age_seconds` (computed when status renders it), `process_alive` (whether the record's `editor_pid` is still a live `godot*` process — the same image check `stop` uses; the field is omitted when the record carries no pid) and `superseded_by` (the `session_id` that project now has, when it has a ready session). The top-level `hint` that sends you off to fully restart the editor is emitted ONLY while at least one record is still current — that project has no ready session, or its editor pid is still alive. So a rejection left over from an editor that exited long ago, on a project that is connected again today, still appears in `recent_rejections` (with its age) but no longer occupies `hint`: do not restart the editor for it.

## Launch-phase codes

Emitted by `launch` itself, before any editor op is possible.

| Code | Meaning | Recovery |
|---|---|---|
| `INVALID_PROJECT` | `--project` dir has no `project.godot` | Point at the real project root. |
| `GODOT_NOT_FOUND` | No binary via `--godot` / `GODOT_BIN` / `godot use` default / PATH / conventional locations | Install Godot, pass `--godot <path>`, or save it once with `godot use <path>`; `godot detect` lists what would be found. |
| `GODOT_VERSION_UNKNOWN` | `--version` on the resolved binary failed/unparseable | Check the binary actually runs. |
| `GODOT_UNSUPPORTED` | Godot outside the 4.7+ 4.x line (`data.detected` / `data.supported`) | Upgrade Godot to 4.7+. 4.5/4.6 AND 5.x are hard failures — the bundled godot-ai v4 plugin fails closed on both ends. |
| `PLUGIN_INSTALL_FAILED` | Could not extract/enable the bundled `godot_ai` plugin | Check project dir writability; retry `plugin install --project <dir>` for the bare error. |
| `FOREIGN_SERVER` | HTTP port held by a foreign process — typically the upstream Python godot-ai server (`data.http_port`) | Do NOT kill it. Relaunch with free `--http-port N --ws-port M`; later commands pick up the recorded ports automatically (an explicit `--http-port N` still works and always wins). |
| `DAEMON_MISMATCH` | The daemon on the requested port runs a different WS port or an INCOMPATIBLE plugin version (major.minor differs; a patch-level drift is adopted with a stale warning instead). `data` carries `running_ws_port` / `requested_ws_port` / versions, and `same_version_daemon` when a compatible daemon runs on another port | Three ways out: ① `same_version_daemon` present → re-launch with `--http-port <that port>` to join it. ② Re-run `launch --upgrade-daemon` — the old daemon shuts down WITHOUT quitting any connected editor; major.minor-compatible plugins reconnect to the new daemon by themselves, incompatible ones need `plugin install --project <dir>` + an editor restart. ③ `stop --http-port <N>` (this quits CLI-launched editors) and launch again. |
| `EDITOR_ALREADY_OPEN` | An editor for THIS project is already connected to ANOTHER daemon (`data.editor_pid`, `data.daemon_http_port`, `data.daemon_version`, `data.session_id`) — launch refuses to double-open the project | Re-run with `--http-port <daemon_http_port>` to join that daemon and reuse the session. Versions incompatible → `plugin install --project <dir>` + restart that editor, or migrate with `--upgrade-daemon`. Last resort: `--force-spawn` opens a second editor anyway (RISK: scene file locks / saves overwriting each other — unsaved changes in one editor are invisible to the other). |
| `SETTINGS_OVERRIDE_ACTIVE` | Legacy (pre-3.2.9 launches): another custom-port session's global EditorSettings overrides are still live (`data.active_http_port`, retryable). Current launches pin ports PER PROJECT (`.godot/godot_ai_ports.json`) and never touch the global settings, so new launches no longer emit this | `stop --http-port <active_http_port>` restores the legacy overrides, then relaunch. |
| `PROJECT_PORTS_FAILED` | Writing `<project>/.godot/godot_ai_ports.json` failed | Check the project dir is writable; `.godot/` is created when missing. |
| `EDITOR_SETTINGS_FAILED` | Reading/writing global EditorSettings or the backup failed | Check the settings file is not locked by a running editor. |
| `EDITOR_LAUNCH_FAILED` | The editor process failed to spawn | Try launching the same binary manually to see the OS error. |
| `LAUNCH_TIMEOUT` | No plugin session within `--wait` (default 60s, retryable) | Usually still starting: check `status` for a session before retrying with `--wait 90`+. |
| `DAEMON_UNREACHABLE` / `DAEMON_START_FAILED` | Daemon could not start or be probed | Check port availability, stale PID file, firewall on localhost. |
| `LAUNCH_LOCK_FAILED` | OS-level failure to open/lock the global launch-lock file — contention never produces this error: a concurrent launch/stop silently QUEUES until the holder finishes (which can look like a hang during a long `--wait`) | If a command seems stuck, another launch/stop is likely still running — wait for it. A real `LAUNCH_LOCK_FAILED` means the lock file itself (`<user cache dir>/godot-ai-cli/launch.lock`) is unusable: check permissions. |

## Image / screenshot codes

Emitted by the `image` command group (local, no daemon) and the CLI-side
extras of `editor screenshot`.

| Code | Meaning | Recovery |
|---|---|---|
| `GAME_NOT_RUNNING` | `editor screenshot --source game` while no game is running (retryable) | Start it with `project run`, then retry; use `--source viewport`/`viewport_2d` for the editor viewport. |
| `PIXEL_ASSERT_FAILED` | One or more `editor screenshot --assert '#RRGGBB@x,y'` checks mismatched (`data.samples` carries expected vs actual) | Inspect `data.samples`; widen `--tolerance` only if the delta is rendering noise, not a real regression. |
| `IMAGE_LOAD_FAILED` | `image palette`/`image probe` could not decode the file | PNG/JPEG only (no WebP); check the path — `res://` needs `--project` or a remembered launch project. |
| `SCREENSHOT_DECODE_FAILED` / `SCREENSHOT_SAVE_FAILED` | The capture's base64 payload was undecodable, or `--out` could not be written | Check disk writability; report undecodable payloads as a bug. |
| `BASELINE_READ_FAILED` | `--baseline <png>` was missing or undecodable (checked BEFORE the screenshot, so no capture is wasted) | Fix the baseline path/format (PNG/JPEG); re-shoot the baseline with `--out` if in doubt. |
| `BASELINE_DIFF_FAILED` | The final image differs from `--baseline`: either the sizes disagree (`data.baseline_size` / `data.image_size`) or `data.diff_ratio` exceeds `--diff-threshold` (`data.diff_pixels` / `data.total_pixels` / `data.samples` name the first differing pixels; `data.diff_out` is the annotated PNG when `--diff-out` was given) | Inspect `data.samples` and the `--diff-out` image to tell a real visual regression from rendering noise; raise `--diff-threshold` only for noise, and re-shoot the baseline after an intentional change. |
| `COORD_SPACE_UNAVAILABLE` | `--coords canvas` was requested but the reply carries no `canvas_scale` — the connected editor plugin predates canvas/image coordinate metadata | Use `--coords image` (source pixels), or install the current plugin (`plugin install --project <dir>` + reopen the editor); the scale is never guessed, so coordinates can never silently pick the wrong pixels. |

Inline screenshots are bounded by both `max_resolution` and the plugin's PNG/MCP
byte budget. Even `--full-res` / `--max-resolution 0` removes only the requested
pixel cap; a large inline PNG can still be downscaled, with actual `width` /
`height` in the response. For a full-size cinematic PNG use `--source cinematic
--width N --height N --save-to res://... --include-image=false`; existing files
require `--overwrite`. `--save-to` is the plugin-side write path, while `--out`
is the CLI's separate local post-processing/output path.

## Local workspace codes

Emitted by the commands that need neither a daemon nor an editor (`filesystem snapshot` / `filesystem changed`, `tilemap dump` / `tilemap render` / `tilemap find-by-color`).

| Code | Meaning | Recovery |
|---|---|---|
| `SNAPSHOT_FAILED` | `filesystem snapshot` / `filesystem changed` could not resolve the project (`--project` absent, the current directory is not a Godot project, and no prior launch recorded one) or could not read/write the snapshot | Pass `--project <dir>` explicitly; check `<project>/.godot/godot_ai_snapshots/` is writable. |
| `SNAPSHOT_NOT_FOUND` | `filesystem changed --tag <tag>` found no baseline with that tag for that project | Take the baseline first: `filesystem snapshot --tag <tag> --project <dir>`. Tags are per project, not global. |
| `SCENE_PARSE_FAILED` | A `tilemap` command could not parse the `.tscn` | Check the path and that the file is a real scene (`--scene` takes a disk path; a `res://` path needs the project resolved). |
| `LAYER_NOT_FOUND` | The named `--layer` is not a TileMapLayer in that scene | `tilemap dump --scene <file>` lists the layers it found. |
| `FIND_FAILED` | `tilemap find-by-color` could not decode the layer's TileSet atlas texture(s) | Check that the TileSet's atlas source paths resolve on disk; `tilemap dump` / `tilemap render` parse the same data. |

## Update-phase codes

Emitted by `update`. None of them modify the install — checksum/download failures always abort before any file is touched.

| Code | Meaning | Recovery |
|---|---|---|
| `UPDATE_CHECK_FAILED` | Releases query failed: no release yet, rate limit (60 req/h/IP unauthenticated), or network down (`data.url`) | Retry later; the updater tracks both stable and prerelease tags. |
| `UPDATE_CHECK_RATE_LIMITED` | The GitHub API answered 403 with `X-RateLimit-Remaining: 0` (`data.http_status`, `data.rate_limit_reset` as RFC3339 UTC, `data.next_steps`); the API being blocked does NOT mean the upgrade is impossible | Bypass the list endpoint with `--tag <vX.Y.Z>` or `--from-atom` (reads `releases.atom` from the site root), wait for `rate_limit_reset`, or go fully offline with `--zip <zip> --checksums <checksums.txt>`. A 403 without the rate-limit header stays `UPDATE_CHECK_FAILED`. |
| `UPDATE_TAG_NOT_FOUND` | `--tag <tag>` asked for a release that does not exist (single-release endpoint answered 404) | Check the tag spelling (with or without the leading `v` as published); `update --check` lists the latest tag. |
| `UPDATE_ATOM_FAILED` | `--from-atom` could not fetch or parse `releases.atom` from the site root (`data.url`) | Retry, or fall back to `--tag <tag>` (same download path, just an explicit tag). |
| `UPDATE_ASSET_NOT_FOUND` | No asset for this OS/arch in the latest release (`data.goos`/`data.goarch`) | Download manually from the release page or build from source. |
| `UPDATE_DOWNLOAD_FAILED` | Asset or checksums download failed | Retry on a stable network. |
| `UPDATE_CHECKSUM_INVALID` / `UPDATE_CHECKSUM_MISMATCH` | Checksums file unusable, or the asset hash differs — install provably untouched | Treat as a supply-chain warning; re-download; report if persistent. |
| `UPDATE_ARCHIVE_INVALID` | The zip holds no matching binary | Report the broken release asset. |
| `UPDATE_REPLACE_FAILED` | Could not swap the executable (`data.path`, `data.locked_by`, `data.next_steps`; the message names the `.old` fallback path when rollback also failed) | `data.locked_by` lists the processes still mapping that file — each entry with `pid` / `exe` / `cmdline`, an empty array on non-Windows or when the scan cannot see them — and `data.next_steps` names the fix. Check file permissions; recover the binary from `<exe>.old` if present. |

**A stale `.old` backup no longer blocks the update.** Windows cannot delete a file that some process still maps (typically the previous binary started as `<exe>.old`), and that leftover used to fail `update` outright. The stale backup is now renamed aside to `<exe>.old.<epoch>` and the update continues; the result payload carries a `warnings[]` entry naming both paths, and the leftover is cleaned up on a later startup once the holder exits. `warnings[]` is the honest channel for that degradation — an `update` that answers `updated` with a non-empty `warnings` did update, but left a copy of the old binary behind.

**Known limits of the fallback channels (registered, not blocking).** Three
deliberate gaps remain, and the CLI does not paper over them:

- A GitHub **secondary** rate limit answers `403` with `Retry-After` and no
  `X-RateLimit-Remaining: 0` header — that stays `UPDATE_CHECK_FAILED` (with
  `data.http_status`) instead of being reported as a rate limit, so a real
  block is never mislabelled as throttling.
- `--tag <vX.Y.Z>` selects a release to install **on**; it is NOT a rollback
  channel — a tag equal to or older than the running version is reported as
  "already up to date" and nothing is downloaded.
- `--zip` verifies two sources (the file name appears in `--checksums` and its
  SHA256 matches) but does **not** inspect the archive's architecture: a zip
  built for another OS/arch passes verification and only fails later, at run
  time.

## Runtime op codes

### EDITOR_NOT_READY — always read `data.sub_code`

| sub_code | State | retryable | Recovery |
|---|---|---|---|
| `EDITOR_IMPORTING` | Asset import in flight | true | The daemon already held the write up to ~8s re-probing; retry once after a short wait. |
| `EDITOR_PLAYING` | Game is running in the editor | false | `project stop`, then retry the write. Repeating `project run` is the sole exception: after a successful live `playing` probe it reaches the already-running no-op. `error.data.game_status`, when present, describes the fresh run state. |
| `EDITOR_NO_SCENE` | No scene is being edited | — | `scene open --path res://...` first. |
| `EDITOR_GAME_NOT_RUNNING` | Game-domain op with no running game — also `game profiler-start` when no editor debugger session is attached | — | `project run` first (or attach an external game with `--remote-debug` and `Keep Debug Server Open` for the profiler). |
| `EDITOR_VIEWPORT_EMPTY` | Capture came back empty — headless or not-yet-drawn viewport | false | Headless renders nothing; relaunch windowed. Do not retry-loop. |
| `EDITOR_VIEWPORT_NOT_3D` | 3D screenshot against a 2D-rooted scene | false | Use `--source viewport_2d` or a 3D scene. |
| `EDITOR_VIEWPORT_UNAVAILABLE` / `EDITOR_UNAVAILABLE` | Viewport/editor interface not available, or viewport overlay guard failed (`editor screenshot --show-grid`/`--show-gizmos`, `editor viewport-overlays`) | per `data` (`false` for `_viewport_overlays_unavailable` refusals) | Overlay-guard refusals carry `hint` (e.g. `"Enable View Grid in the main 3D editor toolbar, then retry with show_grid=true."`): run `editor viewport-overlays` to check `global_grid_enabled`, exit Camera/Cinematic Preview, or relaunch windowed. Bare `EDITOR_UNAVAILABLE` during startup is usually transient — check `editor state`. |
| `EDITOR_TEST_RUNNING` | A synchronous test run holds the main thread | — | Wait for `test run` to finish (300s budget) or poll `test results-get`. |
| *(absent)* | Unobservable state (script compile, modal dialog, …) | — | Bare `EDITOR_NOT_READY` is the honest fallback; check `editor state` and `logs read`. |

### Other runtime codes

| Code | Meaning | Recovery |
|---|---|---|
| `PLUGIN_DISCONNECTED` | Editor session dropped mid-command (`data.retryable: true`) | Retry once; then `status` / relaunch. |
| `TRANSPORT_TIMEOUT` | No plugin reply inside the op budget | Retry once; if persistent, `editor reload-plugin`, then check `logs read --source plugin`. |
| `DEFERRED_TIMEOUT` | A long plugin-side operation exceeded its deferred budget | Same handling as TRANSPORT_TIMEOUT. |
| `INVALID_PARAMS` and family: `MISSING_REQUIRED_PARAM`, `WRONG_TYPE`, `VALUE_OUT_OF_RANGE`, `NODE_NOT_FOUND`, `RESOURCE_NOT_FOUND`, `PROPERTY_NOT_ON_CLASS` | Input problems — the first three are fixable input errors, the last three are structural lookups. `game input-key` with neither `--key` nor a non-zero `--unicode` (or `--unicode 0` alone) is a CLI-local `INVALID_PARAMS` (exit 1, never sent to daemon). On `filesystem move`/`rename`/`remove`, `INVALID_PARAMS` refusals also carry `error.data.sub_code` (`MUTATION_*`) and `outcome`/`retry_safe` (see the filesystem sub_code section below). On parameter or destination refusals these four commands do NOT share one error data shape: `scene inherit` returns `INVALID_PARAMS` with `error.data.reason` (e.g. `destination_exists`, `editor_unsaved`) and carries `disk_committed`/`path` on a post-save failure; `scene instantiate` returns `WRONG_TYPE`, `VALUE_OUT_OF_RANGE`, `RESOURCE_NOT_FOUND` or `NODE_NOT_FOUND` with a descriptive `message` (missing dependency `RESOURCE_NOT_FOUND`, dependency cycle `VALUE_OUT_OF_RANGE`) and no `data.reason` (`--scene-file` mismatch is `EDITED_SCENE_MISMATCH`, next row); `csg bake-mesh` returns `INVALID_PARAMS` when the destination already exists (no `data`) or for a nested non-root CSG child (`INVALID_PARAMS` with `error.data.root_path` naming the root to bake), and `VALUE_OUT_OF_RANGE` for a non-`.res`/`.tres` extension — never `data.reason`; `resource multimesh-set-instances` row errors carry `error.data.row` and `error.data.field` with code `INVALID_PARAMS` (unsupported row key), `MISSING_REQUIRED_PARAM` (missing `transform`), `WRONG_TYPE` or `VALUE_OUT_OF_RANGE` depending on the field, and no `data.reason`. One extra `NODE_NOT_FOUND` branch: `node set-property` with a `{"$node":"<path>"}` value (or `--node-ref`) fails this way when the node REFERENCE does not resolve — the path is relative to the TARGET node (`--path`), so `../Sprite2D` on `/Root/Player` means `/Root/Sprite2D`. An `INVALID_PARAMS` about an instance descendant means the edit would not survive saving | Fix the flags; `api get-class --class-name X` lists real properties; `node find` / `filesystem search` locate real paths; `scene get-hierarchy` shows the tree a `$node` reference resolves against. For an instance override use `node set-editable-children --path /Root/Instance --editable`, then retry; structural edits to instance-owned nodes belong in the source scene. |
| `EDITED_SCENE_MISMATCH` | `--scene-file` guard tripped: another scene is being edited | `scene open` the intended scene or drop the guard. |
| `UNKNOWN_COMMAND` | Plugin command name not registered — when the op IS in `commands --json`, the running editor's plugin is usually stale (see the plugin-version section below) | Check spelling against `commands --json` (`plugin_command` field); on a `plugin_stale` session, `plugin install --project <dir>` and restart the editor. |
| `TEST_RUN_TIMEOUT` | Test run hit its abort ceiling; partial summary in `data` | `test results-get` returns the partial results. |
| `EVAL_COMPILE_ERROR` | `editor eval` code failed to compile. On a LIVE game eval (v4.6.2+) this is an **editor-process precompile** (`EvalCompileProbe`) failure caught BEFORE sending `mcp:eval` to the game: the game never breaks or freezes and no `continue` is needed. On `--syntax-only` it is the editor-side syntax check (`syntax_only` path, game may be stopped). | Read `error.data`: `code_echo` is the exact source that failed compilation (a stripped quote shows up here immediately), `parse_errors` is an array of `{"text","path","line"}` dicts (`text` holds the parser's `Parse Error` text, capped at 5 with `truncated:true` when more were dropped; on precompile errors `ErrorTap` captures them synchronously; on `--syntax-only` in a headless editor `parse_errors` can be empty and `hint` says why), `hint` names the PowerShell-5.1 double-quote trap and `--code-file`/`--code-stdin`, `game_status` shows the game is still `active:true`/`live` on a precompile failure. Fix the snippet — prefer `--code-file` over `--code` whenever it contains `"`. (Only rare game-side `reload()` compile failures AFTER passing precompile still break the game, and those auto-resume.) |
| `EVAL_RUNTIME_ERROR` | `editor eval` code threw at runtime inside the game (passed editor precompile, failed during execution) | The plugin auto-resumes the debugger session bound to the run that received the request (plus headless `session.is_breaked()` fallback, deduplicated against double `continue`); your own breakpoints elsewhere stay parked. Next eval works right after — verify with a trivial `return` if unsure, and use `project continue` only if `game_status` still reports breaked. In the runtime error message, script locations report the generated wrapper script line (`gdscript://...gd:N` where user code starts at wrapper line `CALLER_FIRST_LINE=6`, so user line = `N - 5` — runtime backtrace lines are NOT pre-subtracted, unlike pre-compile `parse_errors[].line` which IS a user-code line). `error.data.prints` carries lines printed before the failure **when `--echo-prints` was passed** (without it `data` may be `{}`). |
| `EVAL_CODE_SOURCE_CONFLICT` / `EVAL_CODE_SOURCE_ERROR` | `editor eval` got two code sources, or one it could not read | Pass exactly one of `--code` / `--code-file` / `--code-stdin` / `--code-b64` (a `--params` object carrying `code` counts as one too); `EVAL_CODE_SOURCE_ERROR` names the unreadable file, the invalid base64, or a terminal stdin given to `--code-stdin`. |
| `EVAL_GAME_NOT_READY` | Game helper not servicing eval/game-debugger requests — cause is in `error.data.sub_code` (`GAME_NOT_READY_*`, top-level code unchanged): `GAME_NOT_READY_NO_RUN`, `GAME_NOT_READY_RUN_ENDED`, `GAME_NOT_READY_RUN_CHANGED`, `GAME_NOT_READY_SESSION_GONE`, `GAME_NOT_READY_LAUNCHING`, `GAME_NOT_READY_NOT_LIVE`, `GAME_NOT_READY_BREAK`, `GAME_NOT_READY_NO_HELPER`, `GAME_NOT_READY_LIVENESS_TIMEOUT`, `GAME_NOT_READY_LOOP_STALLED` | Branch on `sub_code`: `BREAK` means the game is parked at a debugger break (not merely backgrounded) — read `message` for the break reason and run `project continue` if it is a safe break to resume. `NO_RUN`/`RUN_ENDED` → `project run` first. `RUN_CHANGED`/`SESSION_GONE` → game restarted/closed; re-check `editor state` / `status`. `LAUNCHING` → wait for boot and retry. `NOT_LIVE`/`LIVENESS_TIMEOUT`/`LOOP_STALLED` → check focus (`project focus` when window focus was lost) or main-loop stall. Also `game profiler-start` returns this (`sub_code` `GAME_NOT_READY_BREAK`) when trying to start capture while the game is paused at a break. |
| `EVAL_HUNG` | Eval never finished (game CPU-bound or frozen loop) | Simplify/shorten the eval. |
| `EVAL_RESULT_TOO_LARGE` | Serialized eval result too big for the pipeline | Return a smaller slice. |
| `GAME_HELPER_TIMEOUT` | Live game process failed to answer a game-side request | The game main loop is blocked/frozen; `project stop` and re-run. |
| `INTERNAL_ERROR` | Unclassified plugin fault — or a `game_command` bridge failure carrying `error.data.sub_code` in the `GAME_*` failure family: `GAME_COMMAND_TIMEOUT`, `GAME_CONTROL_TIMEOUT`, `GAME_REPORTED_ERROR` (game helper reported failure / malformed `game_command` params JSON), `GAME_CONTROL_UNAVAILABLE`, `GAME_CONTROL_VERIFICATION_FAILED` | For `GAME_*` `sub_code`: inspect `data.sub_code` and `message`, check `game get-scene-tree` / `game get-ui-elements` (target exists and game is live), and retry once if transient timeout. Otherwise `logs read --source plugin --include-details` for the stack. Remember: `input-key`/`type-text` per-event validation failures do NOT use `INTERNAL_ERROR` — they return exit 0 `status:"ok"` with `data.sent:false`. |
| `PLUGIN_VERSION_MISMATCH` | `launch --no-plugin-upgrade` refused to rewrite an `addons/godot_ai` whose version differs from the bundled one (only with that flag) | `data.would_update` / `data.would_create` list the files that WOULD change, `data.git.tracked_update` counts the version-controlled ones, `data.hint` names both versions. Re-run without the flag to accept the upgrade, or `plugin install --project <dir>` explicitly. A fresh install or an in-sync tree never trips this gate. |
| `PLUGIN_VERSION_UNSUPPORTED` | `plugin install --version X` asked for a version this CLI does not embed | The CLI vendors exactly one plugin build; `data.bundled_version` names it. Drop the flag (or use the CLI release that bundles X). |
| `PLUGIN_PLAN_FAILED` | The read-only plugin preview could not read the project (`launch --dry-run`, `plugin status`) | Check `project.godot` readability and filesystem permissions. |
| `SHUTDOWN_FAILED` | `stop` could not complete daemon shutdown | Teardown continued best-effort; check remaining processes manually. |

`filesystem import-set` and `filesystem reimport` allow a 120-second client wait,
but that timeout cannot cancel a native Godot import already in progress. After
an interrupted call, inspect current settings/import status before retrying;
for `import-set`, use `import-get` to obtain a fresh `revision` and pass it as
`--expected-revision` rather than repeating a stale write.

### Filesystem `sub_code`, `outcome` and `retry_safe` (upstream #1120 / #1147 / #1344)

All filesystem `move`/`rename`/`remove` and discovery failures pass `error.data`
through the Go bridge unchanged:

- **Refusal/discovery sub_codes**: `FILESYSTEM_DISCOVERY_FAILED` carries `DISCOVERY_*`
  (`DISCOVERY_EXPIRED`, `DISCOVERY_CHANGED`, `DISCOVERY_ENTRY_LIMIT`,
  `DISCOVERY_BYTE_LIMIT`, `DISCOVERY_OWNER_TOO_LARGE`,
  `DISCOVERY_DIRECTORY_UNREADABLE`, `DISCOVERY_OWNER_UNREADABLE`,
  `DISCOVERY_BINARY_UNREADABLE`, `DISCOVERY_LINKED_ENTRY`,
  `DISCOVERY_UID_UNKNOWN`, `DISCOVERY_UID_UNRESOLVED`); `INVALID_PARAMS` on
  move/rename/remove carries `MUTATION_*` (`MUTATION_DESTINATION_EXISTS`,
  `MUTATION_SCENE_OPEN`, `MUTATION_PROJECT_SETTING_REFERENCE`,
  `MUTATION_PROTECTED_PATH`, `MUTATION_SIDECAR_PATH`, `MUTATION_LINKED_PATH`,
  `MUTATION_LINK_INSPECTION_UNAVAILABLE`, `MUTATION_INVALID_NEW_NAME`,
  `MUTATION_SELF_OR_SUBTREE`, `MUTATION_DESTINATION_PARENT_MISSING`,
  `MUTATION_PERMANENT_DIRECTORY_UNSUPPORTED`, `MUTATION_SOURCE_EXCLUDED`,
  `MUTATION_TARGET_LIMIT`, `MUTATION_STILL_REFERENCED`, `MUTATION_BUSY`,
  `MUTATION_DIRECT_CALL_REQUIRED`, `MUTATION_UID_UNKNOWN`,
  `MUTATION_UID_NOT_AUTHORITATIVE`, and `MUTATION_PATH_REWRITE_*` for
  `EXT_RESOURCE` / `RESOURCE_STRING` / `SCRIPT_LITERAL` / `SHADER_LITERAL` /
  `RELATIVE_LITERAL` / `BINARY_RESOURCE` / `OVERSIZED_BINARY` / `UNCLASSIFIED`).
  Path-rewrite refusals also list `referenced_by` entries with `via` naming the
  matched reference kind. Pre-commit refusals carry top-level `INVALID_PARAMS`
  (discovery faults `FILESYSTEM_DISCOVERY_FAILED`) with `outcome:"unchanged"`,
  while mid-execution move/remove failures carry top-level `INTERNAL_ERROR`
  (default of `_failure`) with `applied`/`unrestored` (move) or
  `removed`/`remaining`/`trashed` (remove) arrays; successful move/remove replies
  also include `data.outcome:"committed"`. `DISCOVERY_UID_UNKNOWN`/`MUTATION_UID_UNKNOWN` mean the
  editor UID cache has no entry (run `filesystem scan`, restart editor if still
  unmapped); `*_UID_UNRESOLVED`/`*_UID_NOT_AUTHORITATIVE` mean the UID maps to a
  different path (`data.mapped_path`). `DISCOVERY_CANCELLED` stays internal to a
  cancelled job and is never returned to its caller. `DISCOVERY_ENTRY_LIMIT` and
  `DISCOVERY_CHANGED` refusal messages name the fullest folder or changed file
  so you can add `.gdignore` to non-resource asset folders or retry.
- **Outcome fields (use these, NOT `retryable`, on these errors)**:
  `error.data.outcome` is `"unchanged"` (nothing changed on disk),
  `"rolled_back"` (a mid-move failure rolled back every applied rename), or
  `"partial"` (some renames/removes could not be restored — move errors also
  carry `applied` and `unrestored` arrays). `error.data.retry_safe` is `true` iff
  `outcome` is `"unchanged"` or `"rolled_back"`. When `retry_safe` is `false`,
  do NOT retry blindly: inspect disk with `filesystem changed` /
  `filesystem search` first. `MUTATION_BUSY` (`outcome:"unchanged"`,
  `retry_safe:true`) means another mutation holds `_busy` — wait for it to
  finish and retry once. After a `filesystem scan` that reloaded the plugin's
  own filesystem handler (#1344) the scan reply now survives the reload instead
  of ending in `DEFERRED_TIMEOUT`.
- **`node set-property` `data.warnings`**: on success the response may carry a
  `warnings` array of strings (node has no `owner` and won't be saved into the
  scene; property lacks `PROPERTY_USAGE_STORAGE` so it isn't serialized
  directly). Treat a non-empty `warnings` as "verify persistence with
  `scene save` + `node get-properties` or fix ownership first".

### Input commands (`game input-key` / `game type-text`): `data.sent` inside exit 0

Both commands route through `game_command` and wrap the game helper's reply in a
normal `status:"ok"` response (`{"sent": ..., ...}` in the response `data`).

- `data.sent == true`: events were injected (`type-text` also reports
  `characters_typed`, `events_sent`, `submitted` and `focus_owner`; `input-key`
  echoes `key`/`pressed` and `unicode` when a `unicode` param was passed).
- `data.sent == false` with `data.error` and exit code **0**: the game helper
  refused the payload — e.g. empty or >4096-char `type-text` text, disallowed
  control characters (anything outside `\n`/`\r`/`\t` among C0/C1/DEL, or
  surrogates), a multi-character `--unicode ab`, or a non-codepoint value.
  NEVER assert only on process exit code for input verification: assert
  `data.sent is True` AND read back the control text (`game get-node-info` or
  `editor eval`) when the text actually matters.
- Exit 1 `INVALID_PARAMS` happens CLI-side only for missing `--text` on
  `type-text` or failing the `input-key` pair rule (neither `--key` nor non-zero
  `--unicode`, or `--unicode 0` without `--key`, after merging `--params`).
  `EDITOR_NOT_READY` (`sub_code` `EDITOR_GAME_NOT_RUNNING`) means the game is not
  running; `INTERNAL_ERROR` with `sub_code` `GAME_REPORTED_ERROR` means the
  `game_command` envelope itself was malformed.
- Focus rules: `type-text` queues events regardless of focus (`focus_owner:""`
  means no Control holds GUI focus — script `_input` still sees keys but a
  `LineEdit`/`TextEdit` inserts nothing). Focus the target Control first and
  check `data.focus_owner`. After `type-text --submit` (Enter), Godot's default
  `LineEdit.keep_editing_on_text_submit=false` leaves the `LineEdit` in
  non-editing mode even while it still owns GUI focus — re-focus
  (`release_focus()` then `grab_focus()` via `editor eval`, or a fresh mouse
  click) before typing more text.

### `batch execute` forbidden subcommands (`VALUE_OUT_OF_RANGE`)

`batch execute` runs synchronously in one dispatcher tick (max 500 entries) and
rejects any `command` in `FORBIDDEN_SUBCOMMANDS` with `VALUE_OUT_OF_RANGE`
before touching state: `reload_plugin`, `batch_execute` (no nesting), `run_tests`,
`game_command` (ALL `game_command` `WrapOp` ops — `input-key`, `type-text`,
`input-action`, `input-mouse`, `input-sequence`, `debug-draw`, etc., plus
`editor record` — because their reply is out-of-band and `_request_id` is stripped
by `dispatch_direct`), `csg_bake_mesh`, `inherit_scene`,
`multimesh_set_instances`, `instantiate_scene`, `configure_client`,
`remove_client`. Deferred third-party custom tools (`custom_tool:*` whose spec
has `deferred:true`) are rejected too. Also inside a batch, a `take_screenshot`
with `source:"viewport_2d"` and a non-empty `view_target` is refused
(`VALUE_OUT_OF_RANGE`) — frame 2D targets after the batch. Call all of these as
standalone CLI commands. Synchronous `profiler_*` ops (`game profiler-start` /
`stop` / `status` / `get`) are NOT in `FORBIDDEN_SUBCOMMANDS`.

## Plugin version compatibility (`plugin_stale`)

The plugin↔daemon handshake is **major.minor compatible**, not exact-match: a 3.2.6 plugin talks to a 3.2.7 daemon (both directions). What happens per case:

- **Patch drift (accepted)**: the session connects and carries `plugin_stale: true` in `status` / `session list`, plus a per-session note `plugin vX < bundled vY — run 'godot-ai-cli plugin install --project <dir>' and restart the editor to pick up new ops`; `launch` reusing such a session adds the same warning. The running editor keeps its OLD plugin code until restarted — ops added in the newer plugin answer `UNKNOWN_COMMAND` until then.
- **Minor/major mismatch (refused)**: the daemon rejects the handshake (`incompatible plugin version …: major.minor must match`) and the plugin dock reports the server incompatible. Fix: align the project with `godot-ai-cli plugin install --project <dir>` and restart the editor, or update the CLI (`godot-ai-cli update`) so both sides share a major.minor.
- **Malformed plugin version (refused)**: same rejection path; only real released plugin builds should ever hit it.

The strict pre-3.2.8 behavior (exact equality both ways) is gone on purpose: every patch bump used to break every installed project at once.

## Port conflicts and the upstream Python godot-ai

Defaults (HTTP 8000, plugin WS 9500) collide with a running upstream godot-ai Python server. Symptoms: `FOREIGN_SERVER` at launch, or the plugin refusing to adopt the daemon. The CLI never kills foreign processes. Standard fix:

```bash
godot-ai-cli launch --project . --http-port 18000 --ws-port 19500
# launch recorded the ports in last-daemon.json — later commands, stop
# included, find this daemon without the flag:
godot-ai-cli scene get-hierarchy
godot-ai-cli stop
```

Port resolution on every daemon-facing command: explicit `--http-port` > recorded last-daemon port > default 8000 (the default is retried when the recorded port is unreachable, and the not-running error names the ports tried). `stop` removes the record when it stops that daemon. One caveat: the record is a single per-user file — when driving several daemons at once (parallel CI), keep passing `--http-port` explicitly.

Ops only take `--http-port` — the WS port is fixed at launch and carried by the daemon.

## Per-project port pinning (3.2.9+) and the legacy EditorSettings backup/restore

Since plugin/CLI 3.2.9, launch pins the daemon ports PER PROJECT: before spawning the editor it writes `<project>/.godot/godot_ai_ports.json` (`{"http_port":N,"ws_port":M}` — default ports too, for determinism), and the plugin resolves ports as **project file > EditorSettings > default**. The global EditorSettings is never touched, so several daemons on different ports coexist without cross-wiring projects, and `stop` deletes the pin again (only while it still points at the stopped daemon's port; the stop payload lists `project_ports_cleared`). `status` reports `ports_override_active: true` when any connected session's project (or the recorded launch project) carries the file — or a legacy global override is still pending.

Launches from BEFORE 3.2.9 instead overrode the user's GLOBAL Godot EditorSettings (`godot_ai/http_port`, `godot_ai/ws_port`, managed-server record). Those leftovers are still cleaned up by the current `stop`:

1. The old launch captured a backup at `<user cache dir>/godot-ai-cli/launch-backup-<httpPort>.json` (`%LOCALAPPDATA%\godot-ai-cli\` on Windows, `~/.cache/godot-ai-cli/` on Linux, `~/Library/Caches/godot-ai-cli/` on macOS). An existing backup is never overwritten — it holds the original, not the mutated state.
2. `status` shows `ports_override_active: true` while a backup for that port exists (even with no project file).
3. `stop` restores byte-identically, but only AFTER the editor process exits — the editor rewrites EditorSettings on exit and would resurrect the overrides. A still-alive editor vetoes the restore: the stop payload warns `editor still running (pid N); settings backup kept at ... — quit the editor and re-run stop`.
4. A crashed daemon is covered: `stop` with no daemon running still restores a pending backup (same editor-alive veto).
5. Manual recovery when all else fails: the backup JSON names the exact `editor_settings_path`, the keys, and their original values (or that they were absent) — edit the settings file by hand from it.

The launch warning `"legacy global EditorSettings overrides from the session on http port N are still active"` means such a pre-3.2.9 leftover exists — it no longer BLOCKS the launch (the project file wins for your editor), but other projects' editors without a port file may still read the stale global pins; `stop --http-port <N>` restores them.

## Multiple daemons at once (versions, ports)

Several godot-ai-cli daemons can coexist on different ports — e.g. an old CLI's daemon still serving a manually opened editor, and the new CLI's daemon for everything else.

- `status` shows them all: `known_daemons` lists every recorded daemon (per-port pid files + the last-daemon record), probed live — running ones with `version` / `http_port` / `ws_port` / session `projects`, dead records with `running:false`. The resolved daemon carries `current: true`.
- A launch whose requested port is held by an old daemon used to be a dead end (`stop` would quit the user's editors). Now: `--upgrade-daemon` shuts the old daemon down WITHOUT the quit_editor round — every editor process stays up, major.minor-compatible plugins reconnect to the new daemon on the same ports automatically, and the launch payload's `warnings` say how many editors were kept. Incompatible plugins must be aligned first (`plugin install` + editor restart).
- Launch also refuses to DOUBLE-OPEN a project: before spawning an editor it scans every known daemon for a session with the same project path and fails with `EDITOR_ALREADY_OPEN` (naming the editor pid, daemon port/version, and session id) when one exists. Join that daemon with `--http-port <port>` instead; `--force-spawn` is the explicit escape (scene file locks / saves can overwrite each other).
- A patch-level version drift between CLI and a running daemon is no longer a hard failure: the daemon is ADOPTED (same major.minor rule as the plugin handshake) and launch adds a stale warning — relaunch with `--upgrade-daemon` to switch the daemon to the bundled build.

## Multiple projects at once

The recommended model is ONE daemon (default ports) hosting one editor session per project — no custom ports needed:

1. `launch --project A` then `launch --project B` — each launch opens that project's editor as an additional session and pins it active. A launch only reuses an existing session when that session belongs to the SAME project; another project's session never suppresses or satisfies it.
2. Ops target the ACTIVE session. Route to another project with `session activate <id>` or an op's `--session <id>` flag; `session list` (or `status`) shows every connected session with its `project_path` and `active` flag.
3. Teardown granularity: `stop --session <id>` quits exactly one editor (daemon and other sessions keep running); plain `stop` quits EVERY connected editor, shuts the daemon down, and restores any settings overrides.
4. Editors reconnect: an editor whose daemon died keeps retrying and joins the NEXT daemon on its ports. A full `stop` prevents such orphans by quitting every session — prefer it over killing the daemon process by hand. If an orphaned editor reconnects mid-launch of the SAME project, launch may still open a second editor for it — `session list` shows both twins; `stop --session` retires the stale one.
5. Session-to-project matching compares normalized paths (case-insensitive on Windows). Exotic spellings of the same directory (junctions, symlinks, 8.3 short names) can fail to match; that failure is loud (a duplicate editor or `LAUNCH_TIMEOUT`), never silent cross-project writes.

Custom ports remain for ISOLATED daemons (e.g. defaults occupied by the upstream Python server). Since 3.2.9 each launch pins its ports in the project's own `.godot/godot_ai_ports.json`, so several custom-port daemons run side by side without interfering — the old single-shared-override constraint (one global EditorSettings, `SETTINGS_OVERRIDE_ACTIVE` when two override sets would stack) only remains for LEGACY pre-3.2.9 leftovers, which a current `stop --http-port <port>` restores. Two launches of the SAME project on different daemons are caught by the double-open guard (`EDITOR_ALREADY_OPEN`) rather than cross-wiring. A second project launched on the SAME custom ports simply joins that daemon as another session, exactly like the default-port model above. While a custom-port daemon is live, other projects' ALREADY-CONNECTED editors are unaffected.

## Headless caveats

- The headless viewport renders nothing: every `editor screenshot` source fails with `EDITOR_NOT_READY` / `EDITOR_VIEWPORT_EMPTY`, `retryable: false`. Relaunch without `--headless` for anything visual.
- Headless has no window focus events: after writing scripts via `script create`/`filesystem write-text`, run `filesystem scan` so the editor file system settles (the ops' responses say so in their diagnostics).
- Editor startup plus first import is slow headless on CI — use `--wait 90` or more.
- Game domain ops and `test run` work headless; viewport/screenshot-dependent suites typically self-skip without a real viewport (they show up as `skipped`, not failures).
- `editor eval` live syntax errors are precompiled in the editor process first (v4.6.2 `EvalCompileProbe`): on Godot 4.7.2 headless they return `EVAL_COMPILE_ERROR` in ~0.069s with `parse_errors` populated from `ErrorTap` (`{text, path, line}` dicts — verified live with `line 2: Parse Error: ...` text) and `code_echo`/`hint`/`game_status`, WITHOUT parking the game in a debugger break and WITHOUT the old ~1s post-break rescan wait. The `--syntax-only` path still uses the fork's `editor_handler` syntax check, where a headless editor may not surface a Parse Error row (`parse_errors:[]` with an explanatory `hint`) — the `reload()` error return value still proves non-compilation.

## GDScript test suites

- Suites are discovered RECURSIVELY under `res://tests/` (#1233): `test_*.gd` scripts subclassing `McpTestSuite`, skipping hidden directories (`.` prefix), directories containing `.gdignore`, and symlinked directories. `load_errors` name each failing script by its path relative to `res://tests/` (load failure, not a `McpTestSuite` subclass, or duplicate `suite_name()` — a duplicate name is refused naming BOTH paths so `--suite` stays unambiguous). `test run` has a 300s budget — set your shell timeout above that.
- Scene-dependent suites assume the project's MAIN scene is the edited scene. Run `scene open --path <main scene>` before `test run`; otherwise expect mass phantom failures. The results payload carries `edited_scene` and a `scene_warning` naming both paths when they differ — check it before trusting a red run.
- `test run` also assumes NO game is playing in the session: with a live game run the no-game-precondition suites (editor/project/manual_play_adoption) fail deterministically (a "23 phantom reds" pattern), and the `project` suite may really stop your game — it is not read-only. Check `game_status.active` / `play_state_warning` in the payload, `project stop` and re-run, or pass `--require-idle-session` to refuse up front.
- A `--suite` filter matching nothing is an explicit error naming the available suites, not `{"total":0}`.
