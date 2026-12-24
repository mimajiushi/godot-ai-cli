// Op command generation: the whole <domain> <op> command tree is built
// from the declarative internal/ops table, plus a `call` escape hatch and
// the hand-wired session/custom leaves (daemon-side concerns without a
// static plugin command).
package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/mimajiushi/godot-ai-cli/internal/daemon"
	"github.com/mimajiushi/godot-ai-cli/internal/ops"
)

// prettyOutput is bound to the root's persistent --pretty flag.
var prettyOutput bool

// newDomainCommands builds one parent command per ops domain with all of
// its generated op leaves attached.
func newDomainCommands() []*cobra.Command {
	byDomain := ops.ByDomain()
	var cmds []*cobra.Command
	for _, domain := range ops.Domains() {
		parent := &cobra.Command{
			Use:   domain,
			Short: ops.DomainSummary(domain),
			// 域父命令显式提供 RunE：裸 `<domain>`（0 个位置参数）打印帮助并正常退出 0；
			// 带未匹配子命令名进入本 RunE（args 非空）时返回 unknown command 错误，
			// 交由根 execute() 统一包装为 USAGE_ERROR JSON + exit 1（避免 Cobra 对非 Runnable
			// 命令提前返回 flag.ErrHelp 造成拼错子命令却退出 0 假成功）。
			RunE: func(cmd *cobra.Command, args []string) error {
				if len(args) == 0 {
					return cmd.Help()
				}
				return fmt.Errorf("unknown command %q for %q", args[0], cmd.CommandPath())
			},
		}
		// The flag is bound here so it exists; leaves read it back through
		// cmd.Flags() during daemon port resolution (daemon_state.go).
		httpPort := daemon.DefaultHTTPPort
		parent.PersistentFlags().IntVar(&httpPort, "http-port", daemon.DefaultHTTPPort, "daemon HTTP port")
		for _, op := range byDomain[domain] {
			parent.AddCommand(newOpCommand(op))
		}
		switch domain {
		case "session":
			parent.AddCommand(newSessionListCommand(), newSessionActivateCommand())
		case "custom":
			parent.AddCommand(newCustomListCommand(), newCustomInvokeCommand())
		case "tilemap":
			parent.AddCommand(newTilemapDumpCommand(), newTilemapRenderCommand(), newTilemapFindByColorCommand())
		case "filesystem":
			// 本地工作区哈希快照/差异（需求 R-6 4.1）：不经 daemon，也不需要编辑器。
			parent.AddCommand(newFilesystemSnapshotCommand(), newFilesystemChangedCommand())
		case "script":
			// 本地探针执行，不经 daemon（需求：headless script run）。
			parent.AddCommand(newScriptRunCommand())
		}
		cmds = append(cmds, parent)
	}
	return cmds
}

// newOpCommand builds one leaf command from its OpSpec: typed flags per
// ParamSpec plus the shared --session/--params flags (and --file for
// batch execute, --out/--assert/--tolerance for editor screenshot).
func newOpCommand(op ops.OpSpec) *cobra.Command {
	cmd := &cobra.Command{
		Use:   op.Name + opUseSuffix(op),
		Short: op.Summary,
		Long: fmt.Sprintf(`%s

Plugin command: %s (timeout %s, %s)%s%s

Every op also accepts:
  --session <id>      pin the call to one connected editor session
  --params '<json>'   base params as a JSON object; explicit flags override colliding keys
  --params-file <p>   read that JSON object from a UTF-8 file instead (a leading BOM is
                      tolerated); explicit --params and typed flags still win. Use it for
                      payloads carrying ASCII double quotes: Windows PowerShell 5.1 strips
                      those quotes out of an argument before the process sees it.
Optional flags left at their zero value are omitted from the wire params
(unless passed via --params).

Examples:
  %s`,
			op.Summary, op.PluginCommand, op.Timeout, writeLabel(op.Write), opResponseNote(op), opHelpNote(op), opExamples(op)),
		Args: boolFlagValueArgs(op),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if op.Domain == "editor" && op.Name == "screenshot" {
				return runScreenshot(cmd, op)
			}
			if op.Domain == "editor" && op.Name == "record" {
				return runRecord(cmd, op)
			}
			// editor eval resolves its code source CLI-side (--code-file /
			// --code-stdin / --code-b64) before the shared param collection.
			if op.Domain == "editor" && op.Name == "eval" {
				return runEval(cmd, op)
			}
			// script create / filesystem write-text 的 --content-file 需要
			// CLI 侧读文件，并在成功回包里附 source_bytes/source_sha256。
			if hasContentFileChannel(op) {
				return runContentFileOp(cmd, op)
			}
			params, err := collectParams(cmd, op)
			if err != nil {
				return jsonError(cmd, "INVALID_PARAMS", err.Error(), nil)
			}
			return executeOp(cmd, op.PluginCommand, params, op.Timeout, op.Write)
		},
	}
	for _, p := range op.Params {
		registerParamFlag(cmd, p)
	}
	cmd.Flags().String("session", "", "pin the call to one connected editor session")
	cmd.Flags().String("params", "", "base params as a JSON object; explicit flags override colliding keys")
	// 共享文件通道（需求 R-4 问题1）：PS 5.1 调原生程序会剥掉参数里的 ASCII
	// 双引号，含引号的 JSON 载荷只能从文件读。所有 op 命令都注册它。
	cmd.Flags().String("params-file", "", "read the base params JSON object from this UTF-8 file (a leading BOM is tolerated); explicit --params and typed flags override colliding keys")
	for _, f := range op.CLIFlags {
		registerCLIFlag(cmd, f)
	}
	return cmd
}

