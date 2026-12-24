package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/mimajiushi/godot-ai-cli/internal/testutil/mockplugin"
	"github.com/mimajiushi/godot-ai-cli/plugin"
)

// staleRejStubPIDAlive 注入测试专用的编辑器进程存活桩并在测试结束时恢复。
func staleRejStubPIDAlive(t *testing.T, fn func(int) bool) {
	t.Helper()
	orig := rejectionPIDAlive
	rejectionPIDAlive = fn
	t.Cleanup(func() { rejectionPIDAlive = orig })
}

// staleRejRunInstall 在真实本地测试 daemon 上端到端执行 plugin install。
func staleRejRunInstall(t *testing.T, httpPort int, projectDir string) map[string]any {
	t.Helper()
	out, err := runPluginCmd(t, "install", "--project", projectDir,
		"--http-port", strconv.Itoa(httpPort))
	if err != nil {
		t.Fatalf("plugin install: %v (%v)", err, out)
	}
	return out
}

// staleRejHasEntry 判断列表里是否存在匹配 source 与 version 的条目。
func staleRejHasEntry(list []map[string]any, source, version string) bool {
	for _, m := range list {
		if m["source"] == source && m["version"] == version {
			return true
		}
	}
	return false
}

// staleRejAnyRejectionEntry 判断 inMemory 列表里是否混入任何拒绝记录来源条目。
func staleRejAnyRejectionEntry(list []map[string]any) bool {
	for _, m := range list {
		if m["source"] != "connected_session" {
			return true
		}
	}
	return false
}

// staleRejPostProbeRejection 通过 daemon 真实探针自阻端点写入一条
// reason=probe_version_mismatch 的拒绝记录（对应 inMemory 的 probe_rejection）。
func staleRejPostProbeRejection(t *testing.T, httpPort int, httpCap, projectDir, peerVersion string, pid int) {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"plugin_version": peerVersion,
		"editor_pid":     pid,
		"project_path":   projectDir,
		"godot_version":  "4.7.2-stable (official)",
	})
	if err != nil {
		t.Fatal(err)
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/godot-ai/probe-rejection", httpPort)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+httpCap)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST probe-rejection: %v", err)
	}
	defer resp.Body.Close()
	var decoded map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		t.Fatalf("decode probe-rejection response: %v", err)
	}
	if resp.StatusCode != http.StatusOK || decoded["recorded"] != true {
		t.Fatalf("probe-rejection not recorded: status=%d body=%v", resp.StatusCode, decoded)
	}
}

// TestPluginInstallStaleRejectionDeadPidSupersededByReadySession 对应 RS-040 Step 5：
// 死 pid（41001）的旧版 3.2.10 拒绝记录仍在 daemon 环里，但同工程已有运行当前安装
// 版本的就绪会话——inMemory 不得混入死 pid 拒绝项，plugin install 不得给 warning。
func TestPluginInstallStaleRejectionDeadPidSupersededByReadySession(t *testing.T) {
	const deadPID = 41001
	staleRejStubPIDAlive(t, func(pid int) bool { return false })

	dir := stubCacheDir(t)
	d := startRecordedDaemon(t, dir, plugin.PluginVersion())
	projectDir := writeProjectFile(t)
	addr := fmt.Sprintf("127.0.0.1:%d", d.WSPort())

	mockplugin.DialRejected(t, addr, d.Bridge().WSCapability, map[string]any{
		"session_id": "old-dead@0001", "plugin_version": "3.2.10",
		"editor_pid": deadPID, "project_path": projectDir,
	})
	mockplugin.Dial(t, addr, d.Bridge().WSCapability, map[string]any{
		"session_id": "new-ready@0002", "project_path": projectDir,
		"plugin_version": plugin.PluginVersion(), "readiness": "ready",
		"editor_pid": deadPID + 1,
	})

	// 确认 daemon 会话快照已带 ready 会话，避免把会话尚未注册当成过滤生效。
	readyID := readySessionIDForProject(recentSessionsForTest(t, d.HTTPPort()), projectDir)
	if readyID != "new-ready@0002" {
		t.Fatalf("ready session not visible on daemon yet: got %q", readyID)
	}

	inMemory := inMemoryPluginVersions(d.HTTPPort(), projectDir)
	if staleRejAnyRejectionEntry(inMemory) {
		t.Errorf("inMemory must not contain dead-pid rejection entries, got %v", inMemory)
	}
	if !staleRejHasEntry(inMemory, "connected_session", plugin.PluginVersion()) {
		t.Errorf("inMemory must keep connected_session entries, got %v", inMemory)
	}
	if w, ns := editorRestartWarning(plugin.PluginVersion(), inMemory); w != "" || ns != nil {
		t.Errorf("editorRestartWarning must be empty for filtered inMemory, got w=%q ns=%v", w, ns)
	}

	out := staleRejRunInstall(t, d.HTTPPort(), projectDir)
	if w, present := out["warning"]; present {
		t.Errorf("plugin install produced stale warning: %v", w)
	}
	if _, present := out["in_memory_plugin"]; present {
		t.Errorf("plugin install produced stale in_memory_plugin: %v", out["in_memory_plugin"])
	}
	if out["version"] != plugin.PluginVersion() {
		t.Errorf("installed version = %v, want %s", out["version"], plugin.PluginVersion())
	}
}

