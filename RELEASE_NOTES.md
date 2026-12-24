# godot-ai-cli v0.2.0-beta.4

预发布版（GitHub prerelease）。这一版把随包 `godot_ai` 编辑器插件从上游 **v4.4.2** 直接同步到正式 release **v4.6.2**（中间跨越上游 4.5.0、4.5.1、4.5.2、4.5.3、4.6.0、4.6.1、4.6.2 共 7 个发布版本），随包 fork 插件版本号升至 **4.6.3**，CLI typed 命令从 217 增至 **235 个（29 个 op 域）**，新增 18 个命令和多组实用参数，并把游戏内 `eval` 语法错误的体验从「把游戏卡进断点」升级为「编辑器内先预编译、游戏完全不受打扰」。引擎门槛仍是 **Godot 4.7+**。

## 这是什么

`godot-ai-cli` 是一套打包在一个仓库、一个发布版本里的四件套：

1. **Go 单文件 CLI**：每条命令在 stdout 输出一个 JSON 对象，不需要搭建 MCP server，任何能跑 shell 的 Agent 都能直接驱动 Godot 编辑器。
2. **内嵌 Go daemon**：替代上游 Python 服务端，负责 HTTP 接口（默认 8000）与插件 WebSocket 桥接（默认 9500），只监听本机回环地址，并自行实现 capability 记录发现 + HMAC 证明握手（protocol v2）。
3. **随包 `godot_ai` 编辑器插件（fork 4.6.3）**：内容 = 上游 **v4.6.2**（release tag，commit `a41fa126cc115ce23837bbf26101751bc0d6924a`，2026-12-15 发布）加上 fork 补丁。`plugin.cfg` 的 `dependency_cutoff="2026-12-15T14:25:37Z"` 和 `python_request=">=3.11,<3.15"` 与上游 v4.6.2 保持一致（仅作元数据对齐，正常运行不要求安装 Python 或 uv）。
4. **Agent skill（`godot-ai-skill.zip`）**：教 Agent 正确使用 CLI 的操作手册、端到端配方、错误恢复指南和首装脚本，命令目录 `references/commands.md` 直接由二进制生成，保证和随包二进制不脱节。

- **支持的 Godot**：**4.7+**（仅 4.x 线；4.5、4.6 与 5.x 都会被拒绝），标准版或 .NET（Mono）版均可。
- **支持平台**：Windows、macOS、Linux（amd64 与 arm64）。
- **命令规模口径（避免数字看着对不上）**：typed 命令共 **235 个 op**，分布在 **29 个带 typed op 的域**（`editor`、`scene`、`node`、`script`、`project`、`test`、`animation`、`material`、`audio`、`particle`、`camera`、`signal`、`input-map`、`game`、`autoload`、`filesystem`、`navigation`、`shader`、`visual-shader`、`theme`、`ui`、`resource`、`api`、`tilemap`、`tileset`、`gridmap`、`csg`、`batch`、`logs`）。此外还有 `session` 和 `custom` 两个纯 CLI 手工命令分组，所以 `godot-ai-cli -h` 里一共能看到 31 个域级分组，而 `godot-ai-cli commands` 只按 29 个 op 域分组。235 个 op 对应 **220 个**不同的插件 wire 命令（其中 `game_command` 被 16 个包装 op 共用），再加上 3 个运行时关闭但源码保留注册的客户端配置命令（`InternalOnly=3`），正好对应插件里 **223 条**去重 `register_lazy` 命令。

## 用户可感的变化

### 1. 新增 18 个 typed 命令：场景继承/放置、MultiMesh、运行剖析、交互式音频等

以前上游新增能力只能走兜底 `call <plugin_command>` 手写 wire JSON，现在全部有了带参数提示、默认值和文档注释的正式子命令。18 个新命令里，下面先列 13 个场景与编辑器资源侧的命令，其余 5 个游戏侧命令（4 个 profiler 命令和 `game type-text`）分别在紧接着的第 2、3 节展开：

| 场景/痛点 | 新增 CLI 命令 | 怎么用与注意什么 |
|---|---|---|
| 基于已有场景做变体 | `scene inherit` | `scene inherit --base-path res://base.tscn --path res://enemy_boss.tscn` 生成原生继承场景并打开为新 tab。目标必须是**全新** `.tscn`（已存在文件/目录/已开 tab 一律拒绝，不覆盖），父目录必须已存在；有未保存场景修改或全局 undo 历史、以及游戏运行或导入中都会拒绝。预算 30 秒（插件内部预算 11 秒），新建文件不可 undo。若错误回包带 `error.data.disk_committed: true`，说明文件已落盘，先查磁盘不要盲重试。 |
| 把预制场景放进当前场景 | `scene instantiate` | 把 `.tscn` 作为真实场景实例放进**当前打开的场景**，整次算一次可撤销操作（`undoable:true`）。`--space` 只支持 `local`（默认）或 `world`（`global` 会被拒）；`--position`/`--scale`/`--rotation-degrees` 必须传 JSON 对象（如 `'{"x":1,"y":2,"z":3}'`），传 `[x,y,z]` 数组会报 `WRONG_TYPE`；Node3D 的旋转也用三元对象，Node2D 的 `rotation_degrees` 用单个数字。`--scene-file` 只是「确认当前编辑场景」的守卫，不会往未打开的文件里放。预算 30 秒。 |
| 批量铺设 MultiMesh 实例 | `resource multimesh-set-instances` | 一次给 `MultiMeshInstance3D` 写入最多 **4096** 行实例（传 `--instances '[]'` 清空），按帧分批构建不卡死编辑器，预算 32 秒（插件 30 秒 + 2 秒余量）。每行必填 `transform`，可选 `color`、`custom_data`（恰好 4 个有限浮点）；只要有任一行带 `color`/`custom_data` 就开启对应通道，所有行都不带则关闭。`--mesh-path` 和 `--mesh-node-path` 二选一互斥，都不传则沿用原 mesh。 |
| 查看网格顶点通道格式 | `resource mesh-surface-formats` | 不拉取几何体，只返回 `MeshInstance3D`（ArrayMesh）每个 surface 的图元类型、`format` 位掩码和启用的通道名（vertex/normal/uv 等）。`--limit` 范围 1..32（默认 16），支持 `--offset` 翻页。 |
| 看清单个节点每个面实际生效的材质 | `material inspect-surfaces` | 报告每个 surface 的网格材质、表面覆盖材质、最终生效材质（`active_material`）以及生效来源 `active_source`（`material_override` / `surface_override` / `mesh` / `none`），排查「改了材质怎么没生效」直接看它。 |
| 做细粒度曲线动画 | `animation add-bezier-track` | 添加贝塞尔曲线轨道（可撤销）。`--track-path` 相对 `AnimationPlayer.root_node` 且必须解析到 **float** 属性或分量——写 `Player:position:x`，不要写裸的 `Player:position`（Vector3 会报 `WRONG_TYPE`）。每个 key 只认 `time`、`value` 和可选 `in_handle`/`out_handle`（`[秒偏移, 值偏移]`，入柄秒偏移 ≤0、出柄 ≥0）。同一目标已有贝塞尔轨会拒绝。 |
| 在动画时间轴上摆音效点 | `animation add-audio-track` | `--target-node-path` 是相对 `root_node` 的路径（不能以 `/` 开头、不能含 `:`），指向 `AudioStreamPlayer`/`2D`/`3D`。key 字段为 `time`、`stream_path`（`res://` 下已被编辑器导入的 `AudioStream`）以及可选 `start_offset`/`end_offset`；**没有 `volume` 键**。同一目标已有音频轨会拒绝。 |
| 做交互式配乐切换 | `audio interactive-create`、`audio interactive-get`、`audio interactive-switch` | 前两个创建/读取原生 `AudioStreamInteractive` `.tres`：1..63 个命名 clip（每项只写 `name` 和 `stream_path`），文件必须是小写 `.tres` 且父目录已存在，**不覆盖已存在文件**；不传 `--initial-clip` 就默认取第一个 clip（不要显式传 `--initial-clip ""`）。`interactive-switch` 切换**正在编辑器里预览播放**该交互流的播放器，只影响运行时试听、不改资源文件；未播放或暂停时会拒绝，先用 `audio play` 开始预览再切。 |
| 检查物体在不在相机视野里 | `camera check-framing` | 传入 `--camera-path` 和 `--target-paths`（JSON 数组，**1..16** 个 `MeshInstance3D` 路径），逐个返回 `contained`（完整在内）、`outside`（在外）或 `possible_overlap`（跨边界）以及涉及的视锥平面名。按世界包围盒 AABB 保守判断，不考虑遮挡和可见层过滤。 |
| 把 CSG 搭好的几何烘成静态网格 | `csg bake-mesh` | 把**根级** `CSGShape3D` 烘焙成一个新的 `ArrayMesh` 存盘（嵌套子形状会拒绝并在 `error.data.root_path` 给出根节点路径）。`--resource-path` 必须是尚不存在的 `.tres` 或 `.res`（不支持 `.mesh` 后缀、不支持覆盖、没有 `--overwrite` 参数），预算 32 秒。注意回包里 `data.resource_path` 是存盘的文件路径，而 `data.path` 是 CSG 节点的场景路径，别混用。`--apply-material-override` 可把根形状的覆盖材质套到产物所有 surface。 |
| 截图前看网格/手柄开关状态 | `editor viewport-overlays` | 无参数只读命令，返回 `show_grid`、`show_gizmos`、`global_grid_enabled` 三个布尔值（从原生 View 菜单状态读取，不受界面语言或自定义快捷键影响）。 |

另外还有两点顺带升级：

- `animation add-property-track` 和 `animation create-simple` 现在可以对节点已挂资源的子属性打关键帧，比如 `material_override:albedo_color` 或只动透明度的 `material_override:albedo_color:a`。
- `batch execute` 虽然好用，但它**不能塞跨帧/deferred 或 `game_command` 类命令**（会提前以 `VALUE_OUT_OF_RANGE` 拒绝，不会执行一半才卡住）：包括所有 `game_command` 包装命令（`input-key`、`type-text` 等以及 `editor record`）、`inherit_scene`、`instantiate_scene`、`multimesh_set_instances`、`csg_bake_mesh`、`run_tests`、`reload_plugin`、嵌套 `batch_execute` 和 deferred 自定义工具。这些命令请**单独一条条直接调**。4 个 `profiler_*` 命令是同步返回的，不在禁用名单里。

