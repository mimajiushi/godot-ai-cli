package ops

// signalOps: signal introspection and wiring.
func signalOps() []OpSpec {
	return []OpSpec{
		{
			Domain: "signal", Name: "list", PluginCommand: "list_signals",
			Summary: "List a node's signals",
			Timeout: DefaultTimeout,
			Params: []ParamSpec{
				ps("path", "path", true, "", "Scene path of the node"),
				pb("include-editor", "include_editor", false, "false", "Include editor-internal connections"),
			},
		},
		{
			Domain: "signal", Name: "connect", PluginCommand: "connect_signal",
			Summary: "Connect a signal to a target method",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("path", "path", true, "", "Scene path of the emitting node"),
				ps("signal", "signal", true, "", "Signal name"),
				ps("target", "target", true, "", "Scene path of the target node"),
				ps("method", "method", true, "", "Method name on the target"),
			},
		},
		{
			Domain: "signal", Name: "disconnect", PluginCommand: "disconnect_signal",
			Summary: "Disconnect a signal from a target method",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("path", "path", true, "", "Scene path of the emitting node"),
				ps("signal", "signal", true, "", "Signal name"),
				ps("target", "target", true, "", "Scene path of the target node"),
				ps("method", "method", true, "", "Method name on the target"),
			},
		},
	}
}

// inputMapOps: project input actions and event bindings.
func inputMapOps() []OpSpec {
	return []OpSpec{
		{
			Domain: "input-map", Name: "list", PluginCommand: "list_actions",
			Summary: "List project input actions and their bindings",
			Timeout: DefaultTimeout,
			Params: []ParamSpec{
				pb("include-builtin", "include_builtin", false, "false", "Include Godot's built-in ui_* actions"),
				ps("action", "action", false, "", "Only list actions whose name matches this glob, e.g. move_*"),
			},
		},
		{
			Domain: "input-map", Name: "add-action", PluginCommand: "add_action",
			Summary: "Add an input action (fails if it exists)",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("action", "action", true, "", "Action name"),
				pf("deadzone", "deadzone", false, "0.5", "Analog deadzone"),
			},
		},
		{
			Domain: "input-map", Name: "ensure-action", PluginCommand: "ensure_action",
			Summary: "Add an input action if missing (idempotent)",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("action", "action", true, "", "Action name"),
				pf("deadzone", "deadzone", false, "0.5", "Analog deadzone"),
			},
		},
		{
			Domain: "input-map", Name: "remove-action", PluginCommand: "remove_action",
			Summary: "Remove an input action and its bindings",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("action", "action", true, "", "Action name"),
			},
		},
		{
			Domain: "input-map", Name: "bind-event", PluginCommand: "bind_event",
			Summary: "Bind an input event to an action (fails on duplicates)",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("action", "action", true, "", "Action name"),
				ps("event-type", "event_type", true, "", "key | mouse_button | joy_button | joy_axis"),
				ps("keycode", "keycode", false, "", "Godot keycode for event-type=key, e.g. A, Space, F1"),
				pi("button", "button", false, "", "Button index for mouse_button (1=left) / joy_button"),
				pi("axis", "axis", false, "", "JoyAxis index for joy_axis, e.g. 0 = left stick X"),
				pf("axis-value", "axis_value", false, "", "Axis value for joy_axis (default 1.0 plugin-side)"),
				pb("ctrl", "ctrl", false, "", "Require Ctrl for event-type=key"),
				pb("alt", "alt", false, "", "Require Alt for event-type=key"),
				pb("shift", "shift", false, "", "Require Shift for event-type=key"),
			},
		},
		{
			Domain: "input-map", Name: "ensure-binding", PluginCommand: "ensure_binding",
			Summary: "Bind an input event if not already bound (idempotent)",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("action", "action", true, "", "Action name"),
				ps("event-type", "event_type", true, "", "key | mouse_button | joy_button | joy_axis"),
				pf("deadzone", "deadzone", false, "0.5", "Analog deadzone"),
				ps("keycode", "keycode", false, "", "Godot keycode for event-type=key, e.g. A, Space, F1"),
				pi("button", "button", false, "", "Button index for mouse_button (1=left) / joy_button"),
				pi("axis", "axis", false, "", "JoyAxis index for joy_axis, e.g. 0 = left stick X"),
				pf("axis-value", "axis_value", false, "", "Axis value for joy_axis (default 1.0 plugin-side)"),
				pb("ctrl", "ctrl", false, "", "Require Ctrl for event-type=key"),
				pb("alt", "alt", false, "", "Require Alt for event-type=key"),
				pb("shift", "shift", false, "", "Require Shift for event-type=key"),
			},
		},
	}
}

