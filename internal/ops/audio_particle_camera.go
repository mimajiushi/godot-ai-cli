package ops

// audioOps: audio players, streams, and playback control.
func audioOps() []OpSpec {
	return []OpSpec{
		{
			Domain: "audio", Name: "player-create", PluginCommand: "audio_player_create",
			Summary: "Create an AudioStreamPlayer node",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("parent-path", "parent_path", true, "", "Parent node path"),
				ps("name", "name", false, "AudioStreamPlayer", "Node name"),
				ps("type", "type", false, "1d", "1d | 2d | 3d"),
			},
		},
		{
			Domain: "audio", Name: "player-set-stream", PluginCommand: "audio_player_set_stream",
			Summary: "Assign an audio stream to a player",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("player-path", "player_path", true, "", "Player node path"),
				ps("stream-path", "stream_path", true, "", "res:// path of the audio stream"),
			},
		},
		{
			Domain: "audio", Name: "player-set-playback", PluginCommand: "audio_player_set_playback",
			Summary: "Configure playback settings (volume, pitch, autoplay, bus)",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("player-path", "player_path", true, "", "Player node path"),
				pf("volume-db", "volume_db", false, "", "Volume in dB"),
				pf("pitch-scale", "pitch_scale", false, "", "Pitch scale factor"),
				pb("autoplay", "autoplay", false, "", "Play automatically when the scene runs"),
				ps("bus", "bus", false, "", "Audio bus name"),
			},
		},
		{
			Domain: "audio", Name: "play", PluginCommand: "audio_play",
			Summary: "Start playback on an audio player",
			Timeout: DefaultTimeout,
			Params: []ParamSpec{
				ps("player-path", "player_path", true, "", "Player node path"),
				pf("from-position", "from_position", false, "0.0", "Start position in seconds"),
			},
		},
		{
			Domain: "audio", Name: "stop", PluginCommand: "audio_stop",
			Summary: "Stop playback on an audio player",
			Timeout: DefaultTimeout,
			Params: []ParamSpec{
				ps("player-path", "player_path", true, "", "Player node path"),
			},
		},
		{
			Domain: "audio", Name: "list", PluginCommand: "audio_list",
			Summary: "List audio streams under res://",
			Timeout: DefaultTimeout,
			Params: []ParamSpec{
				ps("root", "root", false, "res://", "Subtree to search"),
				pb("include-duration", "include_duration", false, "true", "Probe each stream's duration"),
			},
		},
		{
			Domain: "audio", Name: "bus-list", PluginCommand: "audio_bus_list",
			Summary: "List audio buses, routing, and effect state",
			Timeout: DefaultTimeout,
		},
		{
			Domain: "audio", Name: "bus-add", PluginCommand: "audio_bus_add",
			Summary: "Add a uniquely named audio bus",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("name", "name", true, "", "New bus name"),
				pi("at-position", "at_position", false, "-1", "Insertion index (-1 appends; 0 is reserved for Master)"),
				ps("send", "send", false, "Master", "Existing earlier bus to send to"),
			},
		},
		{
			Domain: "audio", Name: "bus-remove", PluginCommand: "audio_bus_remove",
			Summary: "Remove an unreferenced non-Master audio bus",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("name", "name", true, "", "Bus name"),
			},
		},
		{
			Domain: "audio", Name: "bus-set", PluginCommand: "audio_bus_set",
			Summary: "Set audio bus volume, routing, mute, solo, or effect bypass",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("name", "name", true, "", "Bus name"),
				pf("volume-db", "volume_db", false, "", "Bus volume in dB"),
				ps("send", "send", false, "", "Existing earlier bus to send to"),
				pb("mute", "mute", false, "", "Mute the bus"),
				pb("solo", "solo", false, "", "Solo the bus"),
				pb("bypass-effects", "bypass_effects", false, "", "Bypass all effects on the bus"),
			},
		},
		{
			Domain: "audio", Name: "bus-effect-add", PluginCommand: "audio_bus_effect_add",
			Summary: "Insert a concrete native AudioEffect into a bus",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("bus", "bus", true, "", "Target bus name"),
				ps("effect-class", "effect_class", true, "", "Concrete native AudioEffect class"),
				pj("properties", "properties", false, "JSON object of editable effect properties"),
				pi("at-position", "at_position", false, "-1", "Effect insertion index (-1 appends)"),
				pb("enabled", "enabled", false, "true", "Enable the inserted effect"),
			},
		},
		{
			Domain: "audio", Name: "bus-effect-set", PluginCommand: "audio_bus_effect_set",
			Summary: "Edit a native audio effect or its enabled state",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("bus", "bus", true, "", "Target bus name"),
				pi("index", "index", true, "", "Zero-based effect index"),
				pj("properties", "properties", false, "JSON object of editable effect properties"),
				pb("enabled", "enabled", false, "", "Enable or disable the effect"),
			},
		},
		{
			Domain: "audio", Name: "bus-effect-remove", PluginCommand: "audio_bus_effect_remove",
			Summary: "Remove an effect from an audio bus",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("bus", "bus", true, "", "Target bus name"),
				pi("index", "index", true, "", "Zero-based effect index"),
			},
		},
		{
			Domain: "audio", Name: "bus-layout-save", PluginCommand: "audio_bus_layout_save",
			Summary: "Export a snapshot of the current audio bus layout",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("path", "path", false, "res://default_bus_layout.tres", "res:// .tres or .res output path"),
				pb("overwrite", "overwrite", false, "false", "Replace an existing layout file"),
			},
		},
		{
			// 上游 v4.6.2 新增：创建新的 AudioStreamInteractive .tres 资源（不覆盖已有文件）。
			Domain: "audio", Name: "interactive-create", PluginCommand: "audio_interactive_create",
			Summary: "Create a new AudioStreamInteractive .tres resource from named audio clips",
			Timeout: DefaultTimeout, Write: true,
			ResponseNote: `{"resource_path","path","type":"AudioStreamInteractive","initial_clip","clips":[{"name","stream_path"}],"overwritten":false,"undoable":false,"reason","cleanup":{"rm":[path]}}` +
				` — saved via the shared resource saver (UID embedded, EditorFileSystem updated); resource_path and path both name the .tres file; initial_clip echoes the resolved initial clip name; clips lists saved clip names and stream paths in order.`,
			DocNote: "Creates a fresh `AudioStreamInteractive` `.tres` and saves it with `overwrite=false` (never overwrites). " +
				"`path` must end in lowercase `.tres` beneath `res://` (no `::` subresource syntax), its parent directory must ALREADY exist (it is not created for you), and neither `path`, a directory at `path`, nor `path + \".import\"` may already exist (any of them → `VALUE_OUT_OF_RANGE` \"choose a fresh destination\"). " +
				"`clips` is an ordered JSON array of 1..63 clip objects (`MAX_CLIPS=63`). Each entry allows ONLY the keys `name` and `stream_path` — `_fields_error` rejects every other key with `VALUE_OUT_OF_RANGE`. " +
				"Each `name` must be non-empty, unique across `clips`, have no leading/trailing whitespace, and contain no commas or control characters (codepoints < 32 or == 127). Each `stream_path` must be an external `res://` file (no `::`) that is already an imported `AudioStream` on disk and in ResourceLoader. " +
				"`initial_clip` is optional (Default `\"\"` so it is omitted from the wire when `--initial-clip` is not passed): when omitted, the plugin uses the first clip (`clips[0].name`); when supplied it must exactly match one of the clip names (note that explicitly passing `--initial-clip \"\"` sends an empty string which fails validation, so omit the flag rather than passing an empty value).",
			Params: []ParamSpec{
				ps("path", "path", true, "", "Fresh destination .tres path beneath res:// (must not already exist; parent directory must exist)"),
				pj("clips", "clips", true, `Ordered JSON array of 1..63 clip objects: [{"name": "<unique clip name>", "stream_path": "res://..."}] (only name and stream_path keys allowed; names non-empty, unique, trimmed, no commas or control chars; stream_path is an imported AudioStream)`),
				ps("initial-clip", "initial_clip", false, "", "Optional initial clip name from --clips (default = first clip; omitted when flag not passed)"),
			},
		},
		{
			Domain: "audio", Name: "interactive-get", PluginCommand: "audio_interactive_get",
			Summary: "Inspect an AudioStreamInteractive resource on disk",
			Timeout: DefaultTimeout, Write: false,
			ResponseNote: `{"path","type":"AudioStreamInteractive","initial_clip","clips":[{"name","stream_path"}]}` +
				` — clips are in slot order 0..clip_count-1; stream_path is null if a slot has no stream.`,
			DocNote: "Loads `path` fresh (`CACHE_MODE_IGNORE_DEEP`) and inspects it as an `AudioStreamInteractive`. `path` must be an existing readable `res://` AudioStream file without `::` (`RESOURCE_NOT_FOUND` if missing, `WRONG_TYPE` if it is not an `AudioStreamInteractive`). Read-only, synchronous.",
			Params: []ParamSpec{
				ps("path", "path", true, "", "res:// path of the .tres AudioStreamInteractive resource to inspect"),
			},
		},
		{
			// 上游 v4.6.2 新增：切换到正在 preview 播放的 AudioStreamInteractive 的另一条 clip（运行时预览态，不写盘）。
			Domain: "audio", Name: "interactive-switch", PluginCommand: "audio_interactive_switch",
			Summary: "Switch a playing AudioStreamInteractive preview playback to another clip",
			Timeout: DefaultTimeout, Write: false,
			ResponseNote: `{"player_path","previous_clip": string|null,"requested_clip","undoable":false,"reason":"Runtime preview switch; Godot schedules the transition"}` +
				` — previous_clip is the clip name before queuing the switch (null when none).`,
			DocNote: "Queues `switch_to_clip(target)` on the player's LIVE `AudioStreamPlaybackInteractive` — per upstream: \"Queues on the player's live playback without changing the resource, playback position, or serialized parameters on the player.\" " +
				"Upstream deliberately does NOT call `require_writable_async` (`Write: false`) and the change is runtime preview-only (never serialized into the scene or resource). " +
				"Preconditions (any failure returns `VALUE_OUT_OF_RANGE` or `WRONG_TYPE`): the node at `player_path` must carry an `AudioStreamInteractive` (`WRONG_TYPE` otherwise); `clip` must uniquely match an existing clip name whose stream is non-null (no match, null stream, or duplicate names → `VALUE_OUT_OF_RANGE`); and the player must already be previewing it (`player.playing == true`, `player.stream_paused == false`, `player.has_stream_playback() == true`, and its playback cast to `AudioStreamPlaybackInteractive` succeeds) — if stopped or paused, start or resume editor preview audio first or `VALUE_OUT_OF_RANGE` is returned.",
			Params: []ParamSpec{
				ps("player-path", "player_path", true, "", "Node path of the AudioStreamPlayer with an AudioStreamInteractive stream"),
				ps("clip", "clip", true, "", "Target clip name (must uniquely match a playable clip on the stream)"),
			},
		},
	}
}

