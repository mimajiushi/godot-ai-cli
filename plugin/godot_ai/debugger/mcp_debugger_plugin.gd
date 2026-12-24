@tool
class_name McpDebuggerPlugin
extends EditorDebuggerPlugin

const ErrorCodes := preload("res://addons/godot_ai/utils/error_codes.gd")
const ScriptWork := preload("res://addons/godot_ai/utils/script_work.gd")
## Compiles game_eval caller code in the editor process before it is sent to
## the game (see _send_eval).
const EvalCompileProbe := preload("res://addons/godot_ai/utils/eval_compile_probe.gd")

## Editor-side half of the game-process capture bridge.
##
## The game-side counterpart (`plugin/addons/godot_ai/runtime/game_helper.gd`,
## registered as autoload `_mcp_game_helper`) listens on EngineDebugger's
## message channel. This plugin sends "mcp:take_screenshot" requests and
## routes the replies back through the WebSocket McpConnection using the
## request_id the MCP dispatcher threaded through params.
##
## Why this exists: the game always runs as a separate OS process. Even
## "Embed Game Mode" on Windows/Linux (and macOS 4.5+) just reparents the
## game's window into the editor — the game's framebuffer is never reachable
## from the editor's Viewport. The debugger channel is the engine's own
## supported IPC and works identically regardless of embed mode.

const CAPTURE_PREFIX := "mcp"
## CI runners under xvfb can be slow to spin up the game subprocess and
## register the autoload's capture. 8s keeps the message responsive for
## interactive users while still covering slow-CI startup.
const DEFAULT_TIMEOUT_SEC := 8.0
## How long to wait for the game-side autoload to beacon mcp:hello
## before sending the screenshot request. Godot's debugger drops
## messages whose prefix has no registered capture, so sending
## take_screenshot before the game registers its "mcp" capture is a
## silent black hole. On CI the game subprocess has been observed
## taking ~15s to boot + register.
const GAME_READY_WAIT_SEC := 20.0
## #500: how long to wait for the game-side autoload to beacon mcp:hello before
## issuing a game_eval. This is deliberately MUCH shorter than the 20s
## screenshot wait above: the eval path's total editor-side budget is this wait
## plus the 250ms liveness probe and 10s eval backstop
## (request_game_eval's timeout_sec), and that total MUST stay below the 15s
## game_eval timeout enforced at two layers: the Python server's send_command
## budget (src/godot_ai/handlers/editor.py::game_eval) and this plugin's own
## deferred budget (dispatcher.gd's 15000ms game_eval entry, editor/plugin-side
## — not server-side). Either firing produces the opaque tail.
## With the 20s screenshot wait, a not-yet-ready game made the editor poll past
## the 15s deadline, so the server gave up first with an opaque
## ~15s TimeoutError instead of the actionable "Is the game actually running?"
## error below ever reaching the client (#500's residual TimeoutError bucket).
## 3s wait + 0.25s probe + 10s backstop = 13.25s, comfortably under the 15s
## server timeout, so the actionable error always wins. A game launched moments
## before the eval still has the 3s grace to register; if it needs longer, the
## user gets a fast, clear "is it running?" rather than a 15s hang.
const EVAL_READY_WAIT_SEC := 3.0
## game_status state -> readiness sub-code, for eval and game replies built by
## `_explain_not_live`. A state missing here replies without a sub-code.
const NOT_LIVE_SUB_CODES := {
	"not_live": ErrorCodes.GAME_NOT_READY_SUB_NOT_LIVE,
	"break": ErrorCodes.GAME_NOT_READY_SUB_BREAK,
	"no_helper": ErrorCodes.GAME_NOT_READY_SUB_NO_HELPER,
	"launching": ErrorCodes.GAME_NOT_READY_SUB_LAUNCHING,
	"stopped": ErrorCodes.GAME_NOT_READY_SUB_RUN_ENDED,
}
## #859: once the helper has registered, confirm its game loop is still
## advancing before dispatching an eval. The helper replies synchronously from
## the debugger capture, so 250ms is ample while keeping not-ready failures
## below the telemetry target of 0.5s.
const EVAL_LIVENESS_WAIT_SEC := 0.25
## #490: how long to wait for the game's mcp:eval_compiled beacon before
## concluding the eval source failed to compile. A parse error aborts the
## game-side handler before it can reply, so without this we'd wait the
## full eval timeout for a syntax mistake. reload() of valid source is
## sub-millisecond, so 3s is comfortably clear of false positives.
const EVAL_COMPILE_GRACE_SEC := 3.0
## #490: once an eval compiles, the editor polls the game every this many
## seconds with mcp:eval_check. A backgrounded play-in-editor game has a
## frozen idle loop (no _process / SceneTreeTimer ticks) so it can't
## self-report a runtime error that aborted the eval — but its debugger
## capture callback still answers a probe. The editor's own loop keeps
## ticking, so it drives the poll. 0.35s keeps detection well under a second
## without flooding the channel; most evals reply before the first probe.
const EVAL_PROBE_INTERVAL_SEC := 0.35
const GAME_DEBUG_CONTROL_TIMEOUT_SEC := 5.0
const EMBED_SUSPEND_TOGGLE := 0
const EMBED_NEXT_FRAME := 1

const VisionRoutingScript := preload("res://addons/godot_ai/vision_routing.gd")

var _log_buffer: McpLogBuffer
var _game_log_buffer: McpGameLogBuffer
var _editor_log_buffer: McpEditorLogBuffer
var _surfaced_error_tracker
var vision_routing: VisionRoutingScript = null

## Pending request_id -> phase-specific data. Every eval phase carries kind
## and connection; timer-backed phases also retain their bound timeout lambda
## so `_clear_pending` can disconnect it on success/error. Otherwise the
## SceneTreeTimer pins the captured request_id until its timeout elapses.
var _pending: Dictionary = {}

## Testing seam for the readiness wait below. Production leaves this invalid
## and awaits SceneTree.process_frame; editor tests inject a synchronous
## callable because their runner does not pump frames while a test is running.
var _eval_ready_frame_waiter: Callable = Callable()

## Flipped true when the game-side autoload sends its "mcp:hello" boot
## beacon for the current project_run. Reset as soon as a new run is
## requested, before Godot has attached the fresh debugger session, so
## editor_state cannot leak readiness from the previous game process.
var _game_ready := false
var _game_run_token := 0
var _ready_run_token := -1
var _game_session_id := -1
var _game_run_active := false
## Debugger session id of an `mcp:hello` that arrived before the run was
## adopted, or -1 when none is held (#891). A manually started play can beat
## its own adoption: the helper's boot beacon is a one-shot, so discarding it
## left the runtime bridge dead for the whole run with no retry. Buffer it and
## replay on adoption instead. Cleared whenever a run ends, so a beacon can
## never carry across into a later run.
var _pending_hello_session_id := -1
## True when holding a beacon already rotated the game-log run id, so the
## adoption that consumes it must not rotate again (#891 review).
var _pre_adoption_log_rotated := false
var _manual_run_armed := false
var _game_run_started_msec := 0
var _game_run_started_at := 0.0
var _input_sample_received_msec := -1
var _input_sample_age_msec := 0
var _game_run_started_editor_cursor := 0
var _game_run_started_debugger_cursor := 0
var _game_helper_expected := true

## #645: a GDScript parse error hit while an editor-launched game boots calls
## GDScriptLanguage::debug_break_parse — the game parks in a remote-debugger
## break BEFORE the helper's mcp:hello and before any record reaches the
## Errors tab, the editor Logger, or the game log. The only editor-side traces
## are the debugger break signals; the stack frames land in the Stack Trace
## panel a few frames later. Track the break here so game_status can report
## status="break" and a synthesized error record can name the failure.
var _break_active := false
var _break_can_debug := false
var _break_reason := ""
var _break_pre_live := false
var _break_run_token := -1
var _break_record_synthesized := false

## #645: how long after the break signal to scrape the Stack Trace panel for
## frames. The editor requests the stack dump from the game separately, so the
## panel is empty at signal time; ~0.5s has it populated. The late tick
## synthesizes with whatever is available so a scrape failure still yields a
## record carrying the break reason.
const BREAK_FRAME_SCRAPE_DELAYS_SEC: Array[float] = [0.5, 2.0]

## godot-ai-cli fork patch: eval 引发的运行时错误会把游戏停在 debugger
## break，但 break 信号经调试通道异步到达——回复 eval 错误的同一帧
## session.is_breaked() 往往还是 false（见 _capture 附近 #645 注释承认的
## 异步时序），同帧同步自动 continue 因此漏发。改为事件驱动：错误回复时在
## _eval_break_recovery 记下待恢复标记，note_debug_break 记录 break 时统一
## 补发 continue；超时兜底清除，避免标记泄漏到之后无关的用户 break。
const EVAL_BREAK_RECOVER_TIMEOUT_SEC := 2.0
var _eval_break_recovery: Dictionary = {}
## 测试/诊断探针：记录最近一次补发 continue 的上下文与是否真正发出。
var _last_break_continue: Dictionary = {}



func _init(log_buffer: McpLogBuffer = null, game_log_buffer: McpGameLogBuffer = null, editor_log_buffer: McpEditorLogBuffer = null, surfaced_error_tracker = null, vision_routing: VisionRoutingScript = null) -> void:
	_log_buffer = log_buffer
	_game_log_buffer = game_log_buffer
	_editor_log_buffer = editor_log_buffer
	_surfaced_error_tracker = surfaced_error_tracker
	self.vision_routing = vision_routing


func quiesce_for_script_swap() -> Dictionary:
	if not _pending.is_empty():
		return {"ok": false, "error": "Wait for pending game debugger requests before updating."}
	return ScriptWork.quiescence()


func _has_capture(prefix: String) -> bool:
	return prefix == CAPTURE_PREFIX


## Godot calls this for new session slots and for existing slots on reload.
## An active binding survives another slot's setup, even at a breakpoint
## where the bound game sends no activity. Stop and begin_game_run clear
## the binding so the next run can claim it and report its own readiness.
##
## Do NOT log here: add_debugger_plugin() triggers this virtual before
## plugin.gd's _enter_tree logs "plugin loaded", and ci-reload-test
## asserts "plugin loaded" is the first line after a plugin reload.
func _setup_session(session_id: int) -> void:
	_connect_session_stopped(session_id)
	_connect_session_break_signals(session_id)
	if _bound_session_is_active():
		return
	if EditorInterface.is_playing_scene() and not _game_run_active:
		_begin_game_run_tracking(_editor_log_cursor(), true, true, true, true, true, session_id)
		return
	_game_ready = false
	_ready_run_token = -1
	_game_session_id = session_id


func _bound_session_is_active() -> bool:
	return _game_session() != null


func begin_game_run(editor_log_cursor: int = 0, helper_expected: bool = true) -> void:
	_begin_game_run_tracking(editor_log_cursor, helper_expected, true, true)


func _begin_game_run_tracking(
	editor_log_cursor: int = 0,
	helper_expected: bool = true,
	rotate_game_log: bool = true,
	sticky_debugger_scan: bool = true,
	quiet: bool = false,
	manual_armed: bool = false,
	keep_session_id: int = -1,
) -> void:
	_game_run_token += 1
	_game_run_active = true
	_manual_run_armed = manual_armed
	_game_ready = false
	_ready_run_token = -1
	## Adopting a run whose game is ALREADY attached keeps that session id
	## (#891 review): clearing it would leave every staleness guard comparing
	## against -1, so a foreign session's `stopped` could end this live run —
	## `_on_debugger_session_stopped` lets a manual-armed run end on any
	## session while the id is unknown. Spawn-first callers pass -1 and keep
	## the historical clear, since their game has not attached yet.
	_game_session_id = keep_session_id
	clear_debug_break()
	_game_run_started_msec = Time.get_ticks_msec()
	_game_run_started_at = Time.get_unix_time_from_system()
	_input_sample_received_msec = -1
	_game_run_started_editor_cursor = maxi(0, editor_log_cursor)
	if _surfaced_error_tracker != null:
		_surfaced_error_tracker.note_game_run_started(sticky_debugger_scan)
		_game_run_started_debugger_cursor = _surfaced_error_tracker.debugger_promoted_total()
	else:
		_game_run_started_debugger_cursor = 0
	_game_helper_expected = helper_expected
	var run_id := ""
	if _game_log_buffer and rotate_game_log:
		if _pre_adoption_log_rotated:
			## Already rotated when this game's beacon was held, so its boot
			## output is tagged with the run id this adoption is about to
			## announce. Rotating again here would orphan those lines under a
			## superseded id and `logs_read(source="game")` — which returns the
			## CURRENT run only — would report an empty log for a game whose
			## only output happens in `_ready()` (#891 review).
			run_id = _game_log_buffer.run_id()
		else:
			run_id = _game_log_buffer.clear_for_new_run()
	_pre_adoption_log_rotated = false
	if _log_buffer and not quiet:
		var log_text := "[debug] game capture pending run token %d" % _game_run_token
		if not run_id.is_empty():
			log_text += " (run %s)" % run_id
		_log_buffer.log(log_text)
	## #891: a beacon that beat this adoption is held rather than dropped —
	## consume it now so the bridge comes up without waiting for a second
	## hello the game will never send.
	_replay_pending_hello()


func _editor_log_cursor() -> int:
	return _editor_log_buffer.appended_total() if _editor_log_buffer != null else 0


func end_game_run() -> void:
	_fail_pending_evals_not_ready(
		"The game run ended before game_eval completed — the game stopped, crashed, or is restarting. Confirm it is running and retry."
	)
	_fail_pending_game_debug_controls_not_ready(
		"The game run ended before runtime control completed — confirm it is running and retry."
	)
	## Never carry a held beacon across a run boundary (#891).
	_pending_hello_session_id = -1
	_pre_adoption_log_rotated = false
	_game_run_active = false
	_input_sample_received_msec = -1
	_manual_run_armed = false
	_game_ready = false
	_ready_run_token = -1
	_game_session_id = -1
	clear_debug_break()
	## godot-ai-cli fork patch: 运行边界后的 break 属于新游戏进程，eval 恢复标记不能跨运行存活。
	for rid in _eval_break_recovery.keys():
		_cancel_eval_break_recovery(str(rid))
	if _surfaced_error_tracker != null:
		_surfaced_error_tracker.note_game_run_stopped()


## Editor play-state edge, stopped -> playing (#891). `_setup_session` adopts a
## manually started play only when `EditorInterface.is_playing_scene()` is
## ALREADY true at the instant Godot attaches the debugger session — an F5/F6
## launch routinely loses that race, and the run was then never adopted at all,
## leaving game_eval, game logs and runtime inspection silently dead for its
## whole lifetime. This closes the race from the other side: whichever of the
## two edges lands second performs the adoption. No-op for MCP-started runs,
## which `project_run` already adopted via `begin_game_run`.
func note_editor_play_started() -> void:
	if _game_run_active:
		return
	## State belonging to the game that is already talking must survive the
	## adoption that is about to reset run bookkeeping (#891 review).
	var attached_session := _game_session_id
	var had_break := _break_active
	var break_can_debug := _break_can_debug
	var break_reason := _break_reason
	_begin_game_run_tracking(
		_editor_log_cursor(), true, true, true, true, true, attached_session
	)
	if had_break:
		## A boot parse error can break the game before the play-state edge
		## lands. `_begin_game_run_tracking` clears break state, which would
		## drop the actionable #645 diagnosis and leave game_status reporting
		## "not_live" instead of "break". Re-record it against the new run so
		## `_break_pre_live` and the synthetic-error scan are computed for THIS
		## run — the beacon will never arrive for a game parked at a break.
		note_debug_break(break_can_debug, break_reason)