### 2. 运行中游戏性能剖析：`game profiler-start / status / get / stop`

想定位「游戏卡是哪段脚本或哪块渲染耗时」时，不用开 Profiler 面板手点按钮了：

```bash
godot-ai-cli game profiler-start --profilers '["scripts"]'   # 省略 --profilers 默认全开 scripts/visual/monitors
godot-ai-cli game profiler-status                            # 只看状态，不动开关
godot-ai-cli game profiler-get --top-n 20 --sort-by self     # 读取耗时统计与热点函数
godot-ai-cli game profiler-stop                              # 停止采集但保留数据，可继续 profiler-get
```

- 采集走的是编辑器自己的调试器会话（`EditorDebuggerSession.toggle_profiler`），与编辑器 Profiler 面板同一套控制。**开始采集前请先用 `profiler-stop` 停掉采集再去手动用 Profiler 面板按钮**，避免互相抢开关。
- 前提是游戏挂在本编辑器的调试会话上（编辑器 `project run` 启动的游戏，或带 `--remote-debug` 并开启 `Keep Debug Server Open` 连到本编辑器的外部游戏）。游戏停在断点里时不产生帧，会明确报 `EVAL_GAME_NOT_READY`（`sub_code` 为 `GAME_NOT_READY_BREAK`）。
- `profiler-get` 返回 `frame_times`（`frame_ms`/`process_ms`/`physics_ms`/`script_ms` 统计与 p50/p90/p99）、`frame_cap`（`capped:true` 表示卡在垂直同步/帧率上限等待，不是游戏本身慢）、热点 `functions`、`servers`、渲染 `visual`、`monitors` 以及分页 `custom_monitors`；传 `--per-frame` 还会返回逐帧明细（此时要翻后面的页请先 `profiler-stop`，采集中偏移量大于 0 会被拒绝）。
- 停止后数据保留可继续读；重复 `stop` 幂等（第二次 `was_capturing:false` 不报错，还会顺带清理上一个插件实例遗留未关的 profiler 流）；插件卸载时会自动关掉它开启的 profiler 流，不会在后台一直挂着推送。

### 3. 截图四个新开关与游戏文本/按键输入增强

**`editor screenshot` 新增 4 个参数**（都要求 `--source viewport`（默认）且不带 `coverage`（或 `--coverage=false`））：

- `--render-mode`：可选 `normal` 或 `unshaded`（无光照模式截图，方便看纯色/贴图本色，不受灯光阴影干扰）。
- `--orthographic-view`：可选 `top`、`bottom`、`front`、`back`、`left`、`right`、`custom`，用正交视角拍模型或场景。必须给非空 `--view-target`（编辑场景内的 `Node3D` 路径），且**不能给 `--fov`**（写进 `--params` 里也不行）；`top` 等命名视角不能再传 `--elevation`/`--azimuth`，而 `custom` 必须两个都给（`--elevation` 在 -90 到 90 度之间）。
- `--show-grid` 和 `--show-gizmos`：**布尔三态**——不传就保持编辑器原样；显式 `--show-grid=false`（或 `--show-grid false`）和 `--show-grid=true` 都会生效。注意 `--show-grid=true` 还要求编辑器主 3D 工具栏的全局网格本身开着（先用 `editor viewport-overlays` 查 `global_grid_enabled`），否则返回结构化拒绝并在 `error.data.hint` 提示你去开主工具栏网格。
- 这 4 个开关在截图时只是临时改相机渲染层掩码（`cull_mask`）和视口 `debug_draw`，抓完一帧立刻恢复，**不会替你改动编辑器 View 菜单里的开关状态**（实测截图前后 `editor viewport-overlays` 返回值完全一致）。`--source game` 抓运行中游戏画面的用法不变，playing 状态下照常可用。
- 其它截图改进：`viewport_2d` 带 `--view-target` 可以框住指定 `Control`/`Sprite2D` 截图，即使 2D 视图已平移别处；`--view-target` 框选放在普通分组 `Node` 下面的网格体不再缩成原点 1 米盒子；coverage 截图结束后会把视口的正交/锥台投影恢复原样。

**`game type-text`（新）和 `game input-key --unicode`（新）**：

- `game type-text --text 'Hello中文' [--submit]`：向运行中游戏当前聚焦的文本控件输入字符串（上限 4096 字符），`--submit` 会在末尾多敲一次回车。中文、日文、emoji 等非 ASCII 字符按 IME 式 unicode 事件注入（不设物理 keycode），ASCII 字符同时设置正确的 keycode 和 shift 状态。换行 `\n`、`\r`（`\r\n` 合并成一次回车）和制表符 `\t` 可用，其余控制字符和代理项码点会拒绝。
- `game input-key` 新增 `--unicode`：可以传单个字符（`--unicode 中`、`--unicode A`）或十进制码点（`--unicode 65`、`--unicode 20013`；纯数字字符串由 CLI 自动转成整数码点上线）。`--key` 从必填变为**条件必填**：合并 `--params`/`--params-file` 之后，`--key` 或非零 `--unicode` 至少给一个；两个都不给、或只给 `--unicode 0`，CLI 在本地直接报 `INVALID_PARAMS`（exit 1），不发请求到编辑器。老的 `game input-key --key Space` 或 `--params '{"key":"Space"}'` 完全兼容（松开按键加 `--pressed=false`）。注意老的只传 `--key` 方式发送的事件 `ev.unicode=0`：触发快捷键、`ui_accept` 这类看 keycode 的逻辑没问题，但要让 `LineEdit` 往里加字符，请用 `--unicode` 或 `type-text`。

> **最重要的一条调用纪律：检查 `data.sent`，不要只看进程退出码！**
> `input-key` 和 `type-text` 的**内容校验失败**（比如文字超长、含非法控制字符、`--unicode` 传了 `"ab"` 两个字符、码点是代理项或越界）返回的是 **exit 0、`status:"ok"`**，只是里面的 `data.sent` 为 `false` 并带 `data.error` 说明原因。只有「没给 `--key` 也没给有效 `--unicode`」「没给 `--text`」这类 CLI 本地参数检查失败，或游戏根本没在运行，才会以 exit 1 错误信封返回。自动化脚本里每一步都请断言 `data.sent == true`。

两个和 Godot 引擎本身有关的使用细节：

- **焦点**：没有控件持有 GUI 焦点时（`data.focus_owner` 为空字符串），脚本里的 `_input` 仍能收到按键，但 `LineEdit`/`TextEdit` 不会往里插字。打字前先用 `game input-mouse` 点击目标输入框或用 `grab_focus()` 聚焦，并核对回包里的 `focus_owner`。
- **回车提交后的状态**：Godot `LineEdit.keep_editing_on_text_submit` 默认是 `false`——发完 `--submit`（回车）后，输入框虽然还显示为焦点拥有者，但内部已经退出了文本编辑状态，紧接着再发字符不会进文本。要继续打字，先用 `editor eval` 调 `release_focus(); grab_focus()`（或重新点击输入框）让它重新进入编辑态。

### 4. `editor eval` 语法错误改为编辑器内预编译：游戏不再被卡进断点

**以前的痛点**：往运行中的游戏里 `editor eval` 一段有语法错误的代码（最常见的是 Windows PowerShell 5.1 把双引号 `"` 剥掉，导致你以为发的是 `return "abc".length()`，实际发过去的是 `return abc.length()`），游戏进程编译失败会触发调试器断点，把游戏整个停住、画面冻结，后续所有 eval 都报 `EVAL_GAME_NOT_READY`，必须手动 Continue 或等恢复逻辑介入。

**现在的行为（上游 v4.6.2 引入预编译 + fork 错误数据契约）**：

- 发给游戏之前，代码先在**编辑器进程里用同一个包装模板预编译一次**（上游 `EvalCompileProbe` 与游戏运行时共用 `EvalScript`，fork 的 `$Node` 改写也收在同一个模板里，所以 `$Player.position` 在预编译和真实运行里行为一致，模板固定在第 6 行开始你的代码、不额外增删行，预编译返回的错误行号已换算回你的原始代码行）。
- 语法错误根本到不了游戏：直接返回 `EVAL_COMPILE_ERROR`（实测约 **0.069 秒**），**游戏保持运行、不进断点、不冻结**，紧接着发下一条 eval 立刻正常执行，不需要 `project continue`。自动生成的 `references/commands.md` 中 `editor eval` 条目与本节、`SKILL.md` 和排障手册的描述口径一致，都明确写明语法错误由编辑器侧预编译拦截且不中断游戏。
- 返回的 `error.data` 信息齐全：
  - `code_echo`：实际拿去编译的完整源码原文（PowerShell 剥了引号一眼就能看出来）；
  - `parse_errors`：解析错误数组，每项是 `{"text": "...", "path": "", "line": 2}` 形式的字典（`text` 保留解析器报错原文，`line` 是对应的用户代码行号（已减包装偏移）；最多保留 5 条，超出时带 `truncated: true`）；
  - `hint`：代码里含双引号时提示 PowerShell 5.1 剥引号风险，并建议改用 `--code-file` 或 `--code-stdin`；
  - `game_status`：游戏当前状态（预编译失败时仍是 `active: true` / `live`）。
- **原有实用开关全部保留并实测通过**：
  - `--syntax-only`：只想问「这段代码能不能编译」而不执行、游戏没运行也想检查时用它。它走 fork 原有的编辑器编译检查路径（在游戏运行状态检查之前就返回），成功返回 `ok:true`，失败返回 `EVAL_COMPILE_ERROR`；注意这条路径在部分 headless 环境下抓不到编辑器 Errors 面板行，`parse_errors` 可能为空，此时 `hint` 会明确说明原因。
  - `--code-file` / `--code-stdin` / `--code-b64` / `--code` 仍然四选一（给两个会报 `EVAL_CODE_SOURCE_CONFLICT`，绝不静默挑一个）；含双引号或多行代码请优先用 `--code-file`（UTF-8，容忍开头 BOM）。
  - `--echo-prints` 全链路保留：成功时输出在 `data.prints`，传了 `--echo-prints` 的报错路径会把崩溃前打印放进 `error.data.prints`（没开 `--echo-prints` 时运行错误的 `data` 可能就是空对象 `{}`）；没打印任何内容时 `--echo-prints` 也保留 `prints: []`。
