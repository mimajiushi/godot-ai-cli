@tool
extends RefCounted

## Builds the GDScript wrapper source for game_eval caller code.
##
## Shared by the game-process helper (runtime/game_helper.gd) and the
## editor-side debugger plugin (debugger/mcp_debugger_plugin.gd). The editor
## compiles this exact wrapper before sending mcp:eval so caller code that
## fails to parse never reaches the game: in a debug build a parse error
## there parks the game in the engine's debugger interrupt loop
## (RemoteDebugger::debug) until a human presses Continue, whereas reload()
## in the editor process just returns a non-OK error code.
##
## No `class_name` on purpose: this runs in both processes and must not
## depend on either one's global-class cache being warm.

## Line of the generated wrapper the caller's first code line lands on. The
## engine reports parse and runtime errors with wrapper line numbers; the
## editor-side compile probe shifts them back to the caller's lines.
const CALLER_FIRST_LINE := 6


## `execute()` always returns, so it carries a return type. The inner function
## holds caller code that need not return on every path; a declared return type
## there makes Godot reject it with "Not all code paths return a value". It
## stays untyped and suppresses `untyped_declaration` on its own declaration
## instead (#1119). The annotation shares the `func` line so the line numbers
## reported for caller code do not move.
static func _build_eval_script_source(run_fn: String, code: String) -> String:
	return (
		"extends Node\n"
		+ "func execute() -> Variant:\n"
		+ "\treturn await %s()\n\n" % run_fn
		+ "@warning_ignore(\"untyped_declaration\") func %s():\n" % run_fn
		+ _indent_eval_code(_rewrite_dollar_refs(code))  # godot-ai-cli fork patch
		+ "\n" + _SN_HELPER_SOURCE  # godot-ai-cli fork patch: 追加 __sn 定义，不影响用户代码行号
	)


static func _indent_eval_code(code: String) -> String:
	var lines: PackedStringArray = code.split("\n")
	var out := ""
	for line in lines:
		out += "\t" + line + "\n"
	return out

# godot-ai-cli fork patch: 以下 _SN_HELPER_SOURCE / _rewrite_dollar_refs / _is_ident_start /
# _is_dollar_path_char 从 fork 原 runtime/game_helper.gd 原样迁入本文件，供运行时包装与编辑器预编译共用。
# 放在用户代码之后，用户代码行号不受影响。
## godot-ai-cli fork patch: __sn 辅助方法的源码，注入 eval 包装脚本末尾
## （放在用户代码之后，用户代码的行号不受影响）。同时被测试复用以直接
## 验证 __sn 语义——编辑器里端到端跑 _handle_eval 不可行（运行时编译的
## 非 @tool 脚本是 placeholder），语义覆盖只能靠 @tool 副本直接调用。
const _SN_HELPER_SOURCE := (
	"# 解析 $NodeName 引用：优先运行场景根（编辑器内退回被编辑场景根，\n"
	+ "# 与 _current_scene_root 同策略），再退回自身（保持原 get_node 语义）\n"
	+ "func __sn(path: String) -> Node:\n"
	+ "\tvar scene := get_tree().current_scene\n"
	+ "\tif scene == null and Engine.is_editor_hint():\n"
	+ "\t\tvar editor := Engine.get_singleton(&\"EditorInterface\")\n"
	+ "\t\tif editor:\n"
	+ "\t\t\tscene = editor.get_edited_scene_root()\n"
	+ "\tif scene != null and scene.has_node(path):\n"
	+ "\t\treturn scene.get_node(path)\n"
	+ "\treturn get_node_or_null(path)\n"
)


## godot-ai-cli fork patch: 把 eval 用户代码里的 $NodeName 引用改写为
## __sn("NodeName") 调用。eval 临时节点挂在场景根下，但 GDScript 的 $ 只
## 查找执行节点自身的直接子节点（实测 Godot 4.7），永远找不到场景根的
## 子节点；改写后由 __sn 优先在运行场景根解析（文档示例语义），找不到时
## 退回节点自身相对查找（原 get_node 语义）。
##
## 逐字符状态机扫描，只处理"普通"状态的 $：字符串（单/双/三引号，含
## 转义）与行注释内的 $ 原样保留；$"quoted" 形式（$ 后随引号）与 %Unique
## 不动；$ 后非标识符字符不动。替换在同一行内完成，行号不变。
static func _rewrite_dollar_refs(code: String) -> String:
	# 扫描状态
	const STATE_NORMAL := 0
	const STATE_DQUOTE := 1   # "..." 内
	const STATE_SQUOTE := 2   # '...' 内
	const STATE_TRIPLE := 3   # """...""" / '''...''' 内
	const STATE_COMMENT := 4  # # 行注释内
	var out := ""
	var state := STATE_NORMAL
	var triple_quote := ""  # 三引号使用的是哪种引号字符
	var i := 0
	var n := code.length()
	while i < n:
		var c := code.substr(i, 1)
		if state == STATE_NORMAL:
			if c == "#":
				state = STATE_COMMENT
				out += c
				i += 1
			elif c == "\"" or c == "'":
				# 三引号优先判定（连吃三个相同引号字符）
				if i + 2 < n and code.substr(i + 1, 1) == c and code.substr(i + 2, 1) == c:
					state = STATE_TRIPLE
					triple_quote = c
					out += c + c + c
					i += 3
				else:
					state = STATE_DQUOTE if c == "\"" else STATE_SQUOTE
					out += c
					i += 1
			elif c == "$" and i + 1 < n and _is_ident_start(code.substr(i + 1, 1)):
				# $NodeName 引用：收集 [A-Za-z0-9_/] 组成路径 token 并改写
				var j := i + 1
				while j < n and _is_dollar_path_char(code.substr(j, 1)):
					j += 1
				out += "__sn(\"" + code.substr(i + 1, j - i - 1) + "\")"
				i = j
			else:
				out += c
				i += 1
		elif state == STATE_DQUOTE or state == STATE_SQUOTE:
			var quote := "\"" if state == STATE_DQUOTE else "'"
			if c == "\\" and i + 1 < n:
				# 转义字符对原样保留（\" 不终止字符串）
				out += c + code.substr(i + 1, 1)
				i += 2
			elif c == quote:
				state = STATE_NORMAL
				out += c
				i += 1
			else:
				out += c
				i += 1
		elif state == STATE_TRIPLE:
			if c == triple_quote and i + 2 < n and code.substr(i + 1, 1) == c and code.substr(i + 2, 1) == c:
				state = STATE_NORMAL
				out += c + c + c
				i += 3
			else:
				out += c
				i += 1
		else:  # STATE_COMMENT：原样复制到行尾
			if c == "\n":
				state = STATE_NORMAL
			out += c
			i += 1
	return out


## 标识符起始字符：[A-Za-z_]
static func _is_ident_start(c: String) -> bool:
	return (c >= "A" and c <= "Z") or (c >= "a" and c <= "z") or c == "_"


## $ 路径 token 的合法字符：[A-Za-z0-9_/]
static func _is_dollar_path_char(c: String) -> bool:
	return _is_ident_start(c) or (c >= "0" and c <= "9") or c == "/"