## Authoritative fallback for runs whose debugger `stopped` signal never
## fired or was never connected: the editor's play state falling to stopped
## means the game process is gone. A game that exits on its own
## (get_tree().quit(), crash) has no MCP stop op to run the bookkeeping, and
## without this game_status stayed "live" until the next run (#642 smoke).
## Called on the playing→stopped edge only, so the pre-play launch window
## (run tracking begun, is_playing_scene() not yet true) is never clipped.
func note_editor_play_stopped() -> void:
	if not _game_run_active:
		## A beacon held for an adoption that never happened must not survive
		## into the next run (#891).
		_pending_hello_session_id = -1
		_pre_adoption_log_rotated = false
		return
	end_game_run()


## Apply the game helper's boot beacon: the game has registered its "mcp"
## capture and is safe to send take_screenshot / eval requests to — before
## this, Godot's debugger drops our messages silently. Shared by the live
## `mcp:hello` branch in `_capture` and by the buffered replay in
## `_replay_pending_hello`, so a held beacon produces exactly the same state
## and side effects as one that arrived after adoption (#891). Also used by
## `_readopt_from_beacon`, which logs its own line instead (`log_hello` false).
func _accept_game_hello(session_id: int, log_hello: bool = true) -> void:
	_pending_hello_session_id = -1
	## Bind the run to the game that actually announced itself. Adoption
	## clears `_game_session_id`, so without this a replayed beacon would
	## leave the run bound to nothing and the staleness checks toothless
	## until Godot's next `_setup_session` (#891 review).
	if session_id != -1:
		_game_session_id = session_id
	_game_ready = true
	_ready_run_token = _game_run_token
	## #641: boot-time parse errors race the hello beacon — both ride
	## the same debugger channel, and the editor inserts Errors-tab
	## rows with a per-frame throttle, so rows can land moments after
	## the run is declared live. Arm forced scans so those rows get
	## promoted into the watermark even if no tool call follows.
	if _surfaced_error_tracker != null:
		_surfaced_error_tracker.schedule_deferred_scans()
	if _log_buffer and log_hello:
		if _game_log_buffer:
			_log_buffer.log("[debug] <- mcp:hello from game_helper (run %s)" % _game_log_buffer.run_id())
		else:
			_log_buffer.log("[debug] <- mcp:hello from game_helper")


## Consume a beacon that arrived before this run was adopted. Called at the end
## of run-tracking setup; no-op when nothing is held (#891).
func _replay_pending_hello() -> void:
	if _pending_hello_session_id == -1:
		return
	var held := _pending_hello_session_id
	if _game_session_id != -1 and held != _game_session_id:
		## Belongs to a different debugger session than the one this run is
		## bound to — drop it rather than declare the wrong game live.
		_pending_hello_session_id = -1
		if _log_buffer:
			_log_buffer.log("[debug] dropped held mcp:hello from debugger session %d (current %d)" % [held, _game_session_id])
		return
	if _log_buffer:
		_log_buffer.log("[debug] replaying held mcp:hello from debugger session %d" % held)
	_accept_game_hello(held)


## Reloading the plugin while a game runs re-runs `_setup_session`, which adopts
## the already-running game -- but the helper sent its one-shot `mcp:hello` at
## boot and never sends another, so the run stayed not-live for its whole
## lifetime: game_eval, game logs and runtime input all failed until the game
## was restarted. The helper's once-a-second `mcp:input_activity` proves what
## the hello proves (capture registered in `_ready`, main loop ticking; a game
## parked at a break sends none), so it stands in for the hello on an adopted run
## that is still waiting. Same session rule as the hello: never another game's.
## Only for runs the editor side adopted (`_manual_run_armed`, which the reload
## adoption is): a run `project_run` spawned still waits for its own hello.
func _readopt_from_beacon(session_id: int) -> void:
	if not _game_run_active or not _manual_run_armed or is_game_capture_ready():
		return
	if _game_session_id != -1 and session_id != _game_session_id:
		return
	if _log_buffer:
		_log_buffer.log("[debug] game_helper already running (mcp:input_activity from debugger session %d); adopted without mcp:hello" % session_id)
	_accept_game_hello(session_id, false)


func _connect_session_stopped(session_id: int) -> void:
	var session = get_session(session_id)
	if session == null:
		return
	var stopped := Callable(self, "_on_debugger_session_stopped").bind(session_id)
	if not session.stopped.is_connected(stopped):
		session.stopped.connect(stopped)


func _on_debugger_session_stopped(session_id: int) -> void:
	if _game_session_id != -1 and session_id != _game_session_id:
		return
	## MCP-started runs normally end via project_manage(op="stop"), but a game
	## that exits on its own (get_tree().quit(), crash) emits only this signal.
	## Without ending the run here, game_status stays "live" until the next
	## run's bookkeeping rewrites it (#642 live smoke). Before the game session
	## attaches (_game_session_id == -1) only manual runs may end on this
	## signal — a foreign session's stop must not cancel a launching MCP run.
	if not _manual_run_armed and _game_session_id == -1:
		return
	end_game_run()


## #859: a closed debugger session is authoritative. Do not leave evals on
## their 10s backstop after the game process has already gone away. Other
## pending request kinds keep their existing ownership and timeout behavior.
func _fail_pending_evals_not_ready(message: String) -> void:
	for request_id in _pending.keys():
		var pending: Dictionary = _pending.get(request_id, {})
		if str(pending.get("kind", "")) not in [
			"eval_ready_wait", "eval_liveness", "eval"
		]:
			continue
		var connection: McpConnection = pending.get("connection")
		_clear_pending(str(request_id))
		if connection != null and is_instance_valid(connection):
			_send_game_not_ready(connection, str(request_id),
				ErrorCodes.GAME_NOT_READY_SUB_RUN_ENDED, message)


func _is_current_game_run(run_token: int) -> bool:
	return _game_run_active and _game_run_token == run_token


func _fail_eval_not_ready(request_id: String, sub_code: String, message: String) -> void:
	var pending: Dictionary = _pending.get(request_id, {})
	var connection: McpConnection = pending.get("connection")
	_clear_pending(request_id)
	if connection != null and is_instance_valid(connection):
		_send_game_not_ready(connection, request_id, sub_code, message)


## --- #645: boot-time debugger breaks ---------------------------------------

func _connect_session_break_signals(session_id: int) -> void:
	var session = get_session(session_id)
	if session != null:
		var breaked_cb := Callable(self, "_on_debugger_session_breaked").bind(session_id)
		if not session.breaked.is_connected(breaked_cb):
			session.breaked.connect(breaked_cb)
		var continued_cb := Callable(self, "_on_debugger_session_continued").bind(session_id)
		if not session.continued.is_connected(continued_cb):
			session.continued.connect(continued_cb)
	_connect_script_debugger_breaked()


## The session-level `breaked` signal carries only can_debug; the underlying
## ScriptEditorDebugger's own `breaked` also carries the human-readable break
## reason ("Parser Error: ..."), which is otherwise visible only in the
## Debugger UI. EditorDebuggerSession does not expose its debugger node, so
## locate ScriptEditorDebugger instances by walking the editor UI — the same
## approach as the tracker's Errors-tab scrape.
func _connect_script_debugger_breaked() -> void:
	var base := EditorInterface.get_base_control()
	if base == null:
		return
	var debuggers: Array[Node] = []
	_collect_nodes_of_class(base, "ScriptEditorDebugger", debuggers)
	for dbg in debuggers:
		if not dbg.has_signal("breaked"):
			continue
		var cb := Callable(self, "_on_script_debugger_breaked")
		if not dbg.is_connected("breaked", cb):
			dbg.connect("breaked", cb)


static func _collect_nodes_of_class(node: Node, klass: String, out: Array[Node]) -> void:
	if node.get_class() == klass:
		out.append(node)
	for child in node.get_children():
		_collect_nodes_of_class(child, klass, out)


func _on_debugger_session_breaked(can_debug: bool, session_id: int) -> void:
	if _game_session_id != -1 and session_id != _game_session_id:
		return
	note_debug_break(can_debug, "")


func _on_debugger_session_continued(session_id: int) -> void:
	if _game_session_id != -1 and session_id != _game_session_id:
		return
	clear_debug_break()


## reallydid=false is Godot's "left the break" notification (debug_exit).
func _on_script_debugger_breaked(reallydid: bool, can_debug: bool, reason: String, _has_stackdump: bool) -> void:
	if not reallydid:
		clear_debug_break()
		return
	note_debug_break(can_debug, reason)


## Record that the game process is parked in a remote-debugger break. Fires
## once per break from the session signal (no reason text) and again moments
## later from the ScriptEditorDebugger signal (with reason) — the notices
## merge into one break. Public so tests can drive break state directly.
func note_debug_break(can_debug: bool, reason: String) -> void:
	var first_notice := not _break_active
	_break_active = true
	_break_can_debug = can_debug
	if not reason.is_empty():
		_break_reason = reason
	## godot-ai-cli fork patch: eval 错误后的待恢复标记在这里消费——break
	## 多半就是那次 eval 造成的，且 can_debug 说明可以恢复，补发 continue。
	if can_debug and not _eval_break_recovery.is_empty():
		for rid in _eval_break_recovery.keys():
			_cancel_eval_break_recovery(str(rid))
		_send_break_continue("eval error recovery")
	if not first_notice:
		return
	_break_run_token = _game_run_token
	_break_pre_live = _game_run_active and not is_game_capture_ready()
	_break_record_synthesized = false
	if _log_buffer:
		_log_buffer.log("[debug] debugger break (pre_live=%s can_debug=%s)" % [str(_break_pre_live), str(can_debug)])
	if _break_pre_live:
		_schedule_break_record_synthesis()


func clear_debug_break() -> void:
	_break_active = false
	_break_can_debug = false
	_break_reason = ""
	_break_pre_live = false
	_break_run_token = -1
	_break_record_synthesized = false


## Stack frames land in the Stack Trace panel a few frames after the break
## signal (the editor requests the stack dump separately), so the record is
## synthesized on short timers rather than at signal time.
func _schedule_break_record_synthesis() -> void:
	var tree := Engine.get_main_loop() as SceneTree
	if tree == null:
		return
	var token := _break_run_token
	for i in BREAK_FRAME_SCRAPE_DELAYS_SEC.size():
		var final := i == BREAK_FRAME_SCRAPE_DELAYS_SEC.size() - 1
		var timer := tree.create_timer(BREAK_FRAME_SCRAPE_DELAYS_SEC[i])
		var work := ScriptWork.begin("debugger_break_scrape")
		timer.timeout.connect(func() -> void:
			_on_break_scrape_tick(token, final)
			ScriptWork.finish(work))


func _on_break_scrape_tick(run_token: int, final: bool) -> void:
	if not _break_active or _break_record_synthesized or run_token != _break_run_token:
		return
	var frames := _scrape_break_stack_frames()
	if frames.is_empty() and not final:
		return
	synthesize_break_error_record(frames)


## Read the debugger's Stack Trace panel rows. Row metadata is a Dictionary
## {frame, file, function, line} regardless of editor locale, so stack trees
## are identified by metadata shape rather than the translated column title.
func _scrape_break_stack_frames() -> Array[Dictionary]:
	var base := EditorInterface.get_base_control()
	if base == null:
		return []
	var debuggers: Array[Node] = []
	_collect_nodes_of_class(base, "ScriptEditorDebugger", debuggers)
	for dbg in debuggers:
		var trees: Array[Node] = []
		_collect_nodes_of_class(dbg, "Tree", trees)
		for t in trees:
			var frames := _frames_from_stack_tree(t as Tree)
			if not frames.is_empty():
				return frames
	return []


static func _frames_from_stack_tree(tree: Tree) -> Array[Dictionary]:
	var frames: Array[Dictionary] = []
	var root := tree.get_root()
	if root == null:
		return frames
	var item := root.get_first_child()
	while item != null:
		var meta = item.get_metadata(0)
		if not (meta is Dictionary and meta.has("file") and meta.has("frame")):
			return []
		frames.append({
			"path": str(meta.get("file", "")),
			"line": int(meta.get("line", 0)),
			"function": str(meta.get("function", "")),
		})
		item = item.get_next()
	return frames


## Build the Errors-tab-shaped record for a boot-time break and promote it via
## the tracker so recent_editor_errors_since / logs_read / the watermark all
## surface it — the break itself produces no record anywhere else (#645).
## Public so tests can synthesize without waiting on scrape timers.
func synthesize_break_error_record(frames: Array[Dictionary]) -> void:
	if _break_record_synthesized:
		return
	_break_record_synthesized = true
	if _surfaced_error_tracker == null:
		return
	var reason := _break_reason
	if reason.is_empty():
		reason = "Game process broke into the debugger during startup (script parse/load error; reason not captured)"
	var top: Dictionary = frames[0] if not frames.is_empty() else {}
	var location := {
		"path": str(top.get("path", "")),
		"line": int(top.get("line", 0)),
		"function": str(top.get("function", "")),
	}
	var entry := {
		"source": "editor",
		"level": "error",
		"text": reason,
		"path": location["path"],
		"line": location["line"],
		"function": location["function"],
		"details": {
			"debugger_tab": "Stack Trace",
			"message": reason,
			"error_type_name": "debugger_break",
			"source": location.duplicate(true),
			"resolved": location.duplicate(true),
			"frames": frames.duplicate(true),
		},
	}
	_surfaced_error_tracker.record_synthetic_error(entry)
	if _log_buffer:
		_log_buffer.log("[debug] synthesized boot-break error record: %s" % McpSurfacedErrorTracker.format_editor_error_summary(entry))


## --- end #645 ---------------------------------------------------------------


func is_game_capture_ready() -> bool:
	return _game_run_active and _game_ready and _ready_run_token == _game_run_token


static func with_liveness_flags(status: Dictionary) -> Dictionary:
	var enriched := status.duplicate(true)
	var state := str(enriched.get("status", "stopped"))
	enriched["helper_live"] = state == "live"
	enriched["session_active"] = not state in ["not_live", "stopped"]
	return enriched


func get_game_status(now_msec: int = -1, ready_wait_sec: float = GAME_READY_WAIT_SEC) -> Dictionary:
	var resolved_now := Time.get_ticks_msec() if now_msec < 0 else now_msec
	var ready_wait_msec := maxi(0, int(ready_wait_sec * 1000.0))
	var elapsed_msec := maxi(0, resolved_now - _game_run_started_msec) if _game_run_active else 0
	## "stopped" also covers idle/never-ran; no game run is currently active.
	var status := "stopped"
	if _game_run_active:
		## #645: a parked process takes precedence over "live" — a game frozen
		## in a remote-debugger break cannot service game-side tools even when
		## its helper registered before the break.
		if _break_active:
			status = "break"
		elif is_game_capture_ready():
			status = "live"
		elif not _game_helper_expected:
			status = "no_helper"
		elif elapsed_msec >= ready_wait_msec:
			status = "not_live"
		else:
			status = "launching"
	var out := {
		"status": status,
		"run_token": _game_run_token,
		"active": _game_run_active,
		"ready": is_game_capture_ready(),
		"helper_expected": _game_helper_expected,
		"run_started_msec": _game_run_started_msec,
		"elapsed_msec": elapsed_msec,
		"elapsed_s": elapsed_msec / 1000.0,
		"started_by": ("editor" if _manual_run_armed else "mcp") if _game_run_active else null,
		"started_at": _game_run_started_at if _game_run_active else null,
		"last_input_age_s": null,
		"input_sample_age_s": null,
		"ready_wait_msec": ready_wait_msec,
		"editor_log_cursor": _game_run_started_editor_cursor,
	}
	if _game_run_active and _input_sample_received_msec >= 0:
		var sample_age := maxi(0, resolved_now - _input_sample_received_msec)
		out["input_sample_age_s"] = sample_age / 1000.0
		out["last_input_age_s"] = _input_sample_age_msec / 1000.0 + sample_age / 1000.0
	if status == "break":
		out["break"] = {
			"reason": _break_reason,
			"can_debug": _break_can_debug,
			"pre_live": _break_pre_live,
		}
	return with_liveness_flags(out)


