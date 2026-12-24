package ops_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mimajiushi/godot-ai-cli/internal/ops"
)

// v4.6.2 同步后的 op 总数推导（可审计）：
//   - 插件 plugin.gd 的 register_lazy 文本共 223 个不同命令（上游 212 + fork-only 11）；
//   - 减去 InternalOnly 的 3 个 client 命令（configure_client / remove_client / check_client_status），
//     被 ops.All() 覆盖的不同 PluginCommand = 223 - 3 = 220 个；
//   - 这 220 个里 game_command 由 WrapOp 共享，其余 219 个命令各对应 1 个独占 op；
//   - game_command 的 op 共 16 个 = game 域 15 个（旧 14 个 + 新 type-text）+ editor 域 record 1 个（WrapOp="record_frames"）；
//   - 因此 op 总数 = 219 个独占命令 op + 16 个 game_command 共享 op = 235（不同 PluginCommand 数 = 220，220 + 3 = 223）。
//   - 带 typed op 的 domain 仍为 29 个（ops.Domains() 的 domainOrder 另有 session/custom 两个纯 CLI 手工挂载域，共 31 项）。

func TestUpstreamV462CountsDomainsAndInternalOnly(t *testing.T) {
	all := ops.All()
	if len(all) != 235 {
		t.Errorf("len(ops.All()) = %d，want 235（219 独占命令 op + 16 个 game_command op）", len(all))
	}

	// 带 typed op 的 29 个 domain 必须与预期集合及顺序完全一致。
	wantTypedDomains := []string{
		"editor", "scene", "node", "script", "project", "test",
		"animation", "material", "audio", "particle", "camera", "signal",
		"input-map", "game", "autoload", "filesystem", "navigation", "shader",
		"visual-shader", "theme", "ui", "resource", "api", "tilemap", "tileset",
		"gridmap", "csg", "batch", "logs",
	}
	gotTyped := ops.SortedDomainsWithOps()
	if len(gotTyped) != 29 || len(ops.ByDomain()) != 29 {
		t.Errorf("带 typed op 的 domain 数 = %d（ByDomain=%d），want 29", len(gotTyped), len(ops.ByDomain()))
	}
	if len(gotTyped) == len(wantTypedDomains) {
		for i, d := range wantTypedDomains {
			if gotTyped[i] != d {
				t.Errorf("typed domain[%d] = %q，want %q", i, gotTyped[i], d)
			}
		}
	}
	if len(ops.Domains()) != 31 {
		t.Errorf("ops.Domains()（domainOrder 含 session/custom）= %d，want 31", len(ops.Domains()))
	}

	// InternalOnly 仍恰为 3 个 client 命令，且不得以 typed op 形式暴露。
	if len(ops.InternalOnly) != 3 {
		t.Fatalf("len(ops.InternalOnly) = %d，want 3", len(ops.InternalOnly))
	}
	wantInternal := map[string]bool{
		"configure_client":    false,
		"remove_client":       false,
		"check_client_status": false,
	}
	for _, spec := range ops.InternalOnly {
		if _, ok := wantInternal[spec.Command]; !ok {
			t.Errorf("InternalOnly 出现意外命令 %q", spec.Command)
		}
		wantInternal[spec.Command] = true
		if spec.Reason == "" {
			t.Errorf("InternalOnly %q 缺少 Reason", spec.Command)
		}
	}
	for cmd, seen := range wantInternal {
		if !seen {
			t.Errorf("InternalOnly 缺少 %q", cmd)
		}
	}

	seenOp := map[string]bool{}
	distinctCmd := map[string]bool{}
	wrapOps := 0
	gameWrapOps := 0
	recordWrap := false
	for _, op := range all {
		key := op.Domain + "/" + op.Name
		if seenOp[key] {
			t.Errorf("ops.All() 存在重复 op：%s", key)
		}
		seenOp[key] = true
		distinctCmd[op.PluginCommand] = true
		if _, ok := ops.Lookup(op.Domain, op.Name); !ok {
			t.Errorf("Lookup 找不到 ops.All() 中的 %s", key)
		}
		for _, internal := range ops.InternalOnly {
			if op.PluginCommand == internal.Command {
				t.Errorf("op %s 暴露了 InternalOnly 命令 %q", key, internal.Command)
			}
		}
		if op.WrapOp != "" {
			wrapOps++
			if op.PluginCommand != "game_command" {
				t.Errorf("op %s 带 WrapOp=%q 但 PluginCommand=%q，want game_command", key, op.WrapOp, op.PluginCommand)
			}
			if op.Domain == "game" {
				gameWrapOps++
			} else if op.Domain == "editor" && op.Name == "record" && op.WrapOp == "record_frames" {
				recordWrap = true
			} else {
				t.Errorf("意外的 WrapOp 宿主：%s WrapOp=%q", key, op.WrapOp)
			}
		}
	}
	if len(distinctCmd) != 220 {
		t.Errorf("不同 PluginCommand 数 = %d，want 220（223 register_lazy - 3 InternalOnly）", len(distinctCmd))
	}
	if wrapOps != 16 || gameWrapOps != 15 || !recordWrap {
		t.Errorf("game_command WrapOp 计数不符：总 WrapOp=%d（want 16），game 域=%d（want 15），editor record 存在=%v（want true）", wrapOps, gameWrapOps, recordWrap)
	}
}