// opHelpNote renders the optional "Note:" help section (OpSpec.HelpNote).
func opHelpNote(op ops.OpSpec) string {
	if op.HelpNote == "" {
		return ""
	}
	return "\n\nNote:\n  " + op.HelpNote
}

// opUseSuffix lists required flags in the Use line.
func opUseSuffix(op ops.OpSpec) string {
	var b strings.Builder
	for _, p := range op.Params {
		if p.Required {
			b.WriteString(" --" + p.Flag + " <" + p.Kind + ">")
		}
	}
	return b.String()
}

// writeLabel renders the write-gate state for help text.
func writeLabel(write bool) string {
	if write {
		return "write-gated"
	}
	return "read-only"
}

// opResponseNote renders the optional "Response:" help section.
func opResponseNote(op ops.OpSpec) string {
	if op.ResponseNote == "" {
		return ""
	}
	return "\n\nResponse:\n  " + op.ResponseNote
}

// opExamples renders one or two example invocations for the Long help.
// Ops with required params get the flag-form example. Ops without any show
// the bare call plus — when the op declares at least one optional
// string/int param — a --params demo naming one real key, so the JSON
// base-params form is discoverable from -h (a bare `node create` teaches
// nothing).
func opExamples(op ops.OpSpec) string {
	base := "godot-ai-cli " + op.Domain + " " + op.Name
	var required []string
	for _, p := range op.Params {
		if p.Required {
			required = append(required, "--"+p.Flag+" "+exampleValue(p))
		}
	}
	if len(required) > 0 {
		return base + " " + strings.Join(required, " ")
	}
	if demo := paramsDemoExample(base, op); demo != "" {
		return base + "\n  " + demo
	}
	return base
}

// paramsDemoExample builds the second example line for ops without required
// params: a --params call carrying the first optional string/int param with
// a plausible value. Returns "" when the op has no string/int param to demo
// — a made-up JSON key would teach the wrong thing.
func paramsDemoExample(base string, op ops.OpSpec) string {
	for _, p := range op.Params {
		if p.Required || (p.Kind != ops.KindString && p.Kind != ops.KindInt) {
			continue
		}
		payload, err := json.Marshal(map[string]any{p.Param: exampleParamValue(p)})
		if err != nil {
			return ""
		}
		return base + " --params '" + string(payload) + "'"
	}
	return ""
}

// exampleParamValue picks a plausible demo value for one param: the declared
// default when it is non-empty (and not the kind's zero), a "(default: X)"
// hint from the usage text, or a kind-appropriate stand-in last.
func exampleParamValue(p ops.ParamSpec) any {
	if p.Default != "" && p.Default != "0" {
		if p.Kind == ops.KindInt {
			if n, err := strconv.Atoi(p.Default); err == nil {
				return n
			}
		}
		return p.Default
	}
	if hint := usageDefaultHint(p.Usage); hint != "" {
		if p.Kind == ops.KindInt {
			if n, err := strconv.Atoi(hint); err == nil {
				return n
			}
		}
		return hint
	}
	if p.Kind == ops.KindInt {
		return 1
	}
	return "example"
}