func _explain_not_live(status: Dictionary, code: String = ErrorCodes.INTERNAL_ERROR) -> Dictionary:
	var state := str(status.get("status", "stopped"))
	var errors_info := recent_editor_errors_since(int(status.get("editor_log_cursor", 0)))
	var recent_errors: Array = errors_info.get("errors", [])
	var recent_errors_scope := str(errors_info.get("scope", "none"))
	var truncated := bool(errors_info.get("truncated", false))
	var data := {
		"game_status": status.duplicate(true),
		"recent_errors": recent_errors,
		"recent_errors_scope": recent_errors_scope,
		"recent_errors_may_predate_run": recent_errors_scope == "retained_recent",
		"recent_errors_truncated": truncated,
	}
	data.merge(split_errors_by_scope(recent_errors, recent_errors_scope), true)
	var message := ""
	match state:
		"not_live":
			if not recent_errors.is_empty() and recent_errors_scope == "run":
				message = "The game failed to load or crashed before the Godot AI game helper registered: %s. Check logs_read(source='editor', include_details=true)." % _format_editor_error_summary(recent_errors[0])
				if truncated:
					message += " Editor logs since this run may be truncated; showing retained errors."
			elif not recent_errors.is_empty():
				message = "The game is not responding and reported no load errors during this run. A recent editor error may be related, but may predate this run: %s. Check logs_read(source='editor', include_details=true)." % _format_editor_error_summary(recent_errors[0])
			else:
				message = "The game is not responding and reported no load errors before the helper-ready window elapsed. It may still be booting or may have failed silently; check logs_read(source='editor', include_details=true) and retry."
		"break":
			var break_info: Dictionary = status.get("break", {})
			var break_reason := str(break_info.get("reason", ""))
			var reason_suffix := (": %s" % break_reason) if not break_reason.is_empty() else ""
			if bool(break_info.get("pre_live", true)):
				message = "The game hit a script error during startup and is frozen at a debugger break%s. It cannot become live; call project_manage(op='stop') to end the run, fix the error, and relaunch. Check logs_read(source='editor', include_details=true)." % reason_suffix
			else:
				message = "The game is paused at a debugger break%s. Resume it from the editor's Debugger panel or call project_manage(op='stop')." % reason_suffix
		"no_helper":
			message = "The running game has no _mcp_game_helper autoload, so game-side tools cannot connect. If this is a headless or custom-main-loop project, use editor_screenshot(source='viewport') where applicable. Otherwise, re-enable the plugin and relaunch the game."
		"launching":
			message = "The game is still starting (%.1fs elapsed); the Godot AI game helper has not registered yet. Retry shortly." % (float(status.get("elapsed_msec", 0)) / 1000.0)
		"stopped":
			message = "The game is not running. Start the project and retry the game-side tool."
		_:
			message = "The game-side tool could not confirm the game is live (status=%s). Check logs_read(source='editor', include_details=true) and retry." % state
	if NOT_LIVE_SUB_CODES.has(state):
		data["sub_code"] = NOT_LIVE_SUB_CODES[state]
	var err := ErrorCodes.make(code, message)
	var inner: Dictionary = err.get("error", {})
	inner["data"] = data
	err["error"] = inner
	return err


static func split_errors_by_scope(recent_errors: Array, scope: String) -> Dictionary:
	var current_run_errors: Array = []
	var retained_errors: Array = []
	if scope == "run":
		current_run_errors = recent_errors
	elif scope == "retained_recent":
		retained_errors = recent_errors
	return {
		"current_run_errors": current_run_errors,
		"retained_errors": retained_errors,
	}


## `force_debugger_scan` bypasses the tracker's scan gate for one read. Keep it
## false on per-frame polling paths (the run-liveness loop) — a forced scan
## walks the Debugger dock UI — and pass true only for one-shot reads that must
## see rows which landed after the last gated scan (#641).
func recent_editor_errors_since(cursor: int, force_debugger_scan: bool = false) -> Dictionary:
	return _recent_editor_errors_since(cursor, force_debugger_scan)


func _recent_editor_errors_since(cursor: int, force_debugger_scan: bool = false) -> Dictionary:
	var out: Array[Dictionary] = []
	var truncated := false
	if _surfaced_error_tracker != null:
		var captured_by_tracker: Dictionary = _surfaced_error_tracker.editor_entries_since(
			maxi(0, cursor),
			_game_run_started_debugger_cursor,
			force_debugger_scan,
		)
		truncated = bool(captured_by_tracker.get("truncated", false))
		for raw_entry in captured_by_tracker.get("entries", []):
			var compact := _compact_editor_error(raw_entry)
			if compact.is_empty():
				continue
			out.append(compact)
			if out.size() >= 5:
				break
		if not out.is_empty():
			return {"errors": out, "truncated": truncated, "scope": "run"}
		for raw_entry in _surfaced_error_tracker.retained_recent_editor_entries():
			var compact := _compact_editor_error(raw_entry, true)
			if compact.is_empty():
				continue
			out.append(compact)
			if out.size() >= 5:
				break
		if not out.is_empty():
			return {"errors": out, "truncated": false, "scope": "retained_recent"}
		return {"errors": out, "truncated": false, "scope": "none"}
	if _editor_log_buffer == null:
		return {"errors": out, "truncated": false, "scope": "none"}
	var captured: Dictionary = _editor_log_buffer.get_since(maxi(0, cursor), -1)
	truncated = bool(captured.get("truncated", false))
	for raw_entry in captured.get("entries", []):
		var compact := _compact_editor_error(raw_entry)
		if compact.is_empty():
			continue
		out.append(compact)
		if out.size() >= 5:
			break
	if not out.is_empty():
		return {"errors": out, "truncated": truncated, "scope": "run"}

	for raw_entry in _reversed_entries(_editor_log_buffer.get_recent(McpEditorLogBuffer.MAX_LINES)):
		var compact := _compact_editor_error(raw_entry, true)
		if compact.is_empty():
			continue
		out.append(compact)
		if out.size() >= 5:
			break
	if not out.is_empty():
		return {"errors": out, "truncated": false, "scope": "retained_recent"}
	return {"errors": out, "truncated": false, "scope": "none"}


func _compact_editor_error(raw_entry: Variant, fallback_recent: bool = false) -> Dictionary:
	if not raw_entry is Dictionary:
		return {}
	var entry := raw_entry as Dictionary
	if str(entry.get("level", "info")) != "error":
		return {}
	var path := str(entry.get("path", ""))
	if fallback_recent and _is_diagnostic_noise_path(path):
		return {}
	var compact := {
		"source": "editor",
		"level": "error",
		"text": str(entry.get("text", "")),
		"path": path,
		"line": int(entry.get("line", 0)),
		"function": str(entry.get("function", "")),
	}
	if entry.has("details"):
		compact["details"] = entry["details"].duplicate(true)
	return compact


func _is_diagnostic_noise_path(path: String) -> bool:
	return path.begins_with("res://addons/godot_ai/") or path.begins_with("res://tests/")


func _reversed_entries(entries: Array[Dictionary]) -> Array[Dictionary]:
	var out: Array[Dictionary] = []
	for i in range(entries.size() - 1, -1, -1):
		out.append(entries[i])
	return out


func _format_editor_error_summary(entry: Dictionary) -> String:
	return McpSurfacedErrorTracker.format_editor_error_summary(entry)


func _capture(message: String, data: Array, session_id: int) -> bool:
	## Godot passes the full "prefix:tail" string as `message`.
	##
	## #1318: once a run is bound to a game, only that game's debugger session
	## speaks on the mcp channel. Log batches and eval / screenshot / command
	## replies from any other session are dropped, so a second game instance
	## (or a peer on an exposed debug port) cannot write into the game log or
	## settle another game's request by guessing its request_id. `mcp:hello`
	## keeps its own staleness branch below, which logs the drop. Nothing is
	## dropped while no game is bound (`_game_session_id == -1`), so the first
	## attach, held beacons (#891) and reload adoption work as before.
	if message != "mcp:hello" and not _accepts_from_session(message, data, session_id):
		if _log_buffer and message not in ["mcp:log_batch", "mcp:input_activity"]:
			_log_buffer.log("[debug] ignored %s from debugger session %d (bound %d)" % [message, session_id, _game_session_id])
		return true
	match message:
		"mcp:input_activity":
			_readopt_from_beacon(session_id)
			if is_game_capture_ready() and session_id == _game_session_id and data.size() == 1 and data[0] is int and data[0] >= 0:
				_input_sample_age_msec = data[0]
				_input_sample_received_msec = Time.get_ticks_msec()
			return true
		"mcp:screenshot_response":
			_on_screenshot_response(data)
			return true
		"mcp:screenshot_error":
			_on_screenshot_error(data)
			return true
		"mcp:log_batch":
			_on_log_batch(data)
			return true
		"mcp:hello":
			## Staleness is checked FIRST, before the buffering branch below:
			## `_begin_game_run_tracking` clears `_game_session_id`, so a beacon
			## validated only at replay time could never be rejected (#891
			## review). A beacon from a session other than the attached one is
			## some other game's — never hold it, never apply it.
			if _game_session_id != -1 and session_id != _game_session_id:
				if _log_buffer:
					_log_buffer.log("[debug] ignored stale mcp:hello from debugger session %d (current %d)" % [session_id, _game_session_id])
				return true
			if not _game_run_active:
				## #891: the run is not adopted YET — a manually started play
				## whose debugger session attached before the editor flipped
				## `is_playing_scene()` lands here. The beacon is a one-shot,
				## so hold it for the imminent adoption instead of dropping it
				## (which left game_eval waiting forever for a hello that had
				## already been thrown away).
				_pending_hello_session_id = session_id
				## The beacon is this game's first word, and its boot output
				## follows immediately (the helper flushes on its first
				## `_process`). Rotate the run id NOW so those lines are tagged
				## with the identity adoption will announce, instead of landing
				## under the previous run and vanishing from
				## `logs_read(source="game")` (#891 review).
				if _game_log_buffer and not _pre_adoption_log_rotated:
					_game_log_buffer.clear_for_new_run()
					_pre_adoption_log_rotated = true
				if _log_buffer:
					_log_buffer.log("[debug] holding mcp:hello from debugger session %d until the run is adopted" % session_id)
				return true
			_accept_game_hello(session_id)
			return true
		"mcp:eval_liveness_response":
			_on_eval_liveness_response(data)
			return true
		"mcp:debug_status_response":
			_on_debug_status_response(data)
			return true
		"mcp:eval_response":
			_on_eval_response(data)
			return true
		"mcp:eval_error":
			_on_eval_error(data)
			return true
		"mcp:eval_ack":
			_on_eval_ack(data)
			return true
		"mcp:eval_compiled":
			_on_eval_compiled(data)
			return true
		"mcp:eval_runtime_error":
			_on_eval_runtime_error(data)
			return true
		"mcp:game_command_response":
			_on_game_command_response(data)
			return true
		"mcp:game_command_error":
			_on_game_command_error(data)
			return true
		"mcp:monitor_names_response":
			## Read by the profiler handler from ScriptEditorDebugger.debug_data,
			## which sees every message before it is routed here. Claimed so
			## the editor does not warn about an unknown message.
			return true
	return false


func _on_log_batch(data: Array) -> void:
	if _game_log_buffer == null:
		return
	## data layout: [[[level, text, details?], ...]]
	if data.is_empty() or not (data[0] is Array):
		return
	var entries: Array = data[0]
	for entry in entries:
		if entry is Dictionary:
			var dict_details: Dictionary = {}
			var raw_dict_details = entry.get("details", {})
			if raw_dict_details is Dictionary:
				dict_details = raw_dict_details
			_game_log_buffer.append(str(entry.get("level", "info")), str(entry.get("text", "")), dict_details)
			continue
		if not (entry is Array) or entry.size() < 2:
			continue
		var details: Dictionary = {}
		if entry.size() > 2 and entry[2] is Dictionary:
			details = entry[2]
		_game_log_buffer.append(str(entry[0]), str(entry[1]), details)


## Request a game-process framebuffer capture over the debugger channel.
## Reply is pushed back through `connection` out-of-band because the MCP
## dispatcher has already returned a deferred-response marker for this
## request_id. Synchronous from the caller's perspective — if the
## game-side autoload hasn't beaconed yet, the wait + send run as a
## fire-and-forget coroutine kicked off from here. Structured this way
## so the call site in EditorHandler stays a plain non-await invocation.
func request_game_screenshot(
	request_id: String,
	max_resolution: int,
	connection: McpConnection,
	timeout_sec: float = DEFAULT_TIMEOUT_SEC,
) -> void:
	if request_id.is_empty():
		push_warning("MCP debugger: screenshot request missing request_id")
		return

	var tree := Engine.get_main_loop() as SceneTree
	if tree == null:
		_send_error(connection, request_id, ErrorCodes.INTERNAL_ERROR,
			"Editor main loop is not a SceneTree — cannot schedule capture")
		return

	if is_game_capture_ready():
		_send_take_screenshot(tree, request_id, max_resolution, connection, timeout_sec)
		return

	## Not ready yet — run the wait-then-send flow as a detached
	## coroutine. It keeps itself alive via the signal subscription on
	## tree.process_frame; the caller doesn't need to (and shouldn't)
	## await this entrypoint.
	if _log_buffer:
		_log_buffer.log("[debug] waiting for game_helper hello (%s)" % request_id)
	_wait_then_send(tree, request_id, max_resolution, connection, timeout_sec)


## Coroutine: poll each editor frame until the mcp:hello beacon arrives
## (flipping _game_ready true) or the deadline elapses. Once resolved,
## either dispatch the capture or return an actionable timeout error.
func _wait_then_send(
	tree: SceneTree,
	request_id: String,
	max_resolution: int,
	connection: McpConnection,
	timeout_sec: float,
) -> void:
	var work := ScriptWork.begin("game_screenshot_ready")
	await _settle_capture_ready(tree, request_id, max_resolution, connection, timeout_sec)
	ScriptWork.finish(work)


func _settle_capture_ready(
	tree: SceneTree, request_id: String, max_resolution: int,
	connection: McpConnection, timeout_sec: float,
) -> void:
	var deadline := Time.get_ticks_msec() + int(GAME_READY_WAIT_SEC * 1000.0)
	## #645: always yield at least one frame — the dispatcher registers the
	## deferred request only after the handler returns DEFERRED_RESPONSE, so a
	## same-frame error reply would be dropped as an expired request. The break
	## check then bails out with the actionable break error instead of waiting
	## out the full window (a game parked in a debugger break never beacons).
	await tree.process_frame
	while not is_game_capture_ready() and not _break_active and Time.get_ticks_msec() < deadline:
		await tree.process_frame
	if not is_game_capture_ready():
		_send_error_response(connection, request_id,
			_explain_not_live(get_game_status(-1, GAME_READY_WAIT_SEC), ErrorCodes.INTERNAL_ERROR))
		return
	_send_take_screenshot(tree, request_id, max_resolution, connection, timeout_sec)


