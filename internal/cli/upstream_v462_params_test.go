package cli

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/mimajiushi/godot-ai-cli/internal/ops"
)

// 本文件测试上游 v4.6.2 同步新增/修改 op 的 collectParams 参数收集、三态布尔、
// 条件必填与 WrapOp 内层结构。所有用例均离线构造 newOpCommand leaf，不启动 daemon/编辑器、不连端口。

func setTestFlags(t *testing.T, cmd *cobra.Command, kv map[string]string) {
	t.Helper()
	for k, v := range kv {
		if err := cmd.Flags().Set(k, v); err != nil {
			t.Fatalf("设置 --%s=%q 失败（flag 未注册或类型不符）: %v", k, v, err)
		}
	}
}

// collectWrappedInner 调用 collectParams 并解开 WrapOp 信封，返回 (外层, 内层 params, error)。
// WrapOp 包装后的结构为 {"op": WrapOp, "params": {...}}，断言必须落在内层 got["params"] 上。
func collectWrappedInner(cmd *cobra.Command, op ops.OpSpec) (map[string]any, map[string]any, error) {
	got, err := collectParams(cmd, op)
	if err != nil {
		return nil, nil, err
	}
	if op.WrapOp != "" && got["op"] != op.WrapOp {
		return got, nil, &paramTestError{msg: "WrapOp 外层 op 字段与 OpSpec.WrapOp 不一致"}
	}
	inner, ok := got["params"].(map[string]any)
	if !ok {
		return got, nil, &paramTestError{msg: "WrapOp 内层 params 不是 map[string]any（或未被包装）"}
	}
	return got, inner, nil
}

type paramTestError struct{ msg string }

func (e *paramTestError) Error() string { return e.msg }

func TestUpstreamV462ScreenshotParams(t *testing.T) {
	t.Run("未传4个新flag时全部省略", func(t *testing.T) {
		op, cmd := leafFor(t, "editor", "screenshot")
		got, err := collectParams(cmd, op)
		if err != nil {
			t.Fatalf("collectParams 失败: %v", err)
		}
		for _, key := range []string{"show_grid", "show_gizmos", "render_mode", "orthographic_view"} {
			if v, ok := got[key]; ok {
				t.Errorf("未传时 %q 不应出现在 wire params：%v", key, v)
			}
		}
		// 既有参数默认行为不变。
		if got["source"] != "viewport" || got["max_resolution"] != 640 || got["include_image"] != true {
			t.Errorf("既有默认参数漂移: %v", got)
		}
	})

	t.Run("显式false与true布尔三态", func(t *testing.T) {
		op, cmd := leafFor(t, "editor", "screenshot")
		setTestFlags(t, cmd, map[string]string{"show-grid": "false", "show-gizmos": "false"})
		got, err := collectParams(cmd, op)
		if err != nil {
			t.Fatalf("collectParams 失败: %v", err)
		}
		for _, key := range []string{"show_grid", "show_gizmos"} {
			v, exists := got[key]
			b, isBool := v.(bool)
			if !exists || !isBool || b != false {
				t.Errorf("%q 应为存在的 bool false，实际 exists=%v value=%#v (%T)", key, exists, v, v)
			}
		}

		op, cmd = leafFor(t, "editor", "screenshot")
		setTestFlags(t, cmd, map[string]string{"show-grid": "true", "show-gizmos": "true"})
		got, err = collectParams(cmd, op)
		if err != nil {
			t.Fatalf("collectParams 失败: %v", err)
		}
		if got["show_grid"] != true || got["show_gizmos"] != true {
			t.Errorf("显式 true 未正确上线: %v", got)
		}
	})

	t.Run("render-mode与orthographic-view参数进map", func(t *testing.T) {
		op, cmd := leafFor(t, "editor", "screenshot")
		setTestFlags(t, cmd, map[string]string{
			"render-mode": "unshaded", "orthographic-view": "custom",
			"elevation": "10", "azimuth": "20", "view-target": "/Root/Camera3D",
		})
		got, err := collectParams(cmd, op)
		if err != nil {
			t.Fatalf("collectParams 失败: %v", err)
		}
		if got["render_mode"] != "unshaded" || got["orthographic_view"] != "custom" ||
			got["elevation"] != 10.0 || got["azimuth"] != 20.0 || got["view_target"] != "/Root/Camera3D" {
			t.Errorf("新截图参数 wire map 不符: %v", got)
		}
	})

	t.Run("空格分隔布尔--show-grid false与--show-gizmos false", func(t *testing.T) {
		// 模拟 Cobra 真实执行顺序：ParseFlags 解析 "--show-grid"（布尔零参数值 true），
		// 剩余位置参数 "false" 交给 boolFlagValueArgs 校验回填到唯一的已改布尔 flag。
		for _, tc := range []struct {
			args []string
			key  string
			want bool
		}{
			{[]string{"--show-grid", "false"}, "show_grid", false},
			{[]string{"--show-gizmos", "false"}, "show_gizmos", false},
			{[]string{"--show-grid", "true"}, "show_grid", true},
			{[]string{"--show-grid=false"}, "show_grid", false},
		} {
			op, cmd := leafFor(t, "editor", "screenshot")
			if err := cmd.ParseFlags(tc.args); err != nil {
				t.Fatalf("ParseFlags(%v) 失败: %v", tc.args, err)
			}
			if cmd.Args != nil {
				if err := cmd.ValidateArgs(cmd.Flags().Args()); err != nil {
					t.Fatalf("ValidateArgs(%v) 失败: %v", tc.args, err)
				}
			}
			got, err := collectParams(cmd, op)
			if err != nil {
				t.Fatalf("collectParams 失败: %v", err)
			}
			v, exists := got[tc.key]
			if !exists || v != tc.want {
				t.Errorf("args=%v: %s = %#v (exists=%v)，want %v", tc.args, tc.key, v, exists, tc.want)
			}
		}
	})
}