- **游戏侧残余错误仍有兜底自愈**：如果代码通过了编辑器预编译，但在游戏运行环境里才真正报错（例如对 `null` 取属性触发 `EVAL_RUNTIME_ERROR`，或极少数游戏侧 `reload()` 才暴露的编译失败），游戏仍会进入断点后由插件自动恢复：向上游对齐「恢复接收这条请求的那个 debugger 会话」（即使中途切换了活动编辑器也不会恢复到别的游戏），并保留 fork 的 headless 断点状态兜底和防重复发送 continue 的协调机制。行号上注意：编辑器预编译返回的 `parse_errors[].line` 已按包装偏移换算成用户代码行；而运行期 `EVAL_RUNTIME_ERROR` 的报错位置（`gdscript://...gd:N`）是包装脚本行号（首行用户代码在包装第 6 行，即用户行 = `N - 5`），游戏侧残余 `reload()` 编译失败的 `parse_errors[].line` 也未经此偏移换算。你自己在游戏业务代码里设的断点不会被乱恢复，需要手动继续时用 `project continue`。
- 小提醒：单行 `--code` 里写 `for i in range(5): k += 1; return k` 这种冒号后复合语句时，GDScript 会把整行末尾都当成循环体，`return` 会在第一次循环就执行（返回 1 而不是 5）。带循环/分支的代码请写进文件用 `--code-file` 传真实换行。

### 5. 导入与扫描期间不再误放行写操作（`ScanSettleTracker`）与底层调度改进

- **扫描完成的最后一段「类注册窗口」现在也被算作导入中**：以前 `filesystem scan` 扫完文件就报告 `ready`，但 Godot 这时候还没把新脚本的 `class_name` 注册完，立刻写场景或运行项目可能撞上未注册的类。现在上游 `ScanSettleTracker` 让编辑器 readiness 一直保持 `importing`，直到文件系统类注册完成（`sources_changed`）才转 `ready`（另有 30 秒兜底上限，万一编辑器漏发完成信号也不会永久卡死写入）。
- **Go 写门禁配合方式**：标记 `[write]` 的操作和 `project run` 在确认仍处于 `importing` 时失败关闭——daemon 先短暂有界保持写入（每 500ms 重探一次，上限约 8 秒），短导入期间 settles 后写操作直接成功执行（实测并发写被保持约 0.57 秒后成功落盘、没有和导入抢跑）；超过保持上限仍未结束才返回 `EDITOR_NOT_READY`（`error.data.sub_code` 为 `EDITOR_IMPORTING`，`retryable: true`），稍后重试即可。
- **`playing` 状态规则不变**：游戏已经在运行时重复 `project run` 仍是唯一特批，返回 `was_already_running: true` 且不改变 `run_token`；其它写操作照常拒绝为 `EDITOR_NOT_READY`（`sub_code` 为 `EDITOR_PLAYING`，带新鲜 `game_status`），先 `project stop` 再写。内部 readiness 探针发送的参数仍是空对象 `{}`，不会触发插件参数类型错误。

同时吸收的上游底层执行与清理改进：

- **命令改为下一帧合帧调度（`schedule_tick`）**：命令不再在 WebSocket 收包回调/消息队列 flush 里直接执行，而是合并到下一帧 `process_frame` 执行。这修复了原生工作（例如保存场景触发脚本刷新）导致回复丢失或栈帧失效超时的问题，也避免了在消息队列 flush 中弹原生进度对话框造成的嵌套帧异常；保留 fork 对 `UNKNOWN_COMMAND` 的「插件版本过旧需完整重启编辑器」提示。
- **插件卸载清理钩子（`on_teardown`）**：释放 lazy handler 和脚本热替换时会调用 handler 的 `on_teardown()` 做清理，上面提到的 profiler 采集流不会残留；运行中插件重载时，游戏 helper 的每秒活动心跳也能替代只发一次的启动握手，让 `eval`、游戏日志和运行时输入在重载后继续可用。

### 6. 更细的错误原因（`error.data.sub_code`）与一批实打实的插件修复

`error.data` 由 Go bridge 原样透传，顶层 `error.code` 保持不变，细分原因放在 `error.data.sub_code` 里。各命令文档和自动生成的 `references/commands.md` 里列出的 `sub_code` 值就是运行时返回的实际字符串（例如 `"EDITOR_VIEWPORT_UNAVAILABLE"`、`"GAME_NOT_READY_BREAK"`），直接按这些字符串分支即可。

- **编辑器状态类 `EDITOR_NOT_READY`**：读 `sub_code`（如 `EDITOR_IMPORTING`、`EDITOR_PLAYING`、`EDITOR_NO_SCENE`、`EDITOR_GAME_NOT_RUNNING`、`EDITOR_VIEWPORT_EMPTY`、`EDITOR_VIEWPORT_NOT_3D`、`EDITOR_VIEWPORT_UNAVAILABLE` 等）并配合 `data.retryable` 决定是否重试；有 `data.hint` 时优先按提示操作（例如截图网格开关不满足时 `hint` 会告诉你去开主 3D 工具栏的 View Grid）。
- **游戏未就绪 `EVAL_GAME_NOT_READY`**：现在 `sub_code` 明确区分 10 种原因（`GAME_NOT_READY_NO_RUN`、`GAME_NOT_READY_RUN_ENDED`、`GAME_NOT_READY_RUN_CHANGED`、`GAME_NOT_READY_SESSION_GONE`、`GAME_NOT_READY_LAUNCHING`、`GAME_NOT_READY_NOT_LIVE`、`GAME_NOT_READY_BREAK`、`GAME_NOT_READY_NO_HELPER`、`GAME_NOT_READY_LIVENESS_TIMEOUT`、`GAME_NOT_READY_LOOP_STALLED`）。最有用的是 `GAME_NOT_READY_BREAK`：直接告诉你游戏是停在断点上，而不是窗口在后台或主循环卡死。
- **游戏指令执行失败 `INTERNAL_ERROR`**：桥接层归因带 5 种 `sub_code`（`GAME_COMMAND_TIMEOUT`、`GAME_CONTROL_TIMEOUT`、`GAME_REPORTED_ERROR`、`GAME_CONTROL_UNAVAILABLE`、`GAME_CONTROL_VERIFICATION_FAILED`），方便区分是超时还是控件不存在/状态校验失败。
- **文件系统扫描与移动/重命名/删除失败（上游 #1120 等）**：
  - `FILESYSTEM_DISCOVERY_FAILED` 带 `DISCOVERY_*` 子码（如 `DISCOVERY_EXPIRED` 过期需重跑、`DISCOVERY_CHANGED` 文件刚在 3 秒内改过可稍后重试、`DISCOVERY_ENTRY_LIMIT` 超限且消息里会指出条目最多的顶层目录并建议对非资源目录加 `.gdignore`、以及 `DISCOVERY_UID_UNKNOWN` 和 `DISCOVERY_UID_UNRESOLVED` 等）。说明：常量里还有一个 `DISCOVERY_CANCELLED`，但它只留在被取消的任务本地，不会返回给调用方。
  - 移动/重命名/删除在**动手前拒绝**时顶层是 `INVALID_PARAMS` 并带 `MUTATION_*` 子码（如 `MUTATION_DESTINATION_EXISTS`、`MUTATION_SCENE_OPEN` 目标场景正开着、`MUTATION_PROJECT_SETTING_REFERENCE` 被项目设置引用、`MUTATION_BUSY` 另一个文件操作正在跑、`MUTATION_LINKED_PATH` 路径含链接、被字面路径引用挡住时的 `MUTATION_PATH_REWRITE_*` 系列并在 `referenced_by` 里带对应的 `via` 字段，以及区分「UID 缓存里没记录」和「UID 登记在别的路径下」的 `MUTATION_UID_UNKNOWN`/`MUTATION_UID_NOT_AUTHORITATIVE` 等）。
  - **这类错误读 `outcome` 和 `retry_safe`，不要读 `retryable`**：`error.data.outcome` 为 `"unchanged"` 或 `"rolled_back"` 时 `retry_safe` 为 `true`（磁盘未变或已完整回滚，解决掉 `sub_code` 指出的阻碍后可安全重试，例如 `MUTATION_BUSY` 等对方跑完再试一次）；`"partial"` 时 `retry_safe` 为 `false`（部分文件已改动且未能全部回滚，回包会给 `applied`/`unrestored` 或 `removed`/`remaining` 列表，**先查磁盘现状再决定下一步**）。中途执行失败时顶层 `error.code` 是 `INTERNAL_ERROR` 而不是 `INVALID_PARAMS`；成功执行的回包里 `data.outcome` 为 `"committed"`。
  - 顺带修好的痛点：项目里**无关的超过 256 KiB 的脚本/文本文件**不再一刀切阻止移动/重命名/删除（改成按块搜索文件名和 `uid://` 文本，都不含就跳过；含引用或名字非 ASCII 且太大才会拒绝并点名 `owner`）；1 万条发现上限改为只数目录/脚本/shader/场景/资源和相关文件，普通图片和 `.import`/`.uid` 边车文件不再把资产多的项目挤爆（另有 5 万条全类型硬上限与 10 秒首轮列目录时限）。
- **写属性时的保存提醒（`node set-property` 新增 `data.warnings`）**：成功回包如果带 `warnings` 字符串数组，是在提醒你这个节点没有 `owner`（保存场景时不会被打包进去），或者这个属性没有 `PROPERTY_USAGE_STORAGE` 标记（不会直接序列化进 `.tscn`，虽然 setter 可能会间接改到其它已存属性）。看到 `warnings` 请先用 `scene save` + 回读确认改动确实能留下来。

同批吸收并已在插件侧生效的上游改进还有：