// usageDefaultHint extracts X from usage text carrying "(default: X)".
func usageDefaultHint(usage string) string {
	i := strings.Index(usage, "(default: ")
	if i < 0 {
		return ""
	}
	rest := usage[i+len("(default: "):]
	j := strings.Index(rest, ")")
	if j <= 0 {
		return ""
	}
	return rest[:j]
}

// exampleValue renders a kind-typed placeholder value for one param in
// examples, mirroring the --flag <kind> convention of the Use line.
func exampleValue(p ops.ParamSpec) string {
	if p.Kind == ops.KindJSON {
		return `'<json>'` // quoted: raw JSON needs shell protection
	}
	return "<" + p.Kind + ">"
}

// registerParamFlag adds one typed flag for a ParamSpec.
func registerParamFlag(cmd *cobra.Command, p ops.ParamSpec) {
	switch p.Kind {
	case ops.KindInt:
		def := 0
		if p.Default != "" {
			def, _ = strconv.Atoi(p.Default)
		}
		cmd.Flags().Int(p.Flag, def, p.Usage)
	case ops.KindFloat:
		var def float64
		if p.Default != "" {
			def, _ = strconv.ParseFloat(p.Default, 64)
		}
		cmd.Flags().Float64(p.Flag, def, p.Usage)
	case ops.KindBool:
		def := p.Default == "true"
		cmd.Flags().Bool(p.Flag, def, p.Usage)
	default: // string and json both arrive as raw strings; json is validated later
		cmd.Flags().String(p.Flag, p.Default, p.Usage)
	}
}

// registerCLIFlag adds one typed flag for a CLIFlagSpec (CLI-side-only
// flags; consumed by the op's RunE, never sent as wire params).
func registerCLIFlag(cmd *cobra.Command, f ops.CLIFlagSpec) {
	switch f.Kind {
	case ops.KindInt:
		def := 0
		if f.Default != "" {
			def, _ = strconv.Atoi(f.Default)
		}
		cmd.Flags().Int(f.Flag, def, f.Usage)
	case ops.KindFloat:
		var def float64
		if f.Default != "" {
			def, _ = strconv.ParseFloat(f.Default, 64)
		}
		cmd.Flags().Float64(f.Flag, def, f.Usage)
	case ops.KindBool:
		def := f.Default == "true"
		cmd.Flags().Bool(f.Flag, def, f.Usage)
	case ops.KindStringArray:
		cmd.Flags().StringArray(f.Flag, nil, f.Usage)
	default: // string
		cmd.Flags().String(f.Flag, f.Default, f.Usage)
	}
}

// boolFlagValueArgs accepts the `--pressed false` spelling: pflag bool flags
// carry an implicit NoOptDefVal="true" and never consume the next token, so
// `--pressed false` strands "false" as a positional. With exactly one
// true/false positional AND exactly one explicitly-set bool flag on the
// command, treat the positional as that flag's value; anything else gets a
// steering error (bool flags take no space-separated value).
func boolFlagValueArgs(op ops.OpSpec) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return nil
		}
		if len(args) == 1 && (args[0] == "true" || args[0] == "false") {
			if changed := changedBoolFlags(cmd, op); len(changed) == 1 {
				return cmd.Flags().Set(changed[0], args[0])
			}
		}
		boolFlags := boolFlagNames(op)
		hint := ""
		if len(boolFlags) > 0 {
			hint = fmt.Sprintf("; boolean flags (%s) do not take a separate value — use --%s / --%s=false",
				"--"+strings.Join(boolFlags, ", --"), boolFlags[0], boolFlags[0])
		}
		return fmt.Errorf("unknown argument %q for \"godot-ai-cli %s %s\"%s",
			args[0], op.Domain, op.Name, hint)
	}
}

// changedBoolFlags lists the command's explicitly-set bool param flags, in
// OpSpec declaration order.
func changedBoolFlags(cmd *cobra.Command, op ops.OpSpec) []string {
	var out []string
	for _, p := range op.Params {
		if p.Kind != ops.KindBool {
			continue
		}
		if flag := cmd.Flags().Lookup(p.Flag); flag != nil && flag.Changed {
			out = append(out, p.Flag)
		}
	}
	return out
}