// TestPluginInstallStaleRejectionDeadPidNoSessionAlsoNoRestartLoop 旧编辑器已退出
// （pid 死、当前 sessions 为空）：拒绝环里的历史旧版本仍不得触发重启告警。
func TestPluginInstallStaleRejectionDeadPidNoSessionAlsoNoRestartLoop(t *testing.T) {
	staleRejStubPIDAlive(t, func(pid int) bool { return false })

	dir := stubCacheDir(t)
	d := startRecordedDaemon(t, dir, plugin.PluginVersion())
	projectDir := writeProjectFile(t)

	mockplugin.DialRejected(t, fmt.Sprintf("127.0.0.1:%d", d.WSPort()), d.Bridge().WSCapability, map[string]any{
		"session_id": "old-closed@0001", "plugin_version": "3.2.10",
		"editor_pid": 41003, "project_path": projectDir,
	})

	inMemory := inMemoryPluginVersions(d.HTTPPort(), projectDir)
	if len(inMemory) != 0 {
		t.Errorf("inMemory should be empty when only dead-pid rejections exist, got %v", inMemory)
	}
	if w, ns := editorRestartWarning(plugin.PluginVersion(), inMemory); w != "" || ns != nil {
		t.Errorf("editorRestartWarning must be empty, got w=%q ns=%v", w, ns)
	}

	out := staleRejRunInstall(t, d.HTTPPort(), projectDir)
	if w, present := out["warning"]; present {
		t.Errorf("plugin install produced restart-loop warning after old editor exited: %v", w)
	}
	if _, present := out["next_steps"]; present {
		t.Errorf("plugin install produced next_steps for dead editor: %v", out["next_steps"])
	}
}

// TestPluginInstallStaleRejectionAlivePidStillWarns 活着的旧版本编辑器（无论握手被拒
// 还是 HTTP 探针自阻）仍必须触发 PROJECT_PLUGIN_MISMATCH warning 与两步 next_steps，
// 证明过滤只针对死进程、不误伤真活着的旧内存插件。
func TestPluginInstallStaleRejectionAlivePidStillWarns(t *testing.T) {
	const alivePID = 41011
	staleRejStubPIDAlive(t, func(pid int) bool { return pid == alivePID })

	t.Run("rejected_handshake", func(t *testing.T) {
		dir := stubCacheDir(t)
		d := startRecordedDaemon(t, dir, plugin.PluginVersion())
		projectDir := writeProjectFile(t)

		mockplugin.DialRejected(t, fmt.Sprintf("127.0.0.1:%d", d.WSPort()), d.Bridge().WSCapability, map[string]any{
			"session_id": "alive-old@0001", "plugin_version": "3.2.10",
			"editor_pid": alivePID, "project_path": projectDir,
		})

		assertStaleRejAliveWarns(t, d.HTTPPort(), projectDir, "rejected_handshake")
	})

	t.Run("probe_rejection", func(t *testing.T) {
		dir := stubCacheDir(t)
		d := startRecordedDaemon(t, dir, plugin.PluginVersion())
		projectDir := writeProjectFile(t)

		staleRejPostProbeRejection(t, d.HTTPPort(), d.Capabilities().HTTP, projectDir, "3.2.10", alivePID)

		assertStaleRejAliveWarns(t, d.HTTPPort(), projectDir, "probe_rejection")
	})
}