func TestUpstreamV462AudioInteractiveCreateParams(t *testing.T) {
	const clipsJSON = `[{"name":"intro","stream_path":"res://audio/intro.wav"},{"name":"loop","stream_path":"res://audio/loop.ogg"}]`
	t.Run("未传initial-clip时省略键", func(t *testing.T) {
		op, cmd := leafFor(t, "audio", "interactive-create")
		setTestFlags(t, cmd, map[string]string{"path": "res://audio/music.tres", "clips": clipsJSON})
		got, err := collectParams(cmd, op)
		if err != nil {
			t.Fatalf("collectParams 失败: %v", err)
		}
		if _, ok := got["initial_clip"]; ok {
			t.Errorf("未传 --initial-clip 时 initial_clip 不应上线: %v", got)
		}
		if got["path"] != "res://audio/music.tres" {
			t.Errorf("path 不符: %v", got)
		}
		clips, ok := got["clips"].([]any)
		if !ok || len(clips) != 2 {
			t.Fatalf("clips 类型或长度不符: %#v", got["clips"])
		}
		first, ok := clips[0].(map[string]any)
		if !ok || first["name"] != "intro" || first["stream_path"] != "res://audio/intro.wav" {
			t.Errorf("clips[0] 结构不符: %#v", clips[0])
		}
	})

	t.Run("显式initial-clip时发送", func(t *testing.T) {
		op, cmd := leafFor(t, "audio", "interactive-create")
		setTestFlags(t, cmd, map[string]string{
			"path": "res://audio/music.tres", "clips": clipsJSON, "initial-clip": "intro",
		})
		got, err := collectParams(cmd, op)
		if err != nil {
			t.Fatalf("collectParams 失败: %v", err)
		}
		if got["initial_clip"] != "intro" {
			t.Errorf("initial_clip = %v，want intro", got["initial_clip"])
		}
	})

	t.Run("params提供必填键与缺失必填校验", func(t *testing.T) {
		op, cmd := leafFor(t, "audio", "interactive-create")
		setTestFlags(t, cmd, map[string]string{
			"params": `{"path":"res://audio/m.tres","clips":[{"name":"a","stream_path":"res://a.ogg"}],"initial_clip":"a"}`,
		})
		got, err := collectParams(cmd, op)
		if err != nil || got["initial_clip"] != "a" {
			t.Errorf("--params 提供 initial_clip 应通过：err=%v got=%v", err, got)
		}

		op, cmd = leafFor(t, "audio", "interactive-create")
		setTestFlags(t, cmd, map[string]string{"path": "res://audio/m.tres"})
		if _, err := collectParams(cmd, op); err == nil {
			t.Error("缺少必填 --clips 时应报错")
		}
	})
}