## Send the mcp:take_screenshot message and arm the reply timeout.
## Assumes _game_ready is true.
func _send_take_screenshot(
	tree: SceneTree,
	request_id: String,
	max_resolution: int,
	connection: McpConnection,
	timeout_sec: float,
) -> void:
	var session: EditorDebuggerSession = _game_session()
	if session == null:
		_send_game_failure(connection, request_id, ErrorCodes.GAME_NOT_READY_SUB_SESSION_GONE,
			"No active debugger session — is the game actually running and started from this editor?")
		return

	var timer: SceneTreeTimer = tree.create_timer(timeout_sec)
	var timeout_callable := func() -> void: _on_timeout(request_id)
	timer.timeout.connect(timeout_callable)
	_pending[request_id] = {
		"session_id": _game_session_id,
		"connection": connection,
		"timer": timer,
		"timeout_callable": timeout_callable,
	}

	session.send_message("mcp:take_screenshot", [request_id, max_resolution])
	if _log_buffer:
		_log_buffer.log("[debug] -> mcp:take_screenshot (%s)" % request_id)


## Whether `_capture` takes `message` from `session_id` (#1318). A reply is
## accepted from the session its request was sent to, recorded on the pending
## entry, so a request in flight on one game still settles after a second
## debugger session attaches and takes the binding. Game-wide traffic (log
## batches, input activity) and replies with no recorded session follow the
## bound session.
func _accepts_from_session(message: String, data: Array, session_id: int) -> bool:
	if message not in ["mcp:log_batch", "mcp:input_activity"] and not data.is_empty():
		var pending: Variant = _pending.get(str(data[0]))
		if pending is Dictionary and int(pending.get("session_id", -1)) >= 0:
			return int(pending.session_id) == session_id
	return not _is_foreign_session(session_id)


## Debugger session id of the bound game, or -1 when none is bound (#1318).
func bound_game_session_id() -> int:
	return _game_session_id


## True when a game is bound and `session_id` is some other debugger session.
func _is_foreign_session(session_id: int) -> bool:
	return _game_session_id != -1 and session_id != _game_session_id


## The bound game's debugger session while it is active, else null (#1318).
## Every request to the game goes here rather than to the first active session,
## which with several game instances attached may be a different game. Requests
## are gated on `is_game_capture_ready()`, and accepting the hello binds the
## session, so a ready run always has an id. Range-checked first because
## `get_session` prints an engine error for an unknown index.
func _game_session() -> EditorDebuggerSession:
	if _game_session_id < 0 or _game_session_id >= get_sessions().size():
		return null
	var session = get_session(_game_session_id)
	if session is EditorDebuggerSession and session.is_active():
		return session
	return null


func _on_screenshot_response(data: Array) -> void:
	if data.size() < 6:
		push_warning("MCP debugger: malformed screenshot response (expected 6 fields, got %d)" % data.size())
		return
	var request_id: String = data[0]
	var pending = _pending.get(request_id)
	if pending == null:
		## Timed out or unknown — silently drop.
		return
	_clear_pending(request_id)

	var connection: McpConnection = pending.connection
	if connection == null or not is_instance_valid(connection):
		return

	var payload := {
		"source": "game",
		"width": int(data[2]),
		"height": int(data[3]),
		"original_width": int(data[4]),
		"original_height": int(data[5]),
		"format": "png",
		"image_base64": data[1],
	}
	## #777: game helpers append frames_drawn + a stale flag so a capture
	## taken while the game's main loop is frozen (backgrounded window) is
	## honestly labeled instead of timing out. Older helpers send six fields
	## — leave the keys absent rather than guessing.
	if data.size() >= 8:
		payload["frames_drawn"] = int(data[6])
		payload["stale_frame"] = bool(data[7])
		if bool(data[7]):
			payload["note"] = ("The game window appears backgrounded or its main loop is "
				+ "stalled; returning the last rendered frame. Focus the game window and "
				+ "retry for a current frame.")
	## fork 补丁（需求 screenshot-canvas-vs-image-coords 3.1）：游戏侧从第 9 个
	## 字段起附带坐标系元数据（canvas_size/image_size/canvas_scale/note）。旧
	## helper 不发这一段，六/八字段的旧形态原样保留。注意 note 与 #777 的
	## stale 说明共用同一字段名——两个来源都在时并列拼接，不覆盖。
	if data.size() >= 9 and data[8] is Dictionary:
		var coord_meta: Dictionary = data[8]
		if coord_meta.get("canvas_size") is Array:
			payload["canvas_size"] = coord_meta["canvas_size"]
		if coord_meta.get("canvas_scale") is Array:
			payload["canvas_scale"] = coord_meta["canvas_scale"]
		var coord_note := str(coord_meta.get("note", ""))
		if not coord_note.is_empty():
			payload["note"] = (str(payload["note"]) + " " + coord_note) if payload.has("note") else coord_note
	## Vision Routing: when enabled, describe the frame through the configured
	## vision provider on a
	## worker thread and reply with the text description instead of the raw
	## image (see vision_routing.gd). The router replies for us in that case.
	if vision_routing != null and vision_routing.is_routing_enabled():
		if vision_routing.route_game_payload(connection, request_id, {"data": payload}):
			return
	connection.send_deferred_response(request_id, {"data": payload})
	if _log_buffer:
		_log_buffer.log("[debug] <- mcp:screenshot_response (%s)" % request_id)


func _on_screenshot_error(data: Array) -> void:
	if data.size() < 2:
		return
	var request_id: String = data[0]
	var message: String = data[1]
	var pending = _pending.get(request_id)
	if pending == null:
		return
	_clear_pending(request_id)
	var connection: McpConnection = pending.connection
	if connection == null or not is_instance_valid(connection):
		return
	_send_game_failure(connection, request_id, ErrorCodes.GAME_FAILURE_SUB_REPORTED, message)


## #777: the 8s reply timer fired — the screenshot request reached (or should
## have reached) the game helper and no reply came back. Mirror the eval
## timeout split (#518): a not-live game gets the attributed
## _explain_not_live payload; a live game gets GAME_HELPER_TIMEOUT instead of
## the former opaque INTERNAL_ERROR. With the game side's stalled-loop
## stale-frame fallback, a live game only lands here when it has nothing
## rendered to fall back on, its debugger servicing is itself wedged, or the
## helper died mid-run.
func _on_timeout(request_id: String) -> void:
	var pending = _pending.get(request_id)
	if pending == null:
		return
	_pending.erase(request_id)
	var connection: McpConnection = pending.connection
	if connection == null or not is_instance_valid(connection):
		return
	var status := get_game_status(-1, GAME_READY_WAIT_SEC)
	var err: Dictionary
	if status.get("status", "") != "live":
		err = _explain_not_live(status, ErrorCodes.INTERNAL_ERROR)
	else:
		err = ErrorCodes.make(ErrorCodes.GAME_HELPER_TIMEOUT,
			"The game process did not return a frame. The game window may be backgrounded or its main loop blocked — focus the game window and retry, or use game_command to confirm liveness.")
	_send_error_response(connection, request_id, err)
	if _log_buffer:
		_log_buffer.log("[debug] !! screenshot timeout (%s)" % request_id)


func _send_error(connection: McpConnection, request_id: String, code: String, message: String) -> void:
	_send_error_response(connection, request_id, ErrorCodes.make(code, message))


## #645 同帧回复竞态的统一规避：deferred 请求的注册发生在 handler 返回
## 之后，同步回复会被当作过期请求丢弃（connection.gd 的 "dropped late
## response"）。等一帧再回复；测试注入 _eval_ready_frame_waiter 同步推进。
## godot-ai-cli fork patch: 该助手是 fork 补丁（上游无）。
func _send_error_next_frame(connection: McpConnection, request_id: String, err: Dictionary) -> void:
	if _eval_ready_frame_waiter.is_valid():
		await _eval_ready_frame_waiter.call()
	else:
		var tree := Engine.get_main_loop() as SceneTree
		if tree == null:
			_send_error_response(connection, request_id, err)
			return
		await tree.process_frame
	_send_error_response(connection, request_id, err)


func _send_game_failure(connection: McpConnection, request_id: String, sub_code: String, message: String) -> void:
	var err := ErrorCodes.make(ErrorCodes.INTERNAL_ERROR, message)
	err.error["data"] = {"sub_code": sub_code}
	_send_error_response(connection, request_id, err)


## Every EVAL_GAME_NOT_READY reply names its cause in `error.data.sub_code`,
## so telemetry can tell a game parked at a break from one that stopped, is
## still launching, or has a stalled main loop. The message is unchanged.
func _send_game_not_ready(
	connection: McpConnection, request_id: String, sub_code: String, message: String
) -> void:
	_send_error_response(connection, request_id, ErrorCodes.make_game_not_ready(sub_code, message))


## godot-ai-cli fork patch: _send_game_not_ready 的延迟一帧变体，供同步栈可达的 _probe_then_eval 早退分支使用，
## 同时保留上游 error.data.sub_code 契约与 fork 的 deferred 注册时序安全。
func _send_game_not_ready_next_frame(
	connection: McpConnection, request_id: String, sub_code: String, message: String
) -> void:
	_send_error_next_frame(connection, request_id, ErrorCodes.make_game_not_ready(sub_code, message))


## Why a request's run is no longer the one it started against.
func _run_gone_sub_code(run_token: int) -> String:
	if not _game_run_active:
		return ErrorCodes.GAME_NOT_READY_SUB_RUN_ENDED
	if _game_run_token != run_token:
		return ErrorCodes.GAME_NOT_READY_SUB_RUN_CHANGED
	return ErrorCodes.GAME_NOT_READY_SUB_NOT_LIVE


## godot-ai-cli fork patch: 兼容 fork 既有单测/探针里的 _first_active_session() 调用；
## 内部发往游戏的请求主路径一律用上游 #1318 的 _game_session()（绑定会话）。
func _first_active_session() -> EditorDebuggerSession:
	for s in get_sessions():
		if s is EditorDebuggerSession and s.is_active():
			return s
	return null


## godot-ai-cli fork patch: 返回用于 break 归因/恢复的首选会话（绑定会话优先，未绑定时回退首个活跃会话）。
func _break_probe_session() -> EditorDebuggerSession:
	var bound := _game_session()
	if bound != null:
		return bound
	if _game_session_id == -1:
		return _first_active_session()
	return null

func _send_error_response(connection: McpConnection, request_id: String, err: Dictionary) -> void:
	if connection == null or not is_instance_valid(connection):
		return
	connection.send_deferred_response(request_id, err)


func _clear_pending(request_id: String) -> void:
	var pending: Dictionary = _pending.get(request_id, {})
	var timer: SceneTreeTimer = pending.get("timer")
	var cb: Callable = pending.get("timeout_callable", Callable())
	if timer != null and timer.timeout.is_connected(cb):
		timer.timeout.disconnect(cb)
	## #490: eval requests also carry a compile-grace timer and a runtime probe.
	var grace: SceneTreeTimer = pending.get("grace_timer")
	var gcb: Callable = pending.get("grace_callable", Callable())
	if grace != null and grace.timeout.is_connected(gcb):
		grace.timeout.disconnect(gcb)
	var probe: SceneTreeTimer = pending.get("probe_timer")
	var pcb: Callable = pending.get("probe_callable", Callable())
	if probe != null and probe.timeout.is_connected(pcb):
		probe.timeout.disconnect(pcb)
	_pending.erase(request_id)


## --- game_eval: execute arbitrary GDScript in the running game ---

## Editor-side fallback timer for game_eval. MUST stay above the game-side
## EVAL_TIMEOUT_SEC (8.0) in runtime/game_helper.gd and below the dispatcher's
## game_eval budget (15000 ms) in dispatcher.gd — i.e. game 8s < editor 10s <
## dispatcher 15s. This timer only fires when the game never replies at all;
## _on_eval_timeout then attributes the failure (game not live vs never-acked
## vs started-and-hung, #518). Drop timeout_sec at/below 8s and it pre-empts
## the game's more specific "Eval exceeded 8s" message — see the TIMEOUT
## ORDERING note on EVAL_TIMEOUT_SEC.
##
## #500/#859: the *not-ready* path adds EVAL_READY_WAIT_SEC (3s) and the
## EVAL_LIVENESS_WAIT_SEC probe (0.25s) on top of this 10s backstop. That sum
## (13.25s) must also stay below the dispatcher/server 15s budget, or a
## not-yet-ready game makes the server time out opaquely before the editor's
## actionable error returns — exactly the residual ~15s TimeoutError bucket
## #500 tracked down. The cross-file contract is enforced by
## tests/unit/test_game_eval_timeout_ordering.py.
func request_game_eval(
	code: String,
	request_id: String,
	connection: McpConnection,
	timeout_sec: float = 10.0,
	echo_prints: bool = false, # godot-ai-cli fork patch: 回显 eval 的 print 行
) -> void:
	if request_id.is_empty():
		push_warning("MCP debugger: eval request missing request_id")
		return

	var tree := Engine.get_main_loop() as SceneTree
	if tree == null:
		_send_error(connection, request_id, ErrorCodes.INTERNAL_ERROR,
			"Editor main loop is not a SceneTree — cannot schedule eval")
		return

	var run_token := _game_run_token
	if is_game_capture_ready():
		_probe_then_eval(tree, code, request_id, connection, timeout_sec, run_token, echo_prints)
		return

	if _log_buffer:
		_log_buffer.log("[debug] waiting for game_helper hello before eval (%s)" % request_id)
	_wait_then_eval(tree, code, request_id, connection, timeout_sec, run_token, echo_prints)


func _wait_then_eval(
	tree: SceneTree,
	code: String,
	request_id: String,
	connection: McpConnection,
	timeout_sec: float,
	run_token: int,
	echo_prints: bool = false, # godot-ai-cli fork patch
) -> void:
	var work := ScriptWork.begin("game_eval_ready")
	await _settle_eval_ready(tree, code, request_id, connection, timeout_sec, run_token, echo_prints)
	ScriptWork.finish(work)


func _settle_eval_ready(
	tree: SceneTree, code: String, request_id: String,
	connection: McpConnection, timeout_sec: float, run_token: int,
	echo_prints: bool = false, # godot-ai-cli fork patch
) -> void:
	## #500: eval uses EVAL_READY_WAIT_SEC (not the 20s GAME_READY_WAIT_SEC) so
	## the not-ready path returns its actionable error before the 15s server-side
	## command timeout fires an opaque TimeoutError. See EVAL_READY_WAIT_SEC.
	## Read before the first await: a request that arrived with no tracked run
	## is a different failure from a run that ended while the request waited.
	var had_run := _game_run_active
	_pending[request_id] = {
		"session_id": _game_session_id,
		"kind": "eval_ready_wait",
		"connection": connection,
		"run_token": run_token,
		"echo_prints": echo_prints, # godot-ai-cli fork patch: keep the capture flag across the wait
	}
	var deadline := Time.get_ticks_msec() + int(EVAL_READY_WAIT_SEC * 1000.0)
	## #645: the leading yield guarantees the dispatcher has registered the
	## deferred request before any reply (a same-frame reply is dropped as
	## expired); the break check bails out early because a parked game never
	## registers its capture.
	if _eval_ready_frame_waiter.is_valid():
		await _eval_ready_frame_waiter.call()
	else:
		await tree.process_frame
	while (
		_pending.has(request_id)
		and _is_current_game_run(run_token)
		and not is_game_capture_ready()
		and not _break_active
		and Time.get_ticks_msec() < deadline
	):
		if _eval_ready_frame_waiter.is_valid():
			await _eval_ready_frame_waiter.call()
		else:
			await tree.process_frame
	## end_game_run() owns the reply once it has cleared this tracked wait.
	if not _pending.has(request_id):
		return
	if not _is_current_game_run(run_token):
		_fail_eval_not_ready(request_id,
			_run_gone_sub_code(run_token) if had_run else ErrorCodes.GAME_NOT_READY_SUB_NO_RUN,
			"The game run changed before game_eval could start — the game stopped or restarted. Retry against the current run.")
		return
	if not is_game_capture_ready():
		## #518: EVAL_GAME_NOT_READY (not INTERNAL_ERROR) — the play session is up
		## but the game-side capture didn't register within the short wait. Fast
		## and caller-actionable; classifying it apart from the opaque 10s hang
		## keeps the INTERNAL_ERROR telemetry bucket meaning "the eval truly hung".
		_clear_pending(request_id)
		_send_error_response(connection, request_id,
			_explain_not_live(get_game_status(-1, EVAL_READY_WAIT_SEC), ErrorCodes.EVAL_GAME_NOT_READY))
		return
	_clear_pending(request_id)
	_probe_then_eval(tree, code, request_id, connection, timeout_sec, run_token, echo_prints)