// particleOps: particle nodes, process materials, draw passes, presets.
func particleOps() []OpSpec {
	return []OpSpec{
		{
			Domain: "particle", Name: "create", PluginCommand: "particle_create",
			Summary: "Create a particles node",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("parent-path", "parent_path", true, "", "Parent node path"),
				ps("name", "name", false, "Particles", "Node name"),
				ps("type", "type", false, "gpu_3d", "gpu_3d | gpu_2d | cpu_3d | cpu_2d"),
			},
		},
		{
			Domain: "particle", Name: "set-main", PluginCommand: "particle_set_main",
			Summary: "Set main particle node properties (amount, lifetime, ...)",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("node-path", "node_path", true, "", "Particles node path"),
				pj("properties", "properties", true, "JSON object of property names to values"),
			},
		},
		{
			Domain: "particle", Name: "set-process", PluginCommand: "particle_set_process",
			Summary: "Set process material properties (gravity, velocity, ...)",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("node-path", "node_path", true, "", "Particles node path"),
				pj("properties", "properties", true, "JSON object of property names to values"),
			},
		},
		{
			Domain: "particle", Name: "set-draw-pass", PluginCommand: "particle_set_draw_pass",
			Summary: "Configure a draw pass (mesh, texture, material)",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("node-path", "node_path", true, "", "Particles node path"),
				pi("pass", "pass", false, "1", "Draw pass index (1-based)"),
				ps("mesh", "mesh", false, "", "res:// mesh path"),
				ps("texture", "texture", false, "", "res:// texture path"),
				ps("material", "material", false, "", "res:// material path"),
			},
		},
		{
			Domain: "particle", Name: "restart", PluginCommand: "particle_restart",
			Summary: "Restart particle emission",
			Timeout: DefaultTimeout,
			Params: []ParamSpec{
				ps("node-path", "node_path", true, "", "Particles node path"),
			},
		},
		{
			Domain: "particle", Name: "get", PluginCommand: "particle_get",
			Summary: "Read a particles node's configuration",
			Timeout: DefaultTimeout,
			Params: []ParamSpec{
				ps("node-path", "node_path", true, "", "Particles node path"),
			},
		},
		{
			Domain: "particle", Name: "apply-preset", PluginCommand: "particle_apply_preset",
			Summary: "Create particles from a named preset (fire, smoke, rain, ...)",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("parent-path", "parent_path", true, "", "Parent node path"),
				ps("name", "name", true, "", "Node name"),
				ps("preset", "preset", true, "", "Preset name"),
				ps("type", "type", false, "gpu_3d", "gpu_3d | gpu_2d | cpu_3d | cpu_2d"),
				pj("overrides", "overrides", false, "JSON object overriding preset properties"),
			},
		},
	}
}

