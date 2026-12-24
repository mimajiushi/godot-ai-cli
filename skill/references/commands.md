# godot-ai-cli op catalog

Generated from `godot-ai-cli commands --format md` (235 ops). Regenerate against a newer binary with:

```bash
godot-ai-cli commands --format md
```

## Path and param conventions

- **Node paths are scene-root-absolute**: `/Root/Child` — e.g. `--path /Level1/Player` in a scene whose root is named `Level1`. Responses emit this same `/Root/...` form (`path`, `parent_path`, …). A bare `Level1/Player` (no leading slash, root name first) does NOT resolve — it reads as "child `Level1` of the root" and fails with `NODE_NOT_FOUND`.
- **`""` (empty string) means the scene root** for parent-style params: `node create` with no `--parent-path` (or `--parent-path ""`) parents to the root. To name the root itself as a target use `/Root` (e.g. `/Level1`).
- **Resources always use `res://` project paths**: scenes, scripts, materials, themes, textures (`--path res://ui/main.tscn`).
- **`--params '<json>'` merge semantics**: the JSON object is the base of the wire params; explicit typed flags override colliding keys. Optional flags at their zero value stay off the wire unless passed via `--params`.
- **`scene create` switches the edited scene immediately** — the new scene is already open when the call returns; a following `scene open` of the same path is a no-op answering `"settle":"already_current"`.
- **`material get` reads SAVED resource files only**: `--path` must be an on-disk `.tres` / `.material` / `.res`. In-memory or node-attached materials are not readable through it — inspect those via the saved `.tscn` or `node get-properties --path /Root/Node`.
- **Mutation responses may carry a `reason` field** (e.g. `"reason":"File save cannot be undone via editor undo"` on `scene save`): it explains the accompanying `"undoable":false` — informational, not an error.

Conventions applying to every op:

- Output is one JSON object on stdout; exit 0 on success. Errors are `{"status":"error","error":{"code","message","data"}}` with exit 1. Add `--pretty` before the subcommand for indented JSON.
- Every op also accepts `--session <id>` (pin to one connected editor when several are attached) and `--params '<json>'` (base wire params; explicit flags override colliding keys).
- Optional flags left at their zero value are omitted from the wire params.
- `[write]` ops are gated on editor writability: while the editor is importing or playing they fail with `EDITOR_NOT_READY` (see references/troubleshooting.md).
- Timeouts are the daemon-side per-op budget. Long ops: `editor record` 75s, `editor screenshot` 30s, `scene inherit` 30s, `scene instantiate` 30s, `test run` 300s, `game input-sequence` 30s, `filesystem import-set` 120s, `filesystem move` 30s, `filesystem reimport` 120s, `filesystem remove` 30s, `filesystem rename` 30s, `filesystem scan` 30s, `navigation bake` 30s, `resource multimesh-set-instances` 32s, `resource physics-shape-generate` 30s, `csg bake-mesh` 32s, `batch execute` 30s.
- Daemon-level flags (`--http-port`) are accepted by every op command. Port resolution: explicit `--http-port` > port recorded by the last `launch`/`serve` (`last-daemon.json` in the user cache dir) > default 8000, with the default retried when the recorded port is unreachable. So after a custom-port launch you can omit `--http-port` entirely.
- CLI-side extras not in the wire params: `editor eval` also accepts `--code-file`, `--code-stdin`, `--code-b64`; `editor record` also accepts `--out-dir`, `--out`, `--format`, `--duration`, `--fps`, `--full-res`; `editor screenshot` also accepts `--out`, `--assert`, `--tolerance`, `--full-res`, `--region`, `--coords`, `--baseline`, `--diff-threshold`, `--diff-out`; `node set-property` also accepts `--node-ref`, `--value-file`; `script create` also accepts `--content-file`; `script patch` also accepts `--old-file`, `--new-file`; `filesystem write-text` also accepts `--content-file`; `resource create` also accepts `--properties-file`; `batch execute` also accepts `--file`. Each is documented on its op entry below and in `<domain> <op> -h`.
- Boolean flags take no space-separated value: write `--pressed` / `--pressed=false`, never `--pressed false` (the two-token form is auto-corrected when unambiguous, but any other stray positional fails with a steering error).