func TestUpstreamV462NewOps(t *testing.T) {
	type wantParam struct {
		flag, param, kind string
		required          bool
		def               string
	}
	type usageToken struct{ flag, substr string }
	type wantOp struct {
		domain, name, pluginCommand, wrapOp string
		write                               bool
		timeout                             time.Duration
		params                              []wantParam
		noteTokens                          []string // 须出现在 DocNote 中
		respTokens                          []string // 须出现在 ResponseNote 中
		usageTokens                         []usageToken
	}

	stringP := func(flag, param string, required bool, def string) wantParam {
		return wantParam{flag: flag, param: param, kind: ops.KindString, required: required, def: def}
	}
	intP := func(flag, param string, required bool, def string) wantParam {
		return wantParam{flag: flag, param: param, kind: ops.KindInt, required: required, def: def}
	}
	boolP := func(flag, param string, def string) wantParam {
		return wantParam{flag: flag, param: param, kind: ops.KindBool, required: false, def: def}
	}
	jsonP := func(flag, param string, required bool) wantParam {
		return wantParam{flag: flag, param: param, kind: ops.KindJSON, required: required, def: ""}
	}

	cases := []wantOp{
		{
			domain: "scene", name: "inherit", pluginCommand: "inherit_scene",
			write: true, timeout: 30 * time.Second,
			params: []wantParam{
				stringP("base-path", "base_path", true, ""),
				stringP("path", "path", true, ""),
			},
			noteTokens: []string{"deferred", "already exists", "batch execute"},
			respTokens: []string{"path", "base_path", "undoable"},
		},
		{
			domain: "scene", name: "instantiate", pluginCommand: "instantiate_scene",
			write: true, timeout: 30 * time.Second,
			params: []wantParam{
				stringP("scene-path", "scene_path", true, ""),
				stringP("parent-path", "parent_path", false, ""),
				stringP("name", "name", false, ""),
				stringP("scene-file", "scene_file", false, ""),
				stringP("space", "space", false, "local"),
				jsonP("position", "position", false),
				jsonP("rotation-degrees", "rotation_degrees", false),
				jsonP("scale", "scale", false),
			},
			noteTokens: []string{"Node2D", "Node3D", "EDITED_SCENE_MISMATCH", "batch execute"},
			respTokens: []string{"name", "path", "parent_path", "undoable"},
			usageTokens: []usageToken{
				{"position", `{"x":`}, {"rotation-degrees", `{"x":`}, {"scale", `{"x":`}, {"space", "world"},
			},
		},
		{
			domain: "resource", name: "multimesh-set-instances", pluginCommand: "multimesh_set_instances",
			write: true, timeout: 32 * time.Second,
			params: []wantParam{
				stringP("path", "path", true, ""),
				jsonP("instances", "instances", true),
				stringP("mesh-path", "mesh_path", false, ""),
				stringP("mesh-node-path", "mesh_node_path", false, ""),
				stringP("scene-file", "scene_file", false, ""),
			},
			noteTokens: []string{"4096", "use_colors", "use_custom_data", "batch execute"},
			respTokens: []string{"instance_count", "use_colors", "use_custom_data", "changed", "undoable"},
			usageTokens: []usageToken{
				{"instances", "transform"}, {"instances", "custom_data"}, {"instances", "4096"},
			},
		},
		{
			domain: "resource", name: "mesh-surface-formats", pluginCommand: "mesh_surface_formats",
			write: false, timeout: ops.DefaultTimeout,
			params: []wantParam{
				stringP("node-path", "node_path", true, ""),
				stringP("scene-file", "scene_file", false, ""),
				intP("offset", "offset", false, "0"),
				intP("limit", "limit", false, "16"),
			},
			noteTokens: []string{"ArrayMesh"},
			respTokens: []string{"surface_count", "surfaces", "next_offset", "channels"},
		},
		{
			domain: "animation", name: "add-bezier-track", pluginCommand: "animation_add_bezier_track",
			write: true, timeout: ops.DefaultTimeout,
			params: []wantParam{
				stringP("player-path", "player_path", true, ""),
				stringP("animation-name", "animation_name", true, ""),
				stringP("track-path", "track_path", true, ""),
				jsonP("keyframes", "keyframes", true),
			},
			noteTokens: []string{"in_handle", "out_handle", "float"},
			respTokens: []string{"track_path", "track_type", "keyframe_count", "undoable"},
			usageTokens: []usageToken{
				{"keyframes", "in_handle"}, {"keyframes", "out_handle"}, {"track-path", "root_node"},
			},
		},
		{
			domain: "animation", name: "add-audio-track", pluginCommand: "animation_add_audio_track",
			write: true, timeout: ops.DefaultTimeout,
			params: []wantParam{
				stringP("player-path", "player_path", true, ""),
				stringP("animation-name", "animation_name", true, ""),
				stringP("target-node-path", "target_node_path", true, ""),
				jsonP("keyframes", "keyframes", true),
			},
			noteTokens: []string{"stream_path", "start_offset", "end_offset", "root_node"},
			respTokens: []string{"target_node_path", "keyframe_count", "undoable"},
			usageTokens: []usageToken{
				{"keyframes", "stream_path"}, {"target-node-path", "root_node"},
			},
		},
		{
			domain: "material", name: "inspect-surfaces", pluginCommand: "material_inspect_surfaces",
			write: false, timeout: ops.DefaultTimeout,
			params: []wantParam{
				stringP("node-path", "node_path", true, ""),
				stringP("scene-file", "scene_file", false, ""),
			},
			noteTokens: []string{"MeshInstance3D"},
			respTokens: []string{"mesh", "material_override", "material_overlay", "surface_count", "surfaces", "active_source"},
		},
		{
			domain: "audio", name: "interactive-create", pluginCommand: "audio_interactive_create",
			write: true, timeout: ops.DefaultTimeout,
			params: []wantParam{
				stringP("path", "path", true, ""),
				jsonP("clips", "clips", true),
				stringP("initial-clip", "initial_clip", false, ""),
			},
			noteTokens: []string{"63", "initial_clip", "overwrite"},
			respTokens: []string{"resource_path", "initial_clip", "clips", "undoable"},
			usageTokens: []usageToken{
				{"clips", "stream_path"}, {"clips", "63"},
			},
		},
		{
			domain: "audio", name: "interactive-get", pluginCommand: "audio_interactive_get",
			write: false, timeout: ops.DefaultTimeout,
			params: []wantParam{
				stringP("path", "path", true, ""),
			},
			respTokens: []string{"path", "type", "initial_clip", "clips", "stream_path"},
		},
		{
			domain: "audio", name: "interactive-switch", pluginCommand: "audio_interactive_switch",
			write: false, timeout: ops.DefaultTimeout,
			params: []wantParam{
				stringP("player-path", "player_path", true, ""),
				stringP("clip", "clip", true, ""),
			},
			noteTokens: []string{"preview", "stream_paused", "VALUE_OUT_OF_RANGE"},
			respTokens: []string{"player_path", "previous_clip", "requested_clip", "undoable"},
		},
		{
			domain: "camera", name: "check-framing", pluginCommand: "camera_check_framing",
			write: false, timeout: ops.DefaultTimeout,
			params: []wantParam{
				stringP("camera-path", "camera_path", true, ""),
				jsonP("target-paths", "target_paths", true),
				stringP("scene-file", "scene_file", false, ""),
			},
			noteTokens: []string{"16", "MeshInstance3D"},
			respTokens: []string{"camera_path", "projection", "viewport_size", "targets", "status"},
		},
		{
			domain: "csg", name: "bake-mesh", pluginCommand: "csg_bake_mesh",
			write: true, timeout: 32 * time.Second,
			params: []wantParam{
				stringP("path", "path", true, ""),
				stringP("resource-path", "resource_path", true, ""),
				stringP("scene-file", "scene_file", false, ""),
				boolP("apply-material-override", "apply_material_override", ""),
			},
			noteTokens: []string{".tres", ".res", "already exists", "batch execute"},
			respTokens: []string{"resource_path", "surface_count", "material_override_applied", "path", "undoable"},
			usageTokens: []usageToken{
				{"resource-path", ".tres"},
			},
		},
		{
			domain: "editor", name: "viewport-overlays", pluginCommand: "get_viewport_overlays",
			write: false, timeout: ops.DefaultTimeout,
			params:     nil,
			noteTokens: []string{"--show-grid"},
			respTokens: []string{"show_grid", "show_gizmos", "global_grid_enabled", "EDITOR_VIEWPORT_UNAVAILABLE"},
		},
		{
			domain: "game", name: "profiler-start", pluginCommand: "profiler_start",
			write: false, timeout: ops.GameTimeout,
			params: []wantParam{
				jsonP("profilers", "profilers", false),
				intP("max-functions", "max_functions", false, "128"),
				boolP("include-native", "include_native", ""),
			},
			noteTokens: []string{"scripts", "visual", "monitors", "playing"},
			respTokens: []string{"capturing", "profilers", "restarted"},
			usageTokens: []usageToken{
				{"max-functions", "16..512"},
			},
		},
		{
			domain: "game", name: "profiler-stop", pluginCommand: "profiler_stop",
			write: false, timeout: ops.GameTimeout,
			params:     nil,
			respTokens: []string{"was_capturing", "untracked_profilers_stopped", "capturing"},
		},
		{
			domain: "game", name: "profiler-status", pluginCommand: "profiler_status",
			write: false, timeout: ops.DefaultTimeout,
			params:     nil,
			respTokens: []string{"capturing", "profilers", "duration_s", "frames", "truncated"},
		},
		{
			domain: "game", name: "profiler-get", pluginCommand: "profiler_get",
			write: false, timeout: ops.DefaultTimeout,
			params: []wantParam{
				intP("top-n", "top_n", false, "20"),
				stringP("sort-by", "sort_by", false, "self"),
				intP("last-frames", "last_frames", false, "0"),
				boolP("per-frame", "per_frame", ""),
				intP("per-frame-offset", "per_frame_offset", false, "0"),
				intP("per-frame-limit", "per_frame_limit", false, "500"),
				intP("custom-monitors-offset", "custom_monitors_offset", false, "0"),
			},
			noteTokens: []string{"profiler-start", "per_frame", "self"},
			respTokens: []string{"frame_times", "functions", "monitors", "custom_monitors", "per_frame"},
			usageTokens: []usageToken{
				{"sort-by", "self"}, {"per-frame-limit", "1..2000"},
			},
		},
		{
			domain: "game", name: "type-text", pluginCommand: "game_command", wrapOp: "type_text",
			write: false, timeout: ops.GameTimeout,
			params: []wantParam{
				stringP("text", "text", true, ""),
				boolP("submit", "submit", ""),
			},
			noteTokens: []string{"4096", "KEY_NONE", "shift"},
			respTokens: []string{"sent", "text", "characters_typed", "events_sent", "submitted", "focus_owner", "source", "op"},
			usageTokens: []usageToken{
				{"text", "4096"},
			},
		},
	}

	if len(cases) != 18 {
		t.Fatalf("测试表自身应有 18 个新 op，实际 %d", len(cases))
	}
	seenKey := map[string]bool{}
	for _, tc := range cases {
		key := tc.domain + "/" + tc.name
		if seenKey[key] {
			t.Fatalf("测试表自身重复键 %s", key)
		}
		seenKey[key] = true
		t.Run(key, func(t *testing.T) {
			op, ok := ops.Lookup(tc.domain, tc.name)
			if !ok {
				t.Fatalf("缺少 v4.6.2 新 op %s %s", tc.domain, tc.name)
			}
			if op.Domain != tc.domain || op.Name != tc.name {
				t.Errorf("Domain/Name = %q/%q，want %q/%q", op.Domain, op.Name, tc.domain, tc.name)
			}
			if op.PluginCommand != tc.pluginCommand {
				t.Errorf("PluginCommand = %q，want %q", op.PluginCommand, tc.pluginCommand)
			}
			if op.WrapOp != tc.wrapOp {
				t.Errorf("WrapOp = %q，want %q", op.WrapOp, tc.wrapOp)
			}
			if op.Write != tc.write {
				t.Errorf("Write = %v，want %v", op.Write, tc.write)
			}
			if op.Timeout != tc.timeout {
				t.Errorf("Timeout = %s，want %s", op.Timeout, tc.timeout)
			}
			if err := op.Validate(); err != nil {
				t.Errorf("Validate() 失败：%v", err)
			}
			if op.Summary == "" {
				t.Errorf("Summary 为空")
			}
			if len(op.Params) != len(tc.params) {
				t.Errorf("len(Params) = %d，want %d：%+v", len(op.Params), len(tc.params), op.Params)
			} else {
				for i, wp := range tc.params {
					p := op.Params[i]
					if p.Flag != wp.flag || p.Param != wp.param || p.Kind != wp.kind || p.Required != wp.required || p.Default != wp.def {
						t.Errorf("Params[%d] = {%s %s %s req=%v def=%q}，want {%s %s %s req=%v def=%q}",
							i, p.Flag, p.Param, p.Kind, p.Required, p.Default,
							wp.flag, wp.param, wp.kind, wp.required, wp.def)
					}
					if p.Usage == "" {
						t.Errorf("param --%s 的 Usage 为空", p.Flag)
					}
				}
			}
			// 参数 Flag 与 wire Param 均不得在该 op 内重复。
			seenFlag, seenWire := map[string]bool{}, map[string]bool{}
			for _, p := range op.Params {
				if seenFlag[p.Flag] {
					t.Errorf("重复 flag --%s", p.Flag)
				}
				seenFlag[p.Flag] = true
				if seenWire[p.Param] {
					t.Errorf("重复 wire param %q", p.Param)
				}
				seenWire[p.Param] = true
			}
			for _, tok := range tc.noteTokens {
				if !strings.Contains(op.DocNote, tok) {
					t.Errorf("%s DocNote 缺少关键说明 %q：%s", key, tok, op.DocNote)
				}
			}
			for _, tok := range tc.respTokens {
				if !strings.Contains(op.ResponseNote, tok) {
					t.Errorf("%s ResponseNote 缺少关键字段 %q：%s", key, tok, op.ResponseNote)
				}
			}
			for _, ut := range tc.usageTokens {
				found := false
				for _, p := range op.Params {
					if p.Flag == ut.flag {
						found = true
						if !strings.Contains(p.Usage, ut.substr) {
							t.Errorf("%s --%s 的 Usage 缺少 %q：%s", key, p.Flag, ut.substr, p.Usage)
						}
					}
				}
				if !found {
					t.Errorf("%s 缺少 Usage 断言目标 flag --%s", key, ut.flag)
				}
			}
		})
	}
}