- **测试套件支持子目录递归发现**：`test run` 现在会递归查找 `res://tests/` 下子目录里的 `test_*.gd`（跳过 `.` 开头的隐藏目录、含 `.gdignore` 的目录和符号链接目录），方便按功能模块分文件夹放测试。无法加载、不是测试套件子类或 `suite_name()` 重名的脚本会写进 `load_errors` 并点名相对路径（重名会同时列出两个文件路径），不会让 `--suite` 筛选产生歧义。
- **改完脚本立即同步到已打开的脚本编辑器标签页**：`script create`、`script patch`、`filesystem write-text` 写入后，已打开但没有未保存修改的 Script Editor 标签页立刻显示新内容，不用等窗口失焦再聚焦（也就避免了旧标签页保存时把新代码覆盖回去）；有未保存修改的标签页绝不动它，回包新增 `script_editor` 字段说明处理结果。
- **撤销与编辑正确性修复**：撤销「断开信号」会完整还原原来的 callable、绑定参数和连接 flags（保存重开场景也不丢连接）；GridMap 写入和填充在改任何格子之前拒绝 0..23 之外的 `orientation`；撤销 `node delete` 会连同子节点的归属（owner）一起恢复，避免子节点回来了却在保存时丢掉；撤销/保存相关的投影和视口状态泄漏问题也已修复。
- **编辑器探活与多游戏会话隔离更稳**：状态探测支持上游 #1339 的 HMAC status-proof 证明机制，在无法提供 status-proof 的旧服务端上仍只在通过 **OS 同用户监听进程归属校验（`port_listeners_are_own`）**后才回退 Bearer token；自动重探次数用尽后还有每 60 秒一次的只读「watching」检查，服务端稍后恢复上线可自动认回而不用重启编辑器（该 watch 只读，从不启动、停止或替换进程）。调试消息和 eval/输入请求绑定到运行对应的那个 debugger session，多开游戏实例时不会互相抢回包或把日志写进另一个游戏；运行中第二个调试会话接入也不会抢走已有游戏的控制权。
- **路径与链接安全加固（#1305/#1316/#1317/#1320 等）**：写入类操作不再跟随工程内的 symlink/junction 写到链接指向的位置（`write_text`、`script_create`、`script_patch`、`scene create`、`scene save`/`save_as` 等），`.uid`/`.import` 边车路径是链接也拒绝写；`scene save`/`save_as` 还会拒绝保存会通过链接把外部资源写回去的场景（脚本目录链接不受影响，打开场景和普通资源加载仍按编辑器习惯支持链接）。返回文件内容的读取（如 `read_text`、`import_get`、脚本/shader 读取、`user://` JSON 加载）也拒绝穿链接路径，`user://` JSON 在项目配置了自定义用户目录时拒绝操作。动画轨道安全加固：不能给 `script`、`resource_path` 等身份字段或文件路径类属性打关键帧（在编辑器里播放动画会绕过 undo 改写它们），轨道路径和预设目标必须解析在当前编辑场景内、拒绝绝对路径；音频轨道在加载前先校验文件确实是导入的 `AudioStream`。

### 7. 同步合并与实机联调中修复的两个缺陷

这两个问题在合并后的隔离车道实机验证中暴露，均已直接在本仓库修复源码、补齐单元测试并实机回归通过（对应回归场景 RS-092、RS-093）：

1. **修复插件自起/复用 Go daemon 时 `launch` 超时（BUG-001）**
   - **现象**：机器上已有 fork 的 Go daemon 在跑（或需要插件自己拉起 Go daemon）时，新版插件做端口探活发的是上游 #1339 的 HMAC status-proof 请求，Go daemon 只认 `Authorization: Bearer` 头，对这种请求回 `401`、响应头里没有 proof-version 标记、正文是 `{"error":"capability required", ...}`（`error` 是**字符串**）。上游的 `is_pre_proof_refusal` 只认字典形式的 `error` 和 `TRANSPORT_AUTH_REQUIRED` 码，于是没把这个 401 认作「不支持 status-proof 的旧服务端回退信号」，直接把端口判成外部进程占用进入 `BLOCKED` 循环，最后 `launch` 卡到超时。
   - **修法**：在 `is_pre_proof_refusal` 里精确多认一种回包——HTTP 401、无 proof-version 响应头、且 `error` 字符串**恰好等于** `"capability required"`（多一个后缀、其它任意字符串都不认）。识别后仍只标记进入 Bearer 回退分支，发送 Bearer 前**原有的 `port_listeners_are_own` OS 同用户监听进程归属校验一步不少**，安全模型没有放宽。
   - **验证**：新增 GDScript 单测（10 条断言，含 2 正 8 负各种近似字符串/带 proof 头/非 401 反例，非跳过实跑通过）和 Go 侧跨语言契约单测（`TestHandleStatusBearerOnlyContractForPluginProbe`，4 个子测试锁定 Go 401 形状与合法 Bearer 返回字段），实机预启动 Go daemon 后 `launch` 成功复用同一个 daemon（PID 相同）并进入 `ready`。
2. **修复 `plugin install` / `launch` 把已启用的插件写成双份（BUG-002）**
   - **现象**：工程 `project.godot` 里已经按 Godot 4.4+ 和上游 v4 的标准写法启用了插件——`enabled=PackedStringArray("res://addons/godot_ai/plugin.cfg")`——但安装器 `enableContent` 只认带引号的 `"godot_ai"` 短名，于是判断「还没启用」，又往里塞一个 `"godot_ai"`，变成双项。Godot 启动时会报 `Condition "p_enabled && addon_name_to_plugin.has(addon_path)" is true` 的重复插件错误，还会白白弄脏 `project.godot`。
   - **修法**：已启用判断同时精确匹配完整路径元素字面量 `"res://addons/godot_ai/plugin.cfg"`（带首尾双引号，不会把 `godot_ai_other` 误判成已启用）。识别到已经是路径形式后 `project.godot` **一个字节都不改**，重复执行幂等。仓库自己的 `demo/project.godot` 也已统一为单行标准路径写法。
   - **验证**：新增 `TestEnablePathForm`（6 个子测试：纯路径、路径混在其它插件里、CRLF 行尾保持、相似前缀 `godot_ai_other` 仍正常启用、纯短名兼容、历史脏双项不被改写也不再增长；先跑测试确认 3 个路径场景复现失败变红，修复后全绿，原有安装测试文件零改动），并在隔离车道实测连跑两次 `plugin install` 后文件 SHA-256 完全一致、`plugin status` 各项正常。

### 8. 多车道冷启动回归回放后追加修复的缺陷（本版已闭环）

发布前我们安排了多个互不共享施工上下文的全新冷启动成员，在多组隔离环境里把整套本地回归场景表从 `RS-001` 到 `RS-094` 完整跑了一遍回放。这轮独立回放非常值：除了确认大部分历史回归点依然稳，还真抓出了几个此前单测和场景表都没覆盖到的边角问题。下面这几项都已在本版代码里修好、补齐回归测试，并在最终随包构建上实测复验通过：

1. **修复 `plugin install` 拿「已经死掉的旧编辑器进程」的历史拒绝记录反复误报插件版本不一致、死循环催你重启**：从旧版本插件升级到 4.6 后，daemon 的拒绝记录缓冲里还会留着旧编辑器进程退出前的握手拒绝记录。以前 `plugin install` 不检查那个旧进程是不是还活着、也不看是不是已经有新版本的正常会话连上来了，于是你已经重启进了新版本编辑器，它仍提示「磁盘插件已是 4.6.3，但编辑器内存中仍是旧版，必须重启编辑器」。现在内存版本比对只纳入**仍存活的旧编辑器进程**的记录（对没有进程号的异常记录，也只在没有就绪会话取代它时才保守纳入）：活着的旧版本编辑器照常提醒（安全提醒没有削弱），重启成新版本后就干净通过、不再反复催重启。已补 4 组 Go 单元回归测试并实机复验通过。
2. **修复 `game node-screen-rect` 把控件不在原点时的位置算了两遍（坐标翻倍偏移）**：对位置不为 `(0,0)` 的 `Control` 控件，`game node-screen-rect` 原先会把父空间坐标与已经包含平移的变换矩阵叠加两次（比如实际在 `(100,50)` 的控件返回 `canvas_rect` 位置 `(200,100)`）。把它返回的矩形直接喂给 `editor screenshot --coords canvas --region` 裁剪或 `--assert` 取色断言时，就会裁到错误区域。现在控件矩形以零原点局部尺寸参与全局变换，返回位置精确等于控件真实画布坐标；已在既有坐标单测里补了非原点控件和带偏移父容器下的子控件回归断言（测试方法总数不变），并在非单位缩放窗口下实机验证裁剪命中品红测试块主色。
3. **修复域命令下拼错或不存在的子命令名时错误返回退出码 0 的假成功**：以前在域父命令下输错子命令（例如 `godot-ai-cli script list` 或 `script totally-bogus-cmd-xyz`），命令行会打印一段帮助文本然后**退出码返回 0**——写在 `set -e` 脚本里会被当成成功静默放过。现在与根级未知命令行为统一：域下遇到不存在的子命令会在 stdout 返回标准错误信封（`error.code` 为 `USAGE_ERROR`）并以**退出码 1** 退出；而**不带参数的裸 `<domain>`**（以及 `-h`/`--help` 和具体子命令的 `-h`）照常打印帮助并返回 **0**，方便正常查看用法。已补 CLI 单元测试并在随包二进制上离线实测验证。

另外顺带修了一处帮助文本示例错误：`theme stylebox-override` 的 `--patch` 参数帮助示例原先写了扁平的 `corner_radius_top_left` 键（插件实际只接受 `corners` 等嵌套键，照抄示例会被 `INVALID_PARAMS` 拒绝），现已改为可直接运行的合法示例 `{"corners":{"top_left":0},"anti_aliasing":false}` 并在帮助里列明全部合法键——从 `-h` 里原样复制这段示例执行已实测返回 exit 0。

### 9. 本 fork 与上游的差异（刻意保持关闭项与不变的安全边界）

以下边界是 fork 的设计决定，**不是漏合并**：