// cameraOps: camera nodes, 2D follow/limits/damping, presets.
func cameraOps() []OpSpec {
	return []OpSpec{
		{
			Domain: "camera", Name: "create", PluginCommand: "camera_create",
			Summary: "Create a camera node",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("parent-path", "parent_path", true, "", "Parent node path"),
				ps("name", "name", false, "Camera", "Node name"),
				ps("type", "type", false, "2d", "2d | 3d"),
				pb("make-current", "make_current", false, "false", "Make this the active camera"),
			},
		},
		{
			Domain: "camera", Name: "configure", PluginCommand: "camera_configure",
			Summary: "Set arbitrary camera properties",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("camera-path", "camera_path", true, "", "Camera node path"),
				pj("properties", "properties", true, "JSON object of property names to values"),
			},
		},
		{
			Domain: "camera", Name: "set-limits-2d", PluginCommand: "camera_set_limits_2d",
			Summary: "Set Camera2D scroll limits",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("camera-path", "camera_path", true, "", "Camera2D node path"),
				pi("left", "left", false, "", "Left limit in pixels"),
				pi("right", "right", false, "", "Right limit in pixels"),
				pi("top", "top", false, "", "Top limit in pixels"),
				pi("bottom", "bottom", false, "", "Bottom limit in pixels"),
				pb("smoothed", "smoothed", false, "", "Enable smoothed limits"),
			},
		},
		{
			Domain: "camera", Name: "set-damping-2d", PluginCommand: "camera_set_damping_2d",
			Summary: "Set Camera2D follow damping and drag margins",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("camera-path", "camera_path", true, "", "Camera2D node path"),
				pf("position-speed", "position_speed", false, "", "Position smoothing speed"),
				pf("rotation-speed", "rotation_speed", false, "", "Rotation smoothing speed"),
				pj("drag-margins", "drag_margins", false, `JSON object {"left":..,"right":..,"top":..,"bottom":..}`),
				pb("drag-horizontal-enabled", "drag_horizontal_enabled", false, "", "Enable horizontal drag margin"),
				pb("drag-vertical-enabled", "drag_vertical_enabled", false, "", "Enable vertical drag margin"),
			},
		},
		{
			Domain: "camera", Name: "follow-2d", PluginCommand: "camera_follow_2d",
			Summary: "Make a Camera2D follow a target node",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("camera-path", "camera_path", true, "", "Camera2D node path"),
				ps("target-path", "target_path", true, "", "Target node path"),
				pf("smoothing-speed", "smoothing_speed", false, "5.0", "Follow smoothing speed"),
				pb("zero-transform", "zero_transform", false, "true", "Zero the camera's local transform"),
			},
		},
		{
			Domain: "camera", Name: "get", PluginCommand: "camera_get",
			Summary: "Read a camera's configuration (default: the active camera)",
			Timeout: DefaultTimeout,
			Params: []ParamSpec{
				ps("camera-path", "camera_path", false, "", "Camera node path"),
			},
		},
		{
			Domain: "camera", Name: "list", PluginCommand: "camera_list",
			Summary: "List cameras in the edited scene",
			Timeout: DefaultTimeout,
		},
		{
			Domain: "camera", Name: "check-framing", PluginCommand: "camera_check_framing",
			Summary: "Check whether MeshInstance3D targets are inside a Camera3D's frustum",
			Timeout: DefaultTimeout, Write: false,
			ResponseNote: `{"camera_path","projection":"perspective"|"orthogonal"|"frustum","viewport_size": [x,y] (or vector serialization),"targets":[{"path","status":"contained"|"outside"|"possible_overlap","outside_planes":[...],"crossed_planes":[...]}]}` +
				` — frustum plane names are near, far, left, top, right, bottom. status is "outside" when all 8 transformed AABB corners lie outside at least one frustum plane, "possible_overlap" when no plane has all 8 outside but some plane crosses part of the corners, and "contained" otherwise (conservative AABB-vs-frustum classification, not exact mesh-pixel visibility).`,
			DocNote: "Classifies the world-space AABB of each target `MeshInstance3D` against the live `Camera3D` frustum (`camera.get_frustum()` planes). " +
				"`camera_path` must resolve inside the edited scene to a `Camera3D` with a viewport, a `World3D`, finite transforms and a positive viewport size; `target_paths` must be a JSON array of 1..16 strings (`_FRAMING_TARGET_LIMIT = 16` — empty array or >16 entries fail `VALUE_OUT_OF_RANGE`, non-string entries fail `WRONG_TYPE`). " +
				"Each target must resolve inside the edited scene to a `MeshInstance3D` with a non-null `mesh` (`RESOURCE_NOT_FOUND` when mesh is null) and share the camera's `World3D` (`INVALID_PARAMS` otherwise); target AABB and global transform must be finite and non-empty. " +
				"`scene_file` is an optional expected edited-scene guard (`require_scene_or_error` — non-empty value must equal the active scene's `scene_file_path` or fails `EDITED_SCENE_MISMATCH`). Read-only, synchronous.",
			Params: []ParamSpec{
				ps("camera-path", "camera_path", true, "", "Camera3D node path inside the scene"),
				pj("target-paths", "target_paths", true, "JSON array of 1..16 MeshInstance3D node paths to check framing for"),
				ps("scene-file", "scene_file", false, "", "Optional scene file path (default = edited scene; non-empty must match active edited scene path)"),
			},
		},
		{
			Domain: "camera", Name: "apply-preset", PluginCommand: "camera_apply_preset",
			Summary: "Create a camera from a named preset (side_scroll, top_down, ...)",
			Timeout: DefaultTimeout, Write: true,
			Params: []ParamSpec{
				ps("parent-path", "parent_path", true, "", "Parent node path"),
				ps("name", "name", true, "", "Node name"),
				ps("preset", "preset", true, "", "Preset name"),
				ps("type", "type", false, "", "2d | 3d (default: preset-derived)"),
				pb("make-current", "make_current", false, "true", "Make this the active camera"),
				pj("overrides", "overrides", false, "JSON object overriding preset properties"),
			},
		},
	}
}