## #859: registration is run-scoped but not a liveness guarantee. Ping the
## helper's debugger capture and let it report whether its _process beacon is
## still advancing before arming the much longer eval backstop.
func _probe_then_eval(
	tree: SceneTree,
	code: String,
	request_id: String,
	connection: McpConnection,
	timeout_sec: float,
	run_token: int,
	echo_prints: bool = false, # godot-ai-cli fork patch
) -> void:
	## #645 同帧回复竞态：本函数会被 game_eval handler 同步调用（capture
	## ready 时），此处的即时回复发生在调度器注册 deferred 请求之前，会被
	## 当作过期请求丢弃（客户端只能干等 15s TRANSPORT_TIMEOUT）——所有
	## 提前返回的错误统一走 _send_error_next_frame 延迟一帧回复。
	##
	## godot-ai-cli fork patch: break 冻结的是游戏主循环，liveness 探针只会
	## 白白超时——入口直接归因 break 并给出 CLI 恢复路径，不再只提聚焦窗口。
	## 查 _is_game_breaked() 而非仅 _break_active：headless 下 break 信号
	## 可能永不到达，需 session.is_breaked() 同步兜底。
	if _is_game_breaked():
		_send_error_next_frame(connection, request_id, _eval_break_not_ready_error())
		return
	if not _is_current_game_run(run_token) or not is_game_capture_ready():
		# godot-ai-cli fork patch: 延迟一帧回复避开同帧竞态，同时携带上游 sub_code
		_send_game_not_ready_next_frame(connection, request_id, _run_gone_sub_code(run_token),
			"The game run changed before game_eval could be checked — the game stopped or restarted. Retry against the current run.")
		return
	var session: EditorDebuggerSession = _game_session()
	if session == null:
		# godot-ai-cli fork patch: 延迟一帧回复避开同帧竞态，同时携带上游 sub_code
		_send_game_not_ready_next_frame(connection, request_id, ErrorCodes.GAME_NOT_READY_SUB_SESSION_GONE,
			"Game-side capture registered but its debugger session is no longer active — the game likely just stopped or is restarting. Confirm it is running and retry.")
		return

	var timer := tree.create_timer(EVAL_LIVENESS_WAIT_SEC)
	var timeout_callable := func() -> void: _on_eval_liveness_timeout(request_id)
	timer.timeout.connect(timeout_callable)
	_pending[request_id] = {
		"session_id": _game_session_id,
		"kind": "eval_liveness",
		"connection": connection,
		"timer": timer,
		"timeout_callable": timeout_callable,
		"code": code,
		"eval_timeout_sec": timeout_sec,
		"run_token": run_token,
		"echo_prints": echo_prints, # godot-ai-cli fork patch: keep the capture flag across the probe
	}
	session.send_message("mcp:eval_liveness", [request_id])
	if _log_buffer:
		_log_buffer.log("[debug] -> mcp:eval_liveness (%s)" % request_id)


func _on_eval_liveness_timeout(request_id: String) -> void:
	var pending_entry = _pending.get(request_id)
	if pending_entry == null or str(pending_entry.get("kind", "")) != "eval_liveness":
		return
	var connection: McpConnection = pending_entry.get("connection")
	_clear_pending(request_id)
	if connection == null or not is_instance_valid(connection):
		return
	## A probe left over from a replaced run says nothing about the current
	## one, so it must not read the current run's break state.
	if pending_entry.has("run_token") and int(pending_entry["run_token"]) != _game_run_token:
		_send_game_not_ready(connection, request_id, ErrorCodes.GAME_NOT_READY_SUB_RUN_CHANGED,
			"The game run changed while game_eval liveness was being checked — the game stopped or restarted. Retry against the current run.")
		return
	## godot-ai-cli fork patch: break 冻结主循环时探针必然超时——归因 break（保留 fork 的 CLI 恢复指引与
	## headless session.is_breaked() 同步兜底），并在 _eval_break_not_ready_error 内附带 sub_code。
	if _is_game_breaked():
		_send_error_response(connection, request_id, _eval_break_not_ready_error())
		return
	_send_game_not_ready(connection, request_id, ErrorCodes.GAME_NOT_READY_SUB_LIVENESS_TIMEOUT,
		("The game helper did not answer the liveness probe within %.0fms — the game may be backgrounded, frozen, stopped, or restarting. Focus the game window (or relaunch it) and retry."
			% (EVAL_LIVENESS_WAIT_SEC * 1000.0)))


func _on_eval_liveness_response(data: Array) -> void:
	if data.size() < 2:
		push_warning("MCP debugger: malformed eval liveness response")
		return
	var request_id := str(data[0])
	var pending_entry = _pending.get(request_id)
	if pending_entry == null or str(pending_entry.get("kind", "")) != "eval_liveness":
		return
	var connection: McpConnection = pending_entry.get("connection")
	var code := str(pending_entry.get("code", ""))
	var timeout_sec := float(pending_entry.get("eval_timeout_sec", 10.0))
	var run_token := int(pending_entry.get("run_token", -1))
	var echo_prints := bool(pending_entry.get("echo_prints", false)) # godot-ai-cli fork patch
	var loop_live := bool(data[1])
	_clear_pending(request_id)
	if connection == null or not is_instance_valid(connection):
		return
	if not _is_current_game_run(run_token) or not is_game_capture_ready():
		_send_game_not_ready(connection, request_id, _run_gone_sub_code(run_token),
			"The game run changed while game_eval liveness was being checked — the game stopped or restarted. Retry against the current run.")
		return
	if not loop_live:
		## godot-ai-cli fork patch: break 冻结主循环时 loop_live 恒为 false——归因 break 并给出恢复路径
		##（含 headless 下的 session.is_breaked() 同步兜底与 sub_code）；非 break 情况保留聚焦窗口提示。
		if _is_game_breaked():
			_send_error_response(connection, request_id, _eval_break_not_ready_error())
			return
		_send_game_not_ready(connection, request_id, ErrorCodes.GAME_NOT_READY_SUB_LOOP_STALLED,
			"The game helper is registered but its main loop is not advancing — the game window may be backgrounded or the game may be frozen. Focus the game window (or relaunch it) and retry.")
		return
	var current_tree := Engine.get_main_loop() as SceneTree
	if current_tree == null:
		_send_error(connection, request_id, ErrorCodes.INTERNAL_ERROR,
			"Editor main loop is not a SceneTree — cannot schedule eval")
		return
	_send_eval(current_tree, code, request_id, connection, timeout_sec, echo_prints)


func _send_eval(
	tree: SceneTree,
	code: String,
	request_id: String,
	connection: McpConnection,
	timeout_sec: float,
	echo_prints: bool = false, # godot-ai-cli fork patch
) -> void:
	## Pre-compile the exact wrapper source here in the editor process. In a
	## debug build a parse error inside the game parks it in the engine's
	## debugger interrupt loop (RemoteDebugger::debug) — main loop frozen,
	## output muted — until someone presses Continue in the Debugger panel.
	## reload() of parse-erroring source in the editor process has no such
	## side effect; it just returns a non-OK error code. The wrapper function
	## name is a fixed placeholder: parse results don't depend on the name,
	## and the game recompiles the per-eval tokenized wrapper anyway.
	var probe: Dictionary = EvalCompileProbe.compile(code, "_mcp_run_editor_probe")
	if not probe["ok"]:
		# godot-ai-cli fork patch: 预编译失败接入 fork 富数据契约（code_echo / Array[Dictionary] parse_errors /
		# game_status / hint）。此处游戏尚未收到 mcp:eval、从未进入断点，无需 continue 或重扫等待。
		# _send_eval 只会从 liveness 回包回调或 settle 帧等待之后异步进入，发送回包不会抢在 deferred 注册之前。
		var errors: PackedStringArray = probe["errors"]
		var reason := " ".join(errors)
		var parse_errors: Array[Dictionary] = []
		var truncated := false
		for raw_err in errors:
			if parse_errors.size() >= EVAL_PARSE_ERROR_MAX:
				truncated = true
				break
			var raw_text := str(raw_err)
			parse_errors.append({
				"text": raw_text,
				"path": "",
				"line": _probe_error_line_number(raw_text),
			})
		var pre_data := {
			"code_echo": code,
			"parse_errors": parse_errors,
			"game_status": get_game_status(-1, EVAL_READY_WAIT_SEC),
		}
		if truncated:
			pre_data["truncated"] = true
		var pre_hint := _eval_quote_hint(code, parse_errors.is_empty())
		if not pre_hint.is_empty():
			pre_data["hint"] = pre_hint
		# 把解析器原文摘要附在 message 末尾，既保留 fork 的 code_echo/PS 引号说明，又直接可见 "line N" 错误。
		var detail := reason if not reason.is_empty() else ("line 0: Parse Error: " + _eval_compile_message(code, pre_data))
		_send_compile_error(connection, request_id, code, pre_data, "Parser: " + detail)
		if _log_buffer:
			_log_buffer.log("[debug] !! eval pre-compile error (%s)" % request_id)
		return

	var session: EditorDebuggerSession = _game_session()
	if session == null:
		## #518: capture reported ready but the debugger session is no longer live
		## (the game just stopped / is restarting) — a not-ready race, so the same
		## caller-actionable EVAL_GAME_NOT_READY rather than the opaque hang bucket.
		_send_game_not_ready(connection, request_id, ErrorCodes.GAME_NOT_READY_SUB_SESSION_GONE,
			"Game-side capture registered but its debugger session is no longer active — the game likely just stopped or is restarting. Confirm it's running and retry.")
		return

	var timer: SceneTreeTimer = tree.create_timer(timeout_sec)
	var timeout_callable := func() -> void: _on_eval_timeout(request_id, timeout_sec)
	timer.timeout.connect(timeout_callable)

	## #490: arm the compile-grace timer. _on_eval_grace concludes a parse error
	## only when the game acked the eval (it received the message and started
	## reload()) but never sent mcp:eval_compiled — see there for why a missing
	## ack must NOT be read as a compile error.
	var grace: SceneTreeTimer = tree.create_timer(EVAL_COMPILE_GRACE_SEC)
	var grace_callable := func() -> void: _on_eval_grace(request_id)
	grace.timeout.connect(grace_callable)

	_pending[request_id] = {
		"session_id": _game_session_id,
		"kind": "eval",
		"connection": connection,
		"run_token": _game_run_token,
		"timer": timer,
		"timeout_callable": timeout_callable,
		"grace_timer": grace,
		"grace_callable": grace_callable,
		"acked": false,
		"compiled": false,
		## godot-ai-cli fork patch：编译失败归因所需的上下文。code_echo 让
		## "引号被 shell 吞掉"这类参数传输问题一眼可见；两个游标把 Parse
		## Error 行限定在"本次 eval 发出之后新出现"的范围内，避免串上一次
		## eval 的错误文本。
		"code": code,
		"editor_cursor": _editor_log_cursor(),
		"debugger_cursor": _debugger_promoted_cursor(),
	}

	## godot-ai-cli fork patch: echo_prints rides as a third element; older
	## game helpers read only the first two and ignore it.
	session.send_message("mcp:eval", [request_id, code, echo_prints])
	if _log_buffer:
		_log_buffer.log("[debug] -> mcp:eval (%s)" % request_id)


## #518: the 10s editor-side backstop fired — the game never replied at all.
## Attribute the failure instead of emitting a one-size-fits-all INTERNAL_ERROR:
##
## - game not live anymore (parked in a debugger break, stopped, crashed):
##   the eval couldn't run/finish for a *game-state* reason. Reply with the
##   same caller-actionable EVAL_GAME_NOT_READY + `_explain_not_live` payload
##   the pre-hello break path already uses — a break freezes the game's idle
##   loop, so any awaiting eval parks here even though sync evals still work.
## - game live but never acked the eval: its main thread never serviced the
##   debugger message (long frame/load, CPU-bound prior eval, or a
##   backgrounded window whose idle loop is frozen).
## - game live, acked, compiled: the eval genuinely started and never
##   finished, and the game couldn't even self-report via its own 8s guard
##   (which needs a ticking idle loop) — hung await, CPU-bound loop, or a
##   reply the debugger channel dropped.
##
## The live branches reply EVAL_HUNG: the eval code never finished. That code
## plus the game-side 8s guard (also EVAL_HUNG, via mcp:eval_error's code
## element) empties the former INTERNAL_ERROR bucket on this path.
func _on_eval_timeout(request_id: String, timeout_sec: float) -> void:
	var pending_entry = _pending.get(request_id)
	if pending_entry == null:
		return
	var run_token := int(pending_entry.get("run_token", _game_run_token))
	_clear_pending(request_id)
	var conn: McpConnection = pending_entry.connection
	if conn == null or not is_instance_valid(conn):
		return
	if run_token != _game_run_token:
		_send_game_not_ready(conn, request_id, _run_gone_sub_code(run_token),
			"The game run changed before game_eval completed — the original game stopped or restarted. Retry against the current run.")
		if _log_buffer:
			_log_buffer.log("[debug] !! eval timeout from prior run (%s, run=%d, current=%d)"
				% [request_id, run_token, _game_run_token])
		return
	var status := get_game_status(-1, EVAL_READY_WAIT_SEC)
	if str(status.get("status", "")) != "live":
		_send_error_response(conn, request_id,
			_explain_not_live(status, ErrorCodes.EVAL_GAME_NOT_READY))
		if _log_buffer:
			_log_buffer.log("[debug] !! eval timeout, game not live (%s, status=%s)"
				% [request_id, str(status.get("status", ""))])
		return
	var message: String
	if not bool(pending_entry.get("acked", false)):
		message = ("Game eval was sent but the game never picked it up within %.0fs — "
			+ "its main thread is busy or frozen (a long frame/load, a CPU-bound "
			+ "prior eval, or a backgrounded game window whose loop is throttled). "
			+ "Check logs_read(source='game') and retry.") % timeout_sec
	else:
		message = ("Game eval compiled and started running but never returned within "
			+ "%.0fs — the code is likely stuck in an infinite loop or awaiting a "
			+ "signal/timer that never fires (a backgrounded game window also freezes "
			+ "awaits). Check logs_read(source='game').") % timeout_sec
	_send_error(conn, request_id, ErrorCodes.EVAL_HUNG, message)
	if _log_buffer:
		_log_buffer.log("[debug] !! eval timeout (%s)" % request_id)