// boolFlagNames lists every KindBool flag of the op, in declaration order.
func boolFlagNames(op ops.OpSpec) []string {
	var out []string
	for _, p := range op.Params {
		if p.Kind == ops.KindBool {
			out = append(out, p.Flag)
		}
	}
	return out
}

// collectParams merges --params-file (lowest base), --params (next) and the
// typed flags (explicit flags win) into the wire params. Optional flags left
// at their kind's zero value are omitted from the wire params; required params
// must be present afterwards.
// WrapOp routes the collected params through the wrapper command shape.
func collectParams(cmd *cobra.Command, op ops.OpSpec) (map[string]any, error) {
	params := map[string]any{}
	// 全局 --params-file（需求 R-4 问题1）：文件内容必须是 JSON object，作为
	// 最低优先级的基值。PS 5.1 会剥掉命令行载荷里的 ASCII 双引号，含引号的
	// 载荷（如 script patch 的 old/new text）只能这样传。
	if file, _ := cmd.Flags().GetString("params-file"); file != "" {
		value, err := readJSONFileValue(file, "--params-file")
		if err != nil {
			return nil, err
		}
		base, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("--params-file must contain a JSON object (the file's top level must be an object)")
		}
		params = base
	}
	if raw, _ := cmd.Flags().GetString("params"); raw != "" {
		var explicit map[string]any
		if err := json.Unmarshal([]byte(raw), &explicit); err != nil {
			return nil, fmt.Errorf("--params is not a valid JSON object: %v", err)
		}
		// Unmarshalling "null" yields a nil map; the writes below (batch --file,
		// non-zero defaults) must never panic, so normalize it away.
		if explicit == nil {
			explicit = map[string]any{}
		}
		// --params is the caller's own JSON, so it overrides the file base key
		// by key (file → --params → explicit flags, in that order).
		for key, value := range explicit {
			params[key] = value
		}
	}
	if op.Domain == "batch" && op.Name == "execute" {
		if file, _ := cmd.Flags().GetString("file"); file != "" {
			data, err := os.ReadFile(file)
			if err != nil {
				return nil, fmt.Errorf("--file: %v", err)
			}
			var commands []any
			if err := json.Unmarshal(data, &commands); err != nil {
				return nil, fmt.Errorf("--file does not contain a JSON array: %v", err)
			}
			params["commands"] = commands
		}
	}
	// resource create 的 --properties-file（需求 resource-create-payload-file）：
	// 文件内容必须是 JSON object，作为 params["properties"] 的基值；
	// 显式 --properties flag 在其后应用，仍然优先（与 --params 基值语义一致）。
	if op.Domain == "resource" && op.Name == "create" {
		if file, _ := cmd.Flags().GetString("properties-file"); file != "" {
			data, err := os.ReadFile(file)
			if err != nil {
				return nil, fmt.Errorf("--properties-file: %v", err)
			}
			var props map[string]any
			// PowerShell 5.1 的 Set-Content -Encoding utf8 会写 UTF-8 BOM，
			// BOM 在 JSON 解析眼里就是非法字符——与 eval --code-file 同策略剥掉。
			if err := json.Unmarshal([]byte(stripUTF8BOM(string(data))), &props); err != nil || props == nil {
				return nil, fmt.Errorf("--properties-file must contain a JSON object: %v", err)
			}
			params["properties"] = props
		}
	}
	if op.Domain == "node" && op.Name == "set-property" {
		// node set-property 的 --value-file（需求 R-2）：文件内容直接作为 value
		// 的 JSON 基值（不限于 object——数字/字符串/数组都合法）。PS 5.1 会剥掉
		// 载荷里的 ASCII 双引号（{"x":1} → {x:1}），含引号的 JSON 只能走文件。
		if file, _ := cmd.Flags().GetString("value-file"); file != "" {
			value, err := readJSONFileValue(file, "--value-file")
			if err != nil {
				return nil, err
			}
			params["value"] = value
		}
		// CLI-side shorthand: --node-ref <path> expands to the $node
		// reference encoding. It is a BASE value — an explicit --value
		// flag still wins, matching the documented override semantics.
		// (--node-ref 比 --value-file 更具体，同时给出时由它覆盖。)
		if flag := cmd.Flags().Lookup("node-ref"); flag != nil && flag.Changed {
			ref := flag.Value.String()
			if ref == "" {
				return nil, fmt.Errorf("--node-ref must not be empty (want a node path like ../Sprite2D)")
			}
			params["value"] = map[string]any{"$node": ref}
		}
	}
	if op.Domain == "script" && op.Name == "patch" {
		// script patch 的 --old-file/--new-file（需求 R-4 问题1）：文本文件直读，
		// 不做 JSON 解析——引号、反斜杠、换行全部原样保留。PS 5.1 调原生程序会
		// 剥掉参数里的 ASCII 双引号，含引号的锚点/替换文本走不了命令行。
		for _, ch := range []struct{ flag, param string }{
			{"old-file", "old_text"},
			{"new-file", "new_text"},
		} {
			file, _ := cmd.Flags().GetString(ch.flag)
			if file == "" {
				continue
			}
			data, err := os.ReadFile(file)
			if err != nil {
				return nil, fmt.Errorf("--%s: %v", ch.flag, err)
			}
			// 文件前缀的 UTF-8 BOM 同 --params-file 处理：PS 5.1 的
			// Set-Content -Encoding utf8 会写一个，留在锚点里就永远匹配不上。
			params[ch.param] = stripUTF8BOM(string(data))
		}
	}
	for _, p := range op.Params {
		flag := cmd.Flags().Lookup(p.Flag)
		if flag == nil {
			continue
		}
		if !paramIncluded(flag, p) {
			continue
		}
		value, err := parseParamValue(p, flag.Value.String())
		if err != nil {
			return nil, fmt.Errorf("--%s: %v", p.Flag, err)
		}
		params[p.Param] = value
	}
	// game input-key 条件必填与 unicode 规范化（上游 v4.6.2 同步）：
	// 在 op.Params 标志循环之后、WrapOp 包装之前执行，因此已合并 --params-file、
	// --params 基值与显式 typed flags，--params 给出的 key/unicode 同样参与判定。
	// 字符串 unicode 若是十进制整数字符串则转成 int codepoint 上线；非数字字符串
	// （如 "中"、"A"）保留原字符串交给插件 _resolve_unicode_param 做单字符解析；
	// 经 --params 传入的 JSON 数值保持 float64 原样不转成字符串。
	// 条件必填与插件 _build_key_event 对齐：key 为空时必须存在非空字符串或数值 > 0
	// 的 unicode，否则直接在 CLI 报错（不发到 daemon，经 RunE 包成 INVALID_PARAMS）。
	if op.Domain == "game" && op.Name == "input-key" {
		if raw, ok := params["unicode"]; ok {
			if s, isStr := raw.(string); isStr {
				if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
					params["unicode"] = n
				}
			}
		}
		keyName, _ := params["key"].(string)
		hasUnicode := false
		switch u := params["unicode"].(type) {
		case string:
			hasUnicode = u != ""
		case int:
			hasUnicode = u > 0
		case int64:
			hasUnicode = u > 0
		case float64:
			hasUnicode = u > 0
		case float32:
			hasUnicode = u > 0
		}
		if keyName == "" && !hasUnicode {
			return nil, fmt.Errorf("game input-key needs --key or a non-zero --unicode (unicode accepts a single character or integer codepoint)")
		}
	}
	for _, p := range op.Params {
		if p.Required {
			if _, ok := params[p.Param]; !ok {
				return nil, fmt.Errorf("missing required flag --%s (%s)", p.Flag, p.Usage)
			}
		}
	}
	if op.Domain == "batch" && op.Name == "execute" {
		if _, ok := params["commands"]; !ok {
			return nil, fmt.Errorf("batch execute needs --file <json> or --params '{\"commands\": [...]}'")
		}
	}
	if op.WrapOp != "" {
		params = map[string]any{"op": op.WrapOp, "params": params}
	}
	return params, nil
}