- **零遥测（永久）**：`telemetry.gd` 整文件重写为 **21 个方法的 no-op**（方法名、参数类型、默认值与返回类型与上游 v4.6.2 全部 21 个公开方法对齐，比旧版 14 个补齐了 7 个，保证上游新调用点编译运行正常；其中 `record_pending_server_start_blocked` 兼容 1 参和 2 参调用，`retry_pending_opt_out` 按上游真实签名返回 `bool`）。任何事件都不缓存、不发送、不上报，只有清理本地遗留 EditorSettings 键的函数保留本地清理动作。上游 4.6.2 新增的服务启动受阻、更新尝试、HTTP 端口等遥测项在这里同样全部是 no-op；dock 里保留了一个永远不会打开的窗口内的遥测开关对象仅为兼容上游单元测试非空引用，切换它也不会发任何数据。
- **无编辑器内自更新**：`_update_manager` 从不构造（保持 `null`），更新横幅恒隐藏。插件更新只随 `godot-ai-cli` 发布版本走 `plugin install`（`update` 更新的是 CLI 二进制本身）。因此上游 4.6.1/4.6.2 关于多编辑器自更新、更新后临时端口接管和自更新横幅的改动在 fork 运行路径不可达。
- **禁用 MCP 客户端自动配置**：`configure_client`/`remove_client`/`check_client_status` 三条 `register_lazy` 源码保留在 `ForkConfig` 守卫文本块里（运行时不注册，所以二进制 `InternalOnly` 仍是这 3 项，插件↔CLI 命令奇偶校验通过），客户端配置 UI、漂移横幅、CTA、自动修复开关与 worker 全部关闭。上游 4.6.0–4.6.2 在客户端配置上做了大量改动（Clients & Tools 窗口改版、`Use With This Editor`、OpenCode 2.x 配置结构、Hermes 多行 YAML 保留注释、Windows 商店版 Claude Desktop 配置目录迁移等）：相关描述符与解析器代码按上游保留（能编译、纯函数单测照常跑），但 **fork 运行时不会去改写你电脑上 Claude Code、Codex 等工具的 MCP 配置**。如果你要的是上游原版那种自动配置 MCP 客户端、自动起 Python 服务的形态，本 fork 不是那个产品形态。
- **不拉起 Python/uv 服务端**：fork 默认走外部 daemon（Go daemon）模式，Python 服务端拉起入口被门禁拦截，只在找不到 CLI 二进制或版本不符的极端 dormant 回退分支保留上游可编译代码；正常使用 `launch`、插件自起 daemon 都走 `godot-ai-cli serve`。不碰编辑器全局 EditorSettings 的端口设置——每次 `launch` 把端口钉在工程自己的 `.godot/godot_ai_ports.json`（`stop` 在仍指向该 daemon 时删除钉值文件），`stop` 还会对 3.2.9 之前的旧全局 EditorSettings 遗留覆盖做字节级还原（还原前先确认对应编辑器已退出）。
- **握手与停止保护不变**：WS protocol **2**、HMAC capability 双向证明不变；插件握手附带 `launched_by` 标记区分是 CLI 拉起（`cli`）还是用户手动打开（`user`）。裸 `godot-ai-cli stop` 只退出 CLI 启动的编辑器并关闭 daemon，**你手动打开的编辑器会被保留**并列在 `kept_sessions` 里（`stop --all` 才会全部退出，`stop --session <id>` 只退指定那一个）。
- **fork 自有 11 个命令全部保留**：`project continue`、`project focus`、`node reset-property`、`resource set-property`、`resource spriteframes-from-sheet`、`resource spriteframes-add-animation`、`resource spriteframes-add-frame`、`resource spriteframes-list-frames`、`resource spriteframes-swap-frames`、`tileset add-physics-layer`、`tileset set-tile-collision`，外加 `$node` 引用赋值、场景磁盘过期告警、`$`→`__sn` eval 语法糖与 `--echo-prints` 等 fork 特性全部存活（合并后全插件 `godot-ai-cli fork patch` 标记从 241 增至 267，逐文件比较 0 个文件减少）。

## 安装与升级（含跨 4.4 → 4.6 必读）

### 新用户安装

1. 在本 release 页面下载对应平台的压缩包 `godot-ai-cli-0.2.0-beta.4-<os>-<arch>.zip`（`<os>` 为 `windows`/`linux`/`darwin`，`<arch>` 为 `amd64`/`arm64`，共 6 个平台包；每个 zip 根目录只有 `godot-ai-cli` 或 `godot-ai-cli.exe` 一个文件）。
2. 下载 `godot-ai-cli-0.2.0-beta.4-checksums.txt`（每行格式为 `<sha256>  <文件名>`），校验后解压。例如 Linux/macOS/Git Bash：
   `grep linux-amd64 godot-ai-cli-0.2.0-beta.4-checksums.txt | sha256sum -c -`
3. 解压后把二进制所在目录加入 PATH，或直接按完整路径调用，无需额外安装步骤。也可以用 skill 包里自带的首次安装脚本 `bash scripts/install.sh`（Linux/macOS/Git Bash）或 `powershell -ExecutionPolicy Bypass -File scripts/install.ps1`（Windows）安装——但**升级已有安装请用 `godot-ai-cli update`，不要重跑首装脚本**。
4. 需要给 Agent 配 skill 时，下载同一 release 的 `godot-ai-skill.zip`。**它的根目录直接就是 `SKILL.md`、`references/`、`scripts/`**（没有多套一层文件夹）。解压到目标 skills 目录下的 `godot-ai-skill/` 子目录，让路径形如 `<skills目录>/godot-ai-skill/SKILL.md`。

### 已有安装升级：三件套按顺序一起升

CLI 二进制、skill 文档和工程里的编辑器插件是一个整体，**不要只升级其中一个**：

1. **升级 CLI**：
   ```bash
   godot-ai-cli update --yes
   ```
   `update` 查询 GitHub Releases 时 **stable 和 prerelease 标签都算**，会校验 SHA256 后原地替换二进制；`--yes` 跳过交互确认——在没有终端的管道/Agent 环境里不加 `--yes` 不会静默升级，而是返回 `status: "cancelled"` 和提示，补上 `--yes` 再跑一次即可。（Windows 上正在运行的旧程序会先改名成 `.old` 留底，下次启动自动清理。）
2. **升级 skill 文件**：到**同一个 release tag（`v0.2.0-beta.4`）**下载 `godot-ai-skill.zip`，**先把旧的 skill 目录整个删掉再解压**，不要直接往旧目录覆盖拷贝（删目录才能清掉旧版残留文件）。解压后逐个确认目标位置存在 `SKILL.md`，并用 `godot-ai-cli -v` 确认新 CLI 二进制已经就位。
3. **升级每个工程的编辑器插件**：
   ```bash
   godot-ai-cli plugin status --project <你的工程目录>   # 只读预览当前版本与待写入计划
   godot-ai-cli plugin install --project <你的工程目录>  # 实际写入 4.6.3 插件
   ```

> ## ⚠️ 跨 `major.minor`（4.4.x → 4.6.x）必须完整退出并重启 Godot 编辑器
>
> - 握手要求插件和 daemon 的 `major.minor` **完全一致**。还在内存里跑 **4.4.x** 插件的旧编辑器会拒绝 **4.6** daemon 的握手，4.6 插件也会拒绝 4.4 的旧 daemon。
> - **只替换磁盘上的插件文件不够，`editor reload-plugin`、`filesystem scan` 或只重启 daemon 也不够**——编辑器进程内存里加载的旧 GDScript 不会因此换掉；`addons/godot_ai` 是软链接（symlink/junction）的工程同理，一样有缓存。
> - **正确操作顺序**：先停掉正在运行的游戏 → **完全退出 Godot 编辑器进程** → 执行 `godot-ai-cli plugin install --project <工程目录>` → **重新启动 Godot 编辑器**。
> - `plugin_stale` 补丁级漂移容忍只在**同一个 `major.minor`（4.6.x）内部**有效（例如 4.6.2 插件连 4.6.3 daemon 能连上并标记 `plugin_stale: true`）。即便补丁漂移能握手，编辑器内存里跑的还是旧代码，新命令会报 `UNKNOWN_COMMAND`，装新插件并重启编辑器后才会真正生效。
> - 如果升级后 `godot-ai-cli status` 一直显示 `sessions: []` 或 `recent_rejections` 里有版本拒绝/`probe_version_mismatch` 记录（注意看 `age_seconds`/`process_alive`/`superseded_by` 和顶层 `hint`：只有当前仍未恢复的记录才会让顶层提示重启编辑器），基本就是还有那台编辑器在跑旧代码——找到它完整退出重启即可。

**升级后自检三连**：

```bash
godot-ai-cli -v                              # 应看到 bundled plugin: godot-ai v4.6.3 和 plugin command coverage: 235 ops
godot-ai-cli plugin status --project <工程目录>  # installed / enabled / compatible / version_match 符合预期
godot-ai-cli status                          # 目标工程会话在线，且无新的版本拒绝记录
```

**端口默认值小提醒（来自上游 4.6.0 的变化）**：上游把插件在「没有任何端口配置时的兜底 HTTP 端口常量」从 `8000` 改成了 `8642`（WS 兜底仍是 `9500`）。对 fork 的正常用法**没有影响**：`godot-ai-cli launch` 会把端口（默认仍是 CLI 的 `8000`/`9500`，或你传的 `--http-port`/`--ws-port`）写进工程 `.godot/godot_ai_ports.json`，项目钉值文件优先级高于插件兜底常量，所以走 `launch` 的默认端口习惯不变、也不写全局 EditorSettings。但如果你是**手工直接打开 Godot 编辑器**、工程里又没有 `.godot/godot_ai_ports.json` 且 EditorSettings 里也没存过端口键，插件会往 `8642` 找而 Go daemon 默认监听 `8000`——手工开编辑器时建议统一通过 `godot-ai-cli launch`（或 `--attach`）启动，或显式指定一致的端口。

## 验证（只列本地已经真实跑完的结果）

以下数字均来自 2026-12-24 在合并后最终代码上的本地实跑（引擎 `4.7.2-stable (official)`），编辑器实机测试全部在隔离的 replay 车道（Lane 1–4，`demo` 物化插件副本、独立 `APPDATA`/`LOCALAPPDATA` 和独立端口）执行，没有使用工作区源 `demo/` 开编辑器。工作区外层的 `.replay-lanes/...` 证据路径只在本机存在，不随 GitHub 仓库分发。

### Go 单测、静态检查与交叉编译