func _on_eval_response(data: Array) -> void:
	if data.size() < 2:
		push_warning("MCP debugger: malformed eval response (expected 2 fields, got %d)" % data.size())
		return
	var request_id: String = data[0]
	var pending_entry = _pending.get(request_id)
	if pending_entry == null:
		return
	_clear_pending(request_id)

	var connection: McpConnection = pending_entry.connection
	if connection == null or not is_instance_valid(connection):
		return

	var result_json: String = data[1] if data.size() > 1 else "null"
	var json := JSON.new()
	var parse_err := json.parse(result_json)
	var data_payload := {
		"result": json.data if parse_err == OK else result_json,
		"source": "game",
	}
	## godot-ai-cli fork patch: the game side attaches the eval's captured
	## print lines as a third payload element (only for echo_prints requests;
	## 空数组也发，保证 prints 键常驻）。
	var prints = _parse_eval_prints(data, 2)
	if prints != null:
		data_payload["prints"] = prints
	connection.send_deferred_response(request_id, {"data": data_payload})
	if _log_buffer:
		_log_buffer.log("[debug] <- mcp:eval_response (%s)" % request_id)


## godot-ai-cli fork patch: eval 专属 break 错误。归因沿用 #645 的 break
## 状态跟踪，但恢复路径给 CLI 命令（project continue / stop+run），不再只
## 提示聚焦窗口——break 冻结的是游戏主循环，聚焦解决不了。
func _eval_break_not_ready_error() -> Dictionary:
	var reason_suffix := (": %s" % _break_reason) if not _break_reason.is_empty() else ""
	var err := ErrorCodes.make(ErrorCodes.EVAL_GAME_NOT_READY,
		("The game is paused at a debugger break%s — run `godot-ai-cli project continue` to resume it, "
			+ "or `project stop` + `project run` to restart.") % reason_suffix)
	# godot-ai-cli fork patch: 合并上游 sub_code 契约（GAME_NOT_READY_SUB_BREAK），同时保留 fork CLI 恢复指引文案。
	err["error"]["data"] = {"sub_code": ErrorCodes.GAME_NOT_READY_SUB_BREAK}
	return err


## godot-ai-cli fork patch: 解析 eval 响应/错误消息里携带的 prints 元素
## （JSON 字符串数组，游戏侧在 echo_prints 时发出，空数组也发）。
## 索引越界或解析失败返回 null，表示该消息未携带 prints（旧契约）。
func _parse_eval_prints(data: Array, index: int) -> Variant:
	if data.size() <= index:
		return null
	var prints_json := JSON.new()
	if prints_json.parse(str(data[index])) != OK or not (prints_json.data is Array):
		return null
	return prints_json.data


## godot-ai-cli fork patch：一次编译错误最多回传的 Parse Error 条数（超出置
## truncated=true）——一次解析风暴不该把响应撑爆。
const EVAL_PARSE_ERROR_MAX := 5


## godot-ai-cli fork patch：本次 eval 起点的 Debugger 提升序列游标（无 tracker
## 时返回 0，等价于"不过滤"）。
func _debugger_promoted_cursor() -> int:
	if _surfaced_error_tracker == null:
		return 0
	return _surfaced_error_tracker.debugger_promoted_total(false)


## godot-ai-cli fork patch：编译失败的错误文案。原文保留（既有调用方/文案匹配
## 不破），另把"引号可能是被 PowerShell 5.1 吞掉的"直接写进 message。
## parse_errors 是否为空取自即将回传的 data，保证 message 与 data 一致。
func _eval_compile_message(code: String, data: Dictionary) -> String:
	var base := ("Game eval failed to compile — likely a GDScript syntax/parse error. "
		+ "The engine's Parse Error text (when the editor's Debugger Errors tab captured it) "
		+ "rides back in error.data.parse_errors; error.data.code_echo is the code the plugin "
		+ "actually compiled.")
	var empty_parse_errors: Array = data.get("parse_errors", [])
	var hint := _eval_quote_hint(code, empty_parse_errors.is_empty())
	if not hint.is_empty():
		base += " " + hint
	return base


## godot-ai-cli fork patch：编译失败的错误 data —— code_echo（实际编译的代码）、
## parse_errors（引擎 Parse Error 原文）、game_status（**采样当时**的游戏状态：
## 即时路径是断点现场 break，重扫路径在补发 continue 之后故恒为 live——失败当时
## 的现场由重扫路径并入的 game_status_before_continue 携带）、hint（自查提示）
## 与 truncated。只回传本次 eval 之后新提升的错误行。
func _eval_compile_error_data(code: String, editor_cursor: int, debugger_cursor: int) -> Dictionary:
	var parse_errors: Array[Dictionary] = []
	var truncated := false
	if _surfaced_error_tracker != null:
		var captured: Dictionary = _surfaced_error_tracker.editor_entries_since(
			editor_cursor, debugger_cursor, true)
		truncated = bool(captured.get("truncated", false))
		for raw_entry in captured.get("entries", []):
			if not raw_entry is Dictionary:
				continue
			var entry: Dictionary = raw_entry
			if str(entry.get("level", "")) != "error":
				continue
			var text := str(entry.get("text", ""))
			if not text.to_lower().contains("parse error"):
				continue
			parse_errors.append({
				"text": text,
				"path": str(entry.get("path", "")),
				"line": int(entry.get("line", 0)),
			})
			if parse_errors.size() >= EVAL_PARSE_ERROR_MAX:
				truncated = true
				break
	var data := {
		"code_echo": code,
		"parse_errors": parse_errors,
		"game_status": get_game_status(-1, EVAL_READY_WAIT_SEC),
	}
	if truncated:
		data["truncated"] = true
	var hint := _eval_quote_hint(code, parse_errors.is_empty())
	if not hint.is_empty():
		data["hint"] = hint
	return data


## godot-ai-cli fork patch：自查提示。代码含双引号 + 编译失败 → 直接给出两条
## 出路；Parse Error 一条都没抓到 → 说明该来源（Debugger 面板，headless 编辑器
## 不填充）并给 logs read 兜底命令。
func _eval_quote_hint(code: String, parse_errors_empty: bool) -> String:
	var parts: Array[String] = []
	if code.contains("\""):
		parts.append("the code contains double quotes: if it was passed through Windows PowerShell 5.1 they were stripped from the argument — escape them as \\\" or pass the code with --code-file/--code-stdin")
	if parse_errors_empty:
		parts.append("no Parse Error line was captured for this failure (the editor's Debugger Errors tab is the source at reply time) — `godot-ai-cli logs read --source editor --tail 25` has the raw text")
	return "; ".join(parts)


## godot-ai-cli fork patch：编译错误带 Parse Error 原文的重扫窗口。
## 实测（RS-022，插件 3.2.13）：引擎的 Parse Error 行要在补发 continue、断点
## 恢复之后才被提升到编辑器侧（编辑器日志里可见于回复后约 0.7s），所以第一次
## 抓不到时先补发 continue，等这么久再抓一次。失败路径本就已经等了 3s 宽限，
## 多 1s 换回真实引擎原文是划算的；成功路径一分钱不花。
const EVAL_PARSE_ERROR_RESCAN_SEC := 1.0
## 测试/诊断探针：重扫前的等待（生产用 SceneTreeTimer；测试注入同步 waiter，
## 与 _eval_ready_frame_waiter 同一手法）。
var _compile_error_rescan_waiter: Callable = Callable()


## #518: codes the game side may attach as mcp:eval_error's optional third
## payload element. Allowlisted so a game process can't mint arbitrary
## top-level error codes over the debugger channel; anything else (including
## the legacy two-element payload from an older game helper mid-update)
## falls back to INTERNAL_ERROR exactly as before.
const _GAME_EVAL_ERROR_CODES: Array[String] = [
	ErrorCodes.EVAL_HUNG,
	ErrorCodes.EVAL_RESULT_TOO_LARGE,
	## godot-ai-cli fork patch（F2）：宽限窗口内被外部 continue 打断时，游戏侧
	## reload() 恢复执行后会带这个 code 回 mcp:eval_error——加进白名单，回复
	## 才保住 EVAL_COMPILE_ERROR 语义而不是退化成裸 INTERNAL_ERROR。
	ErrorCodes.EVAL_COMPILE_ERROR,
]


func _on_eval_error(data: Array) -> void:
	if data.size() < 2:
		return
	var request_id: String = data[0]
	var message: String = data[1]
	var pending_entry = _pending.get(request_id)
	if pending_entry == null:
		return
	_clear_pending(request_id)
	var connection: McpConnection = pending_entry.connection
	if connection == null or not is_instance_valid(connection):
		return
	var code := ErrorCodes.INTERNAL_ERROR
	if data.size() > 2 and str(data[2]) in _GAME_EVAL_ERROR_CODES:
		code = str(data[2])
	## godot-ai-cli fork patch: 游戏侧守护错误（EVAL_HUNG 等）的第 4 元素可
	## 携带 eval 已捕获的 prints，随错误一并透传给调用方。
	var err := ErrorCodes.make(code, message)
	var prints = _parse_eval_prints(data, 3)
	if prints != null:
		err["error"]["prints"] = prints
		## godot-ai-cli fork patch：CLI 侧的 bridge 只把 error.data 映射进
		## CommandError（error 层的自定义键会被丢弃），因此同一份 prints 在
		## data 里再带一份，CLI 才真的收得到。
		err["error"]["data"] = {"prints": prints}
	_send_error_response(connection, request_id, err)
	if _log_buffer:
		_log_buffer.log("[debug] <- mcp:eval_error (%s): %s" % [request_id, message])
	## godot-ai-cli fork patch: 守护错误（EVAL_HUNG 等）也可能把游戏停在
	## break——同样布防待恢复标记，break 到达时补发 continue。
	_auto_continue_after_eval_error(request_id)


## #490: the game sends this at the top of _handle_eval, BEFORE reload() (so it
## survives a parse-error abort). It positively signals "the game received this
## eval and started compiling it" — letting _on_eval_grace tell a real parse
## error (acked, never compiled) apart from a message the game hasn't serviced
## yet (never acked — main thread blocked by a long frame/load or a CPU-bound
## prior eval).
func _on_eval_ack(data: Array) -> void:
	if data.is_empty():
		return
	var request_id: String = data[0]
	var pending_entry = _pending.get(request_id)
	if pending_entry == null:
		return
	pending_entry["acked"] = true
	if _log_buffer:
		_log_buffer.log("[debug] <- mcp:eval_ack (%s)" % request_id)


## #490: compile-grace timer fired. Conclude a parse error ONLY when the game
## acked the eval (started reload()) but never sent mcp:eval_compiled. If it
## never acked, the game simply hasn't serviced the message yet — NOT a parse
## error — so leave _pending intact and let the normal eval timeout handle it
## rather than false-failing a valid eval and dropping its eventual real reply.
func _on_eval_grace(request_id: String) -> void:
	var pending_entry = _pending.get(request_id)
	if pending_entry == null or pending_entry.get("compiled", false):
		return
	if not pending_entry.get("acked", false):
		if _log_buffer:
			_log_buffer.log("[debug] eval grace: no ack yet, deferring to timeout (%s)" % request_id)
		return
	## godot-ai-cli fork patch：归因上下文必须在 _clear_pending 之前取出——
	## clear 会把整个 pending 条目 erase 掉（code / 两个游标都在里面）。
	var code := str(pending_entry.get("code", ""))
	var editor_cursor := int(pending_entry.get("editor_cursor", 0))
	var debugger_cursor := int(pending_entry.get("debugger_cursor", 0))
	var session_id := int(pending_entry.get("session_id", -1))
	var has_fork_context: bool = pending_entry.has("code")
	_clear_pending(request_id)
	var conn: McpConnection = pending_entry.get("connection")
	## The reply has nowhere to go, but the break this eval caused still needs
	## undoing: the resume goes through the debugger session, not the connection.
	if conn == null or not is_instance_valid(conn):
		_resume_game_after_eval_error(session_id)
		return
	## godot-ai-cli fork patch：不再只说"去看编辑器面板"——Parse Error 原文、
	## 实际编译的代码、可执行 hint 与游戏状态一并回传。
	var data := _eval_compile_error_data(code, editor_cursor, debugger_cursor)
	if data["parse_errors"].is_empty() and has_fork_context:
		## Parse Error 行是"报错 → 断点恢复"之后才提升到编辑器侧的（实测回复
		## 后约 0.7s），所以先恢复断点、重扫一次再回复——否则这次的 data
		## 永远拿不到引擎原文。首采的 game_status（失败当时的断点现场）随
		## pre_data 一并交给重扫路径保留（需求 eval-break-snapshot）。
		_recover_game_after_eval_error(request_id, session_id)
		_send_compile_error_after_rescan(conn, request_id, code, editor_cursor, debugger_cursor, data)
		return
	_send_compile_error(conn, request_id, code, data)
	if _log_buffer:
		_log_buffer.log("[debug] !! eval compile error (%s)" % request_id)
	## 残余路径（编辑器预编译通过但游戏 reload 仍报错）：立即恢复断点并布防 fork 兜底。
	_recover_game_after_eval_error(request_id, session_id)


## godot-ai-cli fork patch: 从 EvalCompileProbe 的 "<path>: line N: msg" / "line N: msg" 字符串解析行号，解析不出给 0。
static func _probe_error_line_number(text: String) -> int:
	var idx := text.find("line ")
	while idx != -1:
		if idx == 0 or text.substr(idx - 2, 2) == ": ":
			var j := idx + 5
			while j < text.length() and text.substr(j, 1) >= "0" and text.substr(j, 1) <= "9":
				j += 1
			if j > idx + 5 and j < text.length() and text.substr(j, 1) == ":":
				return int(text.substr(idx + 5, j - (idx + 5)))
		idx = text.find("line ", idx + 5)
	return 0


## godot-ai-cli fork patch：单点发送编译错误回复（延迟路径与即时路径共用）。extra_message 非空时附加解析器原文摘要。
func _send_compile_error(conn: McpConnection, request_id: String, code: String, data: Dictionary, extra_message: String = "") -> void:
	var msg := _eval_compile_message(code, data)
	if not extra_message.is_empty():
		msg += " " + extra_message
	var err := ErrorCodes.make(ErrorCodes.EVAL_COMPILE_ERROR, msg)
	err["error"]["data"] = data
	_send_error_response(conn, request_id, err)


## godot-ai-cli fork patch：等 EVAL_PARSE_ERROR_RESCAN_SEC 后重扫一次再回复。
## 这一次回复已经是最终答案，不再循环等待（拿不到就靠 hint 指 logs read）。
## pre_data（首采，默认空字典向后兼容）非空时把它的 game_status 以
## game_status_before_continue 键并入——重扫采样在补发 continue 之后，
## game_status 恒为 live，失败当时的断点现场只有首采那份才有
## （需求 eval-break-snapshot；旧调用方忽略新键即无感）。
func _send_compile_error_after_rescan(
	conn: McpConnection, request_id: String, code: String, editor_cursor: int, debugger_cursor: int,
	pre_data: Dictionary = {}
) -> void:
	var tree := Engine.get_main_loop() as SceneTree
	if _compile_error_rescan_waiter.is_valid():
		await _compile_error_rescan_waiter.call()
	elif tree != null:
		await tree.create_timer(EVAL_PARSE_ERROR_RESCAN_SEC).timeout
	var data := _eval_compile_error_data(code, editor_cursor, debugger_cursor)
	if not pre_data.is_empty() and pre_data.has("game_status"):
		data["game_status_before_continue"] = pre_data["game_status"]
	_send_compile_error(conn, request_id, code, data)
	if _log_buffer:
		_log_buffer.log("[debug] !! eval compile error after rescan (%s, parse_errors=%d)"
			% [request_id, data["parse_errors"].size()])