// hasContentFileChannel 报告该 op 是否支持 --content-file 文件内容通道
// （需求 R-1）：正文写入只有 script create 与 filesystem write-text 两个。
func hasContentFileChannel(op ops.OpSpec) bool {
	return (op.Domain == "script" && op.Name == "create") ||
		(op.Domain == "filesystem" && op.Name == "write-text")
}

// contentSource 记录 --content-file 通道实际读入的正文长度与 sha256（hex）。
// 成功回包带上它，调用方才能证明「写进去的就是我准备的内容」——PS 5.1 会剥掉
// 命令行载荷里的 ASCII 双引号，光看命令回显不算数。
type contentSource struct {
	bytes  int
	sha256 string
}

// runContentFileOp 是 script create / filesystem write-text 的 RunE：先把
// --content-file 解析到 --content 标志上（之后 collectParams 的既有优先级自然
// 生效：显式 --content > --content-file > --params/--params-file 里的 content），
// 再把 source_bytes/source_sha256 注入成功回包。失败走与普通 op 相同的错误
// 封装（INVALID_PARAMS / 插件错误码原样透传）。
func runContentFileOp(cmd *cobra.Command, op ops.OpSpec) error {
	source, err := resolveContentFile(cmd)
	if err != nil {
		return jsonError(cmd, "INVALID_PARAMS", err.Error(), nil)
	}
	params, err := collectParams(cmd, op)
	if err != nil {
		return jsonError(cmd, "INVALID_PARAMS", err.Error(), nil)
	}
	resp, err := executeOpRaw(cmd, op.PluginCommand, params, op.Timeout, op.Write)
	if err != nil {
		return err
	}
	// 只在成功回包上附加来源证明：失败回包保持插件原样，便于按错误码机械处理。
	if source != nil {
		if status, _ := resp["status"].(string); status == "ok" {
			data, _ := resp["data"].(map[string]any)
			if data == nil {
				data = map[string]any{}
				resp["data"] = data
			}
			data["source_bytes"] = source.bytes
			data["source_sha256"] = source.sha256
		}
	}
	return printExecuteResponse(cmd, resp)
}

