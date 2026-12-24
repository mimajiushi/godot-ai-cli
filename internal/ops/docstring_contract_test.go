package ops_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/mimajiushi/godot-ai-cli/internal/ops"
)

// TestDocStringsDoNotEmitSubCodeConstantNames 防止 CLI 文档字符串把 GDScript 错误码
// 常量名误当成 wire sub_code 值写给 agent：
// GDScript 内部常量名（如 SUB_EDITOR_PLAYING、GAME_FAILURE_SUB_REPORTED）与线上实际
// 返回的 sub_code 字符串（如 EDITOR_PLAYING、GAME_REPORTED_ERROR）不同，agent 按文档
// 里的常量名去匹配响应 sub_code 会永远匹配不上。本测试直接从插件 error_codes.gd 的
// 真实常量定义构建「常量名集合」与「wire 值集合」，扫描 ops.All() 全部文档字符串。
func TestDocStringsDoNotEmitSubCodeConstantNames(t *testing.T) {
	// 1. 解析插件 error_codes.gd 的 const NAME := "WIRE_VALUE" 定义。
	data, err := os.ReadFile("../../plugin/godot_ai/utils/error_codes.gd")
	if err != nil {
		t.Fatalf("读取 plugin/godot_ai/utils/error_codes.gd 失败: %v", err)
	}
	constRe := regexp.MustCompile(`(?m)^const\s+([A-Z0-9_]+)\s*:=\s*"([A-Z0-9_]+)"`)
	cmap := map[string]string{}
	wireValues := map[string]bool{}
	subConstNames := map[string]bool{}
	for _, m := range constRe.FindAllStringSubmatch(string(data), -1) {
		name, wireVal := m[1], m[2]
		cmap[name] = wireVal
		wireValues[wireVal] = true
		// 常量名与 wire 值不同的项就是「常量名带 SUB 段而 wire 值不带」的子码常量定义。
		if name != wireVal {
			subConstNames[name] = true
		}
	}
	if len(cmap) <= 50 {
		t.Fatalf("error_codes.gd 解析出的常量数 = %d，期望 > 50（正则可能失效，拒绝空跑）", len(cmap))
	}
	if len(subConstNames) == 0 {
		t.Fatal("subConstNames（name != wireVal）集合为空，提取规则异常")
	}
	// 断言 4 个代表性子码常量名确实被提取进集合，证明常量名→wire 值映射准确。
	for _, want := range []string{
		"SUB_EDITOR_VIEWPORT_UNAVAILABLE",
		"SUB_EDITOR_GAME_NOT_RUNNING",
		"GAME_NOT_READY_SUB_BREAK",
		"GAME_FAILURE_SUB_REPORTED",
	} {
		if !subConstNames[want] {
			t.Fatalf("subConstNames 缺少代表项 %q（其 wire 值应为 %q），提取结果不可信", want, cmap[want])
		}
	}

	// 大写下划线 token 正则，以及两种 sub_code 值提取正则（普通引号/无引号、转义引号）。
	tokenRe := regexp.MustCompile(`[A-Z][A-Z0-9_]{2,}`)
	subCodeReQuoted := regexp.MustCompile(`sub_code="?([A-Z][A-Z0-9_]*)"?`)
	subCodeReEscaped := regexp.MustCompile(`sub_code=\\?"([A-Z][A-Z0-9_]*)`)

	// checkText 对单段文本做两条检查：不得出现子码常量名；提取到的 sub_code 值必须是真实 wire 值。
	checkText := func(t *testing.T, opKey, fieldName, text string) {
		t.Helper()
		// 同字段同名常量只报一次，保持报错输出清晰。
		reportedConst := map[string]bool{}
		for _, tok := range tokenRe.FindAllString(text, -1) {
			if subConstNames[tok] && !reportedConst[tok] {
				reportedConst[tok] = true
				t.Errorf("%s 的 %s 中出现了 GDScript 子码常量名 %q，文档必须改写为其真实 wire 值 %q",
					opKey, fieldName, tok, cmap[tok])
			}
		}
		seenVal := map[string]bool{}
		for _, re := range []*regexp.Regexp{subCodeReQuoted, subCodeReEscaped} {
			for _, m := range re.FindAllStringSubmatch(text, -1) {
				val := m[1]
				if seenVal[val] {
					continue
				}
				seenVal[val] = true
				if !wireValues[val] {
					t.Errorf("%s 的 %s 中 sub_code 值 %q 不是 error_codes.gd 定义的任何 wire 值（疑似常量名或臆造值）",
						opKey, fieldName, val)
				}
			}
		}
	}

	// 3. 遍历 ops.All()：DocNote + ResponseNote + HelpNote 拼接串，以及所有参数的 Usage。
	for _, op := range ops.All() {
		opKey := op.Domain + "/" + op.Name
		combined := op.DocNote + "\n" + op.ResponseNote + "\n" + op.HelpNote
		checkText(t, opKey, "DocNote/ResponseNote/HelpNote", combined)
		for _, p := range op.Params {
			checkText(t, opKey, "Usage(--"+p.Flag+")", p.Usage)
		}
	}

	// 4. 专项钉 editor eval：旧「语法错误导致 debugger break 再由游戏 auto-resume」描述必须清除，
	// 且 DocNote 必须写明编辑器侧预编译（pre-compil）拦截。
	evalOp, ok := ops.Lookup("editor", "eval")
	if !ok {
		t.Fatal("ops.Lookup(editor, eval) 未命中，editor eval 必须存在")
	}
	if strings.Contains(evalOp.DocNote, "the game auto-resumes from the debugger break it caused") {
		t.Error("editor/eval 的 DocNote 仍包含过时子串 \"the game auto-resumes from the debugger break it caused\"（语法错误在编辑器预编译阶段拦截，不会使游戏 break）")
	}
	if !strings.Contains(strings.ToLower(evalOp.DocNote), "pre-compil") {
		t.Error("editor/eval 的 DocNote 转小写后未包含 \"pre-compil\"（未写明编辑器侧预编译拦截行为）")
	}
}