- `go test ./... -count=1`：**exit 0**，**12 个包全部 `ok`**（bridge、capability、cli、daemon、daemonctl、godot、image、ops、pluginmeta、tilemapfile、update、plugin），另有 **5 个包无测试文件**。
- `gofmt -l .`：exit 0，输出 **0 行**。
- `go vet ./...`（Windows 默认）以及 `GOOS=linux`、`GOOS=darwin`、`GOOS=windows` 显式跨平台 `go vet ./...`：**全部 exit 0**。
- `CGO_ENABLED=0` 六目标交叉编译（`windows`/`linux`/`darwin` × `amd64`/`arm64`）：**全部 exit 0**。
- 命令奇偶校验 `TestPluginCommandParity` 与错误码奇偶校验 `TestErrorCodeParity` **未放宽任何规则**并全部通过（插件 223 条 `register_lazy` 与 235 个 typed op 加 3 个 `InternalOnly` 精确对应）。18 个新 op 的表驱动单测、参数合并与三态布尔单测、`TestEnablePathForm`（先红后绿）、`TestHandleStatusBearerOnlyContractForPluginProbe`（4 子测试）均 PASS。此外还新增了文档字符串契约单测 `TestDocStringsDoNotEmitSubCodeConstantNames`（先红后绿），锁定所有 op 的文档描述统一使用真实 `sub_code` wire 值、且 `editor eval` 文档描述为编辑器预编译语义。
- **明确未在本地跑的项目**：本机 `CGO_ENABLED=0` 且 PATH 中没有 gcc，本地跑 `go test -race` 会直接报 `go: -race requires cgo`（exit 2），所以**本地没有跑 `-race`**；GitHub CI 的 `-race` 与 release 流水线也要等代码和 tag 推送后才会真正执行，本说明**不提前声称它们已通过**。

### Pristine 两步全量测试与全声明方法覆盖（含最终修复后冻结二进制上的终测）

遵循上游 CI 的两步协议（先干净场景单跑 `instance_placement`，再打开主场景 `main.tscn` 跑全量 general）实测。下面列的是**冷启动回放修复全部落盘、二进制最终冻结之后**在干净隔离车道重新实跑的最终 pristine 数字：

- **第一步（干净场景、空 undo 历史单独跑 `instance_placement`）**：1 套件，**17/17 通过**，`failed=0`、`skipped=0`，**688 条断言**。单独跑通过的原因是该套件 `suite_setup` 硬性要求当前场景干净且 undo/redo 历史为空。
- **第二步（全量 general run）**：`suite_count=111`，`total=3677`（结果行数，`len(results)` 也是 3677），**`passed=3605`、`failed=0`、`skipped=72`、`assertions=25471`**（最终一轮耗时 44571ms），`load_errors` 为空（空数组按接口约定省略不输出）。`assertions` 比早先合并阶段首轮实测的 25453 多出恰好 **18** 条，正是因为上面给 `node-screen-rect` 既有测试函数补了 18 条非原点回归断言，而测试方法数一个没加。
- **终测覆盖与 skip 一致性复核**：静态按插件同一发现规则重数仍是 **111 个套件文件 / 111 个唯一套件名 / 3693 个 `func test_` 方法**；终测两步并集覆盖全部 **3693/3693** 个声明测试方法（`never_executed=[]`、`unexpected_executed=[]`）；终测 71 个逐用例 skip 的 `(套件, 用例)` 名单与最初基线 71 个名单**完全相同**（多 0 个、少 0 个）。
- **为什么声明 3693 个测试、general 显示 3677 行？** 静态按插件同一发现规则（递归找 `test_*.gd`，跳过隐藏目录、`.gdignore` 目录和链接目录）数到 **111 个唯一 `suite_name()` 套件、3693 个 `func test_` 方法**。在 general run 里排在前面的套件会在 `main.tscn` 留下 undo 记录，于是 `instance_placement` 的 17 个测试被 runner 用 **1 条 `<suite_setup>` 汇总跳过行**替代：`total = (3693 − 17) + 1 = 3677`，正好等于结果行数。两步合起来覆盖了全部 **3693 / 3693** 个声明测试方法，`never_executed` 为空，没有「被汇总行藏掉没跑到」的测试。

### Skip 账本（71 个逐用例 skip，与旧基线持平，没有靠 skip 藏失败）

general run 顶层 `skipped=72` = **71 个逐用例 skip + 1 个 `<suite_setup>` 汇总行**。其中 71 个逐用例 skip 与上一版（v4.4.2 同步基线实测的 71 个）**数量持平**，精确变动为 `71 + 12 + 1 − 13 = 71`：

- **`+12` 新增 fork 功能门禁条件 skip**（都有中文原因说明，跳过的是 fork 明确关闭的功能）：`dock` 5 个（客户端配置被 `mcp_client_config_disabled()` 关闭）+ `plugin_lifecycle` 7 个（自更新横幅被 `v4_self_update_disabled()` 关闭）。
- **`+1` 新增上游环境 skip**：`path_validator` 里 1 个场景路径测试需要文件 symlink，Windows 未开开发者模式时按环境条件跳过。
- **`−13` 上游把原本 headless 跳过的测试改成了真实断言，现在 13 个全部实际执行且通过**：`editor` 11 个截图用例（改为断言 headless 下返回正确的结构化拒绝错误）+ `game_helper` 2 个帧捕获用例。
- 另有 1 个 `dock` 的 dev 按钮显示测试只是跳过原因从「只在 dev checkout 有意义」变成了 fork 的 `external_daemon_mode`，**净增 0**。（这也解释了静态合并阶段初列的 13 个 ForkConfig 跳过点和最终实测净增 12 个的关系。）
- 当前 71 个逐用例 skip 按来源分 = **22 个 fork 门禁 skip**（`client_repair` 5 个 + `dock` 9 个 + `plugin_lifecycle` 8 个）+ **49 个平台/环境条件 skip**。其中 `client_repair` 单独跑为 **37 总 / 32 过 / 0 败 / 5 跳过 / 690 断言**（5 个跳过精确为历史保留的 4 个 worker 取消/重连用例 + 1 个设置开关 UI 用例，名单与旧基线完全一致）。

### 聚焦套件、eval 实机、端口与 handoff 专项

- 聚焦套件全部 `failed=0`、`load_errors` 为空：`node` 236/236、`instance_editing` 20/20（真实锁定实例防护断言未削弱）、`game_eval_errors` 80/80（修复了合并时一个布尔写反导致误跳过的辅助判断后，4 个被误跳过的真实测试恢复实跑并全部通过，未删改任何断言）、`game_helper` 83/83、`server_lifecycle` 102/102、`client_attach_config` 58/58、`client_job_owner` 12/12、`connection` 62/62、`dispatcher` 55/55（含 37 个运行时 lazy specs 全物化检查；该套件在紧跟 `editor` 跑时需要 4 秒排空前置测试产生的最长 2 秒 `debugger_break_scrape` 定时器，排空后同会话即全绿）、`clients` 380 总 / 363 过 / 17 跳过 / 0 失败、`editor` 252 总 / 249 过 / 3 个渲染环境条件跳过 / 0 失败、`port_resolver` 57 总 / 55 过 / 2 个系统环境跳过（纯 POSIX 用例和本机未装可选 `pwsh` 的用例）/ 0 失败。
- **eval 实机（headless 运行中的游戏）**：`return 1+1` 得 `2`，`$Camera3D.name` 返回真实节点名 `"Camera3D"`，`--echo-prints` 同时返回结果和 `print` 文本；含双引号的坏语法用 `--code-file` 发送 **0.069 秒**返回 `EVAL_COMPILE_ERROR` 且四个 `error.data` 关键字段齐全、游戏保持 `playing` 未进断点、下一条 `return 42` 立刻返回 `42`；游戏停止时 `--syntax-only` 正/负语法分别返回 `ok:true` 和 `EVAL_COMPILE_ERROR`；运行时 `null.foo` 报 `EVAL_RUNTIME_ERROR`（message 位置报包装脚本行 `gdscript://...gd:6`，未预减偏移；对应用户第 1 行，即用户行 = `N - 5`）后自动恢复、下一条 `return 3` 立即返回 `3`。
- **RS-078 Windows 端口监听回归**：4 个关键用例连跑 **3 轮全部 3/3 非跳过通过**（netstat 看见活监听、占用端口正确报占用、WS 端口被占时 launch 前阻断、外部监听残留时停止已退出进程不误杀），free/UNKNOWN/wildcard/畸形 TCP 行等对照断言同步通过。
- **RS-079 自更新交接测试（fork 同步改造）3 轮**：每轮均为 `total=52, passed=44, failed=0, skipped=8, assertions=221`，目标用例 `test_post_update_handoff_retry_is_amber_only_while_scheduled` 3/3 非跳过且每轮恰好 **17 条断言**通过。
- **插件不经 `launch` 自起 Go daemon**：在钉好项目端口的干净隔离车道直接启动编辑器，插件自己拉起 Go daemon，约 **11 秒**内完成连接进入 `ready`，日志中 `stop grant`、`process_authority_mismatch`、`server start blocked` 出现次数均为 **0**。

### 新命令、新参数与扫描写保护实机（窗口化 + headless）

全部 18 个新命令、4 个截图新参数、`ScanSettleTracker` 导入窗口写保护都做了正向与负向实机调用，全部符合预期（`tools/regression-scenarios.md` 本地登记为 RS-081～RS-091）：

- 场景继承/实例放置、MultiMesh 写入与回读、Bezier/音频轨道写入回读、交互式音频创建/读取/预览切换往返、相机视锥 `contained`/`outside(right)` 分类、CSG 烘焙产物 `.tres` 重新加载为 `ArrayMesh` 均正路径通过；互斥参数、越界 `limit`、重复路径覆盖、错误变换类型、非根 CSG 节点、未播放预览就切歌等负路径全部按设计错误码拒绝。
- 截图 `--render-mode unshaded` 与正常模式截图像素差异达 **55.04%**（逐像素解码比对，排除拿旧缓存图糊弄）；`--show-grid`/`--show-gizmos` 显式 `true/false` 生效；`--orthographic-view top` 对普通 Mesh 节点和 Camera3D 目标都成功；所有覆盖截图跑完后 `editor viewport-overlays` 读数与截图前**逐项完全一致**。
- `type-text "Hello中文" --submit` 内层 `data.sent=true`、`characters_typed=7`、`events_sent=16`，游戏内 `LineEdit.text` 回读精确等于 `Hello中文`；`input-key --unicode 65` 和 `--unicode 中` 均正常输入；多字符 `--unicode ab`、代理项码点、越界码点等 4 类插件拒绝全部验证为 **exit 0 但 `data.sent=false`**，CLI 条件必填负路径验证为 exit 1 `INVALID_PARAMS`。
- `game profiler-start` → `status` → `get`（拿到真实 `_process` 等热点函数统计）→ `stop`（约 378 帧样本保留）→ 再次 `stop` 幂等闭环通过。
- `ScanSettleTracker` 在扫描后短时间内可稳定轮询到 `readiness="importing"` 样本，随后自动恢复 `ready`；并发写场景属性被 Go bridge 有界保持约 0.571 秒后成功执行，未与导入竞争；超过保持上限的持续导入按 `EDITOR_IMPORTING`（`retryable: true`）拒绝。

