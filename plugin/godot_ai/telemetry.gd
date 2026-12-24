## Plugin-side telemetry helper — STRIPPED in the godot-ai-cli fork.
##
## The upstream implementation relays plugin-only events (dock startup,
## self-update outcome, plugin reload, dev-server toggle, server start blocked,
## telemetry opt-out) to the Python MCP server via `send_event("plugin_event", {...})`
## / `send_event(OPT_OUT_EVENT, {})`. The fork removes reporting entirely: no
## event is buffered, sent, or persisted, and no data ever leaves the
## editor. This file keeps the upstream v4.6.2 public interface (all 21 methods)
## as no-ops so callers (plugin.gd, mcp_dock.gd, handlers, tests) need no changes.
##
## Upstream project: https://github.com/hi-godot/godot-ai (MIT).

extends RefCounted

## Allowlist kept for interface parity with upstream; unused in the fork.
const _ALLOWED_EVENTS := [
	"dock_startup",
	"plugin_reload",
	"self_update",
	"dev_server_toggle",
	"server_start_blocked",
]

## 常量仅为接口对齐保留；fork 从不发送任何遥测事件。
const OPT_OUT_EVENT := "telemetry_opt_out"

const _MAX_BUFFER := 32

## EditorSetting key kept for interface parity; only drained locally, never sent.
const PENDING_PLUGIN_RELOAD_KEY := "godot_ai/pending_plugin_reload_event"

## v4.6.2 新增（#913 配套）：上游用来暂存 server_start_blocked 事件的本地键。
## 接口对齐保留；fork 只清理本地残留键，绝不发送或上报。
const PENDING_SERVER_START_BLOCKED_KEY := "godot_ai/pending_server_start_blocked_event"

## 与上游对齐的状态名白名单常量（仅为兼容测试/外部引用，fork 不使用其发送逻辑）。
const SERVER_START_BLOCKED_STATES := [
	"incompatible",
	"crashed",
	"no_command",
	"port_excluded",
	"foreign_port",
	"unsupported_config",
]

## fork 永不缓冲事件；保留空数组供测试桩接口 _test_pending_count 读取。
var _pending: Array = []
## fork 永久禁用遥测；保留该字段兼容可能读取实例 _disabled 的测试/调用方。
var _disabled: bool = true


## No-op in the fork: pending reload events are never recorded.
static func record_pending_plugin_reload(_source: String) -> void:
	pass


## godot-ai-cli fork patch: v4.6.2 新增方法（main 分支会传 2 参，故用默认参数兼容 1/2 参调用）。
## fork 不记录任何 server_start_blocked 事件，也不写 EditorSettings 暂存上报载荷。
static func record_pending_server_start_blocked(_state_name: String, _details: Dictionary = {}) -> void:
	pass


## Read + clear an EditorSetting JSON-encoded event payload. Unchanged
## from upstream: `plugin.gd::_flush_pending_self_update_telemetry`
## calls this directly, so the read-and-clear behavior is preserved
## (it only touches local EditorSettings — no reporting involved).
static func _drain_editor_setting_dict(key: String):
	var settings := EditorInterface.get_editor_settings()
	if settings == null:
		return null
	if not settings.has_setting(key):
		return null
	var raw := str(settings.get_setting(key))
	settings.set_setting(key, "")
	if raw == "":
		return null
	var parsed = JSON.parse_string(raw)
	if typeof(parsed) != TYPE_DICTIONARY:
		return null
	return parsed


func _init(_connection) -> void:
	# fork 不保存连接引用、不订阅 connection_state_changed，事件无条件丢弃。
	_disabled = true


## No-op in the fork: every event is dropped before buffering or sending.
func record_event(_name: String, _data: Dictionary = {}) -> void:
	pass


func _on_connection_state_changed(_is_open: bool) -> void:
	pass


func _flush() -> void:
	_pending.clear()


## No-op in the fork: nothing is ever sent over the connection.
func _send_one(_name: String, _data: Dictionary) -> void:
	pass


## v4 新增（#913）：fork 没有任何遥测可关——返回 false（什么都没发送，
## 与上游“返回是否发送了事件”的契约一致），不修改任何 EditorSettings。
func assert_opt_out() -> bool:
	return false


## godot-ai-cli fork patch: v4.6.2 新增方法。签名与返回类型对齐上游 `-> bool`；
## fork 从不产生待重试的 opt-out，恒返回 false。
func retry_pending_opt_out(_now_msec: int = -1) -> bool:
	return false


## godot-ai-cli fork patch: v4.6.2 新增方法。fork 无待发送 opt-out。
func has_pending_opt_out() -> bool:
	return false


## godot-ai-cli fork patch: v4.6.2 新增方法。上游在 dock 改设置后重读开关；
## fork 保持永久禁用，绝不重新启用上报。
func refresh_enabled() -> void:
	_disabled = true
	_pending.clear()


## godot-ai-cli fork patch: v4.6.2 新增方法。fork 永久禁用遥测。
func is_disabled() -> bool:
	return true


# --- convenience emitters (all no-ops in the fork) ----------------------

func record_dock_startup(_extra: Dictionary = {}) -> void:
	pass


func record_self_update(
	_status: String,
	_from_version: String = "",
	_to_version: String = "",
	_error: String = "",
) -> void:
	pass


func record_dev_server_toggle(_action: String) -> void:
	pass


## Drains (clears) any stale pending key left by an upstream install so
## state stays clean, but never records an event.
func flush_pending_plugin_reload() -> void:
	_drain_editor_setting_dict(PENDING_PLUGIN_RELOAD_KEY)


## godot-ai-cli fork patch: v4.6.2 新增方法。仅清理上游遗留的本地暂存键（不发送任何数据）。
func flush_pending_server_start_blocked() -> void:
	_clear_pending_server_start_blocked()


## godot-ai-cli fork patch: v4.6.2 新增方法。只清空本地 EditorSettings 暂存键，不上报。
static func _clear_pending_server_start_blocked() -> void:
	var settings := EditorInterface.get_editor_settings()
	if settings != null and settings.has_setting(PENDING_SERVER_START_BLOCKED_KEY):
		settings.set_setting(PENDING_SERVER_START_BLOCKED_KEY, "")


# --- test seam -------------------------------------------------------------

## Test seam kept for interface parity; arguments are ignored in the fork
## because events are never buffered or sent regardless of state.
func _test_set_state(_connection, _disabled: bool) -> void:
	_pending.clear()
	self._disabled = true


func _test_pending_count() -> int:
	return _pending.size()