// resolveContentFile 把 --content-file 的正文落到 --content 标志上：
//   - 与显式 --content 互斥（同给时无法判断哪一份才是调用方的意图）→ 报错；
//   - 通过 Set() 写入即被标记为「显式给出」，于是覆盖 --params/--params-file
//     里的 content 基值，与 CLI 其它文件通道的优先级惯例一致；
//   - 剥掉前缀的 UTF-8 BOM（PS 5.1 的 Set-Content -Encoding utf8 会写一个，
//     留在脚本首行会让 Godot 解析失败），其余字节原样（含 CRLF 与引号）。
//
// 未给 --content-file 时返回 (nil, nil)，调用方回落到原本的 collectParams 路径。
func resolveContentFile(cmd *cobra.Command) (*contentSource, error) {
	path := flagString(cmd, "content-file")
	if path == "" {
		return nil, nil
	}
	if f := cmd.Flags().Lookup("content"); f != nil && f.Changed {
		return nil, fmt.Errorf("--content and --content-file are mutually exclusive — pass exactly one content source")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("--content-file: %v", err)
	}
	content := stripUTF8BOM(string(data))
	if err := cmd.Flags().Set("content", content); err != nil {
		return nil, fmt.Errorf("--content-file: %v", err)
	}
	sum := sha256.Sum256([]byte(content))
	return &contentSource{bytes: len(content), sha256: fmt.Sprintf("%x", sum)}, nil
}

// readJSONFileValue reads one CLI file channel carrying raw JSON (any JSON
// type: object, array, string, number, boolean). Paths that cannot be read
// and bytes that are not JSON both fail with the flag name as the prefix, so
// the caller can tell which channel was wrong. A leading UTF-8 BOM is
// stripped: PowerShell 5.1's `Set-Content -Encoding utf8` writes one, and the
// BOM is itself a JSON parse error.
func readJSONFileValue(path, flag string) (any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", flag, err)
	}
	var value any
	if err := json.Unmarshal([]byte(stripUTF8BOM(string(data))), &value); err != nil {
		return nil, fmt.Errorf("%s does not contain valid JSON: %v", flag, err)
	}
	return value, nil
}

// paramIncluded decides whether a flag's value goes onto the wire: always
// when the user set it explicitly, otherwise only when it differs from the
// kind's zero value (a declared non-zero default mirrors the upstream
// handler default and is always sent).
func paramIncluded(flag *pflag.Flag, p ops.ParamSpec) bool {
	if flag.Changed {
		return true
	}
	switch p.Kind {
	case ops.KindBool:
		return flag.Value.String() == "true"
	case ops.KindInt, ops.KindFloat:
		return flag.Value.String() != "0"
	case ops.KindJSON:
		return false // no zero-safe default for raw JSON
	default:
		return flag.Value.String() != ""
	}
}