### Smoke 测试复跑与冷启动回归回放结果

- **修复后冻结二进制上的隔离 `script/smoke-e2e.sh` 复跑**：`script/smoke-e2e.sh`（基线钉值为 111 套件 / 3677 结果行）在全部回放后修复落盘、最终二进制冻结之后，又在完全隔离的环境（临时物化工程副本、独立 `APPDATA`/`LOCALAPPDATA`、独立临时端口 `18403`/`19903`）完整重跑了一遍，结果为 **exit code 0、`PASS=11 FAIL=0`**：
  - 脚本内全量测试行实测为 `OK suites=111 total=3677 passed=3605 skipped=72`（0 失败）；
  - headless 截图探针按脚本内建预期 `SKIP`（headless 无渲染视口），`stop` 返回 `status:"stopped"`；
  - `settings byte-identical` 检查真实通过（SHA 前后相等）。如实说明一个环境细节：全新空白的隔离 `APPDATA` 首次启动 Godot 时，引擎自己会把含 `$APPDATA` 绝对路径的 `debug_keystore` 路径写进配置、插件首轮测试也会首次写入默认设置键，直接跑首轮会出现引擎自身的键变化；验证成员在同一隔离 `APPDATA` 上先让引擎正常预热到稳态后再原样跑门禁脚本，字节一致性检查即真实通过（前后配置副本均留存备查），**全程没有改动用户全局 EditorSettings**（全局配置文件 SHA-256 仍为基线 `65f8863f…`）。测试结束后临时端口全部释放、无残留进程，临时工程目录已删除，脚本自建的临时二进制也没有覆盖冻结的 `dist`。
- **多工程并发 smoke（`script/smoke-concurrent.sh`）**：在本轮集成阶段已在隔离车道的第二组端口实跑通过（**exit code 0、`PASS=16 FAIL=0`**：双独立编辑器 PID、按会话路由互不串台、`stop --session` 只停指定工程、指定工程重启、完整停止无残留进程全部通过）；本轮修复集中在坐标矩形与 `plugin install` 提示过滤，未改动会话并发路由逻辑。
- **本地回归场景登记表自跑记录**：本地回归登记表（属工作区本地机制文件，按规则**不提交**进 `godot-ai-cli` 仓库、不上 GitHub）在同步阶段新增 `RS-081`～`RS-094`（14 条）并更新 `RS-012`、`RS-014`、`RS-070`～`RS-080`（13 条），共 27 条在登记阶段全部自跑通过（27/27 PASS）且发布 Steps 命令块与自跑脚本逐行一致。随后为了让这张登记表本身达到「冷启动外部视角」标准，又做了一轮全表结构化清理（场景参数化 `-Lane`、去掉 Prereq 里重建 `dist` 的旧指引、去掉硬编码端口字面量、修复章节围栏残行、核对全部 `Unit test` Go 命令真实命中非空测试并 exit 0），全部修改条目再次自跑通过。

#### 独立冷启动多车道回放与最终补验结果（已完成）

这一轮**不是**登记成员自己跑自己的脚本，而是另外安排了 **6 个互不相同的全新冷启动回放成员**（各自零共享开发上下文，按并发规程分波并行、各占独立隔离环境或离线环境）按同一份登记表独立执行：

- **覆盖完整性**：整张登记表共 **93 个顶层章节**，涵盖 **`RS-001`～`RS-094` 全部 94 个编号**（`RS-006` 与 `RS-005` 同章，在回放结果里单列为一个判定项）。程序化工整核对 6 份回放报告的判定项编号：合计 **94 个互不相同的编号，94/94 全覆盖，遗漏列表为空、重复为空**。
- **各组记录的最终判定统计**（按各组报告里保存的顶层判定字段汇总；首轮失败项在组内按规程做过干净隔离复跑，期间修正过场景文本的也已记录新版复跑结果；所有首轮旧失败都完整保留在各报告嵌套字段里，没有删改历史）：

| 回放分组 | 判定项数（顶层章节口径） | 顶层记录 PASS | 顶层记录 FAIL | 说明 |
|---|---|---:|---:|---|
| 离线组（`R-OFF`） | 15 | 15 | 0 | 15/15 全 PASS；其中 `RS-068`（Flatpak 边界条目）在 Windows 宿主上按其自身判据通过 Windows 静态断言、Flatpak 专属步骤按判据标记 `N/A` 不计失败，条目判定为 PASS。 |
| 双车道并发组（`R-DUAL`） | 1（`RS-023`） | 1 | 0 | `RS-023` PASS（两台编辑器并发在线 `ready`、端口与插件目录隔离）。首次 shell 调用曾因控制台默认 GBK 编码让 PowerShell 输出被按 UTF-8 解码而报错，切到 UTF-8 控制台后原样 Steps 全绿通过。 |
| 车道 1 组（`R-L1`） | 19 | 17 | 2 | 顶层 FAIL 为 `RS-050`、`RS-054`（首次与干净车道隔离复跑均稳定失败，后审计为场景断言/夹具顺序过期，非产品 bug，修正后已在最终二进制上复跑 PASS，见下）。`RS-082` 顶层 PASS。 |
| 车道 2 组（`R-L2`） | 20 | 18 | 2 | 顶层 FAIL 为 `RS-040`、`RS-052`（两条都是抓到的**真实产品 bug**，已修复并复验 PASS）。`RS-028`、`RS-043` 当前顶层已记录为 **PASS**（更新场景文本后的复跑通过；旧文本首轮失败保留在嵌套历史字段里，属已披露历史而非额外 FAIL）。 |
| 车道 3 组（`R-L3`） | 20 判定项（19 个顶层章节） | 20（对应 19/19 章节全过） | 0 | `RS-005` 与拆列的 `RS-006` 各自判定均为 PASS，其余全部 PASS。 |
| 车道 4 组（`R-L4`） | 19 | 18 | 1 | 顶层 FAIL 仅 `RS-058`。`RS-021`、`RS-022`、`RS-030` 首次执行因回放脚本自身的字符串匹配笔误（如对列对齐多空格的 `-v` 输出做单个空格字面匹配）或路径分隔符字符串断言失败，干净隔离复跑已全部 PASS 判顶层 PASS，首次记录一并保留备查。 |
| **合计** | **94**（覆盖 94 个编号） | **89** | **5** | 顶层记录的 5 条 FAIL 全部在已审计编号内，**白名单之外没有任何未审计 FAIL、漏跑或阻断项**。 |

- **首轮失败白名单账目核对结论**：经逐条审计确认的已知首轮失败白名单为 7 个编号——`RS-050`、`RS-054`、`RS-028`、`RS-052`、`RS-040`、`RS-043`、`RS-058`。其中 `RS-028` 与 `RS-043` 在报告里的**当前顶层判定已经是 PASS**（旧文本首轮失败存在嵌套历史字段），其余 5 个顶层 `FAIL` 全部落在这 7 个白名单编号内。本说明撰写前已用程序逐条核验：**除该白名单外没有任何一个编号的顶层判定为 `FAIL` 或未跑/阻断**。
- **白名单内每一条的最终审计定性与闭合实测结果**（全部已在最终随包二进制或修正后的场景文本上拿到 PASS，没有未闭合项）：
  - `RS-052`（`game node-screen-rect` 位置翻倍）：**真实插件 bug**，已修复。最终冻结二进制上窗口化实测复验 **PASS（14/14 检查）**——非单位缩放（约 1.6667）下非原点控件返回 `canvas_rect=[100,50,80,60]` 不再翻倍，截图 `image_region` 与公式精确相等，主色断言命中品红控件色，`screenshot_coords` 套件 15/15 通过。
  - `RS-040`（`plugin install` 死 PID 历史拒绝假告警）：**真实 CLI bug**，已修复。最终冻结二进制上实测复验 **PASS（12/12 检查）**——第 4 步旧 3.2.10 编辑器**还活着**时 `plugin install` 照常给出 `PROJECT_PLUGIN_MISMATCH` 告警；第 5 步关掉该旧编辑器、启动新 4.6.3 编辑器到 `ready` 后再跑 `plugin install`，返回里**没有 `warning`、也没有 `in_memory_plugin` 键**。
  - `RS-028`（旧场景断言还停留在早期语法错误会把游戏打进断点、带 `game_status_before_continue` 字段的预期）：**场景文本过期**。更新为当前预编译契约后复跑 **PASS**（车道 2 组报告顶层已为 PASS，当前文本首轮 10/10 检查通过；此外在最终冻结二进制上又专项复跑 **9/9 检查 PASS**——`game_eval_errors` 套件 80/80 通过，坏语法约 0.075 秒返回 `EVAL_COMPILE_ERROR`，不执行 `project continue` 紧接 `return 1+1` 立即返回 `2`）。
  - `RS-043`（旧场景把升级后 daemon 版本号硬编码写死为早期版本的 `4.2.5` 字面）：**字面预期过期**。改为从当前 CLI 动态读取版本后，在车道 2 报告顶层已为 **PASS**（新版首轮 7/7 检查通过），并在最终冻结二进制上补跑 **PASS（16/16 断言）**。
  - `RS-050`（旧步骤把源码行前缀大纲扫描 `script find-symbols` 当成编译器，期望它对坏函数体返回非零；而真正的 patch 接口已正确返回 `reload_reason:"parse_error"` 与错误级诊断，回归核心断言本来就全过）：**步骤交叉验证写法不当**。把真语法错误验证改为 `Godot --check-only --script` 非零退出且含 `Parse Error`、同时确认大纲扫描仍列出 `probe` 函数后，在最终冻结二进制上重跑 **PASS（16/16 断言，外加 3 条指定 GDScript 单测全部非跳过通过）**。
  - `RS-054`（旧步骤在已经把测试工程插件版本号改成旧值之后，才做空转对照去断言「插件版本与内置版本完全一致」，夹具顺序自相矛盾；四个方向回归核心当时本就全过）：**夹具顺序问题**。把未改插件前的基线检查放在改版本号之前后，在最终冻结二进制上窗口化重跑 **PASS（25/25 断言，另 11 个隔离环境 Go 聚焦单测也全部通过）**，测后工程内插件配置已恢复原样。
  - `RS-058`（步骤 5 期望 `-h` 里出现只写在目录文档 `DocNote` 中的说明文字，且连带发现上面提到的 `--patch` 帮助示例键名错误；第 6 步又因为没切回主场景 `main.tscn` 就在 `Control` 根场景下跑硬编码 `/Main` 的 `theme` 套件而多挂了 4 条——`--fresh` 核心功能本身两轮全过、在干净主场景下 `theme` 套件本来就 58/58）：**场景文案/顺序问题 + 帮助示例 bug**。帮助示例已修、场景顺序已改，在最终冻结二进制上复验 **PASS（9/9 检查）**——照抄 `-h` 里的 `--patch` 示例 JSON 执行返回 exit 0，切回 `main.tscn` 后 `theme` 套件 **58/58 全过（0 失败）**，文档覆盖门禁也全绿通过。
  - 顺带说明两个**非 FAIL** 的条目：`RS-082` 顶层本来就是 PASS（场景脚本两轮 exit 0 通过；只是测试驱动脚本把 `Unit test` 括号里的简称 `(multimesh)` 误当成了套件名去跑，实际套件名 `multimesh_instances` 实测 17/17 全过，已注明）；`RS-068` 按条目自身判据在 Windows 下走非 Flatpak 分支判 PASS（Flatpak 路径分歧仍如实列在下方「已知边界」，并未宣称修复）。