func assertStaleRejAliveWarns(t *testing.T, httpPort int, projectDir, wantSource string) {
	t.Helper()
	inMemory := inMemoryPluginVersions(httpPort, projectDir)
	if !staleRejHasEntry(inMemory, wantSource, "3.2.10") {
		t.Errorf("inMemory must include alive %s entry of 3.2.10, got %v", wantSource, inMemory)
	}
	w, ns := editorRestartWarning(plugin.PluginVersion(), inMemory)
	if !strings.Contains(w, "PROJECT_PLUGIN_MISMATCH") || !strings.Contains(w, "3.2.10") {
		t.Errorf("editorRestartWarning warning = %q, want PROJECT_PLUGIN_MISMATCH and 3.2.10", w)
	}
	if len(ns) != 2 {
		t.Errorf("editorRestartWarning nextSteps = %v, want 2 steps", ns)
	}

	out := staleRejRunInstall(t, httpPort, projectDir)
	outW, _ := out["warning"].(string)
	if !strings.Contains(outW, "PROJECT_PLUGIN_MISMATCH") || !strings.Contains(outW, "3.2.10") {
		t.Errorf("plugin install warning = %q, want PROJECT_PLUGIN_MISMATCH and 3.2.10", outW)
	}
	steps, ok := out["next_steps"].([]any)
	if !ok || len(steps) != 2 {
		t.Errorf("plugin install next_steps = %v, want 2 steps", out["next_steps"])
	}
	rawMem, _ := out["in_memory_plugin"].([]any)
	found := false
	for _, item := range rawMem {
		m, _ := item.(map[string]any)
		if m != nil && m["source"] == wantSource && m["version"] == "3.2.10" {
			found = true
		}
	}
	if !found {
		t.Errorf("plugin install in_memory_plugin = %v, want %s 3.2.10 entry", rawMem, wantSource)
	}
}

// TestPluginInstallStaleRejectionMissingPidNotSupersededFallback 无 editor_pid（daemon
// 对 pid<=0 省略该字段，map 中取值为 nil）时的保守兜底：无 ready 会话仍纳入；已有
// 同工程 ready 会话则不纳入。
func TestPluginInstallStaleRejectionMissingPidNotSupersededFallback(t *testing.T) {
	staleRejStubPIDAlive(t, func(pid int) bool { return false })

	t.Run("no ready session keeps fallback", func(t *testing.T) {
		dir := stubCacheDir(t)
		d := startRecordedDaemon(t, dir, plugin.PluginVersion())
		projectDir := writeProjectFile(t)

		// editor_pid 传 0 → bridge RejectionMaps 省略 editor_pid 键。
		mockplugin.DialRejected(t, fmt.Sprintf("127.0.0.1:%d", d.WSPort()), d.Bridge().WSCapability, map[string]any{
			"session_id": "nopid@0001", "plugin_version": "3.2.10",
			"editor_pid": 0, "project_path": projectDir,
		})

		inMemory := inMemoryPluginVersions(d.HTTPPort(), projectDir)
		if !staleRejHasEntry(inMemory, "rejected_handshake", "3.2.10") {
			t.Errorf("without ready session, missing-pid rejection must be kept conservatively, got %v", inMemory)
		}
		out := staleRejRunInstall(t, d.HTTPPort(), projectDir)
		if w, _ := out["warning"].(string); !strings.Contains(w, "PROJECT_PLUGIN_MISMATCH") {
			t.Errorf("expected fallback warning without ready session, got %v", out["warning"])
		}
	})

	t.Run("superseded by ready session", func(t *testing.T) {
		dir := stubCacheDir(t)
		d := startRecordedDaemon(t, dir, plugin.PluginVersion())
		projectDir := writeProjectFile(t)
		addr := fmt.Sprintf("127.0.0.1:%d", d.WSPort())

		mockplugin.DialRejected(t, addr, d.Bridge().WSCapability, map[string]any{
			"session_id": "nopid@0002", "plugin_version": "3.2.10",
			"editor_pid": 0, "project_path": projectDir,
		})
		mockplugin.Dial(t, addr, d.Bridge().WSCapability, map[string]any{
			"session_id": "ready-supersede@0003", "project_path": projectDir,
			"plugin_version": plugin.PluginVersion(), "readiness": "ready",
			"editor_pid": 41015,
		})

		if id := readySessionIDForProject(recentSessionsForTest(t, d.HTTPPort()), projectDir); id != "ready-supersede@0003" {
			t.Fatalf("ready session not visible on daemon yet: got %q", id)
		}
		inMemory := inMemoryPluginVersions(d.HTTPPort(), projectDir)
		if staleRejAnyRejectionEntry(inMemory) {
			t.Errorf("missing-pid rejection must be dropped when superseded by ready session, got %v", inMemory)
		}
		out := staleRejRunInstall(t, d.HTTPPort(), projectDir)
		if w, present := out["warning"]; present {
			t.Errorf("superseded missing-pid rejection produced warning: %v", w)
		}
	})
}

// recentSessionsForTest 读取测试 daemon 当前会话快照（仅用于布景就绪同步校验）。
func recentSessionsForTest(t *testing.T, httpPort int) []any {
	t.Helper()
	body, ok := probeKnownDaemonGET(httpPort, "/godot-ai/cli/sessions")
	if !ok {
		t.Fatalf("cannot fetch sessions from daemon on port %d", httpPort)
	}
	list, _ := body["sessions"].([]any)
	return list
}
