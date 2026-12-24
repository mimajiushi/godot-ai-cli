package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// runRootForDomainExit 经根命令 execute() 包装执行参数，返回精确进程退出码与 stdout。
func runRootForDomainExit(t *testing.T, args ...string) (int, string) {
	t.Helper()
	oldPretty := prettyOutput
	prettyOutput = false
	t.Cleanup(func() { prettyOutput = oldPretty })

	root := NewRootCommand()
	buf := &bytes.Buffer{}
	root.SetOut(buf)
	root.SetErr(&bytes.Buffer{})
	root.SetArgs(args)
	code := execute(root)
	return code, buf.String()
}

// TestDomainParentUnknownSubcommandExitCode FB-5 回归：域父命令下拼错/未知子命令必须
// 走 USAGE_ERROR JSON + exit 1（不得因 Cobra 非 Runnable 提前回 flag.ErrHelp 而 exit 0
// 假成功）；裸域、--help/-h 与真实叶子子命令帮助仍 exit 0 正常打印帮助。
func TestDomainParentUnknownSubcommandExitCode(t *testing.T) {
	// 1) 域下未知子命令名：exit 1 且 stdout 为 USAGE_ERROR JSON。
	for _, args := range [][]string{
		{"script", "totally-bogus-cmd-xyz"},
		{"editor", "bogus-subcmd"},
	} {
		code, stdout := runRootForDomainExit(t, args...)
		if code != 1 {
			t.Errorf("%v: exit code = %d, want 1（stdout=%q）", args, code, stdout)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
			t.Errorf("%v: stdout 不是合法 JSON: %v（stdout=%q）", args, err, stdout)
			continue
		}
		errObj, _ := payload["error"].(map[string]any)
		if errObj == nil {
			t.Errorf("%v: 缺少 error 对象（payload=%v）", args, payload)
			continue
		}
		if errObj["code"] != "USAGE_ERROR" {
			t.Errorf("%v: error.code = %v, want USAGE_ERROR", args, errObj["code"])
		}
		msg, _ := errObj["message"].(string)
		if !strings.Contains(msg, "unknown command") || !strings.Contains(msg, args[0]) {
			t.Errorf("%v: error.message = %q, 应含 unknown command 与域名 %q", args, msg, args[0])
		}
	}

	// 2) 裸 <domain>（0 个位置参数）：打印帮助并 exit 0。
	code, stdout := runRootForDomainExit(t, "script")
	if code != 0 {
		t.Errorf("裸 script exit code = %d, want 0", code)
	}
	if !strings.Contains(stdout, "Usage:") && !strings.Contains(stdout, "Available Commands:") {
		t.Errorf("裸 script stdout 应含帮助文本，实际为 %q", stdout)
	}

	// 3) script --help / script -h：exit 0 帮助正常。
	for _, flagArg := range []string{"--help", "-h"} {
		code, out := runRootForDomainExit(t, "script", flagArg)
		if code != 0 {
			t.Errorf("script %s exit code = %d, want 0", flagArg, code)
		}
		if !strings.Contains(out, "Usage:") {
			t.Errorf("script %s stdout 应含 Usage:，实际为 %q", flagArg, out)
		}
	}

	// 4) 真实叶子子命令帮助 script create -h：exit 0（确认叶子路由未被 parent.RunE 拦截）。
	code, out := runRootForDomainExit(t, "script", "create", "-h")
	if code != 0 {
		t.Errorf("script create -h exit code = %d, want 0（out=%q）", code, out)
	}
	if !strings.Contains(out, "Usage:") {
		t.Errorf("script create -h stdout 应含 Usage:，实际为 %q", out)
	}
}
