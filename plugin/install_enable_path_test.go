package plugin_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mimajiushi/godot-ai-cli/plugin"
)

// TestEnablePathForm 钉住 plugin.Enable（及其只读预览 EnableDecision）对
// project.godot [editor_plugins] enabled 数组中「标准路径形式」插件项的识别：
// 上游 v4 / Godot 4.4+ 用 "res://addons/godot_ai/plugin.cfg" 表示已启用插件，
// 不能因为它不是紧跟闭合引号的裸 "godot_ai" 就误判未启用并重复追加。
// 只用 t.TempDir() 本地文件（复用 install_test.go 的 newProject），纯本地文本读写，无网络/外部命令。
func TestEnablePathForm(t *testing.T) {
	cases := []struct {
		name        string
		before      string
		wantChanged bool   // 期望第一次 Enable 的返回值
		wantAfter   string // 期望第一次 Enable 后的完整磁盘内容（逐字节比对）
		extraCheck  func(t *testing.T, after string)
	}{
		{
			// 1. 上游 tests/godot/project.godot 标准写法：仅含完整路径项。
			name: "standard path entry is already enabled",
			before: `[editor_plugins]

enabled=PackedStringArray("res://addons/godot_ai/plugin.cfg")
`,
			wantChanged: false,
			extraCheck: func(t *testing.T, after string) {
				if strings.Contains(after, `"godot_ai"`) {
					t.Errorf("不应追加裸 \"godot_ai\" 元素：\n%s", after)
				}
			},
		},
		{
			// 2. 混合其它插件的路径形式：其它插件保留，不新增裸 "godot_ai"。
			name: "path entry alongside other plugins stays untouched",
			before: `[editor_plugins]

enabled=PackedStringArray("other_plugin", "res://addons/godot_ai/plugin.cfg")
`,
			wantChanged: false,
			extraCheck: func(t *testing.T, after string) {
				if !strings.Contains(after, `"other_plugin"`) {
					t.Errorf("other_plugin 丢失：\n%s", after)
				}
				if strings.Contains(after, `"godot_ai"`) {
					t.Errorf("不应新增裸 \"godot_ai\" 元素：\n%s", after)
				}
			},
		},
		{
			// 3. CRLF 行尾 + 路径形式 enabled：既不改动，也不能把 CRLF 行尾破坏或混入 LF。
			name:        "CRLF line endings preserved when path form already enabled",
			before:      "[editor_plugins]\r\n\r\nenabled=PackedStringArray(\"res://addons/godot_ai/plugin.cfg\")\r\n",
			wantChanged: false,
			extraCheck: func(t *testing.T, after string) {
				if strings.Count(after, "\r\n") != 3 {
					t.Errorf("CRLF 行数期望 3，实际内容：%q", after)
				}
				if strings.Contains(strings.ReplaceAll(after, "\r\n", ""), "\n") {
					t.Errorf("CRLF 文件被混入了裸 LF 行尾：%q", after)
				}
			},
		},
		{
			// 4. 负向对照：前缀相似的不同插件路径（godot_ai_other）不是 godot_ai 本身，
			// 必须仍然追加裸 "godot_ai"（验证带闭合引号的精确匹配没有误伤前缀相似插件）。
			name: "similar prefix plugin path still enables godot_ai",
			before: `[editor_plugins]

enabled=PackedStringArray("res://addons/godot_ai_other/plugin.cfg")
`,
			wantChanged: true,
			wantAfter: `[editor_plugins]

enabled=PackedStringArray("res://addons/godot_ai_other/plugin.cfg", "godot_ai")
`,
			extraCheck: func(t *testing.T, after string) {
				if !strings.Contains(after, `"res://addons/godot_ai_other/plugin.cfg"`) {
					t.Errorf("前缀相似插件项被改动或丢失：\n%s", after)
				}
				if strings.Count(after, `"godot_ai"`) != 1 {
					t.Errorf("应恰好包含 1 个裸 \"godot_ai\" 元素，实际计数 %d：\n%s", strings.Count(after, `"godot_ai"`), after)
				}
			},
		},
		{
			// 5. 回归原逻辑：已含裸 "godot_ai" 的老写法仍然是 no-op。
			name: "bare godot_ai entry remains a no-op",
			before: `[editor_plugins]

enabled=PackedStringArray("godot_ai")
`,
			wantChanged: false,
			extraCheck: func(t *testing.T, after string) {
				if strings.Count(after, `"godot_ai"`) != 1 {
					t.Errorf("裸 godot_ai 重复：\n%s", after)
				}
			},
		},
		{
			// 6. 历史脏双项（路径 + 裸名并存）：本次只做「不再新增」最小修复，
			// 不擅自删除或重写用户 enabled 数组里的既有项——历史双项的清理由
			// 用户手动 / plugin status 提示或后续独立的清理需求负责，不在本次扩大范围。
			name: "existing dirty double entry is not rewritten or grown",
			before: `[editor_plugins]

enabled=PackedStringArray("res://addons/godot_ai/plugin.cfg", "godot_ai")
`,
			wantChanged: false,
			extraCheck: func(t *testing.T, after string) {
				if strings.Count(after, `"godot_ai"`) != 1 {
					t.Errorf("历史脏双项被擅自删改或继续增长：\n%s", after)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := newProject(t, tc.before)
			projectFile := filepath.Join(dir, "project.godot")
			wantAfter := tc.wantAfter
			if wantAfter == "" {
				wantAfter = tc.before
			}

			// EnableDecision（launch --dry-run / plugin status 预览）与 Enable 共用 enableContent，二者判定必须一致。
			decision, err := plugin.EnableDecision(dir)
			if err != nil {
				t.Fatalf("EnableDecision: %v", err)
			}
			if decision != tc.wantChanged {
				t.Errorf("EnableDecision = %v，期望 %v（预览应与实际 Enable 一致）", decision, tc.wantChanged)
			}

			changed, err := plugin.Enable(dir)
			if err != nil {
				t.Fatalf("Enable: %v", err)
			}
			if changed != tc.wantChanged {
				t.Errorf("第一次 Enable changed = %v，期望 %v", changed, tc.wantChanged)
			}
			raw, err := os.ReadFile(projectFile)
			if err != nil {
				t.Fatal(err)
			}
			if string(raw) != wantAfter {
				t.Errorf("Enable 后磁盘内容与期望逐字节不符：\n  got : %q\n  want: %q", string(raw), wantAfter)
			}
			if tc.extraCheck != nil {
				tc.extraCheck(t, string(raw))
			}

			// 第二次调用必须幂等（changed=false 且磁盘文件不再有任何变化）。
			changed2, err := plugin.Enable(dir)
			if err != nil {
				t.Fatalf("第二次 Enable: %v", err)
			}
			if changed2 {
				t.Errorf("第二次 Enable 仍报告 changed=true（非幂等，说明会重复追加）")
			}
			raw2, err := os.ReadFile(projectFile)
			if err != nil {
				t.Fatal(err)
			}
			if string(raw2) != wantAfter {
				t.Errorf("第二次 Enable 改动了磁盘文件：\n  got : %q\n  want: %q", string(raw2), wantAfter)
			}
		})
	}
}