// parseParamValue converts a flag's string value to its wire type.
func parseParamValue(p ops.ParamSpec, raw string) (any, error) {
	switch p.Kind {
	case ops.KindInt:
		v, err := strconv.Atoi(raw)
		if err != nil {
			return nil, fmt.Errorf("want an integer, got %q", raw)
		}
		return v, nil
	case ops.KindFloat:
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return nil, fmt.Errorf("want a number, got %q", raw)
		}
		return v, nil
	case ops.KindBool:
		v, err := strconv.ParseBool(raw)
		if err != nil {
			return nil, fmt.Errorf("want a boolean, got %q", raw)
		}
		return v, nil
	case ops.KindJSON:
		var v any
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			return nil, fmt.Errorf("want raw JSON, got %q: %v", raw, err)
		}
		return v, nil
	default:
		return raw, nil
	}
}

// executeOp posts one command to the daemon's execute endpoint and prints
// the result: the data payload on success, the daemon's error envelope
// (unchanged) plus a non-zero exit on failure. The daemon HTTP port is
// resolved per daemonPortCandidates (--http-port flag → recorded
// last-daemon port → default, with the default as recorded-port fallback).
func executeOp(cmd *cobra.Command, command string, params map[string]any, timeout time.Duration, write bool) error {
	resp, err := executeOpRaw(cmd, command, params, timeout, write)
	if err != nil {
		return err
	}
	return printExecuteResponse(cmd, resp)
}

// executeOpRaw is the transport half of executeOp: it returns the daemon's
// raw response so callers with CLI-side post-processing (editor screenshot's
// --out/--assert, the source=game preflight) can inspect it before printing.
// Transport failures are already enveloped (DAEMON_UNREACHABLE).
func executeOpRaw(cmd *cobra.Command, command string, params map[string]any, timeout time.Duration, write bool) (map[string]any, error) {
	httpPort, err := requireDaemonPort(cmd)
	if err != nil {
		return nil, err
	}
	body := map[string]any{
		"command":     command,
		"params":      params,
		"timeout_sec": timeout.Seconds(),
		"write":       write,
	}
	if sessionID, _ := cmd.Flags().GetString("session"); sessionID != "" {
		body["session_id"] = sessionID
	}
	// The HTTP request must outlive the plugin-side budget; the daemon
	// itself adds its own margin on top of timeout_sec.
	resp, err := postDaemonJSON(httpPort, "/godot-ai/cli/execute", body, timeout+15*time.Second)
	if err != nil {
		return nil, jsonError(cmd, "DAEMON_UNREACHABLE", err.Error(), nil)
	}
	return resp, nil
}

// printExecuteResponse renders the daemon's execute reply: data on
// success, the error envelope verbatim (and a non-zero exit) on failure.
func printExecuteResponse(cmd *cobra.Command, resp map[string]any) error {
	if status, _ := resp["status"].(string); status == "ok" {
		data := resp["data"]
		if data == nil {
			data = map[string]any{}
		}
		return printJSON(cmd.OutOrStdout(), data, prettyOutput)
	}
	_ = printJSON(cmd.OutOrStdout(), resp, prettyOutput)
	code := "COMMAND_FAILED"
	if env, ok := resp["error"].(map[string]any); ok {
		if c, ok := env["code"].(string); ok && c != "" {
			code = c
		}
	}
	return errExit(code)
}

// newCallCommand is the escape hatch: call ANY plugin command directly.
func newCallCommand() *cobra.Command {
	var (
		httpPort   int
		timeoutSec int
		paramsJSON string
		sessionID  string
		write      bool
	)
	cmd := &cobra.Command{
		Use:   "call <plugin_command>",
		Short: "Call any plugin command directly (escape hatch)",
		Long: `call sends an arbitrary plugin command through the execute path —
for commands with no typed subcommand (e.g. third-party custom tools) or
for quick protocol experiments.

Examples:
  godot-ai-cli call get_editor_state
  godot-ai-cli call set_property --params '{"path":"Root","property":"name","value":"X"}' --write`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			params := map[string]any{}
			if paramsJSON != "" {
				if err := json.Unmarshal([]byte(paramsJSON), &params); err != nil {
					return jsonError(cmd, "INVALID_PARAMS",
						fmt.Sprintf("--params is not a valid JSON object: %v", err), nil)
				}
			}
			cmd.Flags().Set("session", sessionID)
			return executeOp(cmd, args[0], params,
				time.Duration(timeoutSec)*time.Second, write)
		},
	}
	cmd.Flags().IntVar(&httpPort, "http-port", daemon.DefaultHTTPPort, "daemon HTTP port")
	cmd.Flags().IntVar(&timeoutSec, "timeout", 8, "plugin command budget in seconds")
	cmd.Flags().StringVar(&paramsJSON, "params", "", "params as a JSON object")
	cmd.Flags().StringVar(&sessionID, "session", "", "pin the call to one connected editor session")
	cmd.Flags().BoolVar(&write, "write", false, "gate on editor writability (for mutating commands)")
	return cmd
}