func TestUpstreamV462InputKeyParams(t *testing.T) {
	// inputKeyCase 表驱动覆盖 --key/--unicode 条件必填、数字字符串规范化、
	// --params 合并后校验，以及 WrapOp 包装后的内层断言。
	cases := []struct {
		name      string
		flags     map[string]string
		wantErr   bool
		wantKey   string // 非空表示期望 inner["key"] 为该字符串
		wantNoKey bool   // true 表示期望 inner 不含 key 键（未传时默认 "" 被省略）
		checkUni  func(t *testing.T, inner map[string]any)
	}{
		{
			name: "只传--key-Space", flags: map[string]string{"key": "Space"},
			wantKey: "Space", wantNoKey: false,
			checkUni: func(t *testing.T, inner map[string]any) {
				if _, ok := inner["unicode"]; ok {
					t.Errorf("未传 unicode 时内层不应含 unicode 键: %v", inner)
				}
				if inner["pressed"] != true {
					t.Errorf("默认 pressed 应为 true: %v", inner)
				}
			},
		},
		{
			name: "只传--unicode中文字符", flags: map[string]string{"unicode": "中"},
			wantNoKey: true,
			checkUni: func(t *testing.T, inner map[string]any) {
				s, ok := inner["unicode"].(string)
				if !ok || s != "中" {
					t.Errorf("内层 unicode 应为字符串 \"中\"，实际 %#v (%T)", inner["unicode"], inner["unicode"])
				}
			},
		},
		{
			name: "只传--unicode单字符A保持字符串", flags: map[string]string{"unicode": "A"},
			wantNoKey: true,
			checkUni: func(t *testing.T, inner map[string]any) {
				if s, ok := inner["unicode"].(string); !ok || s != "A" {
					t.Errorf("单字符 \"A\" 应保留字符串，实际 %#v (%T)", inner["unicode"], inner["unicode"])
				}
			},
		},
		{
			name: "只传--unicode数字字符串65转int", flags: map[string]string{"unicode": "65"},
			wantNoKey: true,
			checkUni: func(t *testing.T, inner map[string]any) {
				n, ok := inner["unicode"].(int)
				if !ok || n != 65 {
					t.Errorf("数字字符串 \"65\" 应规范化为 int(65)，实际 %#v (%T)", inner["unicode"], inner["unicode"])
				}
			},
		},
		{
			name: "unicode带空格数字字符串规范化", flags: map[string]string{"unicode": " 20013 "},
			wantNoKey: true,
			checkUni: func(t *testing.T, inner map[string]any) {
				if n, ok := inner["unicode"].(int); !ok || n != 20013 {
					t.Errorf("带空格数字字符串应转 int(20013)，实际 %#v (%T)", inner["unicode"], inner["unicode"])
				}
			},
		},
		{
			name: "--unicode与--key同时传", flags: map[string]string{"unicode": "65", "key": "A"},
			wantKey: "A",
			checkUni: func(t *testing.T, inner map[string]any) {
				if n, ok := inner["unicode"].(int); !ok || n != 65 {
					t.Errorf("unicode = %#v，want int(65)", inner["unicode"])
				}
			},
		},
		{
			name: "两者都不传报错", flags: nil, wantErr: true,
		},
		{
			name: "显式--unicode-0无key报错", flags: map[string]string{"unicode": "0"}, wantErr: true,
		},
		{
			name: "负数unicode无key报错", flags: map[string]string{"unicode": "-5"}, wantErr: true,
		},
		{
			name: "显式空unicode无key报错", flags: map[string]string{"unicode": ""}, wantErr: true,
		},
		{
			name: "非空多字符串unicode交给插件判定", flags: map[string]string{"unicode": "ab"},
			wantNoKey: true,
			checkUni: func(t *testing.T, inner map[string]any) {
				// CLI 只拦截 不存在/空串/数值<=0；多字符串由插件 _resolve_unicode_param 在 data 里回 sent:false。
				if s, ok := inner["unicode"].(string); !ok || s != "ab" {
					t.Errorf("多字符串应原样透传给插件，实际 %#v", inner["unicode"])
				}
			},
		},
		{
			name: "--params整数unicode无key通过且保留float64", flags: map[string]string{"params": `{"unicode": 65}`},
			wantNoKey: true,
			checkUni: func(t *testing.T, inner map[string]any) {
				n, ok := inner["unicode"].(float64)
				if !ok || n != 65 {
					t.Errorf("--params 的 JSON 数字应保留 float64(65)（不转字符串/int），实际 %#v (%T)", inner["unicode"], inner["unicode"])
				}
			},
		},
		{
			name: "--params浮点0码点无key报错", flags: map[string]string{"params": `{"unicode": 0}`}, wantErr: true,
		},
		{
			name: "--params字符串unicode中通过", flags: map[string]string{"params": `{"unicode": "中"}`},
			wantNoKey: true,
			checkUni: func(t *testing.T, inner map[string]any) {
				if s, ok := inner["unicode"].(string); !ok || s != "中" {
					t.Errorf("--params unicode='中' 应为字符串，实际 %#v", inner["unicode"])
				}
			},
		},
		{
			name: "旧行为兼容--params给key", flags: map[string]string{"params": `{"key":"Space"}`},
			wantKey: "Space",
			checkUni: func(t *testing.T, inner map[string]any) {
				if _, ok := inner["unicode"]; ok {
					t.Errorf("不应凭空多出 unicode 键: %v", inner)
				}
			},
		},
		{
			name: "显式typed-flag覆盖params同名字段", flags: map[string]string{
				"params": `{"key":"Space","unicode":65}`, "key": "B",
			},
			wantKey: "B",
			checkUni: func(t *testing.T, inner map[string]any) {
				if inner["unicode"] != 65.0 {
					t.Errorf("--params 基值 unicode=65 应保留: %v", inner)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			op, cmd := leafFor(t, "game", "input-key")
			if len(tc.flags) > 0 {
				setTestFlags(t, cmd, tc.flags)
			}
			got, inner, err := collectWrappedInner(cmd, op)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("期望 collectParams 报错但成功了: got=%v", got)
				}
				if !strings.Contains(err.Error(), "game input-key needs --key or a non-zero --unicode") {
					t.Errorf("错误消息 %q 未包含预期的条件必填提示", err.Error())
				}
				return
			}
			if err != nil {
				t.Fatalf("collectParams 失败: %v", err)
			}
			if got["op"] != "input_key" {
				t.Errorf("外层 op = %v，want input_key", got["op"])
			}
			if tc.wantKey != "" && inner["key"] != tc.wantKey {
				t.Errorf("内层 key = %#v，want %q", inner["key"], tc.wantKey)
			}
			if tc.wantNoKey {
				if v, ok := inner["key"]; ok {
					t.Errorf("未传 key 时内层不应含 key 键，实际 %#v", v)
				}
			}
			if tc.checkUni != nil {
				tc.checkUni(t, inner)
			}
		})
	}

	t.Run("input-key的--pressed false与--pressed=false两种写法", func(t *testing.T) {
		for _, args := range [][]string{
			{"--key", "Space", "--pressed", "false"},
			{"--key", "Space", "--pressed=false"},
		} {
			op, cmd := leafFor(t, "game", "input-key")
			if err := cmd.ParseFlags(args); err != nil {
				t.Fatalf("ParseFlags(%v) 失败: %v", args, err)
			}
			if err := cmd.ValidateArgs(cmd.Flags().Args()); err != nil {
				t.Fatalf("ValidateArgs(%v) 失败: %v", args, err)
			}
			_, inner, err := collectWrappedInner(cmd, op)
			if err != nil {
				t.Fatalf("collectParams 失败: %v", err)
			}
			if inner["pressed"] != false {
				t.Errorf("args=%v: 内层 pressed = %#v，want bool false", args, inner["pressed"])
			}
		}
	})
}

