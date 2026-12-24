# godot-ai-cli canonical workflows

Eight recipes covering the common tasks. All commands assume the editor is already up via `launch` (see SKILL.md). launch records the daemon's ports, so later commands find the daemon without repeating `--http-port` — pass it only to target a DIFFERENT daemon than the last one launched (e.g. parallel CI jobs). Node paths below use the canonical scene-root-absolute form (`/Root/Child`); see "Path and param conventions" in references/commands.md. JSON flags are shown with bash single quotes — on PowerShell single quotes work too; in cmd.exe use double quotes and escape inner ones, or write payloads to files.

## 1. Build a scene from scratch

```bash
godot-ai-cli scene create --path res://levels/level1.tscn --root-type Node3D --root-name Level1
# scene create already made the new scene the edited scene — this open is a
# no-op returning "settle":"already_current" (kept only to show the verb):
godot-ai-cli scene open --path res://levels/level1.tscn
godot-ai-cli node create --type CharacterBody3D --name Player --parent-path /Level1
godot-ai-cli node create --type Camera3D --name MainCamera --parent-path /Level1
godot-ai-cli node set-property --path /Level1/Player --property position --value '{"x":0,"y":1,"z":0}'
godot-ai-cli script create --path res://scripts/player.gd --content 'extends CharacterBody3D
# ...'
godot-ai-cli script attach --path /Level1/Player --script-path res://scripts/player.gd
godot-ai-cli node create --type Area3D --name Hazard --parent-path /Level1
godot-ai-cli signal connect --path /Level1/Hazard --signal body_entered --target /Level1 --method _on_body_entered
godot-ai-cli scene save
```

Verify: `scene get-hierarchy --depth 5`, `node get-properties --path /Level1/Player`, `logs read --source editor --count 20`.

Notes: `node create --scene-path res://foo.tscn` instantiates a packed scene instead of a bare class; `scene instantiate --scene-path res://prop.tscn --parent-path /Level1 --position '{"x":1,"y":0,"z":2}'` places a saved scene instance with an optional `local`/`world` transform (JSON objects, never `[x,y,z]` arrays) in ONE undoable step into the current scene (30s budget). To create a scene file that inherits another `.tscn`, use `scene inherit --base-path res://base.tscn --path res://child.tscn` — destination must be brand-new, parent dir must exist, no unsaved tab edits or global undo history; it opens the new scene as the active tab. `--scene-file` on mutations guards against editing the wrong scene. Building several synchronous nodes at once → put the `create_node`/`set_property` plugin commands into `batch execute --file ops.json` for atomic apply with rollback — `batch execute` REFUSES deferred and `game_command` subcommands (`game_command`, `inherit_scene`, `instantiate_scene`, `multimesh_set_instances`, `csg_bake_mesh`, `run_tests`, `reload_plugin`, nested `batch_execute`, deferred custom tools) with `VALUE_OUT_OF_RANGE`; run each of those standalone. `script create --content` is fine for a one-liner, but any multi-line or non-ASCII source belongs in a file: write it as UTF-8 and pass `--content-file <path>` — a leading BOM is stripped, `--content` + `--content-file` together is `INVALID_PARAMS`, and only PowerShell 5.1 makes this mandatory (it strips embedded quotes from `--content` and re-encodes the rest through the console code page). The response's `source_bytes` / `source_sha256` prove the bytes that reached the plugin.

## 2. UI + theme

```bash
godot-ai-cli scene create --path res://ui/main_menu.tscn --root-type Control --root-name MainMenu
# (no scene open needed — create already switched the edited scene)
# Declarative layout tree in one call — keys: type (required), name, properties,
# anchor_preset, anchor_margin, theme, children (see ui build-layout -h):
godot-ai-cli ui build-layout --parent-path /MainMenu --tree '{"type":"VBoxContainer","name":"Menu","children":[
  {"type":"Label","name":"Title","properties":{"text":"My Game"}},
  {"type":"Button","name":"StartButton","properties":{"text":"Start"}}]}'
godot-ai-cli ui set-anchor-preset --path /MainMenu/Menu --preset center --resize-mode minsize
godot-ai-cli ui set-text --path /MainMenu/Menu/StartButton --text "Start Game"   # update one control's text
# Theme as a reusable resource:
godot-ai-cli theme create --path res://ui/main_theme.tres
godot-ai-cli theme set-color --theme-path res://ui/main_theme.tres --class-name Button --name font_color --value '{"r":1,"g":1,"b":1,"a":1}'
godot-ai-cli theme set-font-size --theme-path res://ui/main_theme.tres --class-name Label --name font_size --value 32
godot-ai-cli theme set-stylebox-flat --theme-path res://ui/main_theme.tres --class-name Button --name normal --bg-color '{"r":0.2,"g":0.2,"b":0.3,"a":1}' --corners '{"top_left":8,"top_right":8,"bottom_left":8,"bottom_right":8}'
godot-ai-cli theme apply --node-path /MainMenu --theme-path res://ui/main_theme.tres
# Per-node override (no theme resource involved). --fresh starts from an EMPTY
# StyleBoxFlat, so nothing the patch does not mention is inherited:
godot-ai-cli theme stylebox-override --path /MainMenu/Menu/StartButton --slot normal --patch '{"bg_color":{"r":0.2,"g":0.2,"b":0.3,"a":1}}' --fresh
godot-ai-cli scene save
```