Non-op leaves (not in this catalog): `session list` / `session activate` (daemon-side), `custom list` / `custom invoke` (third-party editor tools), `call <plugin_command>` (escape hatch), `image palette` / `image probe` / `image grid-detect` / `image cells` / `image view` / `image find-color` (local texture palette analysis / pixel sampling / sprite-sheet grid detection with forced-grid verification (`--cell WxH` / `--cols N --rows M`) and empty-candidate reason+hints+factor_candidates / per-cell alpha occupancy + bbox / nearest-neighbor upscale for inspection / RGB-euclidean color reverse lookup with a fixed algorithm (`sqrt(dr²+dg²+db²)` on 8-bit channels, match when distance <= `--tolerance`, alpha-0 pixels skipped), mandatory `--tolerance`, optional `--region-size WxH` atlas-grid grouping and `--pixels` per-hit coordinates — no editor needed), `script run` (standalone engine `--script` probe — no editor session or daemon; resolves the Godot binary like launch, prefers the `<name>_console.exe` variant on Windows so stdout is capturable, returns exit_code + stdout/stderr + duration_ms; writes no `.godot/` import cache — a bare `--script` boot does not import resources (verified Godot 4.7.2; earlier releases claimed otherwise)), `tilemap dump` / `tilemap render` / `tilemap find-by-color` (local .tscn TileMapLayer decode / PNG composite with `origin` + `cell_px_size` + `layer_position` for the pixel→cell mapping / cell reverse lookup by atlas pixel color sharing the same `sqrt(dr²+dg²+db²) <= tolerance` rule, returning `cells[]` + parallel `world_center[]` cell centers — no editor needed), `filesystem snapshot` / `filesystem changed` (local workspace hash snapshot into `.godot/godot_ai_snapshots/<tag>.json` and a `changed[]` / `added[]` / `removed[]` diff since (`changed[]` = files whose CONTENT changed, each with `sha_before` / `sha_after`; `added[]` / `removed[]` = paths that appeared / disappeared, so every file lands in exactly one group), each file recorded in the snapshot as relative path + sha256 + size + mtime; `.godot/` and `.git/` skipped at any depth, root-level `.mono/` `bin/` `obj/` `.vs/` `.idea/` skipped too, skipped files counted as `ignored_count`; differences are decided by sha256 — no editor or daemon needed), plus `launch` (pins the daemon ports per project in `.godot/godot_ai_ports.json`, never the global EditorSettings; `--dry-run` prints the plugin write plan — files that would be written, git tracked/untracked impact, whether project.godot would be enabled — and exits WITHOUT probing Godot, starting the daemon or opening an editor; `--no-plugin-upgrade` refuses to rewrite `addons/godot_ai` when the project plugin version differs from the bundled one (`PLUGIN_VERSION_MISMATCH` + the same plan payload) instead of dirtying a version-controlled addon tree; the ready payload reports the step as a structured `plugin` object with `files_changed` / `files_created` / `git_dirty`; `--upgrade-daemon` replaces a mismatched old daemon WITHOUT quitting its editors (the replacement inherits the old daemon's actual WS port unless `--ws-port` is given), then waits (up to 75s) for the kept editors to reconnect and reuses their sessions instead of spawning duplicates; `EDITOR_ALREADY_OPEN` blocks double-opening a project another daemon already hosts — `--force-spawn` overrides at file-lock/save risk) / `stop` (quits CLI-launched editor sessions, shuts the daemon down, and removes the per-project port pins; user-opened editors are kept and reported as `kept_sessions` — `--all` quits every session, `--session <id>` quits exactly one regardless of origin) / `status` (daemon + sessions with per-session `origin`, plus `known_daemons`: every recorded daemon on this machine probed live, and `ports_override_active` covering both per-project port files and legacy global pins) / `serve` / `godot detect` / `godot use` / `plugin install` (`--dry-run` prints the plan; `--version` is a guard — this CLI embeds exactly one plugin version) / `plugin status` (read-only: installed/enabled, bundled vs project version, `compatible` by major.minor, and the pending `would_update` / `would_create` lists with git tracked/untracked counts) / `update` / `version` / `commands`.

## editor (10 ops)

### `editor eval` — Evaluate GDScript code inside the running game
`game_eval` · 15s · --code string (required), --echo-prints bool (default "false"), --syntax-only bool (default "false")
CLI-side flags (not wire params): `--code-file` string — read the GDScript source from this UTF-8 file (a leading BOM is tolerated) instead of --code; `--code-stdin` bool (default "false") — read the GDScript source from stdin instead of --code (a terminal stdin is an error, never a hang); `--code-b64` string — base64-encoded GDScript source: fallback for shells/pipelines that cannot carry quotes
Response: {"result","source"}; result is the value of the code's explicit return (null for plain statements). --echo-prints adds "prints": the print()/printerr() lines this eval produced. Errors are {"status":"error","error":{code,message,data}}; a compile failure (EVAL_COMPILE_ERROR) adds data.code_echo (the exact code the plugin compiled), data.parse_errors (the engine's Parse Error lines), data.hint and data.game_status.
Example: `editor eval --code 'print($Player.position)' --echo-prints` → `{"result":null,"source":"game","prints":["(144, 136)\n"]}` — no follow-up `logs read` needed.
Eval code constraints: the code becomes the body of a generated function. GDScript's inline suite after a colon extends to the END OF THE LINE: `for i in range(5): k += 1; return k` COMPILES but the `return` runs INSIDE the loop (result 1, not 5) — single-line --code with a loop/branch silently misbehaves instead of erroring (verified Godot 4.7.2). Keep compound bodies on their own lines: write multi-line snippets to a file and pass --code-file (or --code-stdin / --code-b64). Parse errors are caught by editor-side pre-compilation (EvalCompileProbe over the exact EvalScript wrapper) before code is sent to the game, so they return EVAL_COMPILE_ERROR immediately with data.code_echo, data.parse_errors, data.hint and data.game_status WITHOUT breaking or interrupting the running game (no project continue needed for pre-compiled syntax errors); runtime errors still use the fork break-recovery path (auto-continue, manual fallback project continue). --syntax-only checks compilation in the editor process without a running game.
Quoting: prefer `--code-file` (or `--code-stdin`) whenever the snippet contains double quotes — Windows PowerShell 5.1 strips them from native-program arguments, and the failure surfaces only as a parse error on a snippet you never wrote. base64 (`--code-b64`) is the fallback for pipelines that cannot carry a file.

### `editor monitors` — Read Godot performance monitor values
`get_performance_monitors` · 8s · --monitors json

### `editor quit` — Ask the connected editor to quit gracefully
`quit_editor` · 8s · no flags

### `editor record` — Capture a frame-aligned burst of the running game (one readback per game frame)
`game_command` · 75s · --frames int, --max-resolution int (default "640")
CLI-side flags (not wire params): `--out-dir` string — save each frame as PNG into this directory (frames omitted from stdout); `--out` string — with --format gif: write the animated GIF to this file; `--format` string (default "png") — png (per-frame files) | gif (animated); `--duration` float (default "0") — capture this many seconds (frame count = duration x --fps); `--fps` int (default "0") — frame rate used with --duration; `--full-res` bool (default "false") — remove the requested per-frame longest-edge pixel cap (sends max_resolution=0); each inline PNG may still be downscaled to fit the MCP/SSE byte budget
Response: {"captured","frames","frame_deltas_ms","width","height"}; "frames" holds base64 PNGs in order. CLI-side flags: --out-dir (save frame_0001.png… locally, frames omitted from stdout, adds "files"), --format gif --out <file.gif> (adds "saved"/"bytes"), --duration/--fps (frame count = duration×fps). --full-res sends max_resolution=0 to remove the requested per-frame longest-edge cap; each inline PNG may still be downscaled to fit the MCP/SSE byte budget.
Captures one readback per game frame — use it to verify per-frame animation content, particles, or projectiles in one call instead of N eval→screenshot round trips. Fails fast with an actionable error when the game's main loop is stalled. Examples: `editor record --frames 60 --out-dir shots/burst1` · `editor record --duration 2 --fps 30 --format gif --out run.gif`.

### `editor reload-plugin` — Reload the godot_ai plugin and wait for reconnect
`reload_plugin` · 8s · no flags

### `editor screenshot` — Capture the editor viewport (3D/2D), a cinematic Camera3D render, or the game framebuffer
`take_screenshot` · 30s · --source string (default "viewport"), --max-resolution int (default "640"), --include-image bool (default "true"), --view-target string, --coverage bool (default "false"), --elevation float, --azimuth float, --fov float, --user-prompt string, --width int, --height int, --save-to string, --overwrite bool (default "false"), --render-mode string, --orthographic-view string, --show-grid bool, --show-gizmos bool
CLI-side flags (not wire params): `--out` string — save the captured image to this file and omit image_base64 from the output; `--assert` string[] — expected pixel as '#RRGGBB@x,y' (repeatable); fails with PIXEL_ASSERT_FAILED on mismatch; `--tolerance` int (default "0") — per-channel tolerance for --assert; `--full-res` bool (default "false") — remove the requested longest-edge pixel cap (sends max_resolution=0; default 640); inline PNG may still be downscaled to fit the MCP/SSE byte budget; `--region` string — crop the capture to "x,y,w,h" in source-image pixels (crops first, then --max-resolution applies; --assert coordinates refer to the cropped image); `--coords` string (default "image") — coordinate space of --region/--assert: image (source-image pixels, default; --assert then refers to the cropped image) | canvas (absolute game canvas coordinates - multiplied by the response's canvas_scale). --coords canvas forces the whole frame (sends max_resolution=0, so --max-resolution is ignored) and keeps the crop at source resolution so image_region/scale map exactly onto the returned pixels; it echoes coord_space/canvas_region/image_region/scale; `--baseline` string — compare the final image (after --region/--max-resolution) with this baseline PNG; a size mismatch or diff_ratio > --diff-threshold fails with BASELINE_DIFF_FAILED carrying diff_ratio and sample points; `--diff-threshold` float (default "0") — maximum tolerated diff_ratio (0..1) for --baseline; 0 = any differing pixel fails; `--diff-out` string — with --baseline: write a diff-annotated PNG (differing pixels marked #FF00FF) to this file, even when the comparison fails
Response: {"format","width","height","frames_drawn","canvas_size","canvas_scale","note","image_base64"}; image_base64 is a data URI ("data:image/png;base64,..."). canvas_scale is the canvas → captured-image factor (image pixel = canvas coordinate × canvas_scale; [1,1] for editor viewport sources, the window stretch for --source game), so --region/--assert stay in image pixels unless --coords canvas converts them. The CLI-side flags --out (save to file, adds "saved"/"bytes"), --assert '#RRGGBB@x,y' (pixel check, --tolerance, adds "passed"/"samples") and --baseline (local diff against a known frame, adds "diff_ratio"; fails with BASELINE_DIFF_FAILED) consume the image locally and omit image_base64 from the output. --full-res sends max_resolution=0 to remove the requested longest-edge pixel cap; the inline PNG may still be downscaled to fit the MCP/SSE byte budget. For source=cinematic, --save-to writes the full render to a res:// PNG before preview scaling. When --render-mode is passed the data also carries "render_mode"; when --show-grid or --show-gizmos is passed (even =false) data carries "viewport_overlays" = {"show_grid","show_gizmos","global_grid_enabled"} with the effective values used for the capture (the overrides only touch camera cull_mask temporarily and are restored after the frame is drawn); when --orthographic-view is passed data carries "orthographic_view" and "orthographic_size" (plus view_target/aabb_center/aabb_size).
`--source game` without a running game fails CLI-side with `GAME_NOT_RUNNING` — start it via `project run` first. Pixel-art games need `--full-res` to eyeball frames: the 640 default shrinks a 32px sprite to ~21 screen pixels under a 2x camera. v4.6.2 viewport flags (all require `--source viewport` and `coverage=false`): `--render-mode` (`normal` | `unshaded`, wire `render_mode`) temporarily sets the 3D SubViewport `debug_draw` to `DEBUG_DRAW_DISABLED` or `DEBUG_DRAW_UNSHADED` only for the capture and restores the previous `debug_draw` immediately afterwards. `--show-grid` / `--show-gizmos` (wire `show_grid` / `show_gizmos`) are tri-state booleans: omitted flag = key not sent = keep current viewport overlay setting; explicit `--show-grid=false` (or `--show-grid false`) sends bool `false`. Passing EITHER flag (even `=false`) requires `source='viewport'` and `coverage=false`, is refused during Camera Preview or Cinematic Preview (`EDITOR_NOT_READY` with `sub_code="EDITOR_VIEWPORT_UNAVAILABLE"`), and temporarily overrides only the editor camera's `cull_mask` grid/gizmos layers via `_viewport_overlay_mask` (`RenderingServer.camera_set_cull_mask`) for the forced draw — `cull_mask` is restored right after capture and the editor's View menu check items are NEVER persisted/changed. `--show-grid=true` additionally requires the global 3D grid (`global_grid_enabled`) enabled in the main 3D toolbar (check with `editor viewport-overlays` first), else fails `EDITOR_NOT_READY` with `sub_code="EDITOR_VIEWPORT_UNAVAILABLE"` and a hint. `--orthographic-view` (wire `orthographic_view`): `top | bottom | front | back | left | right | custom`. Requires `source='viewport'`, `coverage=false`, NO `fov` in params (`--fov` must not be given at all, even via `--params`), and a non-empty `--view-target` (Node3D paths inside the edited scene). Named views (`top`..`right`) forbid `elevation` and `azimuth` keys; `orthographic_view='custom'` requires BOTH `--elevation` (finite degrees in `-90..90`) and `--azimuth` (finite degrees, wrapped modulo 360). Also refused in Camera/Cinematic preview.

### `editor selection-get` — List the currently selected editor nodes
`get_selection` · 8s · no flags

### `editor selection-set` — Select nodes in the editor by scene path
`set_selection` · 8s · **[write]** · --paths json (required)

### `editor state` — Show editor version, project, current scene, readiness, and play state
`get_editor_state` · 8s · no flags

### `editor viewport-overlays` — Read current 3D viewport overlay toggle states (grid, gizmos, global grid)
`get_viewport_overlays` · 8s · no flags
Response: {"show_grid": bool, "show_gizmos": bool, "global_grid_enabled": bool} — booleans read from the native 3D viewport/editor menu check items: show_grid (view grid lines), show_gizmos (gizmos), global_grid_enabled (main toolbar global 3D grid). On failure returns an error envelope with code EDITOR_NOT_READY and error.data.sub_code="EDITOR_VIEWPORT_UNAVAILABLE" (retryable:false).
Takes NO parameters (`get_viewport_overlays(_params)` ignores any params passed via `--params`). Reads `show_grid`, `show_gizmos` and `global_grid_enabled` by matching the native View menu check items' `Shortcut` resources (`spatial_editor/view_grid_lines`, `spatial_editor/view_gizmos`, `spatial_editor/view_grid`), so labels/translations and custom keybindings do not confuse it; if any of the 3 controls or the 3D viewport ancestor is missing it returns `EDITOR_NOT_READY` with `error.data.sub_code = "EDITOR_VIEWPORT_UNAVAILABLE"` and `retryable: false`. Use it before `editor screenshot --show-grid=true` to verify `global_grid_enabled` is true (the screenshot override only touches camera `cull_mask` temporarily and never changes these toggles). Read-only (`Write: false`), synchronous.

## scene (9 ops)

### `scene close` — Close an open scene tab without silently discarding unsaved changes
`close_scene` · 8s · **[write]** · --path string (required), --discard-changes bool (default "false")

### `scene create` — Create a new scene file with a given root node type
`create_scene` · 8s · **[write]** · --path string (required), --root-type string (default "Node3D"), --root-name string

### `scene get-hierarchy` — Paginated scene tree walk of the edited scene
`get_scene_tree` · 8s · --depth int (default "10"), --offset int (default "0"), --limit int (default "100")

### `scene get-roots` — List the scenes currently open in editor tabs
`get_open_scenes` · 8s · no flags

### `scene inherit` — Create a native inherited scene from a base PackedScene path
`inherit_scene` · 30s · **[write]** · --base-path string (required), --path string (required)
Response: {"path","base_path","undoable":false,"reason":"Creating a scene file cannot be undone via editor undo"} — deferred reply after the inherited .tscn is saved to disk, verified to inherit directly from base_path, and opened as the active editor tab. On failure AFTER the file was already written to disk, the error envelope's error.data carries "disk_committed": true and "path" (do not blindly retry without checking disk).
Creates a native inherited scene file (base `PackedScene` set as the immediate base scene) and opens it in the editor. `base_path` must be an existing `res://` `.tscn` file on disk; `path` must be a `res://` path ending in `.tscn` whose parent directory already exists (it does NOT create parent directories). The destination must be brand new: an existing file, an existing directory at that path, or an already-open tab with that path is refused with `INVALID_PARAMS` (`error.data.reason="destination_exists"`) — overwriting an existing scene is never allowed (staged temp write + no-clobber commit). Editor preconditions: not `playing` (`EDITOR_NOT_READY` with `sub_code="EDITOR_PLAYING"`, retryable:false) and not `importing` (`EDITOR_NOT_READY` with `sub_code="EDITOR_IMPORTING"`, retryable:true), no unsaved scene edits in any tab and no unsaved global undo history (`INVALID_PARAMS` with `reason="editor_unsaved"`), and at most one inherit job at a time (`EDITOR_NOT_READY` with `retryable:true`). This is a deferred command: the plugin's deferred budget is `_INHERIT_TIMEOUT_MSEC(10000)+1000 = 11s` and the CLI timeout is `ScenePlacementTimeout` (30s, upstream `timeout=30.0`). `batch execute` cannot run `inherit_scene` (it is in `FORBIDDEN_SUBCOMMANDS`) — call `scene inherit` directly as a standalone command.

### `scene instantiate` — Instantiate a saved PackedScene into a parent node (or scene placement space) with optional placement transform
`instantiate_scene` · 30s · **[write]** · --scene-path string (required), --parent-path string, --name string, --scene-file string, --space string (default "local"), --position json, --rotation-degrees json, --scale json
Response: {"name","type","path","parent_path","undoable":true,"scene_path"} — path and parent_path are scene-root-relative paths of the placed instance and its parent, type is its class, scene_path is the source .tscn path, undoable:true means the whole placement is ONE editor UndoRedo action.
Synchronously instantiates a saved `res://` `.tscn` scene (with `PackedScene.GEN_EDIT_STATE_INSTANCE` so it stays a scene instance) into the edited scene and commits it as ONE undoable editor action. `scene_path` must point to an existing `.tscn` file; dependency pre-scan rejects missing dependencies (`RESOURCE_NOT_FOUND`) and scene dependency cycles including self-instancing (`VALUE_OUT_OF_RANGE`). `parent_path` is relative to the edited scene root (empty/omitted = scene root), must resolve inside the edited scene, be writable, and have only scene-owned ancestors below the root (`owner != null`). `scene_file` is ONLY an expected-scene guard: when non-empty it must equal the active edited scene's `scene_file_path`, otherwise the call fails with `EDITED_SCENE_MISMATCH` — it does NOT place into an unopened or different scene file on disk (use `scene open` first to switch scenes). `space` is `local` (default, sent on the wire when not overridden) or `world` (`global` is rejected with `VALUE_OUT_OF_RANGE`). Transform fields (`position`, `rotation_degrees`, `scale`) MUST be JSON objects with numeric coordinates, NOT arrays: `position`/`scale` take `{"x":..,"y":..}` (exactly 2 keys) for a Node2D root or `{"x":..,"y":..,"z":..}` (exactly 3 keys) for a Node3D root; `rotation_degrees` takes `{"x":..,"y":..,"z":..}` (Vector3 degrees) for a Node3D root, or a single JSON number in degrees for a Node2D root (arrays `[x,y,z]` are always rejected with `WRONG_TYPE`). Passing transform fields requires a Node2D or Node3D scene root, non-zero 2D scale axes and a non-singular finite transform. Placement properties are set detached before attaching so they land on the instance root without creating bogus pre-attachment property overrides. Timeout is `ScenePlacementTimeout` (30s, upstream `timeout=30.0`); if a call times out, inspect `parent_path` before retrying because placement may already have committed. `batch execute` cannot run `instantiate_scene` (`FORBIDDEN_SUBCOMMANDS`: scene placement owns one editor undo action) — call `scene instantiate` standalone. Example: `--scene-path res://props/crate.tscn --position '{"x":1,"y":0,"z":2}' --rotation-degrees '{"x":0,"y":45,"z":0}'`.

### `scene open` — Open a scene in the editor
`open_scene` · 8s · **[write]** · --path string (required), --force-reload bool (default "false")
The response data may carry a `warning` string: the scene file on disk is NEWER than what the editor had loaded (external edit, another tool wrote it), so the open picked up on-disk content that may differ from the editor's previous in-memory state. Informational, not an error — save via `scene save` or re-open with `--force-reload` to settle the state explicitly.

### `scene save` — Save the currently edited scene
`save_scene` · 8s · **[write]** · no flags
Response: {"path","undoable","reason","written_paths":[...],"resaved_resources":[...]} — written_paths lists the files THIS call wrote explicitly (for scene save that is always exactly [path]), resaved_resources lists the resource files the editor re-serialized (or newly created) as a side effect while saving — their on-disk size/mtime changed even though the call never named them. "write_track_truncated":true is appended when the scan hit its file cap, which makes resaved_resources a partial result (written_paths stays exact).
Saving a scene is not a single-file write: the editor re-serializes the scene AND any resource it has loaded, which is how hand-written comments in an unrelated .tres can vanish and values equal to a script default get dropped without anyone asking for it. `resaved_resources` turns that side effect into a checkable fact: the scan snapshots every resource-ish file under the project (`.tscn`/`.scn`/`.tres`/`.res`/`.material`/`.theme`, hidden directories skipped) right before and right after the save and reports the ones that changed. Four limits worth knowing: the diff only walks the AFTER snapshot, so a resource DELETED during the save window is not reported; a resource NEWLY CREATED in that window does appear in `resaved_resources` (it was not there before the save); and detection is size+mtime based (Godot's FileAccess.get_modified_time is second-granular), so a file rewritten twice inside the same second to the same size is not detected. The test is a `(mtime,size)` SUPERSET in the other direction too: a file whose size or mtime moved while its bytes stayed identical is still listed, so a `resaved_resources` entry proves a file was TOUCHED, not that its content changed; compare hashes (`filesystem snapshot` / `filesystem changed`) when that distinction matters.

### `scene save-as` — Save the current scene to a new path
`save_scene_as` · 8s · **[write]** · --path string (required)

## node (15 ops)

### `node add-to-group` — Add a node to a group
`add_to_group` · 8s · **[write]** · --path string (required), --group string (required), --scene-file string

### `node create` — Create a node in the edited scene
`create_node` · 8s · **[write]** · --type string, --name string, --parent-path string, --scene-path string, --scene-file string

### `node delete` — Delete a node from the edited scene
`delete_node` · 8s · **[write]** · --path string (required), --scene-file string

### `node duplicate` — Duplicate a node (and its subtree)
`duplicate_node` · 8s · **[write]** · --path string (required), --name string, --scene-file string

### `node find` — Find nodes by name, type, and/or group
`find_nodes` · 8s · --name string, --type string, --group string, --offset int (default "0"), --limit int (default "100")

### `node get-children` — List a node's direct children (name, type, path)
`get_children` · 8s · --path string (required)

### `node get-groups` — List a node's group memberships
`get_groups` · 8s · --path string (required)

### `node get-properties` — Full property snapshot of a node
`get_node_properties` · 8s · --path string (required), --fields json

### `node move` — Move a node to a different index among its siblings
`move_node` · 8s · **[write]** · --path string (required), --index int (required), --scene-file string

### `node remove-from-group` — Remove a node from a group
`remove_from_group` · 8s · **[write]** · --path string (required), --group string (required), --scene-file string

### `node rename` — Rename a node
`rename_node` · 8s · **[write]** · --path string (required), --new-name string (required), --scene-file string

### `node reparent` — Move a node under a new parent
`reparent_node` · 8s · **[write]** · --path string (required), --new-parent string (required), --scene-file string

### `node reset-property` — Restore one property to its serialization default and drop the scene override
`reset_property` · 8s · **[write]** · --path string (required), --property string (required), --scene-file string
Response: {"path","property","value","old_value","is_default","removed_override","default_source","pinned","undoable"} — value is the restored (default) value, is_default says it now equals the default the packer compares against, removed_override says a stored override existed before the call, default_source names where that default came from ("inheritance_stack"/"instance_stack"/"script"/"class"), and pinned is true when the property is inspector-pinned (a pinned property is written to the .tscn even at its default, so the override line survives).
Companion of `node set-property` for undoing an override instead of changing one: it writes the value Godot's scene packer treats as the default, so the next `scene save` drops the property's line from the .tscn and the node falls back to the script/class default (`@export var level_duration := 60` → an override written as `level_duration = 8` disappears instead of becoming `level_duration = 60`). The default is resolved with the SAME rule the packer uses (PropertyUtils::get_property_default_value): the value stored by the scene's inheritance stack (an edited scene A that extends B takes B's stored value), then by the instancing stack (a node inside an instanced sub-scene takes that sub-scene's stored value — neither is the script's number), else the topmost script's property default (Script.get_property_default_value), else the native class default; the response's `default_source` says which one was used (`inheritance_stack`/`instance_stack`/`script`/`class`). Hard-verifiable: `node reset-property --path . --property level_duration` then `scene save` then grep the .tscn for `level_duration` → no match, and the response reports `is_default:true`,`removed_override:true`. Three caveats, all visible in real behavior: a property the inspector pinned (`_edit_pinned_properties_`) is stored even at its default (reported as `pinned:true`); a property whose usage lacks PROPERTY_USAGE_STORAGE (e.g. `owner`) has no serialized override to drop and is refused with INVALID_PARAMS instead of corrupting the scene; and an Array/Dictionary whose value equals the default but holds a local-to-scene sub-resource is still written by the packer (`SceneState::pack` saves those on purpose), so for that shape the override line legitimately survives a reset.

### `node set-editable-children` — Enable or disable Editable Children on an instanced scene root
`set_editable_children` · 8s · **[write]** · --path string (required), --editable bool (required), --scene-file string

### `node set-property` — Set one property on a node
`set_property` · 8s · **[write]** · --path string (required), --property string (required), --value json (required), --scene-file string
CLI-side flags (not wire params): `--node-ref` string — Shorthand for a Node reference value: `--node-ref ../Sprite2D` sends value as {"$node":"../Sprite2D"} (an explicit --value wins when both are given); `--value-file` string — Read --value from this UTF-8 file as raw JSON (any JSON type; a leading BOM is tolerated) instead of the command line; an explicit --value wins. The PowerShell 5.1-safe channel for JSON values carrying ASCII double quotes
Node-typed properties (e.g. `RemoteTransform2D.remote_path`-style NodePath exports, or `@export var target: Node2D` object slots) take a node REFERENCE, not plain JSON: `--value '{"$node":"../Sprite2D"}'` (or the `--node-ref ../Sprite2D` shorthand). The path resolves RELATIVE TO THE TARGET NODE (`--path`), so `../Sprite2D` on `/Root/Player` points at `/Root/Sprite2D`; scene-root-absolute forms like `/Root/Sprite2D` work too. After `scene save` the reference serializes exactly like a hand-dragged inspector assignment: NodePath-typed properties become a `NodePath("../Sprite2D")` plus a `node_paths` entry in the .tscn, object-typed ones a NodePath the loader resolves. A reference that does not resolve fails with `NODE_NOT_FOUND`; a non-string or malformed `$node` payload fails with `INVALID_PARAMS`. Example: `node set-property --path /Root/Player --property target --node-ref ../Sprite2D`.

## script (6 ops)

### `script attach` — Attach a script to a node
`attach_script` · 8s · **[write]** · --path string (required), --script-path string (required)

### `script create` — Create a GDScript file (response includes per-write diagnostics)
`create_script` · 8s · **[write]** · --path string (required), --content string
CLI-side flags (not wire params): `--content-file` string — Read the script source VERBATIM from this UTF-8 file (a leading BOM is stripped); --content must not be combined with it. The PowerShell 5.1-safe channel for multi-line, non-ASCII sources
Windows PowerShell 5.1 strips the ASCII double quotes out of an argument and re-encodes the rest through the console code page, so a multi-line source with Chinese comments or Chinese string constants cannot travel through `--content` intact. Write the source to a UTF-8 file first — `[IO.File]::WriteAllText("$env:TEMP\hud.gd", $src, (New-Object System.Text.UTF8Encoding($false)))`, or `Set-Content -Encoding utf8`, whose BOM this channel strips for you — then pass `--content-file <path>`: `godot-ai-cli script create --path res://scene/ui/hud.gd --content-file %TEMP%\hud.gd`. Precedence: an explicit `--content` plus `--content-file` is rejected with INVALID_PARAMS (exactly one content source), while `--content-file` outranks a `content` key inside `--params`/`--params-file` — the same "explicit flag beats the base payload" rule the other file channels follow. Only a leading BOM is removed: newlines, tabs and quotes arrive verbatim. The successful response carries `source_bytes` and `source_sha256` (hex digest of the exact UTF-8 content the CLI sent), so the caller can prove the bytes on disk are the bytes it prepared.

### `script detach` — Detach the script from a node
`detach_script` · 8s · **[write]** · --path string (required)

### `script find-symbols` — List the symbols (functions, vars, signals) of a script
`find_symbols` · 8s · --path string (required)

### `script patch` — Anchor-edit a GDScript file (old_text → new_text)
`patch_script` · 8s · **[write]** · --path string (required), --old-text string (required), --new-text string (required), --replace-all bool (default "false")
CLI-side flags (not wire params): `--old-file` string — Read old_text VERBATIM from this UTF-8 file (a leading BOM is stripped, nothing is JSON-parsed); an explicit --old-text wins. The PowerShell 5.1-safe channel for anchors containing ASCII double quotes; `--new-file` string — Read new_text VERBATIM from this UTF-8 file (a leading BOM is stripped, nothing is JSON-parsed); an explicit --new-text wins. Quotes and newlines survive untouched
Windows PowerShell 5.1 strips the ASCII double quotes out of an argument before the native process sees it, so an anchor or replacement containing `"` cannot travel through `--old-text`/`--new-text` (nor through an inline `--params` JSON payload). Use the file channels: `--old-file <path>` / `--new-file <path>` read both sides verbatim (no JSON parsing, quotes and newlines preserved), and `--params-file <json>` carries a whole written-by-a-tool payload. An explicit `--old-text`/`--new-text` still wins when a flag and a file are both given. The response's `diagnostics` describe the file as it now sits on disk; `reload_reason:"reload_pending"` together with `reload_pending:true` means the reported reload noise is unconfirmed and the editor's in-memory copy was not refreshed yet, while a genuine parse failure keeps `reload_reason:"parse_error"` at error level.

### `script read` — Read a GDScript source file
`read_script` · 8s · --path string (required)

## project (7 ops)

### `project continue` — Resume a game paused at a debugger break (e.g. after a failed eval)
`project_continue` · 8s · no flags
Response: {"continued","was_breaked"}
A failed eval that parked the game at a debugger break already auto-resumes; use this for breaks the game hit on its own.

### `project focus` — Bring the running game window to the foreground
`project_focus` · 8s · no flags
Response: {"focused"}
Uses DisplayServer.window_move_to_foreground — the recovery when eval reports the game's main loop not advancing because the game window lost focus. May not take effect while the game is parked at a debugger break; run `project continue` first in that case.

### `project run` — Play the project and wait briefly for game liveness
`run_project` · 8s · **[write]** · --mode string (default "main"), --scene string, --autosave bool (default "true")
Response: {"mode","scene","autosave","was_already_running","written_paths":[...],"resaved_resources":[...]} — when autosave is on the play call saves the editor's open scenes first; written_paths names those scenes and resaved_resources names the resource files (.tscn/.scn/.tres/.res/.material/.theme) the editor re-serialized as a side effect of that autosave. "write_track_truncated":true is appended when the scan hit its file cap, so both lists are partial.
`--autosave` (default true) makes the editor persist in-memory edits before the game starts; that save can rewrite resource files nobody asked about (hand-written comments in a .tres disappear, values equal to a script default get dropped). `resaved_resources` is the checkable list of exactly that: the resource-ish files whose size/mtime changed during the autosave window, minus the open scenes reported in written_paths. Two limits worth knowing (the same detection `scene save` documents): the diff only walks the AFTER snapshot, so a file DELETED during the autosave window is not reported; and a resource NEWLY CREATED in that window does appear in `resaved_resources` (it was not there before the save). Detection is size+mtime based (second-granular mtimes), so same-second same-size rewrites are not detected. The test is a `(mtime,size)` SUPERSET in the other direction too: a file whose size or mtime moved while its bytes stayed identical is still listed, so a `resaved_resources` entry proves a file was TOUCHED, not that its content changed; compare hashes (`filesystem snapshot` / `filesystem changed`) when that distinction matters. `--autosave=false` reports both lists empty.

### `project set-main-scene` — Set the project main scene (application/run/main_scene)
`set_main_scene` · 8s · **[write]** · --path string (required)

### `project settings-get` — Read one project setting by key
`get_project_setting` · 8s · --key string (required)

### `project settings-set` — Write one project setting
`set_project_setting` · 8s · **[write]** · --key string (required), --value json (required)

### `project stop` — Stop the running game
`stop_project` · 8s · no flags

## test (2 ops)

### `test results-get` — Read the most recent test run's results
`get_test_results` · 8s · --verbose bool (default "false")

### `test run` — Run GDScript test suites in the editor
`run_tests` · 300s · --suite string, --test-name string, --exclude-test-name string, --verbose bool (default "false"), --require-idle-session bool (default "false")
Response: Fields: passed / failed / skipped / total / assertions (Σ per-test assertion_count, no --verbose needed) / duration_ms / suite_count / suites_run / edited_scene / game_status (always present: active + status + readiness; a live game makes the no-game-precondition suites fail deterministically). Optional: scene_warning / play_state_warning (failed>0 with a live game) / failures (failed>0) / load_errors / results (only --verbose). Empty-value fields are omitted — absent means none.

## animation (34 ops)

### `animation add-audio-track` — Add an audio track for an AudioStreamPlayer node with stream keyframes to an animation
`animation_add_audio_track` · 8s · **[write]** · --player-path string (required), --animation-name string (required), --target-node-path string (required), --keyframes json (required)
Response: {"player_path","animation_name","target_node_path","keyframe_count","undoable":true} — target_node_path in the response is the computed track path (relative to AnimationPlayer.root_node).
Adds a `TYPE_AUDIO` track to an existing animation on an `AnimationPlayer` (undoable via editor undo). `target_node_path` is a non-empty RELATIVE node path resolved against `AnimationPlayer.root_node` (NOT the scene root unless `root_node` is the scene root): it must NOT be an absolute path (`/...`) and must NOT contain `:`, and `root_node.get_node(target_node_path)` must land on an `AudioStreamPlayer`, `AudioStreamPlayer2D` or `AudioStreamPlayer3D` inside the edited scene. `AnimationPlayer.root_node` itself must resolve inside the edited scene. `keyframes` must be a non-empty JSON array of objects with: `time` (required finite number ≥ 0), `stream_path` (required `res://` path to an existing imported `AudioStream` file in EditorFileSystem — no subresource `::` path; class must inherit `AudioStream`), `start_offset` (optional finite number ≥ 0 seconds, default 0.0) and `end_offset` (optional finite number ≥ 0 seconds, default 0.0). Keys are sorted by `time`; colliding times at float32 storage precision are refused (`INVALID_PARAMS`), and all `time`/`start_offset`/`end_offset` values must fit float32 precision. Fails with `INVALID_PARAMS` if the animation already has an audio track for that target node.

### `animation add-bezier-track` — Add a Bezier curve track targeting a float property or component to an animation
`animation_add_bezier_track` · 8s · **[write]** · --player-path string (required), --animation-name string (required), --track-path string (required), --keyframes json (required)
Response: {"player_path","animation_name","track_path","track_type":"bezier","keyframe_count","undoable":true}
Adds a `TYPE_BEZIER` track to an existing animation on an `AnimationPlayer` (undoable via editor undo). `track_path` is relative to `AnimationPlayer.root_node` (must NOT start with `/`), formatted `Node:property` (optionally `:component` or resource subpaths, e.g. `Door:rotation_degrees:y` or `Node3D:position:x`), and must resolve to a writable **float** property or component on a node inside the edited scene — `Node:position` alone resolves to a Vector3 and is rejected (`WRONG_TYPE`), use `:x`/`:y`/`:z` components for vectors or float properties such as `Node:rotation` on 2D. `keyframes` must be a non-empty JSON array of objects; each object allows ONLY these keys (any other key → `VALUE_OUT_OF_RANGE`): `time` (required finite number ≥ 0), `value` (required finite number), `in_handle` (optional `[seconds, value_offset]` two-number array with `seconds <= 0`, default `[0,0]`), `out_handle` (optional `[seconds, value_offset]` two-number array with `seconds >= 0`, default `[0,0]`). Handles are relative offsets to the key point and must fit real_t precision; keys are sorted by `time` before insertion and times colliding at stored precision are refused. If a Bezier track already targets that path/target, fails `INVALID_PARAMS`.

### `animation add-method-track` — Add a method-call track to an animation
`animation_add_method_track` · 8s · **[write]** · --player-path string (required), --animation-name string (required), --target-node-path string (required), --keyframes json (required)

### `animation add-property-track` — Add a property track with keyframes to an animation
`animation_add_property_track` · 8s · **[write]** · --player-path string (required), --animation-name string (required), --track-path string (required), --keyframes json (required), --interpolation string (default "linear")

### `animation create` — Create an Animation clip (auto-creates player + library if missing)
`animation_create` · 8s · **[write]** · --player-path string (required), --name string (required), --length float (required), --loop-mode string (default "none"), --overwrite bool (default "false")

### `animation create-simple` — Create an animation from a compact tween list
`animation_create_simple` · 8s · **[write]** · --player-path string (required), --name string (required), --tweens json (required), --length float, --loop-mode string (default "none"), --overwrite bool (default "false")

### `animation delete` — Delete an animation
`animation_delete` · 8s · **[write]** · --player-path string (required), --animation-name string (required)

### `animation get` — Read one animation's tracks and settings
`animation_get` · 8s · --player-path string (required), --animation-name string (required)

### `animation library-add` — Attach a saved AnimationLibrary to an AnimationMixer
`animation_library_add` · 8s · **[write]** · --player-path string (required), --resource-path string (required), --library-name string

### `animation library-list` — List an AnimationMixer's libraries, resource paths, and clips
`animation_library_list` · 8s · --player-path string (required)

### `animation library-remove` — Detach an AnimationLibrary from an AnimationMixer
`animation_library_remove` · 8s · **[write]** · --player-path string (required), --library-name string

### `animation list` — List an AnimationPlayer's animations
`animation_list` · 8s · --player-path string (required)

### `animation play` — Play an animation in the editor
`animation_play` · 8s · --player-path string (required), --animation-name string

### `animation player-create` — Create an AnimationPlayer node
`animation_player_create` · 8s · **[write]** · --parent-path string (required), --name string (default "AnimationPlayer")

### `animation preset-fade` — Create a fade in/out animation preset
`animation_preset_fade` · 8s · **[write]** · --player-path string (required), --target-path string (required), --mode string (default "in"), --duration float (default "0.5"), --animation-name string, --overwrite bool (default "false")

### `animation preset-pulse` — Create a scale-pulse animation preset
`animation_preset_pulse` · 8s · **[write]** · --player-path string (required), --target-path string (required), --from-scale float (default "1.0"), --to-scale float (default "1.1"), --duration float (default "0.4"), --animation-name string, --overwrite bool (default "false")

### `animation preset-shake` — Create a shake animation preset
`animation_preset_shake` · 8s · **[write]** · --player-path string (required), --target-path string (required), --intensity float, --duration float (default "0.3"), --frequency float (default "30.0"), --seed int (default "0"), --animation-name string, --overwrite bool (default "false")

### `animation preset-slide` — Create a slide in/out animation preset
`animation_preset_slide` · 8s · **[write]** · --player-path string (required), --target-path string (required), --direction string (default "left"), --mode string (default "in"), --distance float, --duration float (default "0.4"), --animation-name string, --overwrite bool (default "false")

### `animation set-autoplay` — Set an AnimationPlayer's autoplay animation
`animation_set_autoplay` · 8s · **[write]** · --player-path string (required), --animation-name string

### `animation stop` — Stop an AnimationPlayer
`animation_stop` · 8s · --player-path string (required)

### `animation tree-connect` — Connect a blend-tree input port
`animation_tree_connect` · 8s · **[write]** · --tree-path string (required), --input-node string (required), --input-index int (required), --output-node string (required), --graph-path string

### `animation tree-create` — Create an inactive AnimationTree linked to an AnimationPlayer
`animation_tree_create` · 8s · **[write]** · --parent-path string (required), --player-path string (required), --name string (default "AnimationTree"), --root-type string (default "state_machine")

### `animation tree-disconnect` — Disconnect a blend-tree input port
`animation_tree_disconnect` · 8s · **[write]** · --tree-path string (required), --input-node string (required), --input-index int (required), --graph-path string

### `animation tree-get` — Read an AnimationTree graph, its resources, and parameters
`animation_tree_get` · 8s · --tree-path string (required), --graph-path string

### `animation tree-node-add` — Add a native node to an AnimationTree graph
`animation_tree_node_add` · 8s · **[write]** · --tree-path string (required), --name string (required), --node-type string (default "AnimationNodeAnimation"), --properties json, --position json, --graph-path string

### `animation tree-node-remove` — Remove an AnimationTree graph node and its edges
`animation_tree_node_remove` · 8s · **[write]** · --tree-path string (required), --name string (required), --graph-path string

### `animation tree-node-set` — Set editable properties on the selected AnimationTree graph node
`animation_tree_node_set` · 8s · **[write]** · --tree-path string (required), --properties json (required), --graph-path string

### `animation tree-point-add` — Add a named point to a 1D or 2D blend space
`animation_tree_point_add` · 8s · **[write]** · --tree-path string (required), --name string (required), --position json (required), --node-type string (default "AnimationNodeAnimation"), --properties json, --at-index int (default "-1"), --graph-path string

### `animation tree-point-remove` — Remove a blend-space point
`animation_tree_point_remove` · 8s · **[write]** · --tree-path string (required), --name string (required), --graph-path string

### `animation tree-point-set` — Move a blend-space point
`animation_tree_point_set` · 8s · **[write]** · --tree-path string (required), --name string (required), --position json (required), --graph-path string

### `animation tree-transition-add` — Add a state-machine transition
`animation_tree_transition_add` · 8s · **[write]** · --tree-path string (required), --from-state string (required), --to-state string (required), --graph-path string, --properties json

### `animation tree-transition-remove` — Remove a state-machine transition
`animation_tree_transition_remove` · 8s · **[write]** · --tree-path string (required), --from-state string (required), --to-state string (required), --graph-path string

### `animation tree-transition-set` — Set properties on a state-machine transition
`animation_tree_transition_set` · 8s · **[write]** · --tree-path string (required), --from-state string (required), --to-state string (required), --graph-path string, --properties json

### `animation validate` — Validate an animation's tracks against the scene
`animation_validate` · 8s · --player-path string (required), --animation-name string (required)

## material (9 ops)

### `material apply-preset` — Apply a named material preset
`material_apply_preset` · 8s · **[write]** · --preset string (required), --path string, --node-path string, --overrides json

### `material apply-to-node` — Create and apply a material to a node in one step
`material_apply_to_node` · 8s · **[write]** · --node-path string (required), --type string (default "standard"), --shader-path string, --props json, --slot string (default "override"), --save-to string, --overwrite bool (default "false")

### `material assign` — Assign a material resource to a node's material slot
`material_assign` · 8s · **[write]** · --node-path string (required), --resource-path string, --from-node-path string, --slot string (default "override"), --create-if-missing bool (default "false"), --type string (default "standard")
Response: {"node_path","property","slot","resource_path","from_node_path","shared","material_class","material_created","undoable"}

### `material create` — Create a material resource file
`material_create` · 8s · **[write]** · --path string (required), --type string (default "standard"), --shader-path string, --overwrite bool (default "false")

### `material get` — Read a material's properties (disk file or a node's inline material)
`material_get` · 8s · --path string, --node-path string, --slot string (default "override")
Response: {"class","type","properties","shader_parameters","shader_parameter_values","resource_local_to_scene","shader_path"}

### `material inspect-surfaces` — Inspect surface materials, overrides, and active material source of a MeshInstance3D
`material_inspect_surfaces` · 8s · --node-path string (required), --scene-file string
Response: {"node_path","mesh","material_override","material_overlay","surface_count","surfaces"} — each resource entry (mesh, material_override, material_overlay, and per-surface mesh_material/surface_override/active_material) is null when absent or {"class","resource_name","resource_path","instance_id"}. Each surfaces[i] is {"index","name": string|null (ArrayMesh surface name, null for non-ArrayMesh/empty), "slot":"surface_N", "mesh_material", "surface_override", "active_material", "active_source"} where active_source is "material_override" | "surface_override" | "mesh" | "none" following slot precedence.
`node_path` must resolve to a `MeshInstance3D` inside the edited scene (nodes outside the scene root are refused `NODE_NOT_FOUND`; non-MeshInstance3D fails `WRONG_TYPE`). Its `mesh` may be null (`surface_count` is then 0, `mesh` is null, `surfaces` empty); surface names are only read from `ArrayMesh`. `scene_file` is an optional expected-scene guard (must match the edited scene's `scene_file_path` or fails `EDITED_SCENE_MISMATCH`). Pure read — no write gate.

### `material list` — List material resources under res://
`material_list` · 8s · --root string (default "res://"), --type string

### `material set-param` — Set a standard material property
`material_set_param` · 8s · **[write]** · --path string (required), --param string (required), --value json (required)

### `material set-shader-param` — Set a shader uniform on a ShaderMaterial (disk file or a node's inline material)
`material_set_shader_param` · 8s · **[write]** · --path string, --node-path string, --slot string (default "override"), --param string (required), --value json (required)
Response: {"path","node_path","property","slot","param","value","previous_value","undoable"}

## audio (17 ops)

### `audio bus-add` — Add a uniquely named audio bus
`audio_bus_add` · 8s · **[write]** · --name string (required), --at-position int (default "-1"), --send string (default "Master")

### `audio bus-effect-add` — Insert a concrete native AudioEffect into a bus
`audio_bus_effect_add` · 8s · **[write]** · --bus string (required), --effect-class string (required), --properties json, --at-position int (default "-1"), --enabled bool (default "true")

### `audio bus-effect-remove` — Remove an effect from an audio bus
`audio_bus_effect_remove` · 8s · **[write]** · --bus string (required), --index int (required)

### `audio bus-effect-set` — Edit a native audio effect or its enabled state
`audio_bus_effect_set` · 8s · **[write]** · --bus string (required), --index int (required), --properties json, --enabled bool

### `audio bus-layout-save` — Export a snapshot of the current audio bus layout
`audio_bus_layout_save` · 8s · **[write]** · --path string (default "res://default_bus_layout.tres"), --overwrite bool (default "false")

### `audio bus-list` — List audio buses, routing, and effect state
`audio_bus_list` · 8s · no flags

### `audio bus-remove` — Remove an unreferenced non-Master audio bus
`audio_bus_remove` · 8s · **[write]** · --name string (required)

### `audio bus-set` — Set audio bus volume, routing, mute, solo, or effect bypass
`audio_bus_set` · 8s · **[write]** · --name string (required), --volume-db float, --send string, --mute bool, --solo bool, --bypass-effects bool

### `audio interactive-create` — Create a new AudioStreamInteractive .tres resource from named audio clips
`audio_interactive_create` · 8s · **[write]** · --path string (required), --clips json (required), --initial-clip string
Response: {"resource_path","path","type":"AudioStreamInteractive","initial_clip","clips":[{"name","stream_path"}],"overwritten":false,"undoable":false,"reason","cleanup":{"rm":[path]}} — saved via the shared resource saver (UID embedded, EditorFileSystem updated); resource_path and path both name the .tres file; initial_clip echoes the resolved initial clip name; clips lists saved clip names and stream paths in order.
Creates a fresh `AudioStreamInteractive` `.tres` and saves it with `overwrite=false` (never overwrites). `path` must end in lowercase `.tres` beneath `res://` (no `::` subresource syntax), its parent directory must ALREADY exist (it is not created for you), and neither `path`, a directory at `path`, nor `path + ".import"` may already exist (any of them → `VALUE_OUT_OF_RANGE` "choose a fresh destination"). `clips` is an ordered JSON array of 1..63 clip objects (`MAX_CLIPS=63`). Each entry allows ONLY the keys `name` and `stream_path` — `_fields_error` rejects every other key with `VALUE_OUT_OF_RANGE`. Each `name` must be non-empty, unique across `clips`, have no leading/trailing whitespace, and contain no commas or control characters (codepoints < 32 or == 127). Each `stream_path` must be an external `res://` file (no `::`) that is already an imported `AudioStream` on disk and in ResourceLoader. `initial_clip` is optional (Default `""` so it is omitted from the wire when `--initial-clip` is not passed): when omitted, the plugin uses the first clip (`clips[0].name`); when supplied it must exactly match one of the clip names (note that explicitly passing `--initial-clip ""` sends an empty string which fails validation, so omit the flag rather than passing an empty value).

### `audio interactive-get` — Inspect an AudioStreamInteractive resource on disk
`audio_interactive_get` · 8s · --path string (required)
Response: {"path","type":"AudioStreamInteractive","initial_clip","clips":[{"name","stream_path"}]} — clips are in slot order 0..clip_count-1; stream_path is null if a slot has no stream.
Loads `path` fresh (`CACHE_MODE_IGNORE_DEEP`) and inspects it as an `AudioStreamInteractive`. `path` must be an existing readable `res://` AudioStream file without `::` (`RESOURCE_NOT_FOUND` if missing, `WRONG_TYPE` if it is not an `AudioStreamInteractive`). Read-only, synchronous.

### `audio interactive-switch` — Switch a playing AudioStreamInteractive preview playback to another clip
`audio_interactive_switch` · 8s · --player-path string (required), --clip string (required)
Response: {"player_path","previous_clip": string|null,"requested_clip","undoable":false,"reason":"Runtime preview switch; Godot schedules the transition"} — previous_clip is the clip name before queuing the switch (null when none).
Queues `switch_to_clip(target)` on the player's LIVE `AudioStreamPlaybackInteractive` — per upstream: "Queues on the player's live playback without changing the resource, playback position, or serialized parameters on the player." Upstream deliberately does NOT call `require_writable_async` (`Write: false`) and the change is runtime preview-only (never serialized into the scene or resource). Preconditions (any failure returns `VALUE_OUT_OF_RANGE` or `WRONG_TYPE`): the node at `player_path` must carry an `AudioStreamInteractive` (`WRONG_TYPE` otherwise); `clip` must uniquely match an existing clip name whose stream is non-null (no match, null stream, or duplicate names → `VALUE_OUT_OF_RANGE`); and the player must already be previewing it (`player.playing == true`, `player.stream_paused == false`, `player.has_stream_playback() == true`, and its playback cast to `AudioStreamPlaybackInteractive` succeeds) — if stopped or paused, start or resume editor preview audio first or `VALUE_OUT_OF_RANGE` is returned.

### `audio list` — List audio streams under res://
`audio_list` · 8s · --root string (default "res://"), --include-duration bool (default "true")

### `audio play` — Start playback on an audio player
`audio_play` · 8s · --player-path string (required), --from-position float (default "0.0")

### `audio player-create` — Create an AudioStreamPlayer node
`audio_player_create` · 8s · **[write]** · --parent-path string (required), --name string (default "AudioStreamPlayer"), --type string (default "1d")

### `audio player-set-playback` — Configure playback settings (volume, pitch, autoplay, bus)
`audio_player_set_playback` · 8s · **[write]** · --player-path string (required), --volume-db float, --pitch-scale float, --autoplay bool, --bus string

### `audio player-set-stream` — Assign an audio stream to a player
`audio_player_set_stream` · 8s · **[write]** · --player-path string (required), --stream-path string (required)

### `audio stop` — Stop playback on an audio player
`audio_stop` · 8s · --player-path string (required)

## particle (7 ops)

### `particle apply-preset` — Create particles from a named preset (fire, smoke, rain, ...)
`particle_apply_preset` · 8s · **[write]** · --parent-path string (required), --name string (required), --preset string (required), --type string (default "gpu_3d"), --overrides json

### `particle create` — Create a particles node
`particle_create` · 8s · **[write]** · --parent-path string (required), --name string (default "Particles"), --type string (default "gpu_3d")

### `particle get` — Read a particles node's configuration
`particle_get` · 8s · --node-path string (required)

### `particle restart` — Restart particle emission
`particle_restart` · 8s · --node-path string (required)

### `particle set-draw-pass` — Configure a draw pass (mesh, texture, material)
`particle_set_draw_pass` · 8s · **[write]** · --node-path string (required), --pass int (default "1"), --mesh string, --texture string, --material string

### `particle set-main` — Set main particle node properties (amount, lifetime, ...)
`particle_set_main` · 8s · **[write]** · --node-path string (required), --properties json (required)

### `particle set-process` — Set process material properties (gravity, velocity, ...)
`particle_set_process` · 8s · **[write]** · --node-path string (required), --properties json (required)

## camera (9 ops)

### `camera apply-preset` — Create a camera from a named preset (side_scroll, top_down, ...)
`camera_apply_preset` · 8s · **[write]** · --parent-path string (required), --name string (required), --preset string (required), --type string, --make-current bool (default "true"), --overrides json

### `camera check-framing` — Check whether MeshInstance3D targets are inside a Camera3D's frustum
`camera_check_framing` · 8s · --camera-path string (required), --target-paths json (required), --scene-file string
Response: {"camera_path","projection":"perspective"|"orthogonal"|"frustum","viewport_size": [x,y] (or vector serialization),"targets":[{"path","status":"contained"|"outside"|"possible_overlap","outside_planes":[...],"crossed_planes":[...]}]} — frustum plane names are near, far, left, top, right, bottom. status is "outside" when all 8 transformed AABB corners lie outside at least one frustum plane, "possible_overlap" when no plane has all 8 outside but some plane crosses part of the corners, and "contained" otherwise (conservative AABB-vs-frustum classification, not exact mesh-pixel visibility).
Classifies the world-space AABB of each target `MeshInstance3D` against the live `Camera3D` frustum (`camera.get_frustum()` planes). `camera_path` must resolve inside the edited scene to a `Camera3D` with a viewport, a `World3D`, finite transforms and a positive viewport size; `target_paths` must be a JSON array of 1..16 strings (`_FRAMING_TARGET_LIMIT = 16` — empty array or >16 entries fail `VALUE_OUT_OF_RANGE`, non-string entries fail `WRONG_TYPE`). Each target must resolve inside the edited scene to a `MeshInstance3D` with a non-null `mesh` (`RESOURCE_NOT_FOUND` when mesh is null) and share the camera's `World3D` (`INVALID_PARAMS` otherwise); target AABB and global transform must be finite and non-empty. `scene_file` is an optional expected edited-scene guard (`require_scene_or_error` — non-empty value must equal the active scene's `scene_file_path` or fails `EDITED_SCENE_MISMATCH`). Read-only, synchronous.

### `camera configure` — Set arbitrary camera properties
`camera_configure` · 8s · **[write]** · --camera-path string (required), --properties json (required)

### `camera create` — Create a camera node
`camera_create` · 8s · **[write]** · --parent-path string (required), --name string (default "Camera"), --type string (default "2d"), --make-current bool (default "false")

### `camera follow-2d` — Make a Camera2D follow a target node
`camera_follow_2d` · 8s · **[write]** · --camera-path string (required), --target-path string (required), --smoothing-speed float (default "5.0"), --zero-transform bool (default "true")

### `camera get` — Read a camera's configuration (default: the active camera)
`camera_get` · 8s · --camera-path string

### `camera list` — List cameras in the edited scene
`camera_list` · 8s · no flags

### `camera set-damping-2d` — Set Camera2D follow damping and drag margins
`camera_set_damping_2d` · 8s · **[write]** · --camera-path string (required), --position-speed float, --rotation-speed float, --drag-margins json, --drag-horizontal-enabled bool, --drag-vertical-enabled bool

### `camera set-limits-2d` — Set Camera2D scroll limits
`camera_set_limits_2d` · 8s · **[write]** · --camera-path string (required), --left int, --right int, --top int, --bottom int, --smoothed bool

## signal (3 ops)

### `signal connect` — Connect a signal to a target method
`connect_signal` · 8s · **[write]** · --path string (required), --signal string (required), --target string (required), --method string (required)

### `signal disconnect` — Disconnect a signal from a target method
`disconnect_signal` · 8s · **[write]** · --path string (required), --signal string (required), --target string (required), --method string (required)

### `signal list` — List a node's signals
`list_signals` · 8s · --path string (required), --include-editor bool (default "false")

## input-map (6 ops)

### `input-map add-action` — Add an input action (fails if it exists)
`add_action` · 8s · **[write]** · --action string (required), --deadzone float (default "0.5")

### `input-map bind-event` — Bind an input event to an action (fails on duplicates)
`bind_event` · 8s · **[write]** · --action string (required), --event-type string (required), --keycode string, --button int, --axis int, --axis-value float, --ctrl bool, --alt bool, --shift bool

### `input-map ensure-action` — Add an input action if missing (idempotent)
`ensure_action` · 8s · **[write]** · --action string (required), --deadzone float (default "0.5")

### `input-map ensure-binding` — Bind an input event if not already bound (idempotent)
`ensure_binding` · 8s · **[write]** · --action string (required), --event-type string (required), --deadzone float (default "0.5"), --keycode string, --button int, --axis int, --axis-value float, --ctrl bool, --alt bool, --shift bool

### `input-map list` — List project input actions and their bindings
`list_actions` · 8s · --include-builtin bool (default "false"), --action string

### `input-map remove-action` — Remove an input action and its bindings
`remove_action` · 8s · **[write]** · --action string (required)

## game (20 ops)

### `game debug-control` — Suspend/resume/step the running game via the editor debugger bridge
`game_debug_control` · 15s · --action string (required)
Response: {"action","status","frames_advanced"} — debug_status reports whether the game is currently suspended; next_frame advances exactly one frame while suspended.

### `game debug-draw` — Toggle engine debug rendering (collision shapes, paths, navigation) in the running game
`game_command` · 15s · --collisions string, --paths string, --navigation string
Response: {"debug_collisions_hint","debug_paths_hint","debug_navigation_hint"} — the current states after applying the given flags. Pair with editor screenshot --source game (or editor record) to verify collision-shape fit visually.
Debug outlines ARE included in the game framebuffer capture; a capture flagged `stale_frame` predates your change (frozen/backgrounded game), retry with a live loop.

### `game get-mouse` — Read the current mouse position in window/canvas/world coordinate spaces
`game_command` · 15s · no flags
Response: Returns mouse_window / mouse_canvas / mouse_world — use after input-warp (or during play) to verify the aim is where the script intends.

### `game get-node-info` — Property snapshot of a node in the running game
`game_command` · 15s · --path string (required), --include-properties bool (default "true"), --fields json

### `game get-scene-tree` — Scene tree of the running game
`game_command` · 15s · --depth int (default "10"), --root-path string, --name string

### `game get-ui-elements` — UI element tree of the running game
`game_command` · 15s · --root-path string, --include-hidden bool (default "false"), --include-disabled bool (default "true"), --max-depth int (default "10")

### `game input-action` — Press/release an input action in the running game
`game_command` · 15s · --action string (required), --pressed bool (default "true"), --strength float (default "1.0")
Response: {"sent","action","pressed","strength","delivery":"action_state"} — delivery=action_state means the action state was set through Input.action_press/release: it is visible to Input.is_action_pressed-style consumers only and produces NO InputEvent.
Only reaches `Input.is_action_*` consumers (player movement, shooting, action held/pressed polls). It produces no InputEvent, so GUI Controls/Windows never see it and a button or menu entry cannot be clicked with it — even though the reply says `sent:true`. To drive UI use `game input-key` (a real key event, e.g. `--key Enter`, which the focused Control consumes as ui_accept) or `game input-mouse` (a real click at canvas coordinates), or `game ui-activate` to press a specific Button directly.

### `game input-gamepad` — Send a gamepad event to the running game
`game_command` · 15s · --device int (default "0"), --control string (default "button"), --index int (default "0"), --pressed bool (default "true"), --value float (default "0.0")

### `game input-key` — Send a key press/release to the running game
`game_command` · 15s · --key string, --pressed bool (default "true"), --echo bool (default "false"), --unicode string
Response: On success: {"sent": true, "key": <key name string>, "pressed": bool, "unicode": <int codepoint, ONLY when a unicode param was passed>, "source": "game", "op": "input_key"}. Plugin-level input failures are returned INSIDE a successful "status":"ok" data envelope (NOT as an error code and exit 0 on stdout): {"sent": false, "error": "<reason>", "source": "game", "op": "input_key"} — always check data.sent! Causes of sent:false include unknown --key name (OS.find_keycode_from_string returns KEY_NONE), a multi-character --unicode string ("unicode string must be a single character"), non-integer numeric unicode, or out-of-range/surrogate codepoint. Only not-running game (EDITOR_NOT_READY with sub_code="EDITOR_GAME_NOT_RUNNING") or game_command failures (e.g. malformed op params JSON -> INTERNAL_ERROR with sub_code="GAME_REPORTED_ERROR") use the error envelope.
`--key` and `--unicode` are conditionally required as a pair (validated in the CLI AFTER merging `--params-file` and `--params` so values supplied via `--params` count): at least one of non-empty `key` or a usable `unicode` (a non-empty single/multi character string or an integer codepoint > 0) must be present. Passing neither, or only `--unicode 0` / `--params '{"unicode":0}'` with an empty/absent `--key`, fails CLI-side with `INVALID_PARAMS` ("game input-key needs --key or a non-zero --unicode ...") without calling the daemon. `--unicode` normalization: if its value is a string (from `--unicode` or `--params`), `strconv.Atoi(TrimSpace(s))` is attempted first — decimal integer strings like `"65"` or `" 20013 "` are sent on the wire as an integer codepoint `int`, while non-numeric strings (`"中"`, `"A"`, `" "`) are sent unchanged for the plugin's `_resolve_unicode_param` to convert via `unicode_at(0)` (it requires exact length 1). Numeric `unicode` given via `--params` (JSON numbers arrive as `float64`) is kept in its original numeric type, never stringified. Plugin `_resolve_unicode_param` accepts integer codepoints in `1..0x10FFFF` excluding UTF-16 surrogates `0xD800..0xDFFF` (codepoint `0` is accepted by the plugin only together with a valid `--key`); a non-empty multi-character string such as `--unicode ab` without `--key` passes the CLI's non-empty check and is reported by the plugin as `sent:false` in `data`. Sends ONE `InputEventKey` via `_parse_mcp_input` + `Input.flush_buffered_events()` with `keycode=physical_keycode=key_label` from `OS.find_keycode_from_string(key)` (or `KEY_NONE` when only `unicode` is given), `ev.unicode=codepoint`, `pressed` (`Default "true"`, sent unless overridden) and `echo` (`Default "false"`, omitted unless true/set). Press and release are separate calls: pass `--pressed=false` or `--pressed false` to release. When both `--key` and `--unicode` are given and `--key` is non-empty, keycode comes from `--key` while `ev.unicode` is set to the resolved codepoint. Because it wraps `game_command` (deferred), `input_key` cannot run inside `batch execute` (`FORBIDDEN_SUBCOMMANDS`).

### `game input-mouse` — Send a mouse event to the running game
`game_command` · 15s · --event string (required), --position json, --button string (default "left"), --pressed bool (default "true"), --buttons json
Response: Synthetic events do NOT enter the viewport mouse state — the payload carries "affects_mouse_position": false and get_global_mouse_position() is unchanged. To actually move the aim use game input-warp; read back with game get-mouse.

### `game input-sequence` — Drive a frame-timed action timeline in the running game
`game_command` · 30s · --steps json (required), --settle-frames int (default "0")

### `game input-state` — Read currently pressed input actions in the running game
`game_command` · 15s · --actions json

### `game input-warp` — Warp the OS mouse cursor so the game's aim actually follows (Input.warp_mouse + coordinate echo)
`game_command` · 15s · --position json (required), --space string (default "window")
Response: Echoes all three coordinate spaces: mouse_window (window client pixels — what Input.warp_mouse takes), mouse_canvas (viewport/stretch space), mouse_world (what get_global_mouse_position() returns). clamped:true + actual position when the OS clamped the warp (target outside window/screen).

### `game node-screen-rect` — Resolve a node's on-screen rectangle in both canvas and captured-image pixel spaces
`game_command` · 15s · --path string (required)
Response: {"found","path","rect_kind","canvas_rect":[x,y,w,h],"image_rect":[x,y,w,h],"scale":[sx,sy]}; rect_kind says how canvas_rect was derived — "bounds" (the CanvasItem implements get_rect, e.g. Control/Sprite2D, so canvas_rect is its real on-canvas bounding box) or "origin_only" (the CanvasItem has no get_rect and no intrinsic size, e.g. Node2D/CharacterBody2D/Line2D, so canvas_rect is Rect2(transform origin, ZERO) — the exact position with an explicitly zeroed size, never a fabricated rectangle). canvas_rect is in game-canvas coordinates (the space get_global_transform_with_canvas() reports), image_rect is the same rectangle multiplied by scale into the pixels of an editor screenshot --source game capture — feed image_rect to --region/--assert in image space, or canvas_rect with --coords canvas.
Read-only counterpart of `editor screenshot --coords canvas`: ask the game where a node actually is instead of converting a coordinate by hand. Non-CanvasItem nodes answer found:false with an error note.

### `game profiler-get` — Read aggregated frame timing, hot functions, render areas and monitors from a profiler capture
`profiler_get` · 8s · --top-n int (default "20"), --sort-by string (default "self"), --last-frames int (default "0"), --per-frame bool, --per-frame-offset int (default "0"), --per-frame-limit int (default "500"), --custom-monitors-offset int (default "0")
Response: Always returns status keys (capturing, profilers, duration_s, frames, dropped_frames, truncated, game_exited, scripts_interrupted, start_marker_lost, optional game_paused) plus: "frame_times":{"frame_ms","process_ms","physics_ms","script_ms"} (each stats = {"count"} when empty or {"count","avg","min","p50","p90","p99","max"} over last_frames in ms), "frame_cap":{"max_fps","vsync_mode","refresh_rate","cap_ms","capped"} (capped=true when p50 frame_ms sits within 0.9..1.1 of vsync cap_ms — under vsync frame_ms measures refresh wait, not pure game cost), "functions":[{"function","script","line","calls","self_ms","total_ms","self_ms_per_frame","total_ms_per_frame","self_ms_median","total_ms_median","calls_per_frame","frames_seen"}] (top top_n sorted descending by sort_by; averages divide by all script frames, medians over frames where the function ran), "servers" (map "server/function" -> average ms per script frame), "visual":{"cpu_ms":stats,"gpu_ms":stats,"areas":[{"path","leaf","cpu_ms","gpu_ms"}],"areas_total"} (areas sorted by cpu+gpu desc, max 200), "monitors" (built-in monitor name -> stats+last), "custom_monitors" (custom monitor name/id -> stats+last, max 200 per page; unnamed ones appear as custom_N), "custom_monitors_page":{"offset","total","next_offset"} (next_offset null on last page), "hardware" (dict). Only when per_frame=true: also "per_frame" (array of {"stream":"scripts","frame","frame_ms","process_ms","physics_ms","script_ms"} and {"stream":"visual","frame","cpu_render_ms","gpu_render_ms"} rows — script rows first, then visual rows) and "per_frame_page":{"offset","limit","total","next_offset","requires_stop"} (while still capturing, next_offset is forced to null and requires_stop is true when more rows exist).
Summarizes the capture held in the editor's `profiler` handler. Run `game profiler-start` first on a running game (with the wanted profilers enabled) and let frames accumulate before expecting non-empty data; `game profiler-stop` first gives a stable snapshot and enables `per_frame` pagination beyond offset 0. Note: `profiler_get` itself does NOT error when no capture session exists — it runs `_check_session()` (to settle a game exit) and summarizes whatever capture buffer is present (empty/zero summaries before the first start). Parameter ranges (ALL five int params are validated unconditionally by plugin `_int_param` on EVERY call even when `per_frame=false` — non-whole or out-of-range values fail `WRONG_TYPE`/`VALUE_OUT_OF_RANGE`): `top_n` 1..200 (default 20, sent), `last_frames` >= 0 (`0` = all captured frames, omitted unless passed non-zero or explicitly), `per_frame_offset` >= 0 (default 0, omitted unless set; plugin rejects `per_frame_offset > 0` with `VALUE_OUT_OF_RANGE` while `capturing && per_frame` — stop capture first for stable offset pagination), `per_frame_limit` 1..2000 (default `500` = plugin `DEFAULT_PER_FRAME_LIMIT`, always sent so it never sends 0), `custom_monitors_offset` >= 0 (default 0, omitted unless set; custom monitors page size is fixed at 200). `sort_by` must be `self` | `total` | `calls` (default `"self"`, always sent; other values fail `VALUE_OUT_OF_RANGE`). `per_frame` (bool, default false, omitted unless set) opts into the per-frame rows section.

### `game profiler-start` — Start capturing built-in profilers of the running game via the editor debugger
`profiler_start` · 15s · --profilers json, --max-functions int (default "128"), --include-native bool
Response: {"capturing","profilers":[...],"duration_s","frames":{"scripts","visual","monitors"},"dropped_frames","truncated","game_exited","scripts_interrupted","start_marker_lost","restarted"} — restarted is true when a previous capture was replaced; start_marker_lost lists streams whose game-side toggle acknowledgement did not arrive within START_MARKER_TIMEOUT_MSEC(2000ms) and are recorded anyway; when capturing while the game is at a debugger break, an extra "game_paused":{"sub_code","message"} object is included.
Turns on the running game's built-in profilers through `EditorDebuggerSession.toggle_profiler()` (same mechanism as the editor Profiler / Visual Profiler / Monitors panels' Start buttons) and listens on ScriptEditorDebugger's `debug_data` signal. `profilers` (optional JSON array, omitted when not passed → plugin default `VALID_PROFILERS` = all three `["scripts","visual","monitors"]`) must be a non-empty subset of `scripts`, `visual`, `monitors` (empty array or unknown name → `VALUE_OUT_OF_RANGE`; duplicates are deduplicated). `scripts` drives the script/server stream, `visual` drives the visual render profiler stream, `monitors` needs no toggle and also triggers a custom monitor-name request. `max-functions` (int, default `"128"`, always sent at default, range `16..512` = `MIN_FUNCTIONS..MAX_FUNCTIONS` checked by plugin `_int_param`) sets the editor's per-frame max functions setting; `include-native` (bool, default false, omitted when not passed) passes `include_native` in the toggle arguments. Session requirement: requires an ATTACHED EDITOR DEBUGGER SESSION (`_target_finder` finds the debugger plugin's bound session or an active session) — a game started via `project run` or an external game launched with `--remote-debug` to this editor (with `Keep Debug Server Open` on) qualifies; `EditorInterface.is_playing_scene()` itself is not the gate, and `Write: false` lets it run while `playing`. Refuses with `EDITOR_NOT_READY` (`sub_code="EDITOR_GAME_NOT_RUNNING"`) when no game is attached to the debugger, or `EVAL_GAME_NOT_READY` (`error.data.sub_code="GAME_NOT_READY_BREAK"`) when the game is paused at a debugger break (it records no frames while broken). Synchronous reply (returns immediately after sending toggles — no blocking wait inside the handler, so `GameTimeout` 15s comfortably exceeds the async `START_MARKER_TIMEOUT_MSEC=2000` marker/drain windows). Starting while a capture is running restarts a fresh capture (`restarted:true`), dropping previous capture data and sending off-requests for previously marked streams; frames sent before the game's toggle acknowledgement are dropped at the gate. Capture storage caps: at most 36000 script frames / 36000 visual render frames (~10 min at 60fps) and 3600 monitor samples (~1h); hitting a cap ends the capture and sets `truncated:true`. Game profilers switched on are tagged with meta `_godot_ai_profilers_on` so plugin teardown/reload turns them back off.

### `game profiler-status` — Read current profiler capture status without starting or stopping
`profiler_status` · 8s · no flags
Response: {"capturing","profilers","duration_s","frames":{"scripts","visual","monitors"},"dropped_frames","truncated","game_exited","scripts_interrupted","start_marker_lost"} — plus optional "game_paused":{"sub_code","message"} when capturing while the game is paused at a debugger break; game_exited becomes true if the game exited during an active capture (captured frames remain readable).
Pure status poll (`_status_data()` after `_check_session()`). Never toggles profilers and never fails merely because no capture has started yet (`capturing:false`, `profilers:[]`, `duration_s:0`, zeroed `frames` before the first start). `_check_session()` ends the capture cleanly and marks `game_exited:true` if the game process exited or its debug session went inactive mid-capture. Safe to poll anytime; `Write: false`.

### `game profiler-stop` — Stop capturing the running game's profilers (keeps captured data for profiler-get)
`profiler_stop` · 15s · no flags
Response: {"capturing":false (after stop),"profilers","duration_s","frames":{"scripts","visual","monitors"},"dropped_frames","truncated","game_exited","scripts_interrupted","start_marker_lost","was_capturing","untracked_profilers_stopped"}
Stops an active capture (`was_capturing:true`), toggles its profilers off and finishes the capture WITHOUT discarding recorded data — read it afterwards with `game profiler-get`. When no capture is active (`was_capturing:false`), it still attempts to stop profiler streams left marked on by an earlier plugin instance (`untracked_profilers_stopped` reports whether any were stopped). Non-blocking drain: game toggle acknowledgements owed after stop are drained asynchronously over subsequent frames with a `START_MARKER_TIMEOUT_MSEC` (2s) timer fallback (protects a following start from receiving stale pre-stop frames); `GameTimeout` 15s is ample since `profiler_stop` returns synchronously. Calling stop when nothing is capturing is safe (no error). `Write: false` so it works during `playing`.

### `game type-text` — Type a text string into the running game's focused control via key events
`game_command` · 15s · --text string (required), --submit bool
Response: On success: {"sent": true, "text": <input string>, "characters_typed": N, "events_sent": M, "submitted": bool, "focus_owner": "<node path or empty>", "source": "game", "op": "type_text"}. characters_typed counts logical characters typed (CRLF collapsed into one Enter counts as 1); events_sent = 2*(characters_typed + (1 if submitted else 0)) because every key tap pushes a press AND a release. focus_owner is the GUI focus owner path AFTER events are queued ("" when no Control has focus). Content validation failures are returned INSIDE a successful "status":"ok" data envelope (NOT an error code): {"sent": false, "error": "<reason>", "source": "game", "op": "type_text"} for empty text, text > 4096 characters, non-bool submit, or unsupported control characters — always check data.sent! Error envelopes occur only for missing --text key (CLI INVALID_PARAMS before send), game not running (EDITOR_NOT_READY), or malformed JSON at game_command level (INTERNAL_ERROR, sub_code="GAME_REPORTED_ERROR").
Simulates typing a multi-character string into the running game through `InputEventKey` taps injected via `_parse_mcp_input` + `Input.flush_buffered_events()` (unlike `game input-action` which sets action state only, this produces real input events that GUI controls receive). `text` is required and must be a non-empty string of at most 4096 characters (`MAX_TYPE_TEXT_LENGTH = 4096`, mirrored in Python `handlers/game.py`). Allowed control characters are ONLY LF (`\n`), CR (`\r`, with `\r\n` collapsed into a single Enter tap) which emit `KEY_ENTER`, and TAB (`\t`) which emits `KEY_TAB`. Rejected with `sent:false` in `data`: other C0 controls (< 32), DEL (127), C1 controls (U+0080..U+009F), and UTF-16 surrogates (U+D800..U+DFFF). Key mapping per printable character: printable ASCII maps to its Godot `Key` keycode (`a..z` maps to `KEY_A..KEY_Z` with `shift_pressed=false`; uppercase `A..Z` maps to `KEY_A..KEY_Z` with `shift_pressed=true` set on BOTH press and release; digits/punctuation map to their ASCII `Key` constant) AND sets `ev.unicode=cp`. Non-ASCII characters (CJK, emoji, etc.) use `keycode = KEY_NONE` (physical_keycode/key_label also KEY_NONE) with `ev.unicode = codepoint` — IME-style unicode input, matching OS IME in Godot 4 — with `shift_pressed=false`. `submit` (bool, default false, omitted unless set) appends one extra `KEY_ENTER` press/release tap after the text when true. Focus caveat: `_build_type_text_events` queues all events regardless of focus and reports the post-queue `viewport.gui_get_focus_owner()` path in `focus_owner`. When `focus_owner` is `""`, `_input` handlers in scripts still receive the events, but LineEdit/TextEdit will not insert text unless a control has focus — click/focus the target control first (e.g. `game input-mouse` click or `grab_focus()`) and verify via `game get-node-info` or a follow-up read. Routes through deferred `game_command` with `GameTimeout` (15s = upstream `GAME_COMMAND_TIMEOUT_SEC`); `game_command` is in `batch_handler.gd`'s `FORBIDDEN_SUBCOMMANDS`, so `batch execute` cannot run `type_text`.

### `game ui-activate` — Activate a Button in the running game (emits its pressed/toggled signals)
`game_command` · 15s · --node-path string
Response: {"activated","control_path","signal","type","toggled"} — activated:true plus the signal actually emitted ("pressed", plus "toggled" when the button is a toggle); on refusal the payload is {"activated":false,"reason","control_path","hint"} with reason in not_found / not_a_control / no_focus_owner / disabled / not_visible / unsupported_control.
The UI counterpart of `game input-action`: it does not synthesize an event, it emits the target Button's own `pressed` signal (and flips `button_pressed` + emits `toggled` when `toggle_mode` is on), so a paused `AcceptDialog` OK button can be exercised in one call. `--node-path` names the Control in the running game (same path form as `game get-scene-tree`); omit it to use the current GUI focus owner. Refused — with a structured `activated:false` payload rather than a signal attempt — for a missing node, a non-Control, a disabled or hidden button, or a Control that is not a BaseButton (those need `game input-key` / `game input-mouse`). Note that a `Control.set_process_mode(PROCESS_MODE_WHEN_PAUSED)` dialog's handler still runs: emitting the signal calls the connected method directly.

## autoload (3 ops)

### `autoload add` — Register an autoload singleton
`add_autoload` · 8s · **[write]** · --name string (required), --path string (required), --singleton bool (default "true")

### `autoload list` — List the project's autoload singletons
`list_autoloads` · 8s · no flags

### `autoload remove` — Remove an autoload
`remove_autoload` · 8s · **[write]** · --name string (required)

## filesystem (10 ops)

### `filesystem import-get` — Read an imported asset's settings, writable options, and revision
`import_get` · 8s · --path string (required)

### `filesystem import-set` — Patch scalar import options and optionally reimport the asset
`import_set` · 120s · **[write]** · --path string (required), --options json (required), --reimport bool (default "true"), --expected-revision string
The 120-second timeout bounds only the client wait; it cannot cancel a native import already in progress. Inspect the current settings and import status before retrying an interrupted write.

### `filesystem move` — Move a file or directory tree within the project (uid-preserving, reference-checked)
`move_file` · 30s · **[write]** · --path string (required), --new-path string (required)
Response: deferred reply; requires a direct command (batch_execute cannot await it). Path-style references block the move — rewrite them to uid:// first.

### `filesystem read-text` — Read a project text file
`read_file` · 8s · --path string (required)

### `filesystem reimport` — Reimport assets (textures, models, audio — NOT scripts)
`reimport` · 120s · **[write]** · --paths json (required)
The 120-second timeout bounds only the client wait; it cannot cancel a native import already in progress. Inspect current import status before retrying an interrupted write.

### `filesystem remove` — Remove a file or directory (OS trash by default; reference-checked)
`remove_file` · 30s · **[write]** · --path string (required), --permanent bool (default "false"), --force bool (default "false")
Response: deferred reply. referenced_by lists blockers; pass force=true only for known dangling references. Permanent deletion is file-only.

### `filesystem rename` — Rename a file or directory in place (uid-preserving, reference-checked)
`rename_file` · 30s · **[write]** · --path string (required), --new-name string (required)
Response: deferred reply; same reference policy as filesystem move.

### `filesystem scan` — Scan the project filesystem and settle imports
`scan_filesystem` · 30s · no flags

### `filesystem search` — Search project files by name, type, and path prefix
`search_filesystem` · 8s · --name string, --type string, --path string, --offset int (default "0"), --limit int (default "100")

### `filesystem write-text` — Write a project text file
`write_file` · 8s · **[write]** · --path string (required), --content string
CLI-side flags (not wire params): `--content-file` string — Read the file content VERBATIM from this UTF-8 file (a leading BOM is stripped); --content must not be combined with it
The file-content channel (需求 R-1): a multi-line, non-ASCII payload survives here untouched, where `--content` on Windows PowerShell 5.1 loses ASCII double quotes and depends on the console code page — `godot-ai-cli filesystem write-text --path res://scene/ui/hud.gd --content-file %TEMP%\hud.gd`. Precedence and errors match `script create`: exactly one of `--content`/`--content-file`, file channel over a `content` key in `--params`/`--params-file`, only a leading BOM stripped, CRLF preserved. The response adds `source_bytes` and `source_sha256` (hex) for the content actually sent.

## navigation (2 ops)

### `navigation bake` — Bake a NavigationRegion2D/3D mesh (threaded, scene-anchored swap, undoable)
`navigation_bake` · 30s · **[write]** · --region-path string (required), --force-sync bool (default "true")
Response: deferred reply (threaded engine bake, 30s budget); batch_execute cannot await it.

### `navigation path-get` — Query a path on an explicitly selected navigation map (2D or 3D)
`navigation_path_get` · 8s · --dimension string (required), --from-point json (required), --to-point json (required), --region-path string, --scene-file string, --navigation-layers int (default "1"), --optimize bool (default "true"), --force-sync bool (default "false")

## shader (4 ops)

### `shader create` — Create a .gdshader/.gdshaderinc file (engine-parse validated before write)
`shader_create` · 8s · **[write]** · --resource-path string (required), --code string (required), --shader-type string (default "spatial"), --overwrite bool (default "false")

### `shader get` — Read a shader file back (code, uniforms, render modes, includes)
`shader_get` · 8s · --path string (required)

### `shader patch` — Apply a text replacement to a shader file and re-validate before writing
`shader_patch` · 8s · **[write]** · --path string (required), --old-text string (required), --new-text string (required), --replace-all bool (default "false"), --shader-type string (default "spatial")

### `shader validate` — Parse-check shader code through the engine compiler without writing
`shader_validate` · 8s · --code string (required), --kind string (default "shader"), --shader-type string (default "spatial"), --base-dir string

## visual-shader (4 ops)

### `visual-shader create-graph` — Create a VisualShader .tres with selected stages and varyings
`visual_shader_create_graph` · 8s · **[write]** · --resource-path string (required), --shader-type string (default "spatial"), --stages json, --varyings json, --overwrite bool (default "false")

### `visual-shader edit` — Apply a batch of graph edit operations (add/replace/remove/connect/disconnect nodes, varyings)
`visual_shader_edit` · 8s · **[write]** · --resource-path string (required), --operations json (required)
Response: operations[]: {"op":"add_node"|"replace_node"|"remove_node"|"connect_nodes"|"disconnect_nodes"|"add_varying"|"remove_varying", ...}; string ids may reference nodes added earlier in the same batch.

### `visual-shader get` — Read a VisualShader graph (nodes, connections, varyings) as JSON
`visual_shader_get` · 8s · --path string (required)

### `visual-shader node-catalog` — List instantiable VisualShaderNode classes (filter/paginate) with settable properties
`visual_shader_node_catalog` · 8s · --filter string, --offset int (default "0"), --limit int (default "100")

## theme (10 ops)

### `theme apply` — Apply a theme to a Control node (empty theme-path clears)
`apply_theme` · 8s · **[write]** · --node-path string (required), --theme-path string

### `theme create` — Create a Theme resource file
`create_theme` · 8s · **[write]** · --path string (required), --overwrite bool (default "false")

### `theme set-color` — Set a color item on a theme
`theme_set_color` · 8s · **[write]** · --theme-path string (required), --class-name string (required), --name string (required), --value json (required)

### `theme set-constant` — Set a constant item on a theme
`theme_set_constant` · 8s · **[write]** · --theme-path string (required), --class-name string (required), --name string (required), --value int (required)

### `theme set-font` — Assign a Font resource to a theme font slot (button/body/heading fonts)
`theme_set_font` · 8s · **[write]** · --theme-path string (required), --class-name string (required), --name string (required), --font-path string (required)

### `theme set-font-size` — Set a font size item on a theme
`theme_set_font_size` · 8s · **[write]** · --theme-path string (required), --class-name string (required), --name string (required), --value int (required)

### `theme set-icon` — Assign a Texture2D to a theme icon slot (checkbox marks, dropdown arrows)
`theme_set_icon` · 8s · **[write]** · --theme-path string (required), --class-name string (required), --name string (required), --texture-path string (required)

### `theme set-stylebox-flat` — Set a StyleBoxFlat item on a theme
`theme_set_stylebox_flat` · 8s · **[write]** · --theme-path string (required), --class-name string (required), --name string (required), --bg-color json, --border-color json, --border json, --corners json, --margins json, --shadow json, --anti-aliasing bool

### `theme set-stylebox-texture` — Set a texture on a theme's StyleBoxTexture item
`theme_set_stylebox_texture` · 8s · **[write]** · --theme-path string (required), --class-name string (required), --name string (required), --texture-path string (required)

### `theme stylebox-override` — Override one Control node's theme stylebox slot with a patched StyleBoxFlat
`theme_stylebox_override` · 8s · **[write]** · --path string (required), --slot string (required), --patch json (required), --fresh bool (default "false")
Response: {"path","slot","stylebox_class","overrode_existing","fresh","undoable"}
Without `--fresh` the node's resolved stylebox for the slot is the BASE and the patch is applied on top of it: the base comes from the default theme (or the node's own inherited theme), so visual parameters the patch does not mention — notably `corner_radius_*` and `content_margin_*` on a ProgressBar — are inherited silently. Pass `--fresh` to start from an empty `StyleBoxFlat` instead, which is what pixel-art UI needs (a 48x7 bar must not inherit a 6 px corner radius); `--fresh` does not consult the theme at all. An unknown/typo'd slot is NOT an error on either path: with `--fresh` the override is built from blank, and without it `Control.get_theme_stylebox()` never returns null either — it falls back to ThemeDB's engine fallback stylebox, so the override ends up a copy of that fallback (check `has_theme_stylebox()` yourself if you need to know whether a slot is really themed). Existing behavior without the flag is unchanged. `overrode_existing` reports whether the node already had an override for the slot (it is about the node, not about the theme base).

## ui (5 ops)

### `ui build-layout` — Build a Control subtree from a declarative layout tree
`build_layout` · 8s · **[write]** · --tree json (required), --parent-path string

### `ui draw-recipe` — Apply a custom-draw recipe to a Control
`control_draw_recipe` · 8s · **[write]** · --path string (required), --ops json (required), --clear-existing bool (default "true")

### `ui set-anchor-preset` — Apply an anchor preset to a Control
`set_anchor_preset` · 8s · **[write]** · --path string (required), --preset string (required), --resize-mode string (default "minsize"), --margin int (default "0")

### `ui set-richtext` — Set the BBCode text of a RichTextLabel
`set_richtext` · 8s · **[write]** · --path string (required), --text string (required)

### `ui set-text` — Set the text of a Label/Button/RichTextLabel
`set_text` · 8s · **[write]** · --path string (required), --text string (required)

## resource (22 ops)

### `resource assign` — Assign a resource to a node's property
`assign_resource` · 8s · **[write]** · --path string (required), --property string (required), --resource-path string (required)

### `resource create` — Create a resource, optionally saved and/or assigned
`create_resource` · 8s · **[write]** · --type string (required), --properties json, --path string, --property string, --resource-path string, --overwrite bool (default "false")
CLI-side flags (not wire params): `--properties-file` string — read the "properties" JSON object from this UTF-8 file (a leading BOM is tolerated) instead of --properties; an explicit --properties flag still wins

### `resource create-sprite-frames` — Build and save a SpriteFrames resource from animations and texture frames
`create_sprite_frames` · 8s · **[write]** · --resource-path string (required), --animations json (required), --overwrite bool (default "false")

### `resource curve-set-points` — Set the points of a Curve resource
`curve_set_points` · 8s · **[write]** · --points json (required), --path string, --property string, --resource-path string

### `resource environment-create` — Create an Environment resource from a preset
`environment_create` · 8s · **[write]** · --path string, --preset string (default "default"), --properties json, --sky json, --resource-path string, --overwrite bool (default "false")

### `resource get-info` — Inspect a resource class (properties and defaults)
`get_resource_info` · 8s · --type string (required)

### `resource gradient-texture-create` — Create a GradientTexture2D resource
`gradient_texture_create` · 8s · **[write]** · --stops json (required), --width int (default "256"), --height int (default "1"), --fill string (default "linear"), --path string, --property string, --resource-path string, --overwrite bool (default "false")

### `resource inspect` — Inspect the live native resource graph behind a node's built-in Resource property
`inspect_resource` · 8s · --node-path string (required), --property string (required), --depth int (default "2")

### `resource load` — Load a resource and read its properties
`load_resource` · 8s · --path string (required)

### `resource mesh-surface-formats` — Inspect ArrayMesh surface format bitmasks and enabled vertex channels
`mesh_surface_formats` · 8s · --node-path string (required), --scene-file string, --offset int (default "0"), --limit int (default "16")
Response: {"node_path","surface_count","surfaces":[{"index","primitive","format","channels"}],"next_offset"} — surface_count is the total number of surfaces; surfaces holds the requested page with format bitmask and channels (names from vertex, normal, tangent, color, uv, uv2, custom0..custom3, bones, weights, index whose format bit is set); next_offset is the next page offset or null on the last page.
`node_path` must resolve to a node inside the edited scene (`McpScenePath.from_node` non-empty — nodes outside the scene root are rejected `NODE_NOT_FOUND`) that is a `MeshInstance3D` with an `ArrayMesh` (`WRONG_TYPE` otherwise). `scene_file` is an optional expected-scene guard (must match the edited scene's `scene_file_path` or fails `EDITED_SCENE_MISMATCH`). `offset` must be ≥ 0 (default 0, omitted from the wire unless explicitly set via flag or `--params`) and `limit` must be 1..32 (default 16, sent at default; plugin default is also 16); non-whole values fail `WRONG_TYPE`, out-of-range values fail `VALUE_OUT_OF_RANGE`.

### `resource multimesh-set-instances` — Set instances of a MultiMeshInstance3D's MultiMesh from bulk rows (up to 4096)
`multimesh_set_instances` · 32s · **[write]** · --path string (required), --instances json (required), --mesh-path string, --mesh-node-path string, --scene-file string
Response: {"path","instance_count","use_colors","use_custom_data","changed","undoable"} — deferred reply after the cross-frame buffer build commits. instance_count is len(instances); use_colors/use_custom_data are the flags of the new MultiMesh; changed reports whether any buffer/setting actually differed (undoable equals changed; false when an identical buffer is rewritten).
Replaces the target `MultiMeshInstance3D.multimesh` with a freshly built `TRANSFORM_3D` MultiMesh from `--instances` rows, built across editor frames (4ms frame budget) under a 30s plugin deferred budget (`BulkBakeTimeout` 32s on the CLI, matching upstream `MULTIMESH_TIMEOUT_SEC=32`). `instances` is a JSON array of 0..4096 rows (`MAX_INSTANCES=4096`; >4096 → `VALUE_OUT_OF_RANGE`). Each row is an object where `transform` is REQUIRED and ONLY the keys `transform`, `color`, `custom_data` are allowed (any other key fails `INVALID_PARAMS` with `error.data.row` and `error.data.field`). `transform` shapes (via `parse_transform3d`): `{"position":[x,y,z],"rotation_degrees":[rx,ry,rz],"scale":[sx,sy,sz]}` (position accepts {"x":..,"y":..,"z":..} too; `rotation` in radians is an alternative to `rotation_degrees`), OR `{"basis":...,"origin":[x,y,z]}` — must be finite and fit float32. `color` accepts `"#rrggbb"`/color string, `{"r":..,"g":..,"b":..,"a"?:..}`, `[r,g,b]` or `[r,g,b,a]`; `custom_data` must be exactly 4 finite numbers `[r,g,b,a]` (raw shader floats, NOT normalized to 0..1). Channel rules (automatic from row keys, scanned across ALL rows): `use_colors` is set true iff AT LEAST ONE row has a `color` key, and `use_custom_data` true iff AT LEAST ONE row has a `custom_data` key. Rows missing a channel that is enabled get default white `(1,1,1,1)` for `color` or zero `(0,0,0,0)` for `custom_data`. Because the candidate MultiMesh is new, omitting `color` on every row turns `use_colors` back to false even if the old MultiMesh had it enabled. Mesh source: `--mesh-path` (`res://` Mesh file) and `--mesh-node-path` (`MeshInstance3D` node path to copy its mesh from) are mutually exclusive (both non-empty → `INVALID_PARAMS`); omit both to keep the existing MultiMesh's mesh. If the resulting mesh is null while `instances` is non-empty, fails `MISSING_REQUIRED_PARAM`. Empty `instances:[]` is allowed and clears instances. Existing MultiMesh constraints: `instance_count` must be ≤ 4096, scripted MultiMeshes are refused (`WRONG_TYPE`, editing would discard the script), and a populated 2D MultiMesh (`TRANSFORM_2D` with instances) is refused. Preserves `custom_aabb`, `physics_interpolation_quality`, `visible_instance_count` (clamped to count; reset to -1 when count becomes 0), `resource_name`, `resource_local_to_scene` and metadata. `scene_file` is an expected edited-scene guard (`EDITED_SCENE_MISMATCH` if non-empty and != active `scene_file_path`); target must be scene-owned/writable; refuses `playing`/`importing` and any scene/tab switch or concurrent edit during the job (`EDITED_SCENE_MISMATCH`). `batch execute` CANNOT run `multimesh_set_instances` (in `FORBIDDEN_SUBCOMMANDS` because buffer preparation spans frames and its deferred reply has no completion channel inside a batch) — call `resource multimesh-set-instances` directly.

### `resource noise-texture-create` — Create a NoiseTexture2D resource
`noise_texture_create` · 8s · **[write]** · --noise-type string (default "simplex_smooth"), --width int (default "512"), --height int (default "512"), --frequency float (default "0.01"), --seed int (default "0"), --fractal-octaves int (default "0"), --path string, --property string, --resource-path string, --overwrite bool (default "false")

### `resource physics-shape-autofit` — Auto-fit a collision shape to a node's geometry
`physics_shape_autofit` · 8s · **[write]** · --path string (required), --source-path string, --shape-type string

### `resource physics-shape-generate` — Batch-generate collision bodies+shapes for MeshInstance3D nodes
`physics_shape_generate` · 30s · **[write]** · --paths json (required), --shape-type string (default "box"), --body-type string (default "static"), --scene-file string, --overwrite bool (default "false")

### `resource search` — Search resources by type and path prefix
`search_resources` · 8s · --type string, --path string, --offset int (default "0"), --limit int (default "100")

### `resource set-properties` — Patch an existing native .tres/.res resource without resetting omitted values
`set_resource_properties` · 8s · **[write]** · --path string (required), --properties json (required)

### `resource set-property` — Set one property on the Resource held by a node's property slot
`resource_set_property` · 8s · **[write]** · --node-path string (required), --property string (required), --resource-property string (required), --value json (required), --slot string (default "override")
Response: {"node_path","property","slot","resource_property","resource_class","old_value","new_value","undoable"}

### `resource spriteframes-add-animation` — Add a named animation to a SpriteFrames .tres
`spriteframes_add_animation` · 8s · **[write]** · --resource-path string (required), --name string (required), --speed float (default "5.0"), --loop bool (default "true")

### `resource spriteframes-add-frame` — Append a frame (whole texture or an atlas region) to a SpriteFrames animation
`spriteframes_add_frame` · 8s · **[write]** · --resource-path string (required), --anim string (required), --texture string (required), --region string, --at-index int

### `resource spriteframes-from-sheet` — Batch-build SpriteFrames animations from a sprite sheet grid
`spriteframes_from_sheet` · 8s · **[write]** · --resource-path string (required), --texture string (required), --cell string (required), --rows string (required), --fps float (default "8.0"), --loop bool (default "true")
Animations named in --rows are rebuilt in place (idempotent); others are untouched. Example: `resource spriteframes-from-sheet --resource-path res://assets/hero.tres --texture res://assets/hero.png --cell 32x32 --rows "0:normal_down,1:normal_left" --fps 8`.

### `resource spriteframes-list-frames` — List the frames of a SpriteFrames .tres
`resource_spriteframes_list_frames` · 8s · --resource string (required), --animation string
Response: {"animations"}

### `resource spriteframes-swap-frames` — Swap the frame lists of two animations in a SpriteFrames .tres
`resource_spriteframes_swap_frames` · 8s · **[write]** · --resource string (required), --animation-a string (required), --animation-b string (required)
Response: {"swapped","frame_counts"}

## api (1 op)

### `api get-class` — Inspect ClassDB metadata for a Godot class (default: properties only)
`get_class_info` · 8s · --class-name string (required), --sections json, --include-inherited bool (default "false"), --include-inheritors bool (default "false"), --offset int (default "0"), --limit int (default "100")

## tilemap (4 ops)

### `tilemap clear` — Clear all cells of a TileMapLayer
`tilemap_clear` · 8s · **[write]** · --path string (required)

### `tilemap get-cells` — List the used cells of a TileMapLayer
`tilemap_get_cells` · 8s · --path string (required)

### `tilemap set-cell` — Set one tile cell
`tilemap_set_cell` · 8s · **[write]** · --path string (required), --source-id int (required), --atlas-col int (required), --atlas-row int (required), --map-x int (required), --map-y int (required)

### `tilemap set-cells-rect` — Fill a rectangle of cells with one tile
`tilemap_set_cells_rect` · 8s · **[write]** · --path string (required), --source-id int (required), --atlas-col int (required), --atlas-row int (required), --rect-x int (required), --rect-y int (required), --rect-w int (required), --rect-h int (required)

## tileset (5 ops)

### `tileset add-physics-layer` — Add a physics layer to a TileSet
`tileset_add_physics_layer` · 8s · **[write]** · --resource string (required), --collision-layer int (default "1"), --collision-mask int (default "1")
Response: {"physics_layers_count"}

### `tileset create-atlas` — Build and save a TileSet containing one native atlas source
`tileset_create_atlas` · 8s · **[write]** · --resource-path string (required), --texture-path string (required), --tile-size json (required), --tiles json (required), --source-id int (default "0"), --margins json, --separation json, --overwrite bool (default "false")

### `tileset get-atlas-image` — Read a TileSet atlas image
`tileset_get_atlas_image` · 8s · --tileset-path string (required), --source-id int (required), --max-size int (default "0")

### `tileset get-atlas-tiles` — List the tiles of a TileSet atlas source
`tileset_get_atlas_tiles` · 8s · --tileset-path string (required), --source-id int (required)

### `tileset set-tile-collision` — Set a collision polygon on one atlas tile of a TileSet
`tileset_set_tile_collision` · 8s · **[write]** · --resource string (required), --source int (required), --atlas-coords string (required), --points string (required), --layer int (default "0")
Response: {"points"}
Example: `tileset set-tile-collision --resource res://tiles.tres --source 0 --atlas-coords 2,3 --points "0,0 16,0 16,16 0,16"` adds a full-tile square on physics layer 0.

## gridmap (5 ops)

### `gridmap clear` — Clear all cells of a GridMap
`gridmap_clear` · 8s · **[write]** · --path string (required)

### `gridmap fill` — Fill a box of GridMap cells with one item
`gridmap_fill` · 8s · **[write]** · --path string (required), --item int (required), --rect-x int (required), --rect-y int (required), --rect-z int (required), --rect-w int (required), --rect-h int (required), --rect-d int (required), --orientation int (default "0")

### `gridmap get-used-cells` — List the used cells of a GridMap
`gridmap_get_used_cells` · 8s · --path string (required)

### `gridmap list-library-items` — List the MeshLibrary items available to a GridMap
`gridmap_list_library_items` · 8s · --path string (required)

### `gridmap set-item` — Set one GridMap cell item
`gridmap_set_item` · 8s · **[write]** · --path string (required), --item int (required), --map-x int (required), --map-y int (required), --map-z int (required), --orientation int (default "0")

## csg (3 ops)

### `csg bake-mesh` — Bake a root CSGShape3D's evaluated geometry into a new ArrayMesh resource file
`csg_bake_mesh` · 32s · **[write]** · --path string (required), --resource-path string (required), --scene-file string, --apply-material-override bool
Response: {"resource_path","path","surface_count","material_override_applied","overwritten":false,"undoable":false,"reason","cleanup":{"rm":[resource_path]}} — resource_path is the saved .tres/.res file path while path is the CSG ROOT NODE's scene path (do not confuse them); surface_count is the number of surfaces written to the deep-copied ArrayMesh; material_override_applied reports whether --apply-material-override was applied.
Bakes a root `CSGShape3D` (`shape.bake_static_mesh()`, in local coordinates, then deep-duplicated with its embedded resources) into a NEW `ArrayMesh` resource on disk via `McpResourceIO.save_to_disk(overwrite=false)`. `path` must resolve inside the edited scene to a `CSGShape3D` whose `is_root_shape()` is true — nested CSG child shapes are refused (`INVALID_PARAMS` with `error.data.root_path` naming the containing root to bake instead). `resource_path` is REQUIRED and must be a `res://` path ending in `.tres` or `.res` (case-insensitive extension — `.mesh` is rejected with `VALUE_OUT_OF_RANGE`; there is no `.mesh` support here). OVERWRITE RULE: `resource_path` must NOT already exist — if a file or directory already exists at `resource_path`, the call fails with `INVALID_PARAMS` ("Choose a new resource_path; ... already exists"); there is NO `overwrite` parameter and overwrite is re-checked right before commit. `apply_material_override` (optional bool, omitted when flag not passed, default false): when true, the root shape's `material_override` (deep-copied if built-in/local, else shared reference) is applied uniformly to EVERY surface of the output ArrayMesh; when false, the evaluated CSG surface materials are kept. If the CSG root evaluates to 0 surfaces → `VALUE_OUT_OF_RANGE`. Readiness: refuses filesystem scanning/importing (`EDITOR_NOT_READY` with `sub_code="EDITOR_IMPORTING"`, retryable:true) and playing (`EDITOR_NOT_READY` with `sub_code="EDITOR_PLAYING"`, retryable:false), and any scene/tab change or concurrent CSG mutation during baking (`EDITED_SCENE_MISMATCH`). Deferred across a frame boundary with a 30s plugin budget (`_BAKE_DEFERRED_TIMEOUT_MS=30000`); CLI timeout is `BulkBakeTimeout` (32s = 30s + 2s, upstream `CSG_BAKE_TIMEOUT_SEC`). `batch execute` CANNOT run `csg_bake_mesh` (it is in `FORBIDDEN_SUBCOMMANDS` because it waits for a frame and has no completion channel inside a batch) — call `csg bake-mesh` directly. If a failure reports `error.data.disk_committed: true`, the file was already written — clean it up via the returned/hinted path instead of retrying.

### `csg create` — Create a CSG shape node
`csg_create` · 8s · **[write]** · --parent-path string (required), --name string, --shape string (default "box"), --operation string (default "union")

### `csg set-operation` — Change a CSG node's boolean operation
`csg_set_operation` · 8s · **[write]** · --path string (required), --operation string (required)

## batch (1 op)

### `batch execute` — Run multiple plugin commands atomically (rollback on first error); use --file or --params
`batch_execute` · 30s · **[write]** · --commands json, --undo bool (default "true")
CLI-side flags (not wire params): `--file` string — JSON file containing an array of {"command": ..., "params": {...}}
Command naming: batch_execute entries take PLUGIN command names (`create_node`), not CLI op names (`node create`) — an unknown name fails with fuzzy `suggestions`. Rule of thumb: the CLI name is `<domain> <kebab-name>`, the plugin name the snake_case verb_noun shown as `Plugin command:` in every op's -h and entry below (`scene open` → `open_scene`); `call <plugin_command>` accepts the plugin form directly.

## logs (2 ops)

### `logs clear` — Clear the plugin log buffers
`clear_logs` · 8s · --clear-debugger-errors bool (default "false")

### `logs read` — Read plugin / game / editor / combined log buffers
`get_logs` · 8s · --count int (default "50"), --offset int (default "0"), --source string (default "plugin"), --since-run-id string, --since-cursor int, --include-details bool (default "false"), --level string, --grep string, --tail int
Server-side filtering: `--level`/`--grep`/`--tail` filter before windowing; filtered responses add `matched_count` (post-filter, pre-window size) while `total_count` keeps the raw buffer size. Example: `logs read --source game --level error --tail 20`. Incremental editor-log reads: pass `--since-cursor <n>` and continue from the response's `next_cursor`.