- **补验额外覆盖的两条 `4.6.2` 补丁版本邻居分支（全 PASS）**：原有场景里有部分夹具二进制版本较老（低于 4.6），为把「同一 `4.6` 系列内的补丁版本邻居」两条分支也在最终冻结二进制上真实跑一遍，补验成员用 Go 的 `-overlay` 机制在**独立临时目录**里构建了一个仅把内置插件元数据版本号标为 `4.6.2` 的测试用二进制（不改仓库源文件，也不碰冻结的 `dist`），实测：
  - **补丁漂移自动采用分支（10/10 断言 PASS）**：当端口上跑的是 `4.6.2` daemon、用 `4.6.3` 的 CLI 执行 `launch` 时，CLI 不会报 `DAEMON_MISMATCH`，而是直接采用这个同 `major.minor` 的旧补丁版 daemon 并保留其进程不杀不换（daemon PID 前后不变、版本仍是 `4.6.2`），复用原编辑器会话返回 `status:"ready"`，同时给出精确警告提醒旧 daemon 还在跑旧代码、可用 `--upgrade-daemon` 切换（警告原文含 `adopted daemon runs version 4.6.2 (this CLI bundles 4.6.3)` 与 `relaunch with --upgrade-daemon`）。
  - **兼容插件随 daemon 升级自动重连分支（12/12 断言 PASS）**：在 daemon 升级场景中验证了**兼容插件保留原编辑器进程（PID 前后不变）自动重连回 ready**——窗口化编辑器进程号不变，旧 `4.6.2` daemon 关闭、`4.6.3` 新 daemon 接管原端口，命令返回 `status:"ready"`、不新拉编辑器，随后查编辑器状态 `readiness` 为 `ready`，警告中说明保留了 1 个运行中的编辑器；同时也验证了**未重连场景下如实返回 `editor_reconnected:false` 并给出重启指引**的分支（在另一场景里实测到 `status:"ok"` 且明确返回 `editor_reconnected:false` 和两步重启指引）。
- **本地 Go 静态门禁在最终修复与冻结二进制对应源码上全绿**：`go test ./... -count=1` 全部通过（12 个测试包 `ok`、5 个无测试文件包，0 失败）、`gofmt -l .` 无输出（0 行）、四个目标（本机 Windows 及 linux/darwin/windows）`go vet` 全过、`CGO_ENABLED=0` 六平台交叉编译全过（交叉编译产物只放独立临时目录），双 `skill-ops-count.sh --check` 与 `tools/check-doc-coverage.sh`（11 项 `ok:`）全部 exit 0。本文定稿后又复跑了双 `--check` 与 `tools/check-doc-coverage.sh`，同样全部 exit 0、11 项全绿，且与最终冻结 `dist` 的目录生成结果逐字节一致。
- **仍然保留、不提前声称的边界**：本机环境 `CGO_ENABLED=0` 且没有 gcc，本地**没有运行 `go test -race`**；GitHub Actions CI（含 `-race` 与各平台矩阵）和 GitHub Release 打包发布流水线（含发布用 Linux 二进制对 skill 包的 R-8a/R-8b 计数断言与 8 个资产发布）**都要等代码 push 和 tag 推送后才会在线运行，本说明不预先声称其结果**。代码层面的独立复审与最终放行核对、以及精确分批提交和推送 tag，均按发布流程在后续执行，本文只陈述上述已经真实完成的测试与回放结果。

## 已知边界与未纳入内容

- **上游未发布的 `main` 最新提交（`2e4e5605`，PR #1440）未并入**：本次严格对齐上游正式 release tag **v4.6.2**（`a41fa126...`）。`main` 与 v4.6.2 相比，插件目录只差 `plugin.gd` 和 `telemetry.gd` 里的「服务启动受阻自动恢复」遥测记账——而 fork 遥测已整体禁用为 no-op，对 fork 没有任何功能差别；#1440 的另一部分「文件系统互斥队列」写在上游 Python 服务端 `src/` 里，fork 用的是 Go daemon、根本不跑 Python 服务端，因此不适用。等上游发布包含它的正式 tag 时再随下一次同步评估。
- **Flatpak 下 `HOST_XDG_CONFIG_HOME` 路径分歧仍未修（历史遗留，RS-068）**：Linux Flatpak 沙箱共享宿主机配置目录时，插件按 `HOST_XDG_CONFIG_HOME` 找 capability 文件，而 Go daemon 仍读沙箱内的 `XDG_CONFIG_HOME`（Go 端尚不识别 `HOST_XDG_CONFIG_HOME`），两边可能互相找不到对方的记录文件。Windows 完全不受影响（两边都用 `%LOCALAPPDATA%\godot-ai\capabilities`）。修正 Go 端目录解析是一个独立需求，本次不冒充已解决。
- **历史 `fork patch` 标记覆盖不均的遗留问题仍在（RS-069）**：虽然本轮标准标记从 241 增到 267、没有任何文件标记数减少，且三方合并文件做了函数级归属核对，但部分历史 fork 改动仍使用短式中文注释或裸中文说明而没有标准标记。做同步审计时仍需按文件和具体代码块核对，不能只靠 grep 标记数量下结论。
- **上游 Python 服务端专属的错误附加字段不在 Go daemon 路径里**：上游 #1418 提到的「遇到节点/属性不存在或编辑器正忙时，建议先跑只读检查」的结构化建议字段 `error.data.next_call`（带 MCP 工具名 `scene_get_hierarchy`/`node_get_properties`），是在上游 **Python 服务端**（`src/godot_ai/` 的 `client.py` 和 `_readiness.py`）里拼出来的，上游插件目录里并没有这段逻辑，所以 fork 的 Go daemon 不会生成 `next_call`。fork 给你的是插件和 Go 写门禁已经提供的 `sub_code`、`retryable`（文件系统用 `outcome`/`retry_safe`）以及 `hint` 恢复提示字符串、`node set-property` 的 `data.warnings`（同样 Python 服务端的请求过载熔断附加字段和诊断计数提示也不属于 Go 路径）。
- **`project.godot` 里「升级前就已经存在的双 `enabled` 项」不会被自动删改**：本次修复（BUG-002）保证在已按标准路径 `"res://addons/godot_ai/plugin.cfg"` 启用时**绝不再追加**短名、保持原文件字节不动，但不会擅自重写一个本来就脏的双项文件。如果你的工程以前被旧版本写成了 `enabled=PackedStringArray("res://addons/godot_ai/plugin.cfg", "godot_ai")`，请手动删掉多余的 `"godot_ai"` 保留标准路径那一项即可（以后 `plugin install`/`launch` 都不会再把它加回来）。
- **`[write]` 写门禁在导入中的具体时序**：生成的 `commands.md` 通用约定行用一句话概括为「编辑器在 importing 或 playing 时写操作返回 `EDITOR_NOT_READY`」；在 importing 场景下 Go bridge 的实际策略是先每 500ms 重探并有界保持（上限约 8 秒），短导入在保持期内结束后写操作直接成功执行，只有持续导入超过保持上限才返回 `EDITOR_NOT_READY`（`sub_code` 为 `EDITOR_IMPORTING`、`retryable: true`）。
- **端口兜底常量差异（再强调一次场景）**：上游 4.6.0 将插件无配置时的裸兜底 HTTP 端口常量改为 `8642`；正常 `godot-ai-cli launch` 用项目钉值文件钉在 8000/9500 不受影响，但「手工裸开编辑器、无项目钉值文件、无 EditorSettings 端口键」的场景下插件兜底会找 8642，请按「安装与升级」一节统一经 `launch` 启动。
- **其它既有边界维持原状**：Windows 端口 bind-gate 兜底不夸大为「任何对 netstat 完全不可见的 wildcard 监听都绝不会漏判」，监听状态不可知（UNKNOWN）时继续失败关闭；资源 staged 替换在 Windows 上仍非崩溃原子；`update --zip` 手动离线包升级会校验文件名在 checksums 里且哈希匹配，但不会额外检查 zip 内部架构是否与当前机器一致，请下载对应平台的包。
- **本机已安装 skill 与其它工程不自动替换**：按本次同步的锁定范围，只更新仓库源 skill、仓库内 `skill/` 快照、Release 的 `godot-ai-skill.zip` 以及本工作区的测试副本，**不会自动替换本机已安装到各 Agent 目录下的 skill 副本，也不会改动其它工程里已装好的插件**。你本地如果手动安装了 skill，请按上面「升级 skill 文件」步骤用本 release 的 `godot-ai-skill.zip` 更新。