Verify: `node get-children --path /MainMenu`, and visually with `editor screenshot --source viewport_2d` (windowed editor only). `theme stylebox-override` patches the node's RESOLVED stylebox for a slot, so a `corner_radius_*` / `content_margin_*` the patch omits is inherited from the theme silently — pass `--fresh` for pixel-art UI that must not inherit them (it starts from an empty `StyleBoxFlat` and stops consulting the theme, so an unknown slot is not an error either). `overrode_existing` in the response is about the node, not about the theme base.

## 3. Animation

```bash
godot-ai-cli animation player-create --parent-path /Level1 --name AnimationPlayer
# Compact tween-list form for simple clips:
godot-ai-cli animation create-simple --player-path /Level1/AnimationPlayer --name spawn --length 0.5 \
  --tweens '[{"target":"Player","property":"scale","from":{"x":0,"y":0,"z":0},"to":{"x":1,"y":1,"z":1},"duration":0.5}]'
# Or explicit property tracks for full control:
godot-ai-cli animation create --player-path /Level1/AnimationPlayer --name idle --length 1.0 --loop-mode loop
godot-ai-cli animation add-property-track --player-path /Level1/AnimationPlayer --animation-name idle \
  --track-path 'Player:position:y' --keyframes '[{"time":0,"value":1.0},{"time":0.5,"value":1.2},{"time":1.0,"value":1.0}]'
godot-ai-cli animation validate --player-path /Level1/AnimationPlayer --animation-name idle
godot-ai-cli animation play --player-path /Level1/AnimationPlayer --animation-name idle
```

Presets exist for common motions: `animation preset-fade|preset-pulse|preset-shake|preset-slide`. Their `--target-path` takes the same scene-root-absolute node path as every other op (slide/shake/pulse accept Control, Node2D, or Node3D targets; fade needs a `modulate` property — Control/Node2D/Sprite3D only):

```bash
godot-ai-cli animation preset-shake --player-path /Level1/AnimationPlayer --target-path /Level1/Player --duration 0.3
```

(`--track-path` and tween `target` keys are different: they are animation-track paths relative to the AnimationPlayer's root_node, e.g. `Player:position:y` or `Player`.) Verify structure with `animation list --player-path ...` and `animation get`.

Bezier curves, audio tracks and resource subproperty tracks (v4.5.0+):

- `animation add-bezier-track --player-path /Level1/AnimationPlayer --animation-name move --track-path 'Player:position:x' --keyframes '[{"time":0,"value":0,"out_handle":[0.3,1.5]},{"time":1,"value":10,"in_handle":[-0.3,-1.5]}]'` — `track_path` must resolve to a float component (`Node:position:x`, not `Node:position` which is a Vector3); keys allow only `time`, `value` and optional `in_handle`/`out_handle` `[sec_offset, val_offset]` (`in` sec ≤0, `out` sec ≥0).
- `animation add-audio-track --player-path /Level1/AnimationPlayer --animation-name voice --target-node-path AudioCue --keyframes '[{"time":0,"stream_path":"res://sfx/line1.wav","start_offset":0.0,"end_offset":0.0}]'` — `target_node_path` is relative to `root_node` (no leading `/`, no `:`) pointing to an `AudioStreamPlayer`/`2D`/`3D`; `stream_path` must be an imported `res://` `AudioStream` in EditorFileSystem; keys have NO `volume` field.
- `animation add-property-track` and `animation create-simple` also animate properties of a node's assigned resources via subpaths such as `material_override:albedo_color` or `material_override:albedo_color:a` (keys coerced to the target type; upstream #1274). Security note (#1316 pre-release hardening): track paths and preset targets must resolve inside the edited scene — absolute track paths, `script`/`resource_path`/`resource_name`/`resource_local_to_scene`/`resource_scene_unique_id` and file-path-hinted properties are refused so playing an animation in the editor cannot write them without undo.

## 4. Run the GDScript test suites

Scene-dependent suites read nodes under the project's main scene (upstream design: the plugin's runner annotates results with `edited_scene` and a `scene_warning` when it differs from `application/run/main_scene`). Open the main scene BEFORE running, or dozens of suites report phantom failures:

```bash
godot-ai-cli project settings-get --key application/run/main_scene    # discover the main scene
godot-ai-cli scene open --path res://main.tscn                        # substitute your main scene
godot-ai-cli test run                                                  # budget: 300s — set a long shell timeout
godot-ai-cli test run --suite test_animation --test-name test_fade    # narrow when iterating
godot-ai-cli test results-get                                          # re-read the last run
```

Read the summary fields: `suite_count`, `total`, `passed`, `failed`, `skipped`, `assertions` (Σ per-test `assertion_count`, no `--verbose` needed), `duration_ms`, `load_errors`, `edited_scene`, `scene_warning`, `game_status`, `play_state_warning`. Note `load_errors`, `scene_warning` and `play_state_warning` are OMITTED from the payload when empty — absence means "none", not "forgot to check" (`edited_scene` and `game_status` are always present, `""`/`active:false` when idle). `game_status.active:true` means a game run is live in this session: suites that assert the no-game precondition (editor/project/manual_play_adoption) fail deterministically — `project stop` and re-run, or pass `--require-idle-session` to refuse up front with `EDITOR_NOT_READY/EDITOR_PLAYING`. Suites are discovered RECURSIVELY under `res://tests/` (#1233): `test_*.gd` scripts that subclass `McpTestSuite`, skipping hidden dirs, `.gdignore` dirs and symlinked dirs; non-suite/broken `test_*.gd` scripts and duplicate `suite_name()` values land in `load_errors` with their paths (duplicate errors name both files). A run aborted mid-way returns `TEST_RUN_TIMEOUT` with partial results retrievable via `test results-get`.

## 5. Run the game and drive it with input

```bash
godot-ai-cli project run --mode main          # autosaves in-memory edits by default
godot-ai-cli game get-scene-tree --depth 4    # the RUNNING game's tree, not the edited scene
godot-ai-cli game get-ui-elements
godot-ai-cli game input-action --action move_right --pressed true    # project input actions
godot-ai-cli game input-key --key Space                              # raw key by keycode (release: --pressed=false)
godot-ai-cli game input-key --unicode 中                              # unicode codepoint by char (or decimal: --unicode 20013)
godot-ai-cli game type-text --text 'Hello中文' --submit                 # IME-style text into focused Control (+ Enter)
godot-ai-cli game ui-activate --node-path /MainMenu/Menu/StartButton  # press a Button directly (emits its pressed signal)
godot-ai-cli game input-sequence --steps '[{"at_frame":0,"action":"move_right","pressed":true},{"at_frame":30,"action":"move_right","pressed":false}]' --settle-frames 10
godot-ai-cli game input-state               # what is currently pressed
godot-ai-cli editor eval --code 'print(get_tree().current_scene.name)'   # GDScript inside the running game
godot-ai-cli project stop
```

`game input-sequence` drives the game one frame per step (30s budget). For text entry prefer `game type-text` (or `game input-key --unicode <char-or-codepoint>` for single keys): CJK/emoji go through unicode-only `InputEventKey` events (IME-style, `keycode=KEY_NONE`), ASCII sets both keycode and unicode. **Always assert `data.sent` inside the JSON result**: plugin content refusals (empty/`>4096` chars, forbidden control chars, multi-char `--unicode ab`, surrogate or out-of-range codepoint) come back as exit **0** with `status:"ok"` and `data.sent:false` + `data.error`, whereas CLI-side pair validation on `input-key` (`--key` or non-zero `--unicode` required; `--unicode` accepts decimal strings like `65` normalized to int or single chars like `中` sent as string) fails locally with exit 1 `INVALID_PARAMS`. Focus the target `LineEdit`/`TextEdit` first (click with `game input-mouse` or `grab_focus()`) and check `data.focus_owner` — when `focus_owner` is `""`, script `_input` sees the events but text controls insert nothing. After `--submit` (Enter), Godot's `LineEdit.keep_editing_on_text_submit=false` exits editing mode even if focus owner is unchanged: re-focus (`release_focus()` + `grab_focus()` via `editor eval`) before typing more. None of these `game_command` ops can run inside `batch execute` (they are `FORBIDDEN_SUBCOMMANDS` — call them directly). Runtime profiling of a running game uses `game profiler-start --profilers '["scripts"]'` → `game profiler-status` / `game profiler-get --top-n 20` → `game profiler-stop` (needs an attached debugger session; `game profiler-stop` preserves data for `profiler-get` and is idempotent). `game input-action` only reaches `Input.is_action_*` consumers — it synthesizes no InputEvent, so GUI Controls never see it (`sent:true` is not a click). To drive UI use `game input-key` (a real key event the focused Control consumes as `ui_accept`), `game input-mouse` (a real click at canvas coordinates), or `game ui-activate --node-path <Control>` to emit a specific Button's `pressed` signal directly (`toggled` too when the button is a toggle); omit `--node-path` to activate the current GUI focus owner. `ui-activate` refuses with a structured `activated:false` + `reason` (`not_found` / `not_a_control` / `no_focus_owner` / `disabled` / `not_visible` / `unsupported_control`) instead of pretending to click, and it works on a paused dialog: the signal is emitted directly, so a handler behind `PROCESS_MODE_WHEN_PAUSED` still runs. A Control that is not a BaseButton (a Slider, a LineEdit) still needs `input-key` / `input-mouse`. `editor eval` failures are attributed: `EVAL_COMPILE_ERROR` / `EVAL_RUNTIME_ERROR` / `EVAL_GAME_NOT_READY` / `EVAL_HUNG` / `EVAL_RESULT_TOO_LARGE` — see references/troubleshooting.md. Since v4.6.2 a syntax error is precompiled in the editor process first and returns `EVAL_COMPILE_ERROR` (`error.data` with `code_echo`/`parse_errors` `{text,path,line}`/`hint`/`game_status`) in ~0.07s WITHOUT breaking or freezing the game; `project continue` is NOT needed on that path. Only game-side runtime errors (`EVAL_RUNTIME_ERROR`) still break and auto-resume the bound debugger session (`error.data.prints` carries pre-failure prints when `--echo-prints` is passed). `$Node` references like `$Player.position` and `--echo-prints` work across precompile and execution.

## 6. Windowed screenshot verification loop

Requires a headed editor (`launch` without `--headless`). Loop after visual mutations:

```bash
godot-ai-cli editor screenshot                                  # 3D viewport, longest edge 640px
godot-ai-cli editor screenshot --source viewport_2d             # 2D viewport
godot-ai-cli editor screenshot --source cinematic --view-target /Level1/MainCamera --coverage
godot-ai-cli editor screenshot --source game                    # framebuffer of the RUNNING game (allowed while playing)
godot-ai-cli editor viewport-overlays                           # read {show_grid, show_gizmos, global_grid_enabled} first
godot-ai-cli editor screenshot --render-mode unshaded           # 3D viewport unshaded capture (restores debug_draw after)
godot-ai-cli editor screenshot --show-grid=false --show-gizmos=false  # tri-state overlay override for this capture only
godot-ai-cli editor screenshot --orthographic-view top --view-target /Level/Props   # top ortho view framing a Node3D target
```

The response embeds the image by default (`--include-image true`, `--max-resolution 640`). An empty capture comes back as `EDITOR_NOT_READY` with `sub_code: EDITOR_VIEWPORT_EMPTY`, `retryable: false` — that is the headless signature; do not retry-loop it, relaunch windowed. A 3D-source screenshot against a 2D-rooted scene fails with `EDITOR_VIEWPORT_NOT_3D`.

The four v4.6.2 viewport screenshot flags (`--render-mode normal|unshaded`, `--orthographic-view top|bottom|front|back|left|right|custom`, `--show-grid`, `--show-gizmos`) ALL require `--source viewport` and `coverage=false` (mismatched `source`/`coverage`/`fov`/`view_target` combinations fail with `VALUE_OUT_OF_RANGE` or `MISSING_REQUIRED_PARAM`, never silently ignored). `--show-grid`/`--show-gizmos` are tri-state: omit to keep editor setting, pass `--show-grid=false` (or `--show-grid false`) or `=true` to override for ONE capture. Overrides touch only camera `cull_mask` and viewport `debug_draw` temporarily and are restored right after the frame is drawn — the editor's View menu items are never changed (`editor viewport-overlays` before and after returns identical values). `--show-grid=true` requires `global_grid_enabled:true` from `editor viewport-overlays` (else `EDITOR_NOT_READY` with `sub_code` `"EDITOR_VIEWPORT_UNAVAILABLE"`, `retryable:false`, and `hint` telling you to enable View Grid in the main 3D toolbar). `--orthographic-view` requires non-empty `--view-target`, forbids `--fov` (even inside `--params`), and named views (`top`..`right`) forbid `--elevation`/`--azimuth` while `custom` requires both (`--elevation` `-90..90`, `--azimuth` finite degrees). Also on `viewport_2d`, `--view-target <Control or Sprite2D>` frames that 2D node even when the 2D view is panned away.

## 7. Headless CI session

Headless is for build/verify/test automation that never looks at pixels:

```bash
godot-ai-cli launch --project . --headless --wait 90 --http-port 18100 --ws-port 19600
# launch recorded the ports, so later commands find this daemon without --http-port:
godot-ai-cli scene open --path res://main.tscn
godot-ai-cli test run
godot-ai-cli scene get-hierarchy
godot-ai-cli logs read --source all --count 100
godot-ai-cli stop
```

Caveats: screenshots always fail (`EDITOR_VIEWPORT_EMPTY`); newly written scripts need `filesystem scan` (or `filesystem reimport` for assets) before the editor sees them — the script ops' responses say so via diagnostics, and `[write]` ops are held/refused while scan readiness is `importing` until script classes finish registering (`ScanSettleTracker`, up to ~8s bridge hold then `EDITOR_NOT_READY` / `sub_code` `EDITOR_IMPORTING` / `retryable:true`); `--wait 90`+ because cold editor startup plus import on CI is slow; custom ports keep a CI job from colliding with a developer session on 8000/9500. Port rules for parallel jobs on one machine: ① all jobs share one per-user `last-daemon.json`, so pass `--http-port <N>` explicitly on EVERY op (including `status`/`stop` — explicit flag always wins over the record); ② since 3.2.9 launch pins ports PER PROJECT in `<project>/.godot/godot_ai_ports.json` (never in global EditorSettings), so different projects on different custom ports coexist without `SETTINGS_OVERRIDE_ACTIVE` (that code is legacy pre-3.2.9 leftovers only — `stop --http-port <N>` cleans old global backups); ③ because the pin file lives inside each project and scene edits touch that project's files, parallel jobs on DIFFERENT ports must run against SEPARATE project checkouts/copies, never the same working tree — several jobs MAY still share one custom-port daemon on separate projects (pin with `--session` / `session activate`). Fully local offline commands (`image palette`/`probe`/`grid-detect`/`cells`/`view`/`find-color`, `tilemap dump`/`render`/`find-by-color`, `filesystem snapshot`/`changed`, `script run`) do not need a daemon and offline ones such as `image grid-detect` do not accept `--http-port`.

## 8. Catch collateral file rewrites

Saving is never a single-file write: the editor re-serializes the scene AND every resource it holds, which is how hand-written comments disappear from an unrelated `.tres` and why a diff-scoped review cannot see the damage. Two channels answer "what did that write actually touch", neither needs a daemon:

```bash
# 1) Per-call receipts — a save names exactly what IT wrote:
godot-ai-cli scene save
#   → {"path":"res://levels/level1.tscn","written_paths":["res://levels/level1.tscn"],
#      "resaved_resources":["res://ui/main_theme.tres"],...}
#   project run reports the same pair for its autosave window (--autosave, default true).

# 2) Whole-project diff around any batch of ops (local, no editor):
godot-ai-cli filesystem snapshot --tag before-batch --project .
#   ... the mutation batch (scene save, node set-property, resource set-property, ...)
godot-ai-cli filesystem changed --tag before-batch --project .
#   → {"changed":[{"path":"res://ui/main_theme.tres","status":"modified",
#                  "sha_before":"...","sha_after":"..."}],"added":[],"removed":[],
#      "scanned":N,"ignored_count":M,...}
```

`written_paths` are the files the call wrote on purpose; anything in `resaved_resources` is collateral — review it before committing. Both lists are size+mtime based (second-granular mtimes) and PARTIAL when `write_track_truncated:true` is present, so use the snapshot diff when you need a provable answer: `filesystem changed` decides on content alone (a file rewritten with identical bytes is not reported even though its mtime moved), needs no git (untracked and git-ignored files are covered), and counts its walk exclusions in `ignored_count` (`.godot/` and `.git/` at any depth, plus root-level `.mono/` `bin/` `obj/` `.vs/` `.idea/`). Snapshots live in `<project>/.godot/godot_ai_snapshots/<tag>.json`; `--tag` takes one snapshot name per baseline, and `filesystem changed` writes nothing.
