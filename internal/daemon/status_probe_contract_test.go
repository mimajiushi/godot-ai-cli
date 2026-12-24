package daemon_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mimajiushi/godot-ai-cli/internal/capability"
	"github.com/mimajiushi/godot-ai-cli/internal/daemon"
)

// TestHandleStatusBearerOnlyContractForPluginProbe 钉住 /godot-ai/status 与插件
// server_lifecycle.gd 中 is_pre_proof_refusal / _probe_with_capability 回退链的
// 跨语言契约锁（只测现有生产行为，不改 daemon 生产代码）：
//   - 带 GodotAI-Status-Proof 认证方案（非 Bearer）或完全无认证头时，必须返回
//     HTTP 401、不带 X-Godot-AI-Status-Proof-Version 头，且 JSON body 的 "error"
//     字段是类型为 string 的精确值 "capability required" —— 插件的 fork 分支据此
//     判为 pre-proof 拒绝并进入 legacy_bearer=true 的 OS 同用户归属门控回退；
//   - 错误 Bearer token 同样必须返回 401（安全门控未放宽）；
//   - 正确 HTTP capability Bearer 必须返回 200，并带齐插件 project_status_payload
//     投影读取的字段（name/server_version/ws_port/instance_id/package_path/telemetry_enabled）。
func TestHandleStatusBearerOnlyContractForPluginProbe(t *testing.T) {
	// —— 1. 目录与环境隔离（必须先于 daemon.Start）——
	// 只用字符串拼接算出「未隔离时会使用的真实全局目录」作为对照基准，绝不对真实目录做任何文件读写。
	realGlobalCapDir := ""
	if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
		realGlobalCapDir = filepath.Join(localAppData, "godot-ai", "capabilities")
	}

	tempBase := t.TempDir()
	homeDir := filepath.Join(tempBase, "home")
	cacheDir := filepath.Join(tempBase, "cache")
	configDir := filepath.Join(tempBase, "config")
	for _, dir := range []string{homeDir, cacheDir, configDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("创建临时子目录失败: %v", err)
		}
	}

	// Windows 的 capability.Directory() 会拒绝非空 GODOT_AI_CAPABILITY_DIR（与上游读侧一致），
	// 因此 Windows 依靠重定向 LOCALAPPDATA（同时覆盖 os.UserCacheDir 的 PID 文件目录），
	// POSIX 下用绝对路径的 GODOT_AI_CAPABILITY_DIR 并辅以 HOME/XDG 重定向。
	// 本包测试均不调用 t.Parallel()，t.Setenv 在顺序测试中安全并在结束后自动恢复原环境变量。
	t.Setenv("LOCALAPPDATA", tempBase)
	t.Setenv("HOME", homeDir)
	t.Setenv("XDG_CACHE_HOME", cacheDir)
	t.Setenv("XDG_CONFIG_HOME", configDir)
	t.Setenv(capability.DirEnv, "")
	if runtime.GOOS != "windows" {
		t.Setenv(capability.DirEnv, filepath.Join(tempBase, "caps"))
	}
	// 清空外部可能注入的成对 capability 环境变量（避免与同机其它并行验证 Lane 混用 token），
	// 使 daemon.Start 内的 capability.Resolve() 走 Generate() 生成全新随机 token。
	t.Setenv(capability.HTTPEnv, "")
	t.Setenv(capability.WSEnv, "")

	// 校验解析出的 capability 目录与 UserCacheDir 都严格落在 tempBase 内部，绝不指向真实全局目录。
	assertInsideTemp := func(label, target string) {
		t.Helper()
		rel, err := filepath.Rel(tempBase, target)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Fatalf("%s 未隔离在临时目录内：target=%q tempBase=%q rel=%q err=%v", label, target, tempBase, rel, err)
		}
	}
	capDir, err := capability.Directory()
	if err != nil {
		t.Fatalf("解析隔离后的 capability 目录失败: %v", err)
	}
	assertInsideTemp("capability.Directory", capDir)
	if realGlobalCapDir != "" && filepath.Clean(capDir) == filepath.Clean(realGlobalCapDir) {
		t.Fatalf("capability 目录仍等于真实全局目录 %q，隔离未生效", capDir)
	}
	osCacheDir, err := os.UserCacheDir()
	if err != nil {
		t.Fatalf("解析隔离后的 os.UserCacheDir 失败: %v", err)
	}
	assertInsideTemp("os.UserCacheDir", osCacheDir)

	// —— 2. 以 HTTPPort=0 / WSPort=0 启动真实 daemon（与 daemon_test.go startDaemon 同为临时端口方式）——
	// Start 内部把 0 直接传给 net.Listen("tcp", "127.0.0.1:0") 绑定系统分配的临时端口，
	// 不会走 withDefaults() 里的 8000/9500 默认端口。
	const contractVersion = "4.6.3-contract-test"
	d, err := daemon.Start(context.Background(), daemon.Config{
		HTTPPort: 0,
		WSPort:   0,
		Version:  contractVersion,
	})
	if err != nil {
		t.Fatalf("启动隔离测试 daemon 失败: %v", err)
	}
	// 注意 LIFO 清理顺序：此 Cleanup 后于 t.Setenv/t.TempDir 注册，因此先执行 Shutdown，
	// 此时环境变量仍指向 tempBase，Shutdown 清理 PID 文件与 capability 记录都在临时目录内完成。
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = d.Shutdown(ctx)
	})

	isForbiddenPort := func(port int) bool {
		switch port {
		case 8000, 9500, 8010, 9510, 8110, 9610:
			return true
		}
		return false
	}
	httpPort := d.HTTPPort()
	wsPort := d.WSPort()
	if httpPort <= 0 || wsPort <= 0 || isForbiddenPort(httpPort) || isForbiddenPort(wsPort) || httpPort == wsPort {
		t.Fatalf("测试 daemon 端口不合规：HTTPPort=%d WSPort=%d（必须为互不相同的非 0 非保留临时端口）", httpPort, wsPort)
	}

	// 验证 capability 记录确实发布在隔离的临时目录里（只检查临时目录内的文件）。
	recordPath, err := capability.RecordPath(httpPort)
	if err != nil {
		t.Fatalf("计算 capability 记录路径失败: %v", err)
	}
	assertInsideTemp("capability.RecordPath", recordPath)
	if st, err := os.Stat(recordPath); err != nil || !st.Mode().IsRegular() {
		t.Fatalf("隔离目录内应存在已发布的 capability 记录文件 %q：st=%v err=%v", recordPath, st, err)
	}

	// —— 3. 专用 net/http client（3s 超时，禁用代理与重定向，确保只访问本测试临时端口）——
	transport := &http.Transport{Proxy: nil}
	t.Cleanup(func() { transport.CloseIdleConnections() })
	client := &http.Client{
		Transport: transport,
		Timeout:   3 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	baseURL := "http://127.0.0.1:" + strconv.Itoa(httpPort)

	// doStatus 发送真实 HTTP GET /godot-ai/status 并把 body Unmarshal 为 map[string]any。
	// 刻意不按原始字节串比对整段 JSON：daemon.go writeJSON 用 json.Encoder 编码时会把
	// hint 里的 "<http>" HTML 转义为 \u003chttp\u003e，而插件只消费解析后的字段值。
	doStatus := func(t *testing.T, headers map[string]string) (int, http.Header, map[string]any) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, baseURL+"/godot-ai/status", nil)
		if err != nil {
			t.Fatalf("构造 GET 请求失败: %v", err)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("GET /godot-ai/status 失败: %v", err)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("读取响应 body 失败: %v", err)
		}
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatalf("响应 body 不是合法 JSON object：raw=%q err=%v", raw, err)
		}
		return resp.StatusCode, resp.Header, body
	}

	// assertStringField 断言 map 中某键存在、类型为 string 且满足校验函数。
	assertStringField := func(t *testing.T, body map[string]any, key string, check func(string) bool, wantDesc string) {
		t.Helper()
		raw, ok := body[key]
		if !ok {
			t.Errorf("响应缺少字段 %q：body=%v", key, body)
			return
		}
		s, isStr := raw.(string)
		if !isStr || !check(s) {
			t.Errorf("字段 %q 期望 %s，实际 %#v (type %T)", key, wantDesc, raw, raw)
		}
	}

	// assertPreProof401Contract 断言插件 is_pre_proof_refusal fork 分支精确依赖的三个条件。
	assertPreProof401Contract := func(t *testing.T, code int, hdr http.Header, body map[string]any) {
		t.Helper()
		if code != http.StatusUnauthorized {
			t.Errorf("HTTP 状态码 = %d，期望 401", code)
		}
		if got := hdr.Get("X-Godot-AI-Status-Proof-Version"); got != "" {
			t.Errorf("响应头 X-Godot-AI-Status-Proof-Version 应为空（无 proof 支持声明），实际 %q", got)
		}
		// 同时检查小写形式（插件 HTTP 客户端读响应头大小写不敏感），确保绝无该头出现。
		if got := hdr.Get("x-godot-ai-status-proof-version"); got != "" {
			t.Errorf("响应头 x-godot-ai-status-proof-version 应为空，实际 %q", got)
		}
		assertStringField(t, body, "error", func(s string) bool { return s == "capability required" }, `精确字符串 "capability required"`)
	}

	caps := d.Capabilities()
	if caps.HTTP == "" {
		t.Fatal("测试 daemon 的 HTTP capability 不应为空")
	}

	// 子测试 1：插件 pre-proof 探测发送的 GodotAI-Status-Proof scheme（64 hex）+ 32 hex challenge，
	// 不带 Bearer → 必须走 401 "capability required" 契约，触发插件 legacy_bearer 回退。
	t.Run("proof scheme without bearer returns string 401 and no proof-support header", func(t *testing.T) {
		headers := map[string]string{
			"Authorization":               "GodotAI-Status-Proof " + strings.Repeat("0123456789abcdef", 4), // 64 hex 字符
			"X-Godot-AI-Status-Challenge": strings.Repeat("0123456789abcdef", 2),                           // 32 hex 字符
		}
		code, hdr, body := doStatus(t, headers)
		assertPreProof401Contract(t, code, hdr, body)
	})

	// 子测试 2：完全不带 Authorization 头时同样满足同一 401 契约。
	t.Run("no auth returns same contract", func(t *testing.T) {
		code, hdr, body := doStatus(t, nil)
		assertPreProof401Contract(t, code, hdr, body)
	})

	// 子测试 3：错误 Bearer token 必须仍被 401 拒绝，认证门控不能因回退契约而放宽。
	t.Run("wrong bearer rejected", func(t *testing.T) {
		code, hdr, body := doStatus(t, map[string]string{"Authorization": "Bearer wrong-token"})
		if code != http.StatusUnauthorized {
			t.Fatalf("错误 Bearer 应返回 401，实际 %d（body=%v）", code, body)
		}
		assertPreProof401Contract(t, code, hdr, body)
	})

	// 子测试 4：正确 HTTP capability Bearer 返回 200 与插件 project_status_payload 所需字段。
	t.Run("valid bearer returns status fields consumed by plugin projection", func(t *testing.T) {
		code, _, body := doStatus(t, map[string]string{"Authorization": "Bearer " + caps.HTTP})
		if code != http.StatusOK {
			t.Fatalf("正确 Bearer 应返回 200，实际 %d（body=%v）", code, body)
		}

		assertStringField(t, body, "name", func(s string) bool { return s == "godot-ai" }, `精确字符串 "godot-ai"`)

		// instance_id 非空且精确等于本实例 capability 记录的 InstanceNonce（确认打到同一进程实例）。
		assertStringField(t, body, "instance_id", func(s string) bool {
			return s != "" && s == caps.InstanceNonce
		}, "非空字符串且等于本实例 InstanceNonce")

		// ws_port 等于实际 WS bridge 监听端口且非 0（JSON 数字 Unmarshal 后为 float64）。
		rawPort, ok := body["ws_port"]
		if !ok {
			t.Errorf("响应缺少 ws_port 字段：body=%v", body)
		} else if portNum, isFloat := rawPort.(float64); !isFloat || portNum != float64(wsPort) || int(portNum) == 0 {
			t.Errorf("ws_port 期望实际 WS bridge 端口 %d（非 0），实际 %#v (%T)", wsPort, rawPort, rawPort)
		}

		assertStringField(t, body, "server_version", func(s string) bool {
			return s != "" && s == contractVersion
		}, "非空字符串且等于测试配置 Version")
		assertStringField(t, body, "package_path", func(s string) bool {
			return s != ""
		}, "非空字符串（插件 project_status_payload 读取字段）")

		// telemetry_enabled 必须为 bool false（fork 不发遥测，与 project_status_payload 透传一致）。
		rawTel, ok := body["telemetry_enabled"]
		if !ok {
			t.Errorf("响应缺少 telemetry_enabled 字段：body=%v", body)
		} else if b, isBool := rawTel.(bool); !isBool || b {
			t.Errorf("telemetry_enabled 期望 bool false，实际 %#v (%T)", rawTel, rawTel)
		}
	})
}