// newSessionListCommand lists connected editor sessions (daemon-side; the
// upstream session_manage rollup is a server concern, not a plugin command).
func newSessionListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List connected Godot editor sessions",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			httpPort, err := requireDaemonPort(cmd)
			if err != nil {
				return err
			}
			body, err := getDaemonJSON(httpPort, "/godot-ai/cli/sessions")
			if err != nil {
				return jsonError(cmd, "DAEMON_UNREACHABLE", err.Error(), nil)
			}
			return printJSON(cmd.OutOrStdout(), body, prettyOutput)
		},
	}
}

// newSessionActivateCommand pins the active session by exact id (the
// upstream tool also accepts substring hints; the CLI keeps exact ids —
// `session list` prints them).
func newSessionActivateCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "activate <session-id>",
		Short: "Pin subsequent calls to one connected editor session",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			httpPort, err := requireDaemonPort(cmd)
			if err != nil {
				return err
			}
			body, err := postDaemonJSON(httpPort, "/godot-ai/cli/activate",
				map[string]any{"session_id": args[0]}, 5*time.Second)
			if err != nil {
				return jsonError(cmd, "DAEMON_UNREACHABLE", err.Error(), nil)
			}
			return printExecuteResponse(cmd, body)
		},
	}
}

// newCustomListCommand lists the custom tools the connected editor
// registered (catalog cached by the daemon from plugin events).
func newCustomListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List custom tools registered by the connected editor",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			httpPort, err := requireDaemonPort(cmd)
			if err != nil {
				return err
			}
			body, err := getDaemonJSON(httpPort, "/godot-ai/cli/custom-tools")
			if err != nil {
				return jsonError(cmd, "DAEMON_UNREACHABLE", err.Error(), nil)
			}
			return printJSON(cmd.OutOrStdout(), body, prettyOutput)
		},
	}
}

// newCustomInvokeCommand invokes a third-party custom tool; the plugin
// routes it as custom_tool:<name>.
func newCustomInvokeCommand() *cobra.Command {
	var (
		tool       string
		paramsJSON string
		timeoutSec int
		sessionID  string
	)
	cmd := &cobra.Command{
		Use:   "invoke --tool <name>",
		Short: "Invoke a custom tool registered by an editor addon",
		Long: `invoke routes to the plugin as custom_tool:<name>. The tool's own
spec decides whether it is write-gated; pass --params with the tool's
declared parameters.

Examples:
  godot-ai-cli custom list
  godot-ai-cli custom invoke --tool my_tool --params '{"key":"value"}'`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if tool == "" {
				return jsonError(cmd, "INVALID_PARAMS", "missing required flag --tool", nil)
			}
			params := map[string]any{}
			if paramsJSON != "" {
				if err := json.Unmarshal([]byte(paramsJSON), &params); err != nil {
					return jsonError(cmd, "INVALID_PARAMS",
						fmt.Sprintf("--params is not a valid JSON object: %v", err), nil)
				}
			}
			cmd.Flags().Set("session", sessionID)
			return executeOp(cmd, "custom_tool:"+tool, params,
				time.Duration(timeoutSec)*time.Second, false)
		},
	}
	cmd.Flags().StringVar(&tool, "tool", "", "custom tool name (see custom list)")
	cmd.Flags().StringVar(&paramsJSON, "params", "", "params as a JSON object")
	cmd.Flags().IntVar(&timeoutSec, "timeout", 8, "tool budget in seconds (its spec may allow up to 120)")
	cmd.Flags().StringVar(&sessionID, "session", "", "pin the call to one connected editor session")
	return cmd
}
