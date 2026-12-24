# godot-ai-cli

[English](README.md) | **简体中文**

[![CI](https://github.com/mimajiushi/godot-ai-cli/actions/workflows/ci.yml/badge.svg)](https://github.com/mimajiushi/godot-ai-cli/actions/workflows/ci.yml)
[![Release](https://github.com/mimajiushi/godot-ai-cli/actions/workflows/release.yml/badge.svg)](https://github.com/mimajiushi/godot-ai-cli/actions/workflows/release.yml)
[![Go version](https://img.shields.io/github/go-mod/go-version/mimajiushi/godot-ai-cli)](go.mod)
[![License: MIT](https://img.shields.io/github/license/mimajiushi/godot-ai-cli)](LICENSE)

从命令行驱动一个正在运行的 [Godot](https://godotengine.org/) 编辑器——无需 MCP。

`godot-ai-cli` 是一个单文件 Go CLI，通过内置的 `godot_ai` 编辑器插件
（fork 自 [hi-godot/godot-ai](https://github.com/hi-godot/godot-ai)，MIT）工作。
它会把插件安装进你的工程、自行启动编辑器（有界面或 headless），并把每一项编辑器操作——
场景、节点、脚本、信号、UI、材质、动画、粒子、相机、环境、TileMap、测试、截图等——
都暴露为打印 JSON 的普通子命令。任何能执行 shell 命令的 Agent 都能驱动 Godot。

- **支持的 Godot：** 4.7+（仅 4.x 线——4.5/4.6 与 5.x 在 launch 处拒绝），标准版或 .NET（Mono）版均可
- **支持的平台：** Windows、macOS、Linux（amd64 与 arm64）

## 安装

### 下载发布产物（推荐）

每个 [GitHub release](https://github.com/mimajiushi/godot-ai-cli/releases) 都附带
Windows、macOS、Linux（amd64 与 arm64）的预编译二进制。下载对应平台的
`godot-ai-cli-<版本>-<系统>-<架构>.zip`，用 `godot-ai-cli-<版本>-checksums.txt`
校验（`sha256sum -c`；只下载了单个 zip 时用 `grep <系统>-<架构>
godot-ai-cli-<版本>-checksums.txt | sha256sum -c -`），解压后把
`godot-ai-cli`（Windows 为 `godot-ai-cli.exe`）放入 PATH；也可以不安装，直接用
完整路径调用解压出的二进制。

### Skill 安装脚本

随附的 Agent skill（`skill/` 目录，也以 `godot-ai-skill.zip` 附在每个 release 中）
自带各平台安装脚本：解析最新 release、下载并校验对应 zip、完成安装：

```bash
bash scripts/install.sh                                       # Linux / macOS / Git Bash
powershell -ExecutionPolicy Bypass -File scripts/install.ps1  # Windows
```

### 从源码构建

需要 Go（工具链版本见 `go.mod`）：

```bash
git clone https://github.com/mimajiushi/godot-ai-cli.git
cd godot-ai-cli
go build -o godot-ai-cli ./cmd/godot-ai-cli  # Windows 为 godot-ai-cli.exe
```

## 快速上手

```bash
# 先预览 launch 会往工程里写什么（一个字节都不写）
godot-ai-cli launch --project /path/to/project --dry-run

# 把插件装进工程、启动编辑器并等待就绪
godot-ai-cli launch --project /path/to/project

# 驱动编辑器
godot-ai-cli status
godot-ai-cli scene create --path res://main.tscn --root-type Node2D --root-name Main
#（或打开已有场景：godot-ai-cli scene open --path res://your_scene.tscn）
godot-ai-cli scene get-hierarchy
godot-ai-cli node create --type Camera2D --name MainCamera --parent-path /Main

# 运行工程的 GDScript 测试套件
godot-ai-cli test run
```

`launch --dry-run` 打印插件写入计划（会新建/覆盖哪些文件、是否要在
`project.godot` 里启用、其中多少是 git 跟踪的），既不探测 Godot、不启 daemon、
也不打开编辑器。`launch --no-plugin-upgrade` 在版本不匹配时直接失败
（`PLUGIN_VERSION_MISMATCH`），而不是改写受版本控制的 `addons/godot_ai`；
`plugin status --project <dir>` 随时只读地回答同一组问题。

`editor eval` 的 GDScript 只能从 `--code` / `--code-file` / `--code-stdin` /
`--code-b64` 中的**一个**来源传入；后三条通道存在的原因是 shell 会吞引号
（Windows PowerShell 5.1 会把 `--code` 里的 `"` 从参数中剥掉）。运行中游戏上
执行 `eval` 时，语法错误现在会**先在编辑器进程预编译**（上游 v4.6.2
`EvalCompileProbe`，与游戏运行时共用同一份 `EvalScript` 包装模板，因此
`$Player.position` 这类 `$Node` 引用在预编译与实际执行中都生效）：语法错误
约 0.069 秒即快速返回 `EVAL_COMPILE_ERROR`，`error.data` 带 `code_echo`、
`parse_errors`（`{text, path, line}` 字典数组，最多 5 条）、`hint` 与
`game_status`——**不会把游戏卡进 debugger 断点、不会冻结游戏**，也不需要
`project continue`。通过预编译但在游戏内运行时报错（`EVAL_RUNTIME_ERROR`）的
代码仍会自动恢复其绑定的 debugger 会话；你自己设的业务断点仍可用
`project continue` 恢复。`--syntax-only` 仍在编辑器内只做编译检查、不执行
代码且游戏未运行时也可用；`--echo-prints` 把本次 `print` 输出放进 `data.prints`
（传了 `--echo-prints` 时错误路径放在 `error.data.prints`）。

Git Bash 注意：MSYS 会把 `/Main` 这类绝对节点路径改写成 Windows 路径——涉及
此类参数的命令请加 `MSYS_NO_PATHCONV=1` 前缀。

每个命令与子命令都支持 `-h` / `--help`。`godot-ai-cli -v` 会打印 CLI 版本、
支持的 Godot 版本范围以及内置插件（godot-ai）版本。`godot-ai-cli update`
会检查 GitHub Releases 并提供原地更新。

## 接入你自己的工程

- **前提：** 一个 Godot **4.7+** 工程（包含 `project.godot` 的目录）。动手前先跑
  `godot-ai-cli -v`——它会打印支持的 Godot 版本范围，以及工程将被对齐到的内置插件版本。
- **Godot 二进制：** `launch` 依次从 `--godot` 参数、`GODOT_BIN` 环境变量、
  `godot use` 保存的默认路径、PATH、各系统常见安装位置查找编辑器。Godot 不在这些
  位置时，用 `godot-ai-cli godot use /path/to/godot` 保存一次（写入用户配置目录，
  长期生效），或每次显式指定：`launch --project . --godot /path/to/godot`。
- **启动前先检查：** `godot-ai-cli godot detect` 会从同样的来源探测并打印每个候选
  二进制的版本与兼容性（Godot 不在 PATH 时用
  `GODOT_BIN=/path/to/godot godot-ai-cli godot detect`）。
- **`launch` 会改动你的工程：** 内置插件会被复制到 `addons/godot_ai/`、在
  `project.godot` 中启用，并注册一个小型运行时 autoload（`_mcp_game_helper`，
  用于驱动运行中的游戏）。这些改动都可以安全提交；导出插件会在导出包中自动剥离
  该 helper，不会随构建发布。如果工程里已装过上游 hi-godot/godot-ai 插件，
  `launch` 会原地升级为内置的 fork 版本（不再使用 Python 后端）。只想对齐插件版本、
  不启动编辑器时，单独运行 `plugin install --project <dir>`。
  `plugin status --project <dir>` 会只读地报告工程插件版本、内置版本、`compatible`
  （major.minor 是否相同）、是否已启用，以及待写入清单；`launch --no-plugin-upgrade`
  在版本不匹配时直接以 `PLUGIN_VERSION_MISMATCH` 拒绝改写（并返回同一份清单），
  免得把受版本控制的 addon 目录弄脏。
- **CI / 无显示环境：** 加 `--headless`。依赖视口的操作（截图）需要有界面的编辑器。
- **同时开多个工程：** 让每个工程共用同一个 daemon（相同端口）。每次 launch 都会把
  该工程的编辑器作为一个新会话打开并置为活动；操作默认落在活动会话——用
  `session activate <id>` 或操作的 `--session` 标志切换目标工程，用
  `stop --session <id>` 只结束一个工程（裸 `stop` 退出由 CLI 启动的编辑器并关闭
  daemon，保留你手动打开的编辑器并列入 `kept_sessions`；`stop --all` 才会退出全部会话）。
  自定义端口（`--http-port`/`--ws-port`）会拉起独立的第二个 daemon；自 3.2.9 起，
  每次 launch 把端口钉在工程自己的 `.godot/godot_ai_ports.json` 里（插件按
  工程文件 > EditorSettings > 默认值 的顺序解析），多个自定义端口 daemon 可以并排
  共存，不再改写全局共享的 EditorSettings。若同工程的编辑器已经连着另一个
  daemon，launch 会以 `EDITOR_ALREADY_OPEN` 拒绝双开——用 `--http-port <端口>`
  接入该 daemon 复用会话，或用 `launch --upgrade-daemon` 原地迁移旧 daemon
  （只关旧 daemon、不退出任何编辑器，兼容插件会自动重连）。
- **关闭：** `godot-ai-cli stop` 会让 CLI 启动的编辑器退出并停止 daemon（`--session <id>` 只退一个；加 `--all` 连同手动打开的编辑器一起退出）。

### 给 Agent 装 skill

每个 release 还附带 `godot-ai-skill.zip`——一个开箱即用的 Agent skill，内含完整命令
清单、端到端操作手册、错误恢复指南，以及 CLI 安装脚本。把 zip 解压到 Agent 的 skills
目录下的新文件夹中，让 `SKILL.md` 位于 `<skills目录>/godot-ai-skill/SKILL.md`
（例如 `~/.claude/skills/godot-ai-skill/SKILL.md`），Agent 即可获得这些指引。

## 工作原理

```
agent / shell
    |  godot-ai-cli <subcommand>  ->  stdout 输出一个 JSON 对象
    v
+--------------+   HTTP 127.0.0.1:8000    +-------------------------+
|     CLI      | -----------------------> |  daemon（`serve`，即    |
+--------------+                          |  `launch` 拉起的后端）  |
                                          +-----------+-------------+
                                                      | WebSocket 127.0.0.1:9500
                                                      v
                                          +-------------------------+
                                          | godot_ai 编辑器插件     | --> 运行中的 Godot 编辑器
                                          +-------------------------+
```

一条 `godot-ai-cli launch` 即可完成：把内置插件装进工程、拉起 daemon、打开编辑器、
等待插件握手。此后每个子命令都是发给 daemon 的一次轻量 HTTP 调用，daemon 再经
WebSocket 桥转发给编辑器内的插件。全部通信仅限本机回环。拓扑、报文信封与门控
规则详见 [docs/architecture.md](docs/architecture.md)。

## 命令面

随包 fork 插件 **4.6.3**（fork 自上游 **v4.6.2**）配套 **29 个 op 域、共 235 个
typed 编辑器操作（op）**：`editor`、`scene`、`node`、`script`、`project`、`test`、
`animation`、`material`、`audio`、`particle`、`camera`、`signal`、`input-map`、
`game`、`autoload`、`filesystem`、`navigation`、`shader`、`visual-shader`、`theme`、
`ui`、`resource`、`api`、`tilemap`、`tileset`、`gridmap`、`csg`、`batch`、`logs`。
直接问二进制要实时清单：

```bash
godot-ai-cli commands                    # 文本清单（29 个 ## <domain> 分组）
godot-ai-cli commands --json --domain node
godot-ai-cli <domain> <op> -h            # 每个操作的参数、超时、写门控
```

带文字约定与逐条 `DocNote` / `ResponseNote` 契约的同一份清单在
[skill/references/commands.md](skill/references/commands.md)（由
`godot-ai-cli commands --format md` 机械生成）。根命令树里还有两个不对应 typed
插件 op 的纯 CLI 分组——`session`（`session list` / `session activate`）和
`custom`（`custom list` / `custom invoke`）——所以 `godot-ai-cli -h` 一共列出 31 个
域级分组（29 个 op 域 + `session` + `custom`）。

核心生命周期与服务命令（不在 op 目录里，见 `godot-ai-cli -h` 和 `commands.md`
开头）：`launch`、`status`、`stop`、`update`、`godot detect`、`godot use`、
`plugin install`、`plugin status`、`serve`、`session list`、`session activate`、
`custom list`、`custom invoke`、`version`、`commands`，以及兜底通道
`godot-ai-cli call <plugin_command> --params '<json>'`。235 个 typed op 覆盖
**220 个**不同的插件命令（219 个独占 op + 16 个共用 `game_command` 的包装 op）；
再加上运行时关闭但源码注册的 3 个 `InternalOnly` client 配置命令
（`configure_client` / `remove_client` / `check_client_status`），恰好对应插件里
**223** 条去重 `register_lazy` 命令。fork 自有的 **11 个 op** 全部保留
（`project continue`、`project focus`、`node reset-property`、
`resource set-property`、`resource spriteframes-from-sheet`、
`resource spriteframes-add-animation`、`resource spriteframes-add-frame`、
`resource spriteframes-list-frames`、`resource spriteframes-swap-frames`、
`tileset add-physics-layer`、`tileset set-tile-collision`）。

`batch execute --file ops.json` 原子执行多条**同步**插件命令（首个失败即回滚，
上限 500 条，条目 `command` 写 `create_node` 这类 wire 命令名，不是 CLI 的 kebab
子命令名）。它会在执行前拒绝 deferred 与 `game_command` 子命令并报
`VALUE_OUT_OF_RANGE`——包括 `game_command`（所有 `game` 域的 `input-key`/`type-text`
等包装 op 以及 `editor record`）、`inherit_scene`、`instantiate_scene`、
`multimesh_set_instances`、`csg_bake_mesh`、`run_tests`、`reload_plugin`、嵌套
`batch_execute`、`configure_client`/`remove_client` 以及 deferred 自定义工具；
这些命令都必须单独直接调用。

另有无需编辑器也无需 daemon 的本地辅助命令：`image palette` 提取贴图主色调
（`--grid WxH` 可按瓦片网格逐格统计，适合 TileSet 图集分析），`image probe` 采样
已保存 PNG/JPEG 的指定坐标像素，`image grid-detect` / `image cells` / `image view` /
`image find-color` 做精灵图表网格检测、逐格占用/包围盒、最近邻放大查看与 RGB 欧氏
颜色反查（`image find-color` 必传 `--tolerance`），`tilemap dump` / `tilemap render` /
`tilemap find-by-color` 直接从磁盘解析或渲染 `.tscn` TileMapLayer，
`filesystem snapshot` / `filesystem changed` 对比全工程内容哈希，`script run`
独立执行无编辑器的 `--script` 探针——贴图与场景检查不再需要 Python 等第三方
运行时（`image grid-detect` 等纯本地命令不接受 `--http-port`）。

### 本次 v4.6.2 同步新增的命令与参数

CLI typed op 从 217 增至 **235**（**净增 18 个**：17 个新 lazy 插件命令各 1 个 typed
op，加上 `game_command` 上的 `game type-text`）。全部 18 个新 op 都在
`skill/references/commands.md` 有完整参数与返回契约：

| 类别 | 新增 typed op | 关键契约要点 |
|---|---|---|
| 场景继承与实例放置 | `scene inherit`、`scene instantiate` | CLI 预算均 30 秒（`inherit` 插件 deferred 预算 11 秒）。`scene inherit` 新建原生继承场景 `.tscn`（禁覆盖已存在文件/目录/已开 tab，父目录必须已存在）并打开为当前 tab；有未保存场景或全局 undo 历史、或处于 `playing`/`importing` 时拒绝。`scene instantiate` 把 `.tscn` 作为真实实例放进当前编辑场景，整次为单个可撤销 action；`--space` 只认 `local`（默认）/`world`（`global` 拒绝）；变换参数必须是 JSON 对象（`{"x":..,"y":..}` 或 `{"x":..,"y":..,"z":..}`），不能传 `[x,y,z]` 数组。 |
| MultiMesh 与表面检查 | `resource multimesh-set-instances`、`resource mesh-surface-formats`、`material inspect-surfaces` | `multimesh-set-instances`（预算 32 秒 = 插件 30 秒 + 2 秒余量）单次写入最多 4096 行实例（每行必填 `transform`；`mesh-path` 与 `mesh-node-path` 互斥；`use_colors`/`use_custom_data` 由行键自动决定）。`mesh-surface-formats` 读取各 surface 的 `format` 位掩码与 `channels`（`--limit` 1..32，默认 16）。`material inspect-surfaces` 报告每个 surface 的网格材质、表面覆盖材质、最终生效材质 `active_material` 与生效来源 `active_source`（`material_override` / `surface_override` / `mesh` / `none`）。 |
| 动画轨道 | `animation add-bezier-track`、`animation add-audio-track` | Bezier `track_path` 必须解析到 float 属性或分量（写 `Player:position:x`，裸 Vector3 `position` 会报 `WRONG_TYPE`）；key 只允许 `time`/`value`/`in_handle`/`out_handle`。音频轨道 `--target-node-path` 相对 `AnimationPlayer.root_node`（不能以 `/` 开头或含 `:`）；key 字段为 `time`/`stream_path`（已导入的 `AudioStream`）/`start_offset`/`end_offset`，**没有 `volume` 键**。目标轨道已存在同名轨道会拒绝。 |
| 交互式音频 | `audio interactive-create`、`audio interactive-get`、`audio interactive-switch` | 创建/读取 `AudioStreamInteractive` `.tres`（1..63 个命名 clip，小写 `.tres`，禁覆盖；不传 `--initial-clip` 默认取第一个 clip）。`interactive-switch` 切换**正在编辑器预览播放**该流的播放器（`Write: false`，只改运行时预览、不写回资源）。 |
| 相机取景与 CSG 烘焙 | `camera check-framing`、`csg bake-mesh` | `check-framing` 检查 1..16 个 `MeshInstance3D` 的世界 AABB 对 `Camera3D` 视锥的包含关系（`contained`/`outside`/`possible_overlap`；保守 AABB 判定，不算遮挡与可见层）。`csg bake-mesh`（预算 32 秒）把根级 `CSGShape3D` 烘焙成全新的 `.tres` 或 `.res` `ArrayMesh`（禁覆盖，`.mesh` 拒绝）；返回里 `data.resource_path` 是保存的文件路径，`data.path` 是 CSG 根节点的场景路径。 |
| 视口覆盖层 | `editor viewport-overlays` | 只读返回 `{"show_grid","show_gizmos","global_grid_enabled"}`；3D 覆盖层控件不可用时返回 `EDITOR_NOT_READY`（`sub_code` 为 `EDITOR_VIEWPORT_UNAVAILABLE`）。 |
| 游戏文本输入与性能剖析 | `game type-text`、`game profiler-start`、`game profiler-stop`、`game profiler-status`、`game profiler-get` | `type-text` 向当前聚焦文本控件输入最多 4096 字符（`--submit` 末尾补一次 Enter；中文/emoji 走 IME 式 unicode 输入）。4 个 profiler op 通过编辑器 `EditorDebuggerSession` 采集剖析数据（`start` 需要已附加的调试会话且游戏处于断点时拒绝；`stop` 保留数据供 `get` 读取且重复调用幂等；全部 `Write: false`，playing 时可用）。 |

既有命令的新参数与行为变化：

- **`editor screenshot` 新增 4 个视口专用参数**——四者都要求 `--source viewport`
  （默认）且 `coverage=false`（或不传 `--coverage` / 显式 `--coverage=false`），
  截图期间临时修改的 `cull_mask` / `debug_draw` 在抓帧后立即恢复，**绝不改写编辑器
  View 菜单开关**：
  - `--render-mode`（`normal` | `unshaded`）：只对本张截图切换无光照渲染模式。
  - `--orthographic-view`（`top` | `bottom` | `front` | `back` | `left` | `right` | `custom`）：
    必须给非空 `--view-target`，且完全不能带 `--fov`（包括写进 `--params`）；
    命名视图（`top`..`right`）禁止 `--elevation`/`--azimuth`，`custom` 必须两者都给。
  - `--show-grid` / `--show-gizmos`：布尔三态——不传保持编辑器当前设置；显式
    `--show-grid=false`（或 `--show-grid false`）与 `=true` 都生效。`--show-grid=true`
    还要求主 3D 工具栏全局网格 `global_grid_enabled=true`（先用 `editor viewport-overlays`
    确认）。覆盖层前置条件不满足时返回 `EDITOR_NOT_READY`（`sub_code` 为字符串
    `"EDITOR_VIEWPORT_UNAVAILABLE"`，`retryable:false`）并附 `hint` 指引。
  `--source game` 不变，仍在游戏运行时可用。另外 `viewport_2d` 配 `--view-target`
  可在 2D 视图平移后仍对准指定 `Control`/`Sprite2D` 截图，coverage 截图结束后恢复
  相机原有投影方式。
- **`game input-key` 新增 `--unicode`，`--key` 改为条件必填**：在合并
  `--params`/`--params-file` 后，`--key`（非空）与非零 `--unicode` 至少给一个。
  `--unicode` 可传单字符（`中`、`A`、空格）或十进制码点（`65`、`20013`——纯整数
  字符串会被 CLI 自动转为 `int` 码点上线）。两者都不给、或只给 `--unicode 0`，会在
  CLI 本地以 exit 1 `INVALID_PARAMS` 拒绝，不请求 daemon。旧的只传 `--key Space`
  用法完全兼容（松开按键传 `--pressed=false`；不传 `--unicode` 的旧 `--key` 写法
  `ev.unicode=0`，适合快捷键/`ui_accept`，往 `LineEdit` 输入字符请用 `--unicode` 或
  `type-text`）。**`game input-key` 与 `game type-text` 的插件侧内容拒绝返回的是
  exit 0、`status:"ok"`**——务必检查 `data.sent`（`false` 时原因在 `data.error`）。
  先确保目标控件有焦点（看 `data.focus_owner`）；`type-text --submit` 发送 Enter 后，
  由于 Godot `LineEdit.keep_editing_on_text_submit` 默认 `false`，`LineEdit` 会退出
  内部编辑态，继续输入前需重新聚焦（`grab_focus()` 或再点一次）。
- **扫描 settle 就绪保护（`ScanSettleTracker`）**：文件系统扫描后，编辑器
  `importing` 状态会一直持续到脚本类注册完成（`sources_changed`），带 30 秒兜底
  释放上限。Go 写门禁对 `importing` 失败关闭：确认仍在导入的写操作会有界保持
  （每 500ms 重探、上限约 8 秒），超时后报 `EDITOR_NOT_READY`（`sub_code` 为
  `EDITOR_IMPORTING`，`retryable:true`）；游戏已运行时再次 `project run` 的
  `was_already_running` 幂等分支仍是唯一 `playing` 特批。
- **更细的错误 `sub_code` 与恢复提示**（都在 `error.data` 内由 Go bridge 原样透传，
  顶层 `error.code` 不变）：`FILESYSTEM_DISCOVERY_FAILED` 新增 `DISCOVERY_*` 子码，
  filesystem move/rename/remove 的 `INVALID_PARAMS` 拒绝新增 `MUTATION_*` 子码
  （这类错误请读 `error.data.outcome` 和 `error.data.retry_safe`，**不是** `retryable`），
  `EVAL_GAME_NOT_READY` 新增 `GAME_NOT_READY_*` 子码（如 `GAME_NOT_READY_BREAK`），
  `INTERNAL_ERROR` 的游戏命令失败带 `GAME_*` 失败子码。重试前先读 `error.data.retryable`
  （有该字段时）与 `error.data.hint`。`node set-property` 成功回包在节点无 `owner`
  或属性无 `PROPERTY_USAGE_STORAGE` 时新增 `data.warnings` 提醒（该改动可能不会被
  序列化保存）。（上游 #1418 的结构化 `next_call` MCP 工具建议字段在上游未合并的
  Python 服务端 `src/` 中，Go daemon 不生成它；fork 走插件/Go 的 `error.data.hint`
  与 `sub_code` 提供恢复指引——详见 `docs/fork-patches.md` §26。）
- **吸收的其他上游插件改进（v4.5.0–v4.6.2）**：`test run` **递归**发现 `res://tests/`
  下子目录的 `test_*.gd` 套件（跳过隐藏目录、含 `.gdignore` 目录与符号链接目录；
  无法加载/非套件脚本和重复 `suite_name()` 在 `load_errors` 中点名报告）；`script create`/
  `script patch`/`filesystem write-text` 后立即同步已打开的干净 Script Editor 标签页
  文本（回包 `data.script_editor` 说明处理结果，有未保存改动的标签页绝不覆盖）；
  `animation add-property-track` / `create-simple` 支持动画驱动节点资源子属性（如
  `material_override:albedo_color[:a]`）；撤销 signal 断开时恢复原始 callable、绑定参数
  与 flags；GridMap 写入/填充在改格前拒绝 0..23 之外的 `orientation`；撤销 `node delete`
  恢复子节点所有权；编辑器 status-proof 探测（#1339）配合未放宽的 OS 同用户进程归属
  门控 Bearer 回退与 60 秒只读服务 watch；按绑定 debugger 会话收发游戏请求，避免多开
  游戏互相抢回包/串日志；symlink/junction 路径写入与内容读取拒绝、`scene save` 外链
  资源保护；`filesystem scan` 回包在插件自身 handler 重载后仍能送达；`schedule_tick`
  按 `process_frame` 合帧派发命令与 `on_teardown` 清理（插件卸载时自动关闭其开启的
  profiler 流）。

## 更新

### 三件套一起升级（CLI + skill + 插件）

CLI 二进制、Agent skill 与 `godot_ai` 编辑器插件是**同一个发布单元**。从旧版
升级到 **v0.2.0-beta.4**（GitHub **prerelease**，内置 fork 插件 **4.6.3**）时，
请按以下顺序三件一起更新，不要只换二进制：

1. **CLI 二进制**：执行 `godot-ai-cli update --yes`（`update` 查询版本时
   包含 prerelease；无终端的管道环境必须加 `--yes`）——或手动下载本 release 的
   `godot-ai-cli-0.2.0-beta.4-<os>-<arch>.zip`，用
   `godot-ai-cli-0.2.0-beta.4-checksums.txt` 校验 SHA256 后解压替换。
2. **Agent skill（如果你在用）**：从同一个 release tag 下载
   `godot-ai-skill.zip`，**先删除旧的 skill 目录副本**（避免旧版残留文件没
   被清掉），再解压，确保 `SKILL.md` 直接位于
   `<skills目录>/godot-ai-skill/SKILL.md`。升级不需要重跑 `scripts/install.sh`
   （它只用于首次安装），用 `update` 即可。
3. **工程内插件（每个工程各做一次）**：执行
   `godot-ai-cli plugin install --project <工程目录>`（先预览可跑
   `plugin status --project <工程目录>` 或 `plugin install --dry-run`）。

**跨 `major.minor`（4.4.x → 4.6.x）必须完整退出并重启编辑器。** 内存里还
跑着 4.4.x 插件的编辑器会拒绝 4.6 daemon 握手，4.6 插件也会拒绝 4.4 daemon。
只替换磁盘文件不够，`editor reload-plugin` / `filesystem scan` 也不能可靠替换
已加载进内存的插件脚本。**请先停掉运行中的游戏、完全退出 Godot 编辑器，再执行
`plugin install --project <工程目录>`，然后重新启动 Godot**——`addons/godot_ai`
使用软链接（symlink/junction）的工程同理。补丁级 `plugin_stale` 容忍只在同一个
`major.minor`（例如 `4.6.2` 插件配 `4.6.3` daemon）内有效：能握手并标
`plugin_stale: true`，但内存里仍是旧代码。如果 `status` 的 `recent_rejections`
出现 `probe_version_mismatch` 或版本握手拒绝，说明那台编辑器还在跑旧代码，
必须完整重启。

本版一并修复了两个安装/探测缺陷：`plugin install` 和 `launch` 现在能识别
`project.godot` 中标准路径形式的 `"res://addons/godot_ai/plugin.cfg"` 启用项，
不再重复追加 `"godot_ai"` 短名（旧写法会生成双 `enabled` 项并触发引擎
`addon_name_to_plugin` 重复插件报错）；插件 status 探针现在能识别 Go daemon
仅支持 Bearer 时返回的 HTTP 401（无 proof-version 响应头、`error` 为字符串
`"capability required"`），并在**原有的 OS 同用户进程归属门控
（`port_listeners_are_own`）校验通过后**回退 Bearer 证明，使 `launch` 能正确
采用或自起 Go daemon 而不再卡到 `LAUNCH_TIMEOUT`。

`godot-ai-cli update` 查询 GitHub Releases 的最新版本（stable 与 prerelease 标签都计入），
与当前构建做语义化版本比较，经确认提示后下载对应平台的 zip、按 release 校验和文件验证 SHA256，然后原地替换可执行文件
（Windows 上先改名留底；残留的 `.old` 会在下次启动时清理）。更新后需要重启。
下载失败会自动退避重试，并在错误里给出可机读诊断（`url`/`http_status`/`content_length`/
`bytes_read`/`redirect_host`/`proxy_used`/`attempts`）——TUN/fake-ip 代理环境下不再是
一句没头没尾的 `unexpected EOF`。`--proxy <url>` 显式指定代理；`--proxy auto` 依次读
`HTTPS_PROXY`/`HTTP_PROXY` 环境变量与 Windows 注册表系统代理——系统栈能用但 Go 下载
被掐的现场，这就是解法。`--check` 只回答「有没有新版本」，不下载不替换。
`--yes` 跳过确认提示；在无终端环境（脚本、CI、agent 管道）下不会静默执行更新——
结果为 `"status":"cancelled"` 并附带 release 详情与提示，调用方据此以 `--yes` 重跑即可应用更新。

## 开发

```bash
go build ./...                 # 构建
go vet ./...                   # vet
gofmt -l .                     # 格式检查（必须无输出）
go test ./... -count=1         # 单元测试
```

基于真实编辑器的测试使用 `../demo` 演示工程——它是开发工作区里的兄弟目录，
**不随本仓库发布**。其中包含 GDScript 测试套件与 fixture 场景，`script/` 下的脚本
（如 `script/smoke-e2e.sh`、`script/build-demo-scenes.sh`）会通过 CLI 本身驱动一个
真实的 headless 编辑器来跑测试。

发布完全自动化：推送 `vX.Y.Z` tag 即触发
[.github/workflows/release.yml](.github/workflows/release.yml)。本地演练发布流程：
先 `bash script/sync-skill.sh`，再 `VERSION=x.y.z bash
script/build-release.sh`（见 [CONTRIBUTING.md](CONTRIBUTING.md)）。

## 与 hi-godot/godot-ai 的关系

`plugin/godot_ai/` 下的编辑器插件 fork 自上游 **v4.6.2**（正式 release tag，
commit `a41fa126cc115ce23837bbf26101751bc0d6924a`，2026-12-15 发布；距 v4.4.2
跨越 7 个上游版本：4.5.0、4.5.1、4.5.2、4.5.3、4.6.0、4.6.1、4.6.2），遥测全部
重写为 no-op，禁用了编辑器内自更新、MCP 客户端自动配置与 Python server 拉起
逻辑（Go daemon 完全取代 Python 后端，并自行实现了 v4 认证传输——capability
记录发现 + HMAC 证明握手，WS 协议 **2** 不变）。上游尚未发布的 `main` 提交
`2e4e5605e6d300d8b9ba4fdef4e965e299128f25`（PR #1440）刻意未并入（它在插件目录
的差异只是遥测记账，而 fork 遥测已禁用；文件系统互斥队列在 Python `src/`，
fork 不使用 Python 服务端）。每一处分叉都在 GDScript 源码中以
`godot-ai-cli fork patch` 标注，并在
[docs/fork-patches.md](docs/fork-patches.md) 中逐条列出（当前同步条目：**§26**；
§1–§25 作为历史原文保留）。上游许可证：MIT，"Godot AI contributors"。见
`UPSTREAM-LICENSE.txt`。

当前内置 fork 插件版本为 **4.6.3**（上游 v4.6.2 加 fork 补丁；`plugin.cfg`
保留上游 `dependency_cutoff` 与 `python_request` 元数据）。支持的 Godot 仍为
**4.7+**（4.5/4.6 与 5.x 拒绝）。从 4.4.x（或 4.3.x）插件升级到本版会跨越
`major.minor` 兼容边界：请先执行 `plugin install --project <dir>`，再完整退出并
重启编辑器，然后连接 4.6 daemon。只替换磁盘文件而不重启，编辑器内存里仍会运行
旧插件。端口默认值说明见 `docs/fork-patches.md` §26.3：正常 `launch` 仍按工程把
8000/9500（或 `--http-port`/`--ws-port` 指定值）钉在工程 `.godot/godot_ai_ports.json`
里、不改全局 EditorSettings；未生成钉值文件的手动开编辑器场景下，插件兜底的
`DEFAULT_HTTP_PORT` 随上游 4.6.0 变为 8642，建议统一经 `launch` 启动。

## 许可证

MIT —— 见 `LICENSE`。