func TestUpstreamV462TypeTextParams(t *testing.T) {
	t.Run("text与submit进入type_text包装内层", func(t *testing.T) {
		op, cmd := leafFor(t, "game", "type-text")
		setTestFlags(t, cmd, map[string]string{"text": "你好", "submit": "true"})
		got, inner, err := collectWrappedInner(cmd, op)
		if err != nil {
			t.Fatalf("collectParams 失败: %v", err)
		}
		if got["op"] != "type_text" {
			t.Errorf("外层 op = %v，want type_text", got["op"])
		}
		if inner["text"] != "你好" || inner["submit"] != true {
			t.Errorf("内层参数不符: %v", inner)
		}
	})

	t.Run("未传submit时省略submit键", func(t *testing.T) {
		op, cmd := leafFor(t, "game", "type-text")
		if err := cmd.ParseFlags([]string{"--text", "hello"}); err != nil {
			t.Fatal(err)
		}
		got, err := collectParams(cmd, op)
		if err != nil {
			t.Fatalf("collectParams 失败: %v", err)
		}
		inner, ok := got["params"].(map[string]any)
		if !ok || got["op"] != "type_text" {
			t.Fatalf("WrapOp 包装不符: %v", got)
		}
		if _, exists := inner["submit"]; exists {
			t.Errorf("未传 --submit 时 submit 不应上线: %v", inner)
		}
		if inner["text"] != "hello" {
			t.Errorf("text 不符: %v", inner)
		}
	})

	t.Run("缺少text时报错", func(t *testing.T) {
		op, cmd := leafFor(t, "game", "type-text")
		if _, err := collectParams(cmd, op); err == nil {
			t.Error("缺少必填 --text 时应报错")
		}
	})
}