## #490: the game sends this the instant reload() of the eval source
## succeeds. Flips the pending entry's `compiled` flag so the compile-grace
## timer won't fire a false EVAL_COMPILE_ERROR.
func _on_eval_compiled(data: Array) -> void:
	if data.is_empty():
		return
	var request_id: String = data[0]
	var pending_entry = _pending.get(request_id)
	if pending_entry == null:
		return
	pending_entry["compiled"] = true
	if _log_buffer:
		_log_buffer.log("[debug] <- mcp:eval_compiled (%s)" % request_id)
	## #490: compiled OK — start polling for a runtime error that may have
	## aborted execute(). A backgrounded game can't self-report it, so the
	## editor probes via mcp:eval_check until the eval resolves.
	_arm_eval_probe(request_id)


## #490: the game reported a runtime error that aborted the eval — either
## from its _process fast path (focused game) or in answer to an editor
## eval_check probe (backgrounded game). Reply fast with the real error text
## instead of waiting for the hang timeout.
func _on_eval_runtime_error(data: Array) -> void:
	if data.size() < 2:
		return
	var request_id: String = data[0]
	var message: String = data[1]
	var pending_entry = _pending.get(request_id)
	if pending_entry == null:
		return
	_clear_pending(request_id)
	var connection: McpConnection = pending_entry.get("connection")
	## The reply has nowhere to go, but the break this eval caused still needs
	## undoing: the resume goes through the debugger session, not the connection.
	if connection == null or not is_instance_valid(connection):
		_resume_game_after_eval_error(int(pending_entry.get("session_id", -1)))
		return
	var msg := "Game eval raised a runtime error: %s" % message if not message.is_empty() else "Game eval raised a runtime error (no message captured). Check logs_read(source='game')."
	## godot-ai-cli fork patch: 游戏侧第 3 元素可携带 eval 崩溃前捕获的
	## prints（echo_prints 时），随错误一并透传。
	var err := ErrorCodes.make(ErrorCodes.EVAL_RUNTIME_ERROR, msg)
	var prints = _parse_eval_prints(data, 2)
	if prints != null:
		err["error"]["prints"] = prints
		## godot-ai-cli fork patch：同上——bridge 只保留 error.data，CLI 要靠
		## data.prints 才看得到崩溃前的输出。
		err["error"]["data"] = {"prints": prints}
	_send_error_response(connection, request_id, err)
	if _log_buffer:
		_log_buffer.log("[debug] <- mcp:eval_runtime_error (%s): %s" % [request_id, message])
	_recover_game_after_eval_error(request_id, int(pending_entry.get("session_id", -1)))


## godot-ai-cli fork patch: 合并上游按请求原会话恢复（#1355 / resume_breaked_session 消息对）与
## fork 的 headless 同步兜底 + 事件驱动标记。若上游恢复已向正处于 break 的目标会话发出 continue 对，
## 则不再重复发 continue；否则走 fork 的即时同步兜底/延迟标记（由 note_debug_break 消费）。
var _eval_resume_sent_now: bool = false


func _recover_game_after_eval_error(request_id: String, session_id: int) -> void:
	_eval_resume_sent_now = false
	_resume_game_after_eval_error(session_id)
	if not _eval_resume_sent_now:
		_auto_continue_after_eval_error(request_id)


## Resume the game after an error this eval caused was reported. In a debug
## build, a runtime error inside eval code breaks into the engine's debugger
## interrupt loop (RemoteDebugger::debug): the game's main loop freezes and
## the editor mutes its output until Continue is pressed in the Debugger
## panel. The eval tool caused that break, so it also undoes it.
## Sent ONLY after an error attributed to this specific eval: the game's own
## script errors and breakpoints the user set are left parked. One caveat: a
## user breakpoint that sits on the eval's own path is passed by this resume.
func _resume_game_after_eval_error(session_id: int) -> void:
	## The current binding may have moved to a different game during the eval.
	var sent_now := resume_breaked_session(_eval_session(session_id))
	_eval_resume_sent_now = sent_now
	if sent_now and _log_buffer:
		_log_buffer.log("[debug] eval error resume: sent continue + servers:foreground")


func _eval_session(session_id: int):
	return get_session(session_id) if session_id >= 0 and session_id < get_sessions().size() else null


## Send the editor Continue button's exact message pair to a session parked in
## a break: "continue", then "servers:foreground" (the game replies debug_exit
## and the editor clears its own break UI). Returns whether anything was sent.
## Takes any object answering is_active() / is_breaked() / send_message() so
## tests can pass a recorder: EditorDebuggerSession is an abstract native
## class that GDScript can neither subclass nor instantiate.
static func resume_breaked_session(session) -> bool:
	if session == null or not session.is_active() or not session.is_breaked():
		return false
	session.send_message("continue", [])
	session.send_message("servers:foreground", [])
	return true


## godot-ai-cli fork patch: an eval-attributed error parks the game at a
## debugger break, which freezes the helper loop and silently kills every
## later eval (the shoot-2d report: parse error → status="break" → all
## subsequent evals return {"result":null}). The break was caused by OUR eval,
## not by user debugging — resume the game right after replying the error.
##
## 两层并存的自动恢复：
## - 同步兜底（beta.10 原路径）：直接查 session.is_breaked()，不依赖 break
##   信号——headless 编辑器没有 ScriptEditorDebugger UI，break 信号可能
##   永不到达，纯事件驱动会让恢复与 break 归因全部落空（live 回归）。
## - 事件驱动：未 break 时记下待恢复标记，由 note_debug_break 在 break
##   真正到达时补发；2s 超时兜底再查一次 session 后清除，
##   避免误恢复之后无关的用户 break。
func _auto_continue_after_eval_error(request_id: String) -> void:
	## 已 break（信号已记录或 session 直接可查）立即补发，不等信号。
	## can_debug 未知时宽容处理：is_breaked() 为 true 即可发——eval 引发的
	## 运行时 break 本来就可 continue。
	if _is_game_breaked():
		_send_break_continue("session breaked (%s)" % request_id)
		return
	var tree := Engine.get_main_loop() as SceneTree
	if tree == null:
		return
	_cancel_eval_break_recovery(request_id)
	var timer := tree.create_timer(EVAL_BREAK_RECOVER_TIMEOUT_SEC)
	var timeout_callable := func() -> void: _on_eval_break_recovery_timeout(request_id)
	timer.timeout.connect(timeout_callable)
	_eval_break_recovery[request_id] = {"timer": timer, "callable": timeout_callable}


func _cancel_eval_break_recovery(request_id: String) -> void:
	var entry: Dictionary = _eval_break_recovery.get(request_id, {})
	_eval_break_recovery.erase(request_id)
	var timer: SceneTreeTimer = entry.get("timer")
	var cb: Callable = entry.get("callable", Callable())
	if timer != null and timer.timeout.is_connected(cb):
		timer.timeout.disconnect(cb)


func _on_eval_break_recovery_timeout(request_id: String) -> void:
	_eval_break_recovery.erase(request_id)
	## 兜底补发：break 信号始终未到时（headless），到期前最后查一次
	## session 状态，确实 break 则补发 continue 再清标记。
	if _is_game_breaked():
		_send_break_continue("recovery timeout (%s)" % request_id)
	elif _log_buffer:
		_log_buffer.log("[debug] eval break recovery marker expired (%s)" % request_id)


func _send_break_continue(context: String) -> void:
	# godot-ai-cli fork patch: 优先使用绑定会话（_break_probe_session 内部处理未绑定回退），保持 fork 记录与文案。
	var session := _break_probe_session()
	_last_break_continue = {"context": context, "sent": session != null}
	if session == null:
		return
	if session.is_active() and session.is_breaked():
		resume_breaked_session(session)
	else:
		session.send_message("continue", [])
	if _log_buffer:
		_log_buffer.log("[debug] auto-continue after eval error (%s)" % context)


## 测试缝：替代"任一活跃 session 报告 breaked"的查询。生产留空走真实
## 查询（单测环境没有游戏 session，无法直接制造 is_breaked()=true）。
var _session_breaked_probe: Callable = Callable()


## godot-ai-cli fork patch: 游戏是否停在 debugger break。_break_active 依赖
## break 信号（headless 编辑器没有 ScriptEditorDebugger UI，信号可能永不
## 到达），因此同时直接查活跃 session 的 is_breaked() 作同步兜底——任一
## 命中即视为 break。
func _is_game_breaked() -> bool:
	if _break_active:
		return true
	return _session_reports_breaked()


func _session_reports_breaked() -> bool:
	if _session_breaked_probe.is_valid():
		return bool(_session_breaked_probe.call())
	var session := _break_probe_session()
	return session != null and session.is_breaked()


## godot-ai-cli fork patch: resume a game paused at a debugger break
## (CLI `project continue`). The game-side remote debugger resumes on a plain
## "continue" message (remote_debugger.cpp).
func continue_game() -> Dictionary:
	var session := _break_probe_session()
	if session == null:
		return ErrorCodes.make_not_ready(
			ErrorCodes.SUB_EDITOR_GAME_NOT_RUNNING,
			"Game is not running — start the project first", false,
			"Start the game with project_run, then retry.")
	var was_breaked := session.is_breaked()
	if was_breaked:
		session.send_message("continue", [])
		if _log_buffer:
			_log_buffer.log("[debug] project continue -> sent continue")
	return {"data": {
		"continued": was_breaked,
		"was_breaked": was_breaked,
	}}


## godot-ai-cli fork patch: bring the running game's window to the foreground
## (CLI `project focus`). The game side answers "mcp:focus" with
## DisplayServer.window_move_to_foreground(). A game parked at a debugger
## break may not service the message until resumed — say so in the response.
func focus_game() -> Dictionary:
	var session := _break_probe_session()
	if session == null:
		return ErrorCodes.make_not_ready(
			ErrorCodes.SUB_EDITOR_GAME_NOT_RUNNING,
			"Game is not running — start the project first", false,
			"Start the game with project_run, then retry.")
	session.send_message("mcp:focus", [])
	if _log_buffer:
		_log_buffer.log("[debug] project focus -> sent mcp:focus")
	var data := {"focused": true}
	if _is_game_breaked():
		data["note"] = ("The game is paused at a debugger break; the focus message may not be "
			+ "processed until it resumes (run `godot-ai-cli project continue` first).")
	return {"data": data}


## #490: arm one probe tick for an in-flight eval. Re-arms itself each tick
## until the request resolves — eval_response / eval_runtime_error /
## eval_compile_error / hang-timeout all call _clear_pending, which erases the
## entry and stops the chain. Uses the editor's own SceneTreeTimer because the
## editor loop keeps ticking even while a backgrounded game's loop is frozen.
func _arm_eval_probe(request_id: String) -> void:
	var pending_entry = _pending.get(request_id)
	if pending_entry == null:
		return
	var tree := Engine.get_main_loop() as SceneTree
	if tree == null:
		return
	var probe_timer: SceneTreeTimer = tree.create_timer(EVAL_PROBE_INTERVAL_SEC)
	var probe_callable := func() -> void: _on_eval_probe_tick(request_id)
	pending_entry["probe_timer"] = probe_timer
	pending_entry["probe_callable"] = probe_callable
	probe_timer.timeout.connect(probe_callable)


## #490: poke the game for a runtime-error verdict, then re-arm. The game's
## _handle_eval_check answers with mcp:eval_runtime_error if a script error
## aborted this eval, else stays silent and we poll again next interval.
func _on_eval_probe_tick(request_id: String) -> void:
	if not _pending.has(request_id):
		return  ## resolved — stop probing
	## Follow the request, not the current binding: a game parked at the eval's
	## break reports the error only in answer to this probe (#1355).
	var session = _eval_session(int(_pending[request_id].get("session_id", -1)))
	if session != null and session.is_active():
		session.send_message("mcp:eval_check", [request_id])
	_arm_eval_probe(request_id)


## --- native embedded Game View runtime control (#939) ---

static func game_debug_verification(
	action: String, state_before: Dictionary, state_after: Dictionary
) -> Dictionary:
	var before_ticks := int(state_before.get("process_ticks", -1))
	var after_ticks := int(state_after.get("process_ticks", -1))
	var ticks_advanced := after_ticks - before_ticks if before_ticks >= 0 and after_ticks >= 0 else -1
	match action:
		"suspend":
			return {"status": "verified" if bool(state_after.get("suspended", false)) else "pending", "ticks_advanced": ticks_advanced}
		"resume":
			return {"status": "verified" if not bool(state_after.get("suspended", true)) else "pending", "ticks_advanced": ticks_advanced}
		"next_frame":
			if before_ticks < 0 or after_ticks < 0:
				return {"status": "failed", "reason": "missing_process_ticks", "ticks_advanced": ticks_advanced}
			if ticks_advanced > 1:
				return {"status": "failed", "reason": "multiple_process_ticks", "ticks_advanced": ticks_advanced}
			if ticks_advanced == 1 and bool(state_after.get("suspended", false)):
				return {"status": "verified", "ticks_advanced": 1}
			return {"status": "pending", "ticks_advanced": ticks_advanced}
	return {"status": "failed", "reason": "unsupported_action", "ticks_advanced": ticks_advanced}


func _active_game_debug_mutation() -> Dictionary:
	for raw_request_id in _pending.keys():
		var pending_entry: Dictionary = _pending.get(raw_request_id, {})
		if str(pending_entry.get("kind", "")) != "game_debug_control":
			continue
		var active_action := str(pending_entry.get("action", ""))
		if active_action in ["suspend", "resume", "next_frame"]:
			return {"request_id": str(raw_request_id), "action": active_action}
	return {}


func request_game_debug_control(
	action: String,
	request_id: String,
	connection: McpConnection,
	timeout_sec: float = GAME_DEBUG_CONTROL_TIMEOUT_SEC,
) -> void:
	if request_id.is_empty():
		push_warning("MCP debugger: game debug control missing request_id")
		return
	## The dispatcher registers the deferred request only after the handler returns.
	## Start the entire guard/control flow deferred so even fast failures cannot race
	## that registration and get dropped as an expired response.
	_begin_game_debug_control.call_deferred(action, request_id, connection, timeout_sec)


func _begin_game_debug_control(
	action: String,
	request_id: String,
	connection: McpConnection,
	timeout_sec: float,
) -> void:
	if action not in ["suspend", "resume", "next_frame", "debug_status"]:
		_send_error(connection, request_id, ErrorCodes.VALUE_OUT_OF_RANGE,
			"Unsupported game debug action: %s" % action)
		return
	var tree := Engine.get_main_loop() as SceneTree
	if tree == null:
		_send_error(connection, request_id, ErrorCodes.INTERNAL_ERROR,
			"Editor main loop is not a SceneTree — cannot schedule game debug control")
		return
	if not is_game_capture_ready():
		_send_error_response(connection, request_id,
			_explain_not_live(get_game_status(-1, GAME_READY_WAIT_SEC), ErrorCodes.INTERNAL_ERROR))
		return
	if action != "debug_status":
		var active_mutation := _active_game_debug_mutation()
		if not active_mutation.is_empty():
			var busy := ErrorCodes.make(
				ErrorCodes.EDITOR_NOT_READY,
				"Another game runtime-control mutation is already in flight — retry after it completes."
			)
			busy["error"]["data"] = {
				"action": action,
				"active_action": str(active_mutation.get("action", "")),
				"retryable": true,
			}
			_send_error_response(connection, request_id, busy)
			return
	var session := _game_session()
	if session == null:
		_send_game_failure(connection, request_id, ErrorCodes.GAME_NOT_READY_SUB_SESSION_GONE,
			"No active debugger session — is the game actually running?")
		return
	var timer := tree.create_timer(timeout_sec)
	var timeout_callable := func() -> void:
		var pending_entry: Dictionary = _pending.get(request_id, {})
		if pending_entry.is_empty():
			return
		_pending.erase(request_id)
		var conn: McpConnection = pending_entry.get("connection")
		if conn != null and is_instance_valid(conn):
			var err := ErrorCodes.make(ErrorCodes.INTERNAL_ERROR,
				"Game debug action '%s' timed out after %.0fs" % [action, timeout_sec])
			err["error"]["data"] = {
				"sub_code": ErrorCodes.GAME_FAILURE_SUB_CONTROL_TIMEOUT,
				"action": action,
				"state_before": pending_entry.get("state_before", {}),
				"state_after": pending_entry.get("state_after", {}),
				"focus_handoff": pending_entry.get("focus_handoff", {}),
				"path": pending_entry.get("path", ""),
				"game_view_ui_synced": pending_entry.get("game_view_ui_synced", false),
			}
			_send_error_response(conn, request_id, err)
	timer.timeout.connect(timeout_callable)
	_pending[request_id] = {
		"session_id": _game_session_id,
		"kind": "game_debug_control",
		"phase": "before",
		"action": action,
		"connection": connection,
		"timer": timer,
		"timeout_callable": timeout_callable,
		"run_token": _game_run_token,
	}
	session.send_message("mcp:debug_status", [request_id])