func TestUpstreamV462ModifiedOps(t *testing.T) {
	t.Run("editor screenshot 新增4个三态flag且既有契约不变", func(t *testing.T) {
		op, ok := ops.Lookup("editor", "screenshot")
		if !ok {
			t.Fatal("editor screenshot 不存在")
		}
		if op.Write {
			t.Error("editor screenshot 的 Write 必须保持 false（--source game 需在 playing 下可用）")
		}
		if op.Timeout != ops.ScreenshotTimeout {
			t.Errorf("editor screenshot Timeout = %s，want ScreenshotTimeout", op.Timeout)
		}
		if len(op.CLIFlags) != 9 {
			t.Errorf("editor screenshot CLIFlags 数量 = %d，want 保持 9 不变", len(op.CLIFlags))
		}
		byFlag := map[string]ops.ParamSpec{}
		for _, p := range op.Params {
			if _, dup := byFlag[p.Flag]; dup {
				t.Errorf("editor screenshot 重复 flag --%s", p.Flag)
			}
			byFlag[p.Flag] = p
		}
		// 既有 13 个参数保持不变。
		existing := map[string][3]string{
			"source":         {"source", ops.KindString, "viewport"},
			"max-resolution": {"max_resolution", ops.KindInt, "640"},
			"include-image":  {"include_image", ops.KindBool, "true"},
			"view-target":    {"view_target", ops.KindString, ""},
			"coverage":       {"coverage", ops.KindBool, "false"},
			"elevation":      {"elevation", ops.KindFloat, ""},
			"azimuth":        {"azimuth", ops.KindFloat, ""},
			"fov":            {"fov", ops.KindFloat, ""},
			"user-prompt":    {"user_prompt", ops.KindString, ""},
			"width":          {"width", ops.KindInt, ""},
			"height":         {"height", ops.KindInt, ""},
			"save-to":        {"save_to", ops.KindString, ""},
			"overwrite":      {"overwrite", ops.KindBool, "false"},
		}
		if len(byFlag) != len(existing)+4 {
			t.Errorf("editor screenshot Params 总数 = %d，want %d（13 旧 + 4 新）", len(byFlag), len(existing)+4)
		}
		for flag, want := range existing {
			p, ok := byFlag[flag]
			if !ok {
				t.Errorf("既有 flag --%s 丢失", flag)
				continue
			}
			if p.Param != want[0] || p.Kind != want[1] || p.Default != want[2] || p.Required {
				t.Errorf("既有 flag --%s 被改动：%+v", flag, p)
			}
		}
		// 新增 4 个参数：Default 必须为 ""（KindBool 未传不发，显式 false 也发）。
		wantNew := map[string][2]string{
			"render-mode":       {"render_mode", ops.KindString},
			"orthographic-view": {"orthographic_view", ops.KindString},
			"show-grid":         {"show_grid", ops.KindBool},
			"show-gizmos":       {"show_gizmos", ops.KindBool},
		}
		for flag, want := range wantNew {
			p, ok := byFlag[flag]
			if !ok {
				t.Errorf("editor screenshot 缺少新 flag --%s", flag)
				continue
			}
			if p.Param != want[0] || p.Kind != want[1] || p.Required || p.Default != "" || p.Usage == "" {
				t.Errorf("新 flag --%s 规格不符：%+v，want Param=%s Kind=%s Required=false Default=\"\"", flag, p, want[0], want[1])
			}
		}
		docAndResp := op.DocNote + "\n" + op.ResponseNote
		for _, tok := range []string{"cull_mask", "show_grid", "show_gizmos", "render_mode", "orthographic_view", "custom"} {
			if !strings.Contains(docAndResp, tok) {
				t.Errorf("editor screenshot 说明缺少 %q", tok)
			}
		}
	})

	t.Run("game input-key 条件必填与 unicode", func(t *testing.T) {
		op, ok := ops.Lookup("game", "input-key")
		if !ok {
			t.Fatal("game input-key 不存在")
		}
		if op.PluginCommand != "game_command" || op.WrapOp != "input_key" || op.Write || op.Timeout != ops.GameTimeout {
			t.Errorf("game input-key 基础契约不符：%+v", op)
		}
		if len(op.Params) != 4 {
			t.Fatalf("game input-key Params 数 = %d，want 4", len(op.Params))
		}
		byFlag := map[string]ops.ParamSpec{}
		for _, p := range op.Params {
			byFlag[p.Flag] = p
		}
		key, ok := byFlag["key"]
		if !ok || key.Param != "key" || key.Kind != ops.KindString || key.Required || key.Default != "" {
			t.Errorf("input-key --key 应为 Required=false 的可选 string：%+v", key)
		}
		uni, ok := byFlag["unicode"]
		if !ok || uni.Param != "unicode" || uni.Kind != ops.KindString || uni.Required || uni.Default != "" || uni.Usage == "" {
			t.Errorf("input-key --unicode 应为 KindString/Required=false/Default=\"\"：%+v", uni)
		}
		if p := byFlag["pressed"]; p.Kind != ops.KindBool || p.Default != "true" || p.Required {
			t.Errorf("input-key --pressed 被改动：%+v", p)
		}
		if p := byFlag["echo"]; p.Kind != ops.KindBool || (p.Default != "false" && p.Default != "") || p.Required {
			t.Errorf("input-key --echo 被改动：%+v", p)
		}
		allText := op.DocNote + "\n" + op.ResponseNote + "\n" + op.HelpNote
		for _, tok := range []string{"unicode", "sent", "--params"} {
			if !strings.Contains(allText, tok) {
				t.Errorf("input-key 说明缺少 %q", tok)
			}
		}
	})
}