// autoloadOps: project autoload singletons.
func autoloadOps() []OpSpec {
	return []OpSpec{
		{
			Domain: "autoload", Name: "list", PluginCommand: "list_autoloads",
			Summary: "List the project's autoload singletons",
			Timeout: DefaultTimeout,
		},
		{
			Domain: "autoload", Name: "add", PluginCommand: "add_autoload",
			Summary: "Register an autoload singleton",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("name", "name", true, "", "Autoload name"),
				ps("path", "path", true, "", "res:// path of the script or scene"),
				pb("singleton", "singleton", false, "true", "Register as a singleton"),
			},
		},
		{
			Domain: "autoload", Name: "remove", PluginCommand: "remove_autoload",
			Summary: "Remove an autoload",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("name", "name", true, "", "Autoload name"),
			},
		},
	}
}

// gameOps: introspect and drive the RUNNING game. game_command 子操作经 WrapOp 包装
// （{"op": ..., "params": {...}}）；profiler_* 与 debug-control 走各自独立的插件命令。
func gameOps() []OpSpec {
	return []OpSpec{
		{
			Domain: "game", Name: "get-scene-tree", PluginCommand: "game_command", WrapOp: "get_scene_tree",
			Summary: "Scene tree of the running game",
			Timeout: GameTimeout,
			Params: []ParamSpec{
				pi("depth", "depth", false, "10", "Maximum depth below the root"),
				ps("root-path", "root_path", false, "", "Subtree root (default: game root)"),
				ps("name", "name", false, "", "Only include nodes whose name matches this glob (non-matching subtrees are still traversed; hits carry full paths)"),
			},
		},
		{
			Domain: "game", Name: "get-node-info", PluginCommand: "game_command", WrapOp: "get_node_info",
			Summary: "Property snapshot of a node in the running game",
			Timeout: GameTimeout,
			Params: []ParamSpec{
				ps("path", "path", true, "", "Node path in the running game"),
				pb("include-properties", "include_properties", false, "true", "Include the property dump"),
				pj("fields", "fields", false, `JSON array of property names to keep in the properties dump, e.g. ["position","visible"] (unresolved names are reported in unknown_fields)`),
			},
		},
		{
			Domain: "game", Name: "get-ui-elements", PluginCommand: "game_command", WrapOp: "get_ui_elements",
			Summary: "UI element tree of the running game",
			Timeout: GameTimeout,
			Params: []ParamSpec{
				ps("root-path", "root_path", false, "", "Subtree root (default: game root)"),
				pb("include-hidden", "include_hidden", false, "false", "Include hidden controls"),
				pb("include-disabled", "include_disabled", false, "true", "Include disabled controls"),
				pi("max-depth", "max_depth", false, "10", "Maximum depth below the root"),
			},
		},
		{
			Domain: "game", Name: "input-key", PluginCommand: "game_command", WrapOp: "input_key",
			Summary: "Send a key press/release to the running game",
			Timeout: GameTimeout,
			ResponseNote: `On success: {"sent": true, "key": <key name string>, "pressed": bool, "unicode": <int codepoint, ONLY when a unicode param was passed>, "source": "game", "op": "input_key"}. ` +
				`Plugin-level input failures are returned INSIDE a successful "status":"ok" data envelope (NOT as an error code and exit 0 on stdout): {"sent": false, "error": "<reason>", "source": "game", "op": "input_key"} — always check data.sent! ` +
				`Causes of sent:false include unknown --key name (OS.find_keycode_from_string returns KEY_NONE), a multi-character --unicode string ("unicode string must be a single character"), non-integer numeric unicode, or out-of-range/surrogate codepoint. ` +
				`Only not-running game (EDITOR_NOT_READY with sub_code="EDITOR_GAME_NOT_RUNNING") or game_command failures (e.g. malformed op params JSON -> INTERNAL_ERROR with sub_code="GAME_REPORTED_ERROR") use the error envelope.`,
			DocNote: "`--key` and `--unicode` are conditionally required as a pair (validated in the CLI AFTER merging `--params-file` and `--params` so values supplied via `--params` count): at least one of non-empty `key` or a usable `unicode` (a non-empty single/multi character string or an integer codepoint > 0) must be present. " +
				"Passing neither, or only `--unicode 0` / `--params '{\"unicode\":0}'` with an empty/absent `--key`, fails CLI-side with `INVALID_PARAMS` (\"game input-key needs --key or a non-zero --unicode ...\") without calling the daemon. " +
				"`--unicode` normalization: if its value is a string (from `--unicode` or `--params`), `strconv.Atoi(TrimSpace(s))` is attempted first — decimal integer strings like `\"65\"` or `\" 20013 \"` are sent on the wire as an integer codepoint `int`, while non-numeric strings (`\"中\"`, `\"A\"`, `\" \"`) are sent unchanged for the plugin's `_resolve_unicode_param` to convert via `unicode_at(0)` (it requires exact length 1). Numeric `unicode` given via `--params` (JSON numbers arrive as `float64`) is kept in its original numeric type, never stringified. " +
				"Plugin `_resolve_unicode_param` accepts integer codepoints in `1..0x10FFFF` excluding UTF-16 surrogates `0xD800..0xDFFF` (codepoint `0` is accepted by the plugin only together with a valid `--key`); a non-empty multi-character string such as `--unicode ab` without `--key` passes the CLI's non-empty check and is reported by the plugin as `sent:false` in `data`. " +
				"Sends ONE `InputEventKey` via `_parse_mcp_input` + `Input.flush_buffered_events()` with `keycode=physical_keycode=key_label` from `OS.find_keycode_from_string(key)` (or `KEY_NONE` when only `unicode` is given), `ev.unicode=codepoint`, `pressed` (`Default \"true\"`, sent unless overridden) and `echo` (`Default \"false\"`, omitted unless true/set). " +
				"Press and release are separate calls: pass `--pressed=false` or `--pressed false` to release. When both `--key` and `--unicode` are given and `--key` is non-empty, keycode comes from `--key` while `ev.unicode` is set to the resolved codepoint. " +
				"Because it wraps `game_command` (deferred), `input_key` cannot run inside `batch execute` (`FORBIDDEN_SUBCOMMANDS`).",
			HelpNote: "Pass --key, --unicode (single char or decimal codepoint), or both; --key may be omitted only with a non-zero --unicode. Values already present in --params/--params-file count toward this check. Explicit --unicode 0 with no --key is rejected CLI-side. Both --pressed=false and --pressed false work; always check response data.sent because plugin key/unicode errors arrive inside status=ok data.",
			Params: []ParamSpec{
				ps("key", "key", false, "", "Key name, e.g. Space, A, Escape (required unless --unicode is a non-zero codepoint / single char)"),
				pb("pressed", "pressed", false, "true", "true = press, false = release"),
				pb("echo", "echo", false, "false", "Mark the event as an echo"),
				ps("unicode", "unicode", false, "", "Unicode character (e.g. 中, A) or decimal codepoint integer (e.g. 20013, 65); normalized to int codepoint when numeric string; non-zero value allows omitting --key"),
			},
		},
		{
			Domain: "game", Name: "input-mouse", PluginCommand: "game_command", WrapOp: "input_mouse",
			Summary: "Send a mouse event to the running game",
			Timeout: GameTimeout,
			// fork 补丁：合成事件不进 viewport 鼠标状态，返回值里明说
			ResponseNote: `Synthetic events do NOT enter the viewport mouse state — the payload carries "affects_mouse_position": false and get_global_mouse_position() is unchanged. To actually move the aim use game input-warp; read back with game get-mouse.`,
			Params: []ParamSpec{
				ps("event", "event", true, "", "button | motion"),
				pj("position", "position", false, `JSON {"x":..,"y":..} position`),
				ps("button", "button", false, "left", "left | right | middle | wheel_up | wheel_down"),
				pb("pressed", "pressed", false, "true", "true = press, false = release"),
				pj("buttons", "buttons", false, `Motion only: JSON array overriding held buttons for this event, e.g. ["left","right"]`),
			},
		},
		{
			// fork 补丁（game_helper.gd input_warp）：鼠标瞄准类玩法的真实鼠标控制
			Domain: "game", Name: "input-warp", PluginCommand: "game_command", WrapOp: "input_warp",
			Summary:      "Warp the OS mouse cursor so the game's aim actually follows (Input.warp_mouse + coordinate echo)",
			Timeout:      GameTimeout,
			ResponseNote: `Echoes all three coordinate spaces: mouse_window (window client pixels — what Input.warp_mouse takes), mouse_canvas (viewport/stretch space), mouse_world (what get_global_mouse_position() returns). clamped:true + actual position when the OS clamped the warp (target outside window/screen).`,
			Params: []ParamSpec{
				pj("position", "position", true, `JSON {"x":..,"y":..} target position`),
				ps("space", "space", false, "window", "Coordinate space of --position: window (client pixels) | canvas (viewport/stretch) | world (game world)"),
			},
		},
		{
			// fork 补丁（game_helper.gd get_mouse）：瞄准到位自检
			Domain: "game", Name: "get-mouse", PluginCommand: "game_command", WrapOp: "get_mouse",
			Summary:      "Read the current mouse position in window/canvas/world coordinate spaces",
			Timeout:      GameTimeout,
			ResponseNote: `Returns mouse_window / mouse_canvas / mouse_world — use after input-warp (or during play) to verify the aim is where the script intends.`,
		},
		{
			// fork 补丁（game_helper.gd node_screen_rect）：节点在画布/截图两套
			// 像素坐标系里的只读查询，与 editor screenshot --coords canvas 对齐。
			// rect_kind 记录 canvas_rect 的来源：能力分派后「包围盒」与「退化原点」
			// 两种结果形状相同，调用方必须靠该字段区分，不能把零尺寸当成 0×0 节点。
			Domain: "game", Name: "node-screen-rect", PluginCommand: "game_command", WrapOp: "node_screen_rect",
			Summary:      "Resolve a node's on-screen rectangle in both canvas and captured-image pixel spaces",
			Timeout:      GameTimeout,
			ResponseNote: `{"found","path","rect_kind","canvas_rect":[x,y,w,h],"image_rect":[x,y,w,h],"scale":[sx,sy]}; rect_kind says how canvas_rect was derived — "bounds" (the CanvasItem implements get_rect, e.g. Control/Sprite2D, so canvas_rect is its real on-canvas bounding box) or "origin_only" (the CanvasItem has no get_rect and no intrinsic size, e.g. Node2D/CharacterBody2D/Line2D, so canvas_rect is Rect2(transform origin, ZERO) — the exact position with an explicitly zeroed size, never a fabricated rectangle). canvas_rect is in game-canvas coordinates (the space get_global_transform_with_canvas() reports), image_rect is the same rectangle multiplied by scale into the pixels of an editor screenshot --source game capture — feed image_rect to --region/--assert in image space, or canvas_rect with --coords canvas.`,
			DocNote:      "Read-only counterpart of `editor screenshot --coords canvas`: ask the game where a node actually is instead of converting a coordinate by hand. Non-CanvasItem nodes answer found:false with an error note.",
			Params: []ParamSpec{
				ps("path", "path", true, "", "Node path in the running game (a CanvasItem, e.g. /root/Game/Player)"),
			},
		},
		{
			Domain: "game", Name: "input-gamepad", PluginCommand: "game_command", WrapOp: "input_gamepad",
			Summary: "Send a gamepad event to the running game",
			Timeout: GameTimeout,
			Params: []ParamSpec{
				pi("device", "device", false, "0", "Gamepad device id"),
				ps("control", "control", false, "button", "button | axis"),
				pi("index", "index", false, "0", "Button or axis index"),
				pb("pressed", "pressed", false, "true", "true = press, false = release"),
				pf("value", "value", false, "0.0", "Axis value for control=axis"),
			},
		},
		{
			Domain: "game", Name: "input-action", PluginCommand: "game_command", WrapOp: "input_action",
			Summary: "Press/release an input action in the running game",
			Timeout: GameTimeout,
			// fork 补丁（需求 R-4①）：delivery=action_state 的适用边界必须写在 help 里，
			// 否则调用方会以为 sent:true 已经"点到了按钮"（实测暂停态的 AcceptDialog
			// 按钮完全无反应）。
			ResponseNote: `{"sent","action","pressed","strength","delivery":"action_state"}` +
				` — delivery=action_state means the action state was set through Input.action_press/release: it is visible to Input.is_action_pressed-style consumers only and produces NO InputEvent.`,
			// HelpNote 是同一口径的短版，只进 `--help`（需求 R-4① 的原文要求：
			// 「在 game input-action --help 里加一句」）。DocNote 是长版、只进
			// commands.md，两者各自服务一个面，别把长版灌进 help 淹没其它说明。
			HelpNote: "delivery=action_state only reaches `Input.is_action_*` consumers — no InputEvent is produced, so GUI Controls/Windows never see it and a Button or menu entry cannot be clicked with it (the reply still says `sent:true`). To drive UI use `game input-key` (a real key event), `game input-mouse` (a real click), or `game ui-activate` to press a specific Button directly.",
			DocNote:  "Only reaches `Input.is_action_*` consumers (player movement, shooting, action held/pressed polls). It produces no InputEvent, so GUI Controls/Windows never see it and a button or menu entry cannot be clicked with it — even though the reply says `sent:true`. To drive UI use `game input-key` (a real key event, e.g. `--key Enter`, which the focused Control consumes as ui_accept) or `game input-mouse` (a real click at canvas coordinates), or `game ui-activate` to press a specific Button directly.",
			Params: []ParamSpec{
				ps("action", "action", true, "", "Input action name"),
				pb("pressed", "pressed", false, "true", "true = press, false = release"),
				pf("strength", "strength", false, "1.0", "Action strength (analog)"),
			},
		},
		{
			// fork 补丁（需求 R-4②）：GUI 激活的原子操作——对指定 Control（缺省当前
			// 焦点控件）激活，省掉"按键事件要先把焦点摆对"这一步。
			Domain: "game", Name: "ui-activate", PluginCommand: "game_command", WrapOp: "ui_activate",
			Summary: "Activate a Button in the running game (emits its pressed/toggled signals)",
			Timeout: GameTimeout,
			ResponseNote: `{"activated","control_path","signal","type","toggled"}` +
				` — activated:true plus the signal actually emitted ("pressed", plus "toggled" when the button is a toggle); on refusal the payload is {"activated":false,"reason","control_path","hint"} with reason in not_found / not_a_control / no_focus_owner / disabled / not_visible / unsupported_control.`,
			DocNote: "The UI counterpart of `game input-action`: it does not synthesize an event, it emits the target Button's own `pressed` signal (and flips `button_pressed` + emits `toggled` when `toggle_mode` is on), so a paused `AcceptDialog` OK button can be exercised in one call. `--node-path` names the Control in the running game (same path form as `game get-scene-tree`); omit it to use the current GUI focus owner. Refused — with a structured `activated:false` payload rather than a signal attempt — for a missing node, a non-Control, a disabled or hidden button, or a Control that is not a BaseButton (those need `game input-key` / `game input-mouse`). Note that a `Control.set_process_mode(PROCESS_MODE_WHEN_PAUSED)` dialog's handler still runs: emitting the signal calls the connected method directly.",
			Params: []ParamSpec{
				ps("node-path", "node_path", false, "", "Node path of the Control (default: current GUI focus owner)"),
			},
		},
		{
			Domain: "game", Name: "input-sequence", PluginCommand: "game_command", WrapOp: "input_sequence",
			Summary: "Drive a frame-timed action timeline in the running game",
			Timeout: InputSequenceTimeout,
			Params: []ParamSpec{
				pj("steps", "steps", true, `JSON array of {"at_frame": N, "action": "...", "pressed": bool, "strength": f}`),
				pi("settle-frames", "settle_frames", false, "0", "Frames to settle after the last step"),
			},
		},
		{
			Domain: "game", Name: "input-state", PluginCommand: "game_command", WrapOp: "input_state",
			Summary: "Read currently pressed input actions in the running game",
			Timeout: GameTimeout,
			Params: []ParamSpec{
				pj("actions", "actions", false, "JSON array of action names (default: all)"),
			},
		},
		{
			Domain: "game", Name: "debug-draw", PluginCommand: "game_command", WrapOp: "debug_draw",
			Summary: "Toggle engine debug rendering (collision shapes, paths, navigation) in the running game",
			Timeout: GameTimeout,
			ResponseNote: `{"debug_collisions_hint","debug_paths_hint","debug_navigation_hint"} —
  the current states after applying the given flags. Pair with editor screenshot
  --source game (or editor record) to verify collision-shape fit visually.`,
			DocNote: "Debug outlines ARE included in the game framebuffer capture; a capture flagged `stale_frame` predates your change (frozen/backgrounded game), retry with a live loop.",
			Params: []ParamSpec{
				ps("collisions", "collisions", false, "", "on | off (omit to leave unchanged)"),
				ps("paths", "paths", false, "", "on | off (omit to leave unchanged)"),
				ps("navigation", "navigation", false, "", "on | off (omit to leave unchanged)"),
			},
		},
		{
			// 上游 v4 原生命令（非 game_command 包装）：走编辑器调试桥的
			// suspend/resume/next_frame/debug_status。
			Domain: "game", Name: "debug-control", PluginCommand: "game_debug_control",
			Summary: "Suspend/resume/step the running game via the editor debugger bridge",
			Timeout: GameTimeout,
			ResponseNote: `{"action","status","frames_advanced"} — debug_status reports
  whether the game is currently suspended; next_frame advances exactly one frame
  while suspended.`,
			Params: []ParamSpec{
				ps("action", "action", true, "", "suspend | resume | next_frame | debug_status"),
			},
		},
		{
			// 上游 v4.6.2 新增：开启运行中游戏的内置 profiler 采集（作用于游戏调试会话，允许 playing）。
			Domain: "game", Name: "profiler-start", PluginCommand: "profiler_start",
			Summary: "Start capturing built-in profilers of the running game via the editor debugger",
			Timeout: GameTimeout, Write: false,
			ResponseNote: `{"capturing","profilers":[...],"duration_s","frames":{"scripts","visual","monitors"},"dropped_frames","truncated","game_exited","scripts_interrupted","start_marker_lost","restarted"}` +
				` — restarted is true when a previous capture was replaced; start_marker_lost lists streams whose game-side toggle acknowledgement did not arrive within START_MARKER_TIMEOUT_MSEC(2000ms) and are recorded anyway; ` +
				`when capturing while the game is at a debugger break, an extra "game_paused":{"sub_code","message"} object is included.`,
			DocNote: "Turns on the running game's built-in profilers through `EditorDebuggerSession.toggle_profiler()` (same mechanism as the editor Profiler / Visual Profiler / Monitors panels' Start buttons) and listens on ScriptEditorDebugger's `debug_data` signal. " +
				"`profilers` (optional JSON array, omitted when not passed → plugin default `VALID_PROFILERS` = all three `[\"scripts\",\"visual\",\"monitors\"]`) must be a non-empty subset of `scripts`, `visual`, `monitors` (empty array or unknown name → `VALUE_OUT_OF_RANGE`; duplicates are deduplicated). `scripts` drives the script/server stream, `visual` drives the visual render profiler stream, `monitors` needs no toggle and also triggers a custom monitor-name request. " +
				"`max-functions` (int, default `\"128\"`, always sent at default, range `16..512` = `MIN_FUNCTIONS..MAX_FUNCTIONS` checked by plugin `_int_param`) sets the editor's per-frame max functions setting; `include-native` (bool, default false, omitted when not passed) passes `include_native` in the toggle arguments. " +
				"Session requirement: requires an ATTACHED EDITOR DEBUGGER SESSION (`_target_finder` finds the debugger plugin's bound session or an active session) — a game started via `project run` or an external game launched with `--remote-debug` to this editor (with `Keep Debug Server Open` on) qualifies; `EditorInterface.is_playing_scene()` itself is not the gate, and `Write: false` lets it run while `playing`. " +
				"Refuses with `EDITOR_NOT_READY` (`sub_code=\"EDITOR_GAME_NOT_RUNNING\"`) when no game is attached to the debugger, or `EVAL_GAME_NOT_READY` (`error.data.sub_code=\"GAME_NOT_READY_BREAK\"`) when the game is paused at a debugger break (it records no frames while broken). " +
				"Synchronous reply (returns immediately after sending toggles — no blocking wait inside the handler, so `GameTimeout` 15s comfortably exceeds the async `START_MARKER_TIMEOUT_MSEC=2000` marker/drain windows). " +
				"Starting while a capture is running restarts a fresh capture (`restarted:true`), dropping previous capture data and sending off-requests for previously marked streams; frames sent before the game's toggle acknowledgement are dropped at the gate. " +
				"Capture storage caps: at most 36000 script frames / 36000 visual render frames (~10 min at 60fps) and 3600 monitor samples (~1h); hitting a cap ends the capture and sets `truncated:true`. Game profilers switched on are tagged with meta `_godot_ai_profilers_on` so plugin teardown/reload turns them back off.",
			Params: []ParamSpec{
				pj("profilers", "profilers", false, `Optional JSON array subset of ["scripts","visual","monitors"] (default = all three); omitted when not passed`),
				pi("max-functions", "max_functions", false, "128", "Maximum script functions recorded per capture (16..512, default 128)"),
				pb("include-native", "include_native", false, "", "Include native profiler streams (scripts/visual native streams); default false"),
			},
		},
		{
			Domain: "game", Name: "profiler-stop", PluginCommand: "profiler_stop",
			Summary: "Stop capturing the running game's profilers (keeps captured data for profiler-get)",
			Timeout: GameTimeout, Write: false,
			ResponseNote: `{"capturing":false (after stop),"profilers","duration_s","frames":{"scripts","visual","monitors"},"dropped_frames","truncated","game_exited","scripts_interrupted","start_marker_lost","was_capturing","untracked_profilers_stopped"}`,
			DocNote: "Stops an active capture (`was_capturing:true`), toggles its profilers off and finishes the capture WITHOUT discarding recorded data — read it afterwards with `game profiler-get`. When no capture is active (`was_capturing:false`), it still attempts to stop profiler streams left marked on by an earlier plugin instance (`untracked_profilers_stopped` reports whether any were stopped). " +
				"Non-blocking drain: game toggle acknowledgements owed after stop are drained asynchronously over subsequent frames with a `START_MARKER_TIMEOUT_MSEC` (2s) timer fallback (protects a following start from receiving stale pre-stop frames); `GameTimeout` 15s is ample since `profiler_stop` returns synchronously. Calling stop when nothing is capturing is safe (no error). `Write: false` so it works during `playing`.",
		},
		{
			Domain: "game", Name: "profiler-status", PluginCommand: "profiler_status",
			Summary: "Read current profiler capture status without starting or stopping",
			Timeout: DefaultTimeout, Write: false,
			ResponseNote: `{"capturing","profilers","duration_s","frames":{"scripts","visual","monitors"},"dropped_frames","truncated","game_exited","scripts_interrupted","start_marker_lost"}` +
				` — plus optional "game_paused":{"sub_code","message"} when capturing while the game is paused at a debugger break; game_exited becomes true if the game exited during an active capture (captured frames remain readable).`,
			DocNote: "Pure status poll (`_status_data()` after `_check_session()`). Never toggles profilers and never fails merely because no capture has started yet (`capturing:false`, `profilers:[]`, `duration_s:0`, zeroed `frames` before the first start). `_check_session()` ends the capture cleanly and marks `game_exited:true` if the game process exited or its debug session went inactive mid-capture. Safe to poll anytime; `Write: false`.",
		},
		{
			Domain: "game", Name: "profiler-get", PluginCommand: "profiler_get",
			Summary: "Read aggregated frame timing, hot functions, render areas and monitors from a profiler capture",
			Timeout: DefaultTimeout, Write: false,
			ResponseNote: `Always returns status keys (capturing, profilers, duration_s, frames, dropped_frames, truncated, game_exited, scripts_interrupted, start_marker_lost, optional game_paused) plus: ` +
				`"frame_times":{"frame_ms","process_ms","physics_ms","script_ms"} (each stats = {"count"} when empty or {"count","avg","min","p50","p90","p99","max"} over last_frames in ms), ` +
				`"frame_cap":{"max_fps","vsync_mode","refresh_rate","cap_ms","capped"} (capped=true when p50 frame_ms sits within 0.9..1.1 of vsync cap_ms — under vsync frame_ms measures refresh wait, not pure game cost), ` +
				`"functions":[{"function","script","line","calls","self_ms","total_ms","self_ms_per_frame","total_ms_per_frame","self_ms_median","total_ms_median","calls_per_frame","frames_seen"}] (top top_n sorted descending by sort_by; averages divide by all script frames, medians over frames where the function ran), ` +
				`"servers" (map "server/function" -> average ms per script frame), ` +
				`"visual":{"cpu_ms":stats,"gpu_ms":stats,"areas":[{"path","leaf","cpu_ms","gpu_ms"}],"areas_total"} (areas sorted by cpu+gpu desc, max 200), ` +
				`"monitors" (built-in monitor name -> stats+last), "custom_monitors" (custom monitor name/id -> stats+last, max 200 per page; unnamed ones appear as custom_N), "custom_monitors_page":{"offset","total","next_offset"} (next_offset null on last page), "hardware" (dict). ` +
				`Only when per_frame=true: also "per_frame" (array of {"stream":"scripts","frame","frame_ms","process_ms","physics_ms","script_ms"} and {"stream":"visual","frame","cpu_render_ms","gpu_render_ms"} rows — script rows first, then visual rows) and "per_frame_page":{"offset","limit","total","next_offset","requires_stop"} (while still capturing, next_offset is forced to null and requires_stop is true when more rows exist).`,
			DocNote: "Summarizes the capture held in the editor's `profiler` handler. Run `game profiler-start` first on a running game (with the wanted profilers enabled) and let frames accumulate before expecting non-empty data; `game profiler-stop` first gives a stable snapshot and enables `per_frame` pagination beyond offset 0. " +
				"Note: `profiler_get` itself does NOT error when no capture session exists — it runs `_check_session()` (to settle a game exit) and summarizes whatever capture buffer is present (empty/zero summaries before the first start). " +
				"Parameter ranges (ALL five int params are validated unconditionally by plugin `_int_param` on EVERY call even when `per_frame=false` — non-whole or out-of-range values fail `WRONG_TYPE`/`VALUE_OUT_OF_RANGE`): `top_n` 1..200 (default 20, sent), `last_frames` >= 0 (`0` = all captured frames, omitted unless passed non-zero or explicitly), `per_frame_offset` >= 0 (default 0, omitted unless set; plugin rejects `per_frame_offset > 0` with `VALUE_OUT_OF_RANGE` while `capturing && per_frame` — stop capture first for stable offset pagination), `per_frame_limit` 1..2000 (default `500` = plugin `DEFAULT_PER_FRAME_LIMIT`, always sent so it never sends 0), `custom_monitors_offset` >= 0 (default 0, omitted unless set; custom monitors page size is fixed at 200). " +
				"`sort_by` must be `self` | `total` | `calls` (default `\"self\"`, always sent; other values fail `VALUE_OUT_OF_RANGE`). `per_frame` (bool, default false, omitted unless set) opts into the per-frame rows section.",
			Params: []ParamSpec{
				pi("top-n", "top_n", false, "20", "Top functions to return (1..200, default 20)"),
				ps("sort-by", "sort_by", false, "self", "Function sort key: self | total | calls (default self)"),
				pi("last-frames", "last_frames", false, "0", "Summarize timing over the last N frames (0 = all captured frames per plugin default; omitted when 0)"),
				pb("per-frame", "per_frame", false, "", "Include per-frame breakdown section in the result"),
				pi("per-frame-offset", "per_frame_offset", false, "0", "Per-frame pagination offset (>= 0; only applies with --per-frame; plugin rejects nonzero offset while capturing)"),
				pi("per-frame-limit", "per_frame_limit", false, "500", "Per-frame page size (1..2000, default 500; plugin default is 500)"),
				pi("custom-monitors-offset", "custom_monitors_offset", false, "0", "Custom monitors pagination offset (>= 0)"),
			},
		},
		{
			// 上游 v4.6.2 新增：向运行中游戏当前焦点控件模拟打字（IME 式 unicode 事件序列）。
			Domain: "game", Name: "type-text", PluginCommand: "game_command", WrapOp: "type_text",
			Summary: "Type a text string into the running game's focused control via key events",
			Timeout: GameTimeout, Write: false,
			ResponseNote: `On success: {"sent": true, "text": <input string>, "characters_typed": N, "events_sent": M, "submitted": bool, "focus_owner": "<node path or empty>", "source": "game", "op": "type_text"}. ` +
				`characters_typed counts logical characters typed (CRLF collapsed into one Enter counts as 1); events_sent = 2*(characters_typed + (1 if submitted else 0)) because every key tap pushes a press AND a release. ` +
				`focus_owner is the GUI focus owner path AFTER events are queued ("" when no Control has focus). ` +
				`Content validation failures are returned INSIDE a successful "status":"ok" data envelope (NOT an error code): {"sent": false, "error": "<reason>", "source": "game", "op": "type_text"} for empty text, text > 4096 characters, non-bool submit, or unsupported control characters — always check data.sent! ` +
				`Error envelopes occur only for missing --text key (CLI INVALID_PARAMS before send), game not running (EDITOR_NOT_READY), or malformed JSON at game_command level (INTERNAL_ERROR, sub_code="GAME_REPORTED_ERROR").`,
			DocNote: "Simulates typing a multi-character string into the running game through `InputEventKey` taps injected via `_parse_mcp_input` + `Input.flush_buffered_events()` (unlike `game input-action` which sets action state only, this produces real input events that GUI controls receive). " +
				"`text` is required and must be a non-empty string of at most 4096 characters (`MAX_TYPE_TEXT_LENGTH = 4096`, mirrored in Python `handlers/game.py`). Allowed control characters are ONLY LF (`\\n`), CR (`\\r`, with `\\r\\n` collapsed into a single Enter tap) which emit `KEY_ENTER`, and TAB (`\\t`) which emits `KEY_TAB`. Rejected with `sent:false` in `data`: other C0 controls (< 32), DEL (127), C1 controls (U+0080..U+009F), and UTF-16 surrogates (U+D800..U+DFFF). " +
				"Key mapping per printable character: printable ASCII maps to its Godot `Key` keycode (`a..z` maps to `KEY_A..KEY_Z` with `shift_pressed=false`; uppercase `A..Z` maps to `KEY_A..KEY_Z` with `shift_pressed=true` set on BOTH press and release; digits/punctuation map to their ASCII `Key` constant) AND sets `ev.unicode=cp`. Non-ASCII characters (CJK, emoji, etc.) use `keycode = KEY_NONE` (physical_keycode/key_label also KEY_NONE) with `ev.unicode = codepoint` — IME-style unicode input, matching OS IME in Godot 4 — with `shift_pressed=false`. " +
				"`submit` (bool, default false, omitted unless set) appends one extra `KEY_ENTER` press/release tap after the text when true. " +
				"Focus caveat: `_build_type_text_events` queues all events regardless of focus and reports the post-queue `viewport.gui_get_focus_owner()` path in `focus_owner`. When `focus_owner` is `\"\"`, `_input` handlers in scripts still receive the events, but LineEdit/TextEdit will not insert text unless a control has focus — click/focus the target control first (e.g. `game input-mouse` click or `grab_focus()`) and verify via `game get-node-info` or a follow-up read. " +
				"Routes through deferred `game_command` with `GameTimeout` (15s = upstream `GAME_COMMAND_TIMEOUT_SEC`); `game_command` is in `batch_handler.gd`'s `FORBIDDEN_SUBCOMMANDS`, so `batch execute` cannot run `type_text`.",
			Params: []ParamSpec{
				ps("text", "text", true, "", `Non-empty string to type into the running game's focused text control (max 4096 characters; control chars other than \n/\r/\t, C1 controls and surrogates rejected)`),
				pb("submit", "submit", false, "", "Press Enter after typing the text (default false)"),
			},
		},
	}
}