func _on_debug_status_response(data: Array) -> void:
	if data.size() < 2 or not (data[1] is Dictionary):
		push_warning("MCP debugger: malformed debug_status response")
		return
	var request_id := str(data[0])
	var pending_entry: Dictionary = _pending.get(request_id, {})
	if str(pending_entry.get("kind", "")) != "game_debug_control":
		return
	var connection: McpConnection = pending_entry.get("connection")
	if not _is_current_game_run(int(pending_entry.get("run_token", -1))):
		_clear_pending(request_id)
		if connection != null and is_instance_valid(connection):
			_send_game_not_ready(connection, request_id,
				_run_gone_sub_code(int(pending_entry.get("run_token", -1))),
				"The game run changed while runtime control was in flight — retry against the current run.")
		return
	var state: Dictionary = (data[1] as Dictionary).duplicate(true)
	pending_entry["state_after"] = state
	match str(pending_entry.get("phase", "before")):
		"before":
			_handle_game_debug_before(request_id, pending_entry, state)
		"verify":
			_handle_game_debug_verify(request_id, pending_entry, state)
		_:
			_clear_pending(request_id)
			if connection != null and is_instance_valid(connection):
				_send_error(connection, request_id, ErrorCodes.INTERNAL_ERROR,
					"Invalid game debug control phase")


func _default_focus_handoff() -> Dictionary:
	return {"attempted": false, "main_screen": "", "embedded_process_found": false, "focused": false}


func _handle_game_debug_before(
	request_id: String, pending_entry: Dictionary, state: Dictionary
) -> void:
	var action := str(pending_entry.get("action", ""))
	var connection: McpConnection = pending_entry.get("connection")
	var focus_handoff := _default_focus_handoff()
	if action == "debug_status":
		_clear_pending(request_id)
		if connection != null and is_instance_valid(connection):
			connection.send_deferred_response(request_id, {"data": {
				"action": action, "state": state, "focus_handoff": focus_handoff,
			}})
		return
	var suspended := bool(state.get("suspended", false))
	if action in ["suspend", "resume"]:
		var desired := action == "suspend"
		if suspended == desired:
			_clear_pending(request_id)
			if connection != null and is_instance_valid(connection):
				connection.send_deferred_response(request_id, {"data": {
					"action": action, "changed": false, "verified": true,
					"state_before": state, "state_after": state,
					"focus_handoff": focus_handoff,
				}})
			return
	elif action == "next_frame" and not suspended:
		_clear_pending(request_id)
		if connection != null and is_instance_valid(connection):
			_send_error(connection, request_id, ErrorCodes.INVALID_PARAMS,
				"next_frame requires a suspended game — call suspend first")
		return
	if action == "next_frame":
		focus_handoff = _focus_embedded_game_view()
	var desired_suspended := action == "suspend"
	var control := _emit_game_debug_runtime_action(action, desired_suspended)
	if not bool(control.get("ok", false)):
		var err := ErrorCodes.make(ErrorCodes.INTERNAL_ERROR,
			"No active debugger path accepted the native game runtime action")
		err["error"]["data"] = {
			"sub_code": ErrorCodes.GAME_FAILURE_SUB_CONTROL_UNAVAILABLE,
			"action": action,
			"reason": control.get("reason", "runtime_control_unavailable"),
			"focus_handoff": focus_handoff,
		}
		_clear_pending(request_id)
		if connection != null and is_instance_valid(connection):
			_send_error_response(connection, request_id, err)
		return
	pending_entry["phase"] = "verify"
	pending_entry["state_before"] = state
	pending_entry["focus_handoff"] = focus_handoff
	pending_entry["path"] = str(control.get("path", ""))
	pending_entry["game_view_ui_synced"] = bool(control.get("game_view_ui_synced", false))
	_request_game_debug_verify.call_deferred(request_id)


func _request_game_debug_verify(request_id: String) -> void:
	var tree := Engine.get_main_loop() as SceneTree
	if tree == null:
		return
	await tree.process_frame
	var pending_entry: Dictionary = _pending.get(request_id, {})
	if str(pending_entry.get("phase", "")) != "verify":
		return
	var session := _game_session()
	if session == null:
		var connection: McpConnection = pending_entry.get("connection")
		_clear_pending(request_id)
		if connection != null and is_instance_valid(connection):
			_send_game_not_ready(connection, request_id, ErrorCodes.GAME_NOT_READY_SUB_SESSION_GONE,
				"The debugger session ended before runtime control could be verified")
		return
	session.send_message("mcp:debug_status", [request_id])


func _handle_game_debug_verify(
	request_id: String, pending_entry: Dictionary, state_after: Dictionary
) -> void:
	var action := str(pending_entry.get("action", ""))
	var connection: McpConnection = pending_entry.get("connection")
	var state_before: Dictionary = pending_entry.get("state_before", {})
	var verdict := game_debug_verification(action, state_before, state_after)
	match str(verdict.get("status", "failed")):
		"pending":
			_request_game_debug_verify.call_deferred(request_id)
			return
		"verified":
			pass
		_:
			var err := ErrorCodes.make(ErrorCodes.INTERNAL_ERROR,
				"Game debug action '%s' violated its verification contract" % action)
			err["error"]["data"] = {
				"sub_code": ErrorCodes.GAME_FAILURE_SUB_CONTROL_VERIFICATION,
				"action": action,
				"reason": verdict.get("reason", "verification_failed"),
				"ticks_advanced": verdict.get("ticks_advanced", -1),
				"state_before": state_before,
				"state_after": state_after,
				"focus_handoff": pending_entry.get("focus_handoff", {}),
				"path": pending_entry.get("path", ""),
				"game_view_ui_synced": pending_entry.get("game_view_ui_synced", false),
			}
			_clear_pending(request_id)
			if connection != null and is_instance_valid(connection):
				_send_error_response(connection, request_id, err)
			return
	var payload := {
		"action": action,
		"changed": true,
		"verified": true,
		"state_before": state_before,
		"state_after": state_after,
		"focus_handoff": pending_entry.get("focus_handoff", {}),
		"path": pending_entry.get("path", ""),
		"game_view_ui_synced": pending_entry.get("game_view_ui_synced", false),
	}
	if action == "next_frame":
		payload["ticks_advanced"] = int(verdict.get("ticks_advanced", -1))
	_clear_pending(request_id)
	if connection != null and is_instance_valid(connection):
		connection.send_deferred_response(request_id, {"data": payload})


func _focus_embedded_game_view() -> Dictionary:
	var result := {
		"attempted": true,
		"main_screen": "Game",
		"embedded_process_found": false,
		"focused": false,
	}
	EditorInterface.set_main_screen_editor("Game")
	var base := EditorInterface.get_base_control()
	if base == null:
		return result
	var embedded_nodes: Array[Node] = []
	_collect_nodes_of_class(base, "EmbeddedProcess", embedded_nodes)
	for node in embedded_nodes:
		if node is Control:
			var embedded := node as Control
			result["embedded_process_found"] = true
			embedded.grab_focus()
			result["focused"] = embedded.has_focus()
			break
	return result


static func direct_game_debug_message(action: String, desired_suspended: bool) -> Dictionary:
	match action:
		"suspend", "resume":
			return {"message": "scene:suspend_changed", "data": [desired_suspended]}
		"next_frame":
			return {"message": "scene:next_frame", "data": []}
	return {}


func _emit_game_debug_runtime_action(action: String, desired_suspended: bool) -> Dictionary:
	var embed_action := EMBED_NEXT_FRAME if action == "next_frame" else EMBED_SUSPEND_TOGGLE
	var base := EditorInterface.get_base_control()
	## The Game View shortcut acts on whichever game is embedded, which may not
	## be the bound one when several games are attached (#1318 review). Use it
	## only while the bound session is the sole active one; otherwise send the
	## control straight to the bound session below.
	if base != null and _bound_session_is_sole_active():
		var debuggers: Array[Node] = []
		_collect_nodes_of_class(base, "ScriptEditorDebugger", debuggers)
		for debugger in debuggers:
			if not debugger.has_signal("embed_shortcut_requested"):
				continue
			if debugger.get_signal_connection_list("embed_shortcut_requested").is_empty():
				continue
			debugger.emit_signal("embed_shortcut_requested", embed_action)
			return {"ok": true, "path": "embed_signal", "game_view_ui_synced": true}

	var session := _game_session()
	if session == null or not session.is_active():
		return {"ok": false, "reason": "no_active_debugger_session"}
	var direct := direct_game_debug_message(action, desired_suspended)
	if direct.is_empty():
		return {"ok": false, "reason": "unsupported_action"}
	session.send_message(str(direct.message), direct.data as Array)
	## The direct debugger-session path works without embedding, but bypasses
	## Game View's suspend button, so its visual pressed state is not synchronized.
	return {"ok": true, "path": "direct_session", "game_view_ui_synced": false}


func _bound_session_is_sole_active() -> bool:
	if _game_session() == null:
		return false
	var active := 0
	for session in get_sessions():
		if session is EditorDebuggerSession and session.is_active():
			active += 1
	return active == 1


func _fail_pending_game_debug_controls_not_ready(message: String) -> void:
	for request_id in _pending.keys():
		var pending_entry: Dictionary = _pending.get(request_id, {})
		if str(pending_entry.get("kind", "")) != "game_debug_control":
			continue
		var connection: McpConnection = pending_entry.get("connection")
		_clear_pending(str(request_id))
		if connection != null and is_instance_valid(connection):
			_send_game_not_ready(connection, str(request_id),
				ErrorCodes.GAME_NOT_READY_SUB_RUN_ENDED, message)


## --- game_command: curated runtime game operations ---

func request_game_command(
	op: String,
	params: Dictionary,
	request_id: String,
	connection: McpConnection,
	timeout_sec: float = 10.0,
) -> void:
	if request_id.is_empty():
		push_warning("MCP debugger: game command request missing request_id")
		return

	var tree := Engine.get_main_loop() as SceneTree
	if tree == null:
		_send_error(connection, request_id, ErrorCodes.INTERNAL_ERROR,
			"Editor main loop is not a SceneTree — cannot schedule game command")
		return

	if is_game_capture_ready():
		_send_game_command(tree, op, params, request_id, connection, timeout_sec)
		return

	if _log_buffer:
		_log_buffer.log("[debug] waiting for game_helper hello before game_command (%s)" % request_id)
	_wait_then_game_command(tree, op, params, request_id, connection, timeout_sec)


func _wait_then_game_command(
	tree: SceneTree,
	op: String,
	params: Dictionary,
	request_id: String,
	connection: McpConnection,
	timeout_sec: float,
) -> void:
	var work := ScriptWork.begin("game_command_ready")
	await _settle_game_command_ready(tree, op, params, request_id, connection, timeout_sec)
	ScriptWork.finish(work)


func _settle_game_command_ready(
	tree: SceneTree, op: String, params: Dictionary, request_id: String,
	connection: McpConnection, timeout_sec: float,
) -> void:
	var deadline := Time.get_ticks_msec() + int(GAME_READY_WAIT_SEC * 1000.0)
	## #645: the leading yield guarantees the dispatcher has registered the
	## deferred request before any reply (a same-frame reply is dropped as
	## expired); the break check bails out early because a parked game never
	## registers its capture.
	await tree.process_frame
	while not is_game_capture_ready() and not _break_active and Time.get_ticks_msec() < deadline:
		await tree.process_frame
	if not is_game_capture_ready():
		_send_error_response(connection, request_id,
			_explain_not_live(get_game_status(-1, GAME_READY_WAIT_SEC), ErrorCodes.INTERNAL_ERROR))
		return
	_send_game_command(tree, op, params, request_id, connection, timeout_sec)


func _send_game_command(
	tree: SceneTree,
	op: String,
	params: Dictionary,
	request_id: String,
	connection: McpConnection,
	timeout_sec: float,
) -> void:
	var session: EditorDebuggerSession = _game_session()
	if session == null:
		_send_game_failure(connection, request_id, ErrorCodes.GAME_NOT_READY_SUB_SESSION_GONE,
			"No active debugger session — is the game actually running?")
		return

	var timer: SceneTreeTimer = tree.create_timer(timeout_sec)
	var timeout_callable := func() -> void:
		var pending_entry = _pending.get(request_id)
		if pending_entry == null:
			return
		_pending.erase(request_id)
		var conn: McpConnection = pending_entry.connection
		if conn == null or not is_instance_valid(conn):
			return
		_send_game_failure(conn, request_id, ErrorCodes.GAME_FAILURE_SUB_COMMAND_TIMEOUT,
			"Game command '%s' timed out after %.0fs" % [op, timeout_sec])
		if _log_buffer:
			_log_buffer.log("[debug] !! game_command timeout (%s)" % request_id)
	timer.timeout.connect(timeout_callable)
	_pending[request_id] = {
		"session_id": _game_session_id,
		"connection": connection,
		"timer": timer,
		"timeout_callable": timeout_callable,
	}

	session.send_message("mcp:game_command", [request_id, op, JSON.stringify(params)])
	if _log_buffer:
		_log_buffer.log("[debug] -> mcp:game_command %s (%s)" % [op, request_id])


func _on_game_command_response(data: Array) -> void:
	if data.size() < 2:
		push_warning("MCP debugger: malformed game_command response (expected 2 fields, got %d)" % data.size())
		return
	var request_id: String = data[0]
	var pending_entry = _pending.get(request_id)
	if pending_entry == null:
		return
	_clear_pending(request_id)

	var connection: McpConnection = pending_entry.connection
	if connection == null or not is_instance_valid(connection):
		return

	var result_json: String = data[1] if data.size() > 1 else "{}"
	var json := JSON.new()
	var parse_err := json.parse(result_json)
	connection.send_deferred_response(request_id, {
		"data": json.data if parse_err == OK else {"source": "game", "result": result_json}
	})
	if _log_buffer:
		_log_buffer.log("[debug] <- mcp:game_command_response (%s)" % request_id)


func _on_game_command_error(data: Array) -> void:
	if data.size() < 2:
		return
	var request_id: String = data[0]
	var message: String = data[1]
	var pending_entry = _pending.get(request_id)
	if pending_entry == null:
		return
	_clear_pending(request_id)
	var connection: McpConnection = pending_entry.connection
	if connection == null or not is_instance_valid(connection):
		return
	_send_game_failure(connection, request_id, ErrorCodes.GAME_FAILURE_SUB_REPORTED, message)
	if _log_buffer:
		_log_buffer.log("[debug] <- mcp:game_command_error (%s): %s" % [request_id, message])