func TestUpstreamV462ProfilerAndInstantiateDefaults(t *testing.T) {
	t.Run("profiler-start默认max-functions且可选JSON布尔省略", func(t *testing.T) {
		op, cmd := leafFor(t, "game", "profiler-start")
		got, err := collectParams(cmd, op)
		if err != nil {
			t.Fatalf("collectParams 失败: %v", err)
		}
		if got["max_functions"] != 128 {
			t.Errorf("max_functions 默认应为 128: %v", got)
		}
		if _, ok := got["profilers"]; ok {
			t.Errorf("未传 --profilers 时应省略: %v", got)
		}
		if _, ok := got["include_native"]; ok {
			t.Errorf("未传 --include-native 时应省略: %v", got)
		}

		setTestFlags(t, cmd, map[string]string{"profilers": `["visual"]`, "include-native": "true"})
		got, err = collectParams(cmd, op)
		if err != nil || got["include_native"] != true {
			t.Errorf("显式 include-native=true 应上线: err=%v got=%v", err, got)
		}
		arr, ok := got["profilers"].([]any)
		if !ok || len(arr) != 1 || arr[0] != "visual" {
			t.Errorf("profilers 应为 JSON 数组 [\"visual\"]: %#v", got["profilers"])
		}
	})

	t.Run("profiler-get默认per-frame-limit-500且0值省略显式0发送", func(t *testing.T) {
		op, cmd := leafFor(t, "game", "profiler-get")
		got, err := collectParams(cmd, op)
		if err != nil {
			t.Fatalf("collectParams 失败: %v", err)
		}
		if got["top_n"] != 20 || got["sort_by"] != "self" || got["per_frame_limit"] != 500 {
			t.Errorf("profiler_get 非零默认值不符: %v", got)
		}
		for _, key := range []string{"last_frames", "per_frame", "per_frame_offset", "custom_monitors_offset"} {
			if _, ok := got[key]; ok {
				t.Errorf("零值默认 %q 未传时应省略: %v", key, got)
			}
		}
		setTestFlags(t, cmd, map[string]string{"last-frames": "0"})
		got, err = collectParams(cmd, op)
		if err != nil {
			t.Fatalf("collectParams 失败: %v", err)
		}
		if v, ok := got["last_frames"]; !ok || v != 0 {
			t.Errorf("显式 --last-frames 0 应发送 last_frames=0: %v", got)
		}
	})

	t.Run("scene-instantiate默认space-local且JSON字段省略", func(t *testing.T) {
		op, cmd := leafFor(t, "scene", "instantiate")
		setTestFlags(t, cmd, map[string]string{"scene-path": "res://enemy.tscn"})
		got, err := collectParams(cmd, op)
		if err != nil {
			t.Fatalf("collectParams 失败: %v", err)
		}
		if got["scene_path"] != "res://enemy.tscn" || got["space"] != "local" {
			t.Errorf("基础参数与默认 space 不符: %v", got)
		}
		for _, key := range []string{"position", "rotation_degrees", "scale", "parent_path", "name", "scene_file"} {
			if _, ok := got[key]; ok {
				t.Errorf("可选 %q 未传时应省略: %v", key, got)
			}
		}
	})
}
