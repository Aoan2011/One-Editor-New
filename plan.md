# one-editor-new 产品与开发计划（plan.md）

> 更新日期：2027-01-01 ｜ 阶段：v0.2 插件优先（P0 原型 + P1 插件内核 + P2–P6 已完成；P7 DAP 调试器首批进行中：Run & Debug 侧栏/launch.json/DAP 客户端/适配器目录；修复指针悬停自动消失、右键菜单改用真实右键键位并完成冷启动性能/启动进度界面优化，冷启动到主界面预算 ≤500ms；P8 排入毛玻璃/模糊 UI 议程）｜ 功能目标：**与 ttt 一比一对齐**（§12）
> 仓库：`F:/one-editor-new` ｜ 远程：`origin` → `https://github.com/Aoan2011/One-Editor-New`（默认分支 `main`）｜ 技术栈：Go 1.26 + tcell v3 ｜ 二进制：`bin/oen`
> 交互与视觉基调：**VS Code 式交互 + LazyVim 式视觉 + ttt 功能全集一比一对齐**

## 0. 本次调整摘要

| 维度 | 旧方案（v0.1） | 新方案（v0.2） |
| --- | --- | --- |
| 产品范式 | 单体内核，功能全部内置 | **插件优先**：核心只保留基础文本编辑与工作台壳层，其他能力由插件提供 |
| 交互标杆 | LazyVim / Neovim（leader、Dashboard、which-key 为主） | **VS Code**（活动栏、侧边栏、命令面板、快捷键、设置、插件管理、面板组织） |
| 视觉语言 | LazyVim 全盘风格 | **仅视觉**借鉴 LazyVim（圆角浮层、胶囊徽标、bufferline 风格标签、渐变大字欢迎页） |
| 主题与功能表现 | 单一 Catppuccin 风格主题 | **参考 ttt**：内置主题集合按 ttt 命名与规模组织；插件管理、权限确认、语言包、输出通道等功能呈现参考 ttt |
| 功能范围 | 草案曾限定首批语言、单编辑组、DAP 仅预留、多根/PR/jj 不做 | **ttt 功能一比一对齐**：ttt 的全部用户可见功能与插件能力面逐项对齐（§12），不得作为可裁剪项；实现方式、默认键位与视觉可不同 |
| 代码组织 | `internal/app` 直接持有全部功能 | `workbench`（壳层）+ `plugin`（宿主）+ `services`（库）+ 一方内置插件 |
| 里程碑 | M0–M14 按功能平铺 | P0 原型资产、P1 插件内核已完成；其余按 ttt 对齐矩阵重排为 **P2–P10**（§8），每阶段以 T 编号验收 |

原则性变化：**交互学 VS Code，视觉学 LazyVim，功能与 ttt 一比一对齐（§12），能力靠插件生长。**
`ttt/` 仍是只读参考目录（已 gitignore），不参与构建；不直接复制源码，主题资产如移植按 ttt 许可证保留署名。**对齐项不得以"v1 边界"为由删除或无限期延后。**

## 1. 产品范围

### 1.1 定位

一个**插件优先的终端文本编辑器**：单个静态可执行文件、开箱即用的类 VS Code 工作台、
基础编辑完全不依赖插件；语法、语言支持、AI、主题、Git、终端、搜索、界面扩展等能力
通过清单化的插件体系提供。禁用全部插件后，仍可完成"打开 → 编辑 → 保存"的完整闭环。

### 1.2 目标用户

- 终端重度用户：SSH、容器、远程机器上希望获得接近 VS Code 的工作流。
- 希望轻量但不想回到纯 Vim/Emacs 配置的开发者。
- 插件作者：用声明式清单或少量 Lua 即可交付主题、语言包、语言支持或 AI 能力。

### 1.3 功能范围（与 ttt 一比一对齐）

以下 11 个域覆盖 ttt 的全部用户可见功能与插件能力面；逐项编号、现状、验收阶段见 **§12 对齐矩阵**，
每项都必须落地，不允许以"首批""预留"为由缺项：

1. **编辑基础（T1）**：非模态编辑、多光标全套、行操作、文本变换、注释切换、代码折叠、软换行（含语言覆盖）、
   缓冲区查找替换（大小写/正则/异步流式扫描/替换全部）、跳转行、滚动命令、括号匹配与配色、`.editorconfig`/缩进检测、
   外部文件变化重载、链接交互、Markdown 预览、大文件保护、标签页 pin/reopen/移动/拖拽。
2. **分屏与会话（T2）**：最多 16 个编辑组（右/下分屏、网格）、同文档多视图共享文本与撤销、标签拖拽换组、
   分隔线调整、焦点切换、工作区会话恢复（标签/布局/分隔/焦点/光标位置与清理策略）。
3. **工作区、资源管理器与导航（T3）**：多根工作区与工作区文件、CLI 打开文件夹/文件/多根、资源管理器完整增删改查/
   Trash/筛选/紧凑目录/隐藏与忽略文件/跟随活动文件、快速打开、命令面板及历史/帮助主题、欢迎页收藏与最近、
   大纲面板、克隆仓库、单文件窗口语义。
4. **搜索（T4）**：ripgrep 驱动的侧边栏搜索（按文件分组计数、大小写/正则、包含/排除 glob、多根、防抖与选区预填）、
   跨文件替换、结果树展开折叠与帮助。
5. **终端、面板与外部应用（T5）**：完整 VT 终端模拟器（PTY、24-bit、scrollback、选择复制粘贴、shell integration、
   快捷键转发、终端内链接/OSC8）、面板与编辑器终端标签、底部/右侧面板（终端/问题/引用/输出/插件面板）、
   Apps 侧栏与 Open With、输出通道。
6. **源代码管理、Diff 与合并（T6）**：Git 完整阶段化/提交/历史/提交详情/丢弃/Pull/Push/Sync/分支/Blame/gutter/
   仓库监听、可编辑 Unified/Split/Changes-Only/Full-File diff、Current Changes、合并冲突 Text/两栏/三栏编辑器、
   GitHub PR 评审与永久链接、Jujutsu（jj）、SCM 提供者抽象。
7. **语言支持与工具链（T7）**：120+ 内置 TextMate 语法与外部语法/语法插件、语言模式选择器、LSP 全方法集与
   多服务器合并、内置 23+ 语言服务器目录与 Language Tools、补全/签名帮助/路径补全/snippet、诊断行内与面板、
   格式化（LSP + 外部 + formatOnSave）、Code Actions/Organize Imports/Fix All、重命名与引用、Inlay Hints、
   服务器重启与日志、Outline、Markdown 预览、`.editorconfig`。
8. **调试器（T8）**：DAP 全流程——Debug File、Run & Debug、launch/attach 配置与 `.oen/launch.json`、
   适配器目录、断点随编辑移动与确认、会话控制与重启、Call Stack/Variables/Watch/Evaluate/变量 hover、
   Disassembly/Registers/Flags/异常、调试输出通道、工具栏停靠。
9. **主题、外观与界面（T9）**：22 套 ttt 内置主题 + 默认 `lazyvim` 主题 + 78 套扩展主题包、完整自定义主题 token 架构、
   主题插件与实时预览、图标/字体图标开关与覆盖、边框/标签栏/行号栏/选区/动画/透明/指针形状/滚动条样式、
   菜单条与 Options 全套开关、状态栏完整字段、欢迎页、关于/帮助/快捷键帮助、通知与对话框统一视觉。
10. **插件系统与生态（T10）**：清单/安装/更新/卸载/重载/审计与系统目录共享批准、权限全集（面板/编辑器/文件/进程/
    终端/网络 HTTP+RPC/事件/设置/输入/屏幕等）、Lua API 与面板/Widget 20+ 控件/命令/键位/文件处理器/终端模块/
    command_line/抽屉/浮层/主题/语法/语言包/LSP/Formatter 插件、TS/JSX→Lua SDK、语言包 31 语言目录与更新、
    插件测试工具链；AI 扩展点作为附加能力（不抵扣上述对齐项）。
11. **平台与发布（T11）**：CLI 全部参数（多根、`--workspace`、`--welcome`、stdin、PR URL、file:line:col、`--exec`）、
    单实例复用窗口、Windows/Linux/macOS（并评估 FreeBSD/Termux）、`keyboard.modifierKey`（Cmd/Super 方案）、
    应用内更新、版本注入与发行包、性能与大文件回归、对齐验收套件。

### 1.4 明确不做（Out of Scope，v1）

以下均为 ttt 本身不具备的能力或实现层面的非目标；**不包含任何 ttt 已有功能**：

- 不兼容 VS Code 扩展 API，不运行 Node.js 扩展，不加载任意原生二进制作为插件。
- 不内置大模型、不代管 API Key、不提供托管 AI 服务（AI 仅通过插件扩展点与可选参考插件提供）。
- 不做远程开发（SSH/容器/WSL 桥）、多人协作、Web/GUI 版本。
- 不做插件市场托管/付费/自动签名体系；使用静态社区索引 + Git URL + 本地目录（与 ttt 同一模式）。
- 不把 Vim 模式做进核心（可由插件提供按键拦截与模式状态）。
- 不承诺 OS 级插件沙箱；权限与信任是应用层能力边界（见 §7.2）。
- 不做 ttt 之外的独立产品形态（如独立 GUI）；附加能力（AI 贡献点、插件优先进程模型）不得导致任何 ttt 功能缺失或降级。

### 1.5 设计原则

1. **核心最小化**：进入核心的只有"每个编辑会话都必需、与具体语言/工具/厂商无关、无外部进程依赖、API 小而稳定"的能力。
2. **插件优先、声明式优先**：能用清单声明的不写代码；能由一方插件做的，不放进核心（一方插件与第三方走同一套清单与贡献点）。
3. **单一命令模型**：菜单、命令面板、快捷键、右键菜单、状态栏按钮、欢迎页入口全部映射到命令 ID，保证入口一致、可发现、可改键。
4. **能力默认拒绝**：Lua 插件默认无文件、进程、网络、终端、剪贴板能力；按权限清单逐项授权，权限扩大需重新确认。
5. **故障隔离**：插件加载失败、回调报错、视图崩溃不得带崩编辑器；禁用插件即刻撤销其全部贡献。
6. **终端原生、键盘可达、鼠标可选**：所有鼠标操作都有键盘等价路径；非 Nerd Font 终端可完整使用。
7. **样式只走令牌**：任何界面不得硬编码颜色；主题切换后全部区域（含终端 ANSI、diff、诊断）一致换肤。
8. **可回归**：核心状态机、工作台布局、渲染帧、插件生命周期与权限都可在无终端环境下测试。
9. **一致性优先于数量**：先让"编辑器—插件管理—设置—命令—键位—主题"六处体验自洽，再扩充插件数量。

## 2. 总体架构

### 2.1 分层

```text
cmd/oen                       启动、参数、安全模式、组合根（只装配，不含产品逻辑）
  └─ internal/app             组合根：装配 workbench + plugin host + services
       ├─ internal/workbench  工作台壳层：布局/焦点/标签/侧栏/面板/状态栏/菜单
       │     ├─ internal/quickinput   命令面板、快速选择、输入框、权限确认等浮层
       │     ├─ internal/ui            Canvas、控件原语（列表/树/输入/表格/按钮）、文本宽度
       │     ├─ internal/theme         语义令牌 → tcell 样式；主题解析与回退
       │     ├─ internal/keymap        上下文 when 求值、多段和弦、冲突检测
       │     └─ internal/i18n          文案目录、占位符校验、回退
       ├─ internal/plugin     插件宿主：清单校验/发现/注册表/权限/生命周期/Lua VM/贡献点分发
       │     │                 （Lua 宿主 API 网关目前在 internal/plugin/runtime.go）
       │     └─ internal/builtin       embed 的一方插件（与第三方同一规范，无后门）
       ├─ internal/core, internal/editor   文档模型、光标/选区/撤销/多光标/查找替换
       └─ internal/services/*  宿主服务库：workspace/fs、process/task、lsp、search、scm、pty、net、storage
  └─ internal/term            tcell 屏幕与事件封装
```

依赖禁令（用测试强制，参考 ttt 的 architecture_test 思路）：

- `core`/`editor` 不得导入 `term`、`ui`、`workbench`、`plugin`、`services`。
- `workbench` 不得导入 `git`/`lsp`/`search`/`ai` 等任何具体功能实现，也不得导入 `services` 以外的功能包。
- `services/*` 不得导入 `workbench`/`ui`/`plugin`。
- Lua 代码只能经 `internal/plugin` 运行时内的权限网关进入宿主；一方插件也必须走该网关。

### 2.2 核心与插件的判定规则

满足全部条件的才进入核心：

- 每个编辑会话都必需（基础编辑、布局、命令分发、快速输入、主题令牌、设置存储、插件宿主本身）；
- 与具体语言、工具、厂商、外部进程无关；
- 实现小且接口稳定，可长期保持兼容；
- 移除它会让"禁用全部插件后仍能编辑保存"不成立。

不满足的进入**一方内置插件**（可禁用、可替换），第三方插件与之并列。

**安全模式验收线**：`--safe-mode` 下可打开/编辑/保存文件、撤销重做、单缓冲区查找替换、切换核心默认主题、使用命令面板调用核心命令；无任何插件代码被执行。

### 2.3 计划包结构

```text
cmd/oen                 启动与装配
internal/term           tcell 封装（屏幕、事件、尺寸、光标）
internal/ui             Canvas + 通用控件原语
internal/quickinput     快速输入 / 快速选择 / 命令面板 / 模态确认
internal/theme          主题令牌、解析、回退、默认主题
internal/keymap         按键解析、when 上下文、和弦、键位编辑模型
internal/i18n           文案目录与回退
internal/core           文档、位置、编辑历史、行 diff
internal/editor         缓冲区：光标/选区/多光标/命令/查找替换
internal/workbench      布局树、焦点、活动栏、侧栏、编辑组、面板、状态栏、菜单、通知
internal/plugin         清单、发现、注册表、贡献点、权限、生命周期、Lua 宿主与 API 网关
internal/builtin        go:embed 的一方插件集合
internal/services/...   workspace、task、lsp、search、scm、pty、net、storage
plugins/                一方插件源码目录（编译时 embed；含 plugin.json / main.lua / 资源）
```

### 2.4 现有代码迁移映射（P0 → 目标）

| 现有位置 | 去向 | 说明 |
| --- | --- | --- |
| `internal/core`、`internal/editor` | 核心编辑内核 | 保留文档模型/撤销/原子保存/智能配对；扩充多光标、查找替换 UI 接线、注释与行操作 |
| `internal/ui`、`internal/term` | 工作台渲染基础 | Canvas、宽字符、圆角框、Flush 保留 |
| `internal/theme`、`internal/theme/themes` | 主题引擎 + 内置主题插件数据 | `Theme` 结构改为语义令牌；主题文件迁移到主题插件/内置主题集 |
| `internal/app` | 拆分为 `workbench` + `plugin` 宿主 + 一方插件 | 现有 render/overlays/explorer/mouse/keys 中的功能逻辑逐步迁出；`app.go` 只留装配与异步投递 |
| `internal/syntax` | 语法引擎（宿主能力）+ 语法数据插件 | 引擎保留；`LanguageForPath`/扩展名映射移入语言插件 |
| `internal/lsp` | 宿主服务 + 语言插件声明 | 客户端库保留为 `services/lsp`；语言 ID/命令/配置由语言插件声明 |
| `internal/git` | 一方插件 `scm-git` 的后端 | 宿主 SCM 服务仅保留通用模型 |
| `internal/finder`、`internal/search` | 一方插件 `search` 的服务后端 | 继续保留 rg + 纯 Go 回退；呈现从单一浮层改为侧边栏搜索视图 |
| `internal/fileicons` | 图标主题插件数据 | 内置 Nerd Font 与 plain 两套图标主题 |
| `internal/config` | 核心设置 + 插件设置 schema | JSONC 设置、默认值、作用域、设置 UI 由 schema 生成 |
| 旧 Dashboard / which-key / leader | 视觉保留、交互退役 | Dashboard 作为欢迎页（一方插件或核心空态）；which-key 作为可选提示插件；leader 改为可选，不再作为默认导航 |

### 2.5 数据流与异步约定

- 输入：`事件 → keymap(when) → 命令 → 处理器（核心或插件命令）→ 状态变更 → 重绘`。
- 异步：搜索、Git、LSP、任务、终端、AI 流式输出全部离开 UI 协程执行；结果经 `Post` 回到主事件循环。
- 每个异步请求带身份（序号/取消函数）；过期结果必须丢弃；插件/视图关闭时取消其订阅。
- 所有 UI 状态只在主循环内变更；插件回调在主循环上以受保护调用执行，长任务必须交给宿主异步作业。

## 3. 核心模块

### 3.1 文档与编辑内核（core + editor）

- 文档：行存储、rune 列、CRLF/BOM 保真、原子保存、版本号。
- 历史：可合并的单步撤销/重做；多光标编辑、替换全部各记为单步。
- 编辑命令（全部有命令 ID，可改键）：光标移动（字符/词/行/文档/括号匹配）、选区扩展、
  输入/删除/缩进/反缩进、行上移/下移/复制/删除、注释切换、查找/替换（当前缓冲区，命中高亮、
  下一个/上一个、替换当前、全部替换）、多光标（添加下一个同词、列选择由终端能力决定，v1 至少支持添加下一个匹配与多光标编辑）。
- 与 ttt 对齐的编辑能力（T1/T2）：多光标全套、代码折叠、软换行与语言覆盖、行/文本变换、跳转行、滚动命令、
  括号匹配与配色、`.editorconfig` 与缩进检测/切换、外部文件变化重载、查找替换异步扫描与正则/大小写、
  最多 16 个编辑组与共享文档多视图、会话恢复。
- 语言相关但属于基础体验的部分通过**语言配置贡献**（注释符号、括号对、缩进规则、单词字符）实现，核心不硬编码语言表。

### 3.2 工作台（workbench）

```text
菜单条     File  Edit  Selection  View  Go  Run  Terminal  Help   （可隐藏；全部项映射命令）
活动栏     [资源管理器] [搜索] [源代码管理] [运行] [插件]
主侧边栏   资源管理器 / 搜索 / 源代码管理 / 运行 / 插件 …（对应活动栏项或视图容器）
编辑区     标签栏（图标/脏点/关闭/拖拽排序/溢出） + 面包屑（文件 > 符号） + 正文或欢迎页
辅助侧栏   右侧，默认隐藏；用于 AI 聊天 / 会话视图，可切换宽度
底部面板   问题 / 输出 / 终端 / 调试控制台（预留）/ 插件面板
状态栏     左：分支 · 诊断计数 · 状态项    右：Ln/Col · 缩进 · 编码 · 语言 · 通知
```

- **固定区域 + 贡献槽位**：插件只能向已定义槽位贡献内容（视图、状态项、菜单项、面板标签），不能替换整个壳层。
- 编辑区：标签栏（图标、脏点、关闭、拖拽排序、溢出）、面包屑（文件 > 符号，符号来自语言插件）、欢迎页（无文件时，LazyVim 风格大字 Logo + 快捷入口 + 最近文件）。
- 支持最多 16 个编辑组（右/下分屏、网格、拖拽标签换组、共享文档多视图独立光标/滚动、分隔线调整、活动组边框高亮），与 ttt T2 对齐。
- 面板：问题（诊断聚合）、输出（按通道：插件/语言服务/任务/搜索）、终端、插件自定义面板；面板可最大化、可调整高度。
- 通知：右下角 toast + 通知中心（历史、严重级别、动作按钮）；与输出通道联动（"查看输出"）。
- 焦点：显式焦点栈（活动栏/侧栏/编辑区/面板/浮层），`Esc` 返回编辑区；鼠标点击与键盘循环一致。
- 辅助侧边栏（右侧）：默认隐藏，供 AI 聊天/会话视图使用，可切换宽度。

### 3.3 命令、键位与菜单

- 命令描述：`{id, title, category, icon, enablement(when), handler, keybinding?}`；核心与插件共用注册表。
- 命令面板：`F1` / `Ctrl+Shift+P`，展示 `Category: Title`，支持最近使用、按键提示；不可用命令显示原因或隐藏。
- 键位：`key + when` 上下文（如 `editorFocus`、`editorLangId == go`、`terminalFocus`、`inQuickInput`、`view == explorer`），支持 `Ctrl+K Ctrl+S` 形式的和弦；用户 `keybindings.json` 覆盖；冲突检测与键位编辑 UI（`Ctrl+K Ctrl+S`）。
- 菜单：菜单条、视图标题栏 `…`、右键上下文菜单均由贡献点生成；命令是唯一执行入口。
- 旧 `Ctrl+K` leader 交互退役为普通和弦前缀；which-key 风格提示由可选插件提供，仅作视觉辅助。

### 3.4 快速输入与浮层

- 统一 `quickinput`：输入框、单选/多选列表、分组与分隔、异步加载项、校验与错误态、权限确认、模态确认。
- 面向用户的位置与观感参考 VS Code（顶部居中的命令面板/快速打开）；圆角、边框、悬浮感等视觉原语沿用 LazyVim 风格。
- 其他浮层（补全、悬停、查找条、通知、插件审批）共用同一组控件原语与焦点管理，不允许各自实现输入/列表逻辑。

### 3.5 主题与样式引擎

- 语义令牌分类：`surface.*`（base/mantle/crust/raised/overlay/panel/status）、`text.*`、`chrome.*`（tab/border/pill/badge/input）、
  `editor.*`（bg/cursor/lineHighlight/selection/indentGuide/match/currentMatch）、`syntax.*`（TextMate 类别）、
  `diagnostic.*`、`diff.*`、`git.*`、`terminal.ansi.*`（16 色）、`quickinput.*`、`notification.*`。
- 主题文件：JSON，声明 `name`、`label`、`type`（dark/light/hc）、`tokens`；缺失令牌按规则回退到基础色，不崩溃。
- 图标主题：文件/文件扩展名/特殊文件名/文件夹（开/关）映射；内置 Nerd Font 图标主题与 ASCII plain 图标主题。
- 组件层（tab、pill、rounded popup、logo 渐变、面包屑、徽标）只消费令牌；边框圆角/直角由外观设置控制。
- 主题切换实时预览，`Esc` 还原、`Enter` 确认；命令面板/欢迎页/终端同步换肤。

### 3.6 配置与设置

- `settings.json`（JSONC）：用户目录 `~/.config/one-editor-new/`（`OEN_CONFIG_DIR` 可重定向）+ 工作区 `.oen/settings.json`；优先级 默认 < 用户 < 工作区。
- 插件设置：插件在清单 `configuration` 中声明 schema（类型、默认值、枚举、描述、范围、是否需重启）；统一存于 `extensions.<pluginId>.*`。
- 设置 UI：schema 驱动的分组表单 + 搜索 + "在 settings.json 中编辑"；键位、插件开关、语言、主题、AI 提供商等都在设置 UI 有入口。
- 禁止插件静默改写用户设置；插件运行时写设置需 `settings.write` 权限且仅限自身命名空间。
- 配置文件损坏时保留备份并回退默认值，给出可操作通知。

### 3.7 插件宿主

见第 4 节。

### 3.8 宿主服务（库，不直接产出 UI）

| 服务 | 职责 | 主要消费者 |
| --- | --- | --- |
| workspace / fs | 工作区根、目录遍历、原子读写、文件监听 | 核心、所有插件 |
| process / task | 受控子进程、shell 任务、取消、输出流、问题匹配器 | 语言插件、任务、终端、AI 工具 |
| lsp | JSON-RPC/stdio、生命周期、补全/悬停/定义/诊断/格式化等能力封装 | 语言插件声明驱动的宿主 |
| search | 工作区文本搜索（rg 优先 + 纯 Go 回退） | 搜索插件、AI 上下文 |
| scm | 分支/状态/差异通用模型 | Git 插件 |
| pty | 伪终端会话 | 终端插件 |
| net | 受权限约束的 HTTP/SSE/WebSocket 客户端 | AI 插件、通用扩展 |
| storage | 每插件私有 KV（`plugin-data/<id>/`） | 所有插件 |

服务不感知插件身份；权限网关把"插件请求"翻译为对服务的受限调用。

### 3.9 核心明确不包含

语法数据与语言映射表、Git/SCM 逻辑、终端实现、LSP 服务器配置与语言 ID 表、主题资产（除核心默认主题）、
非英文文案、AI 提供商与提示词、文件树视图、工作区搜索视图、任务定义、插件市场逻辑以外的具体扩展功能。

## 4. 插件体系

### 4.1 插件形态与清单

插件目录三选一：纯声明式（主题/语言包/语法/片段/语言配置，无需代码）、声明式 + Lua 入口、纯 Lua 交互插件。
清单固定为根目录 `plugin.json`：

```jsonc
{
  "id": "oen.lang-go",                  // 全局唯一，kebab-case；一方内置统一 oen. 前缀
  "name": "Go Language Support",
  "version": "0.3.0",
  "apiVersion": 1,
  "engines": { "oen": ">=0.2.0" },
  "description": "Go grammar, gopls, gofmt, run/test tasks and test discovery.",
  "author": "one-editor-new",
  "categories": ["languages"],
  "icon": "assets/go.svg",              // 可选，实际以字形/文本徽标降级
  "main": "main.lua",                   // 纯声明式插件可省略
  "activationEvents": ["onLanguage:go", "onCommand:oen.go.runTest"],
  "contributes": {
    "languages": [{ "id": "go", "extensions": [".go"], "grammar": "grammars/go.tmLanguage.json", "configuration": "languages/go.json" }],
    "snippets": [{ "language": "go", "path": "snippets/go.json" }],
    "lspServers": { "go": { "command": "gopls", "args": [], "rootMarkers": ["go.mod", ".git"] } },
    "formatters": [{ "language": "go", "command": "gofmt", "args": ["-w", "${file}"] }],
    "tasks": [{ "id": "go.test", "label": "go: test package", "group": "test", "command": "go", "args": ["test", "./..."] }],
    "configuration": { "title": "Go", "properties": { "go.gopath": { "type": "string", "default": "" } } }
  },
  "permissions": {
    "workspace.read": true,
    "editor.read": true,
    "process.exec": ["go", "gopls", "gofmt"],
    "network.http": []
  }
}
```

字段规则：`id` 与目录名一致；`apiVersion` 高于宿主支持则拒绝加载并提示原因；未知字段保留并告警（向后兼容）；
`contributes` 全部先做 schema 校验再注册，单条无效只拒绝该条并记入输出通道。

### 4.2 目录、发现与优先级

- 用户：`~/.config/one-editor-new/plugins/<id>/`
- 工作区：`<workspace>/.oen/plugins/<id>/`（未信任工作区默认不激活，仅展示）
- 系统：`<plugins.systemDir>/<id>/`（设置中显式开启；可带管理员批准清单）
- 内置：编译期 `embed` 的一方插件，id 以 `oen.` 开头，不可被同名第三方覆盖，可被用户禁用。
- 同名冲突：用户 > 工作区 > 系统；状态与授权记录在配置目录 `plugins.json`（启用状态、已授权权限、安装来源、版本）。
- 市场索引：`community-plugins.json`（名称、显示名、作者、描述、repo、path、version、tags、featured），
  支持从索引安装、Git URL 安装、本地目录加载（开发模式）。

### 4.3 贡献点（Contribution Points）

| 领域 | 贡献点 | 用途 | 消费方 |
| --- | --- | --- | --- |
| 语言基础 | `languages` / `grammars` / `snippets` | 语言 ID、扩展名、TextMate 语法、语言配置、代码片段 | 语法引擎、编辑内核 |
| 编程语言支持 | `lspServers` / `formatters` / `linters` / `taskDefinitions` / `testAdapters` / `debugAdapters`(预留) / `repl` | 服务器、格式化、诊断、构建/运行/测试、测试视图、调试、交互式运行 | 语言插件、任务服务、LSP 服务 |
| AI | `ai.providers` / `ai.chatParticipants` / `ai.completionProviders` / `ai.inlineActions` / `ai.contextProviders` / `ai.tools` / `ai.mcpServers` | 模型接入、聊天参与者、行内补全、行内编辑动作、上下文、工具与 MCP | AI 宿主 API、聊天视图、编辑器 |
| 界面定制 | `viewsContainers` / `views` / `panels` / `statusBarItems` / `menus` / `keybindings` / `commands` / `configuration` / `welcomeItems` | 活动栏容器、侧栏/面板视图、状态项、菜单、键位、命令、设置 schema、欢迎页项 | 工作台 |
| 主题 | `themes`（颜色）/ `iconThemes` | 颜色令牌集、图标映射 | 主题引擎 |
| 语言包 | `locales` | 界面文案目录（locale、名称、消息表） | i18n 引擎 |
| 常见扩展 | `scmProviders`(P5) / `customEditors`(P9) / 通用视图与命令 | Git 提供者、自定义编辑器、通用工具面板 | 对应服务/工作台 |
| 生命周期 | `activationEvents` | 懒激活触发条件 | 插件宿主 |

贡献点分级：`v1 稳定`（上表除标注预留外）与 `预留`（按 §12 矩阵在 P5/P9 启用，先冻结字段含义）。

P1 已实现并校验的贡献点：`commands`、`views`、`statusBarItems`、`themes`、`locales`、`configuration`（激活事件支持 `onStartup`、`onCommand:*`、`onView:*` 及隐式命令/视图激活）。其余贡献点随 P2–P9 阶段逐步启用（以 §12 对齐矩阵为准）；当前清单中出现未实现的贡献点会记录 warning 并忽略。

### 4.4 运行时与 API

- 语言：**纯 Go 实现的 Lua 5.1 兼容 VM**（无 CGO）；`main.lua` 中 `local oen = require("oen")`。
- 宿主 API 模块（全部经权限网关）：`oen.commands`、`oen.keybindings`、`oen.ui`（注册视图/状态项/打开快速输入）、
  `oen.editor`（读/写当前缓冲区与选区，写入走撤销栈）、`oen.workspace`（文件枚举/读/写/监听）、
  `oen.process`（白名单命令）、`oen.net`（白名单主机）、`oen.terminal`、`oen.lsp`、`oen.storage`、`oen.settings`、
  `oen.notifications`、`oen.events`、`oen.ai`（AI 贡献与调用）、`oen.i18n`。
- 执行模型：声明式贡献在注册阶段解析，不执行代码；事件回调在主循环内执行并受调用预算（指令数 / 时长）保护；
  耗时操作必须调用异步作业 API 并返回进度、支持取消，结果回主循环生效。
- 扩展语言 SDK：v1 仅 Lua；TypeScript/JSX → Lua 编译工具链在 P9 交付（对齐 ttt，不引入运行时 Node.js）。

### 4.5 激活与生命周期

```text
发现 → 清单校验 → 工作区信任/权限确认 → 注册声明式贡献（不执行代码）
     → 等待 activationEvents（onStartup / onLanguage:<id> / onCommand:<id> /
        onView:<id> / workspaceContains:<glob> / onAI:*）
     → 加载 Lua VM 并执行 main → active
     → 禁用 / 卸载 / 重载：释放订阅、取消作业、撤销贡献
```

- 启动只解析已启用插件的清单；代码按事件懒加载。
- 插件报错：捕获并写入 `插件: <name>` 输出通道，toast 提示一次；同一插件连续失败超阈值自动停用并标记。
- 重载：开发模式可热重载单个插件；生产环境优先提示"重新加载"或下次启动生效，不静默丢失未保存状态。
- 禁用/卸载：立即移除其视图、状态项、命令、键位、语言与主题；已打开的该插件视图切换为占位提示。

### 4.6 权限模型

| 权限 | 说明 | 典型申请者 |
| --- | --- | --- |
| `workspace.read` / `workspace.write` | 读写工作区（`true` 或路径列表） | 语言插件、搜索、SCM |
| `editor.read` / `editor.write` | 读取/修改缓冲区（写入自动进撤销栈） | AI 行内编辑、格式化、Vim 模式 |
| `process.exec` | 执行指定可执行文件（白名单，参数不限但仍受工作区 cwd 约束） | 语言服务器、格式化、任务、MCP stdio |
| `network.http` | 访问指定主机/端口（含流式响应） | AI 提供商、HTTP 工具 |
| `terminal.control` / `terminal.read` | 创建/写入/读取终端会话 | 任务、AI 终端工具 |
| `clipboard.read` / `clipboard.write` | 系统/编辑器剪贴板 | 通用扩展 |
| `settings.write` | 写入自身命名空间设置 | 配置管理类插件 |
| `events.editor` / `events.workspace` | 订阅编辑/工作区事件 | 界面定制、AI 上下文 |
| `storage` | 每插件私有存储（自动授予，隔离目录） | 所有有状态插件 |

规则：首次加载/安装弹出权限确认（展示每项权限与用途）；权限集合扩大需重新确认；用户可撤销；工作区插件在未信任时不加载；
`--safe-mode` / `--disable-plugins` 跳过全部插件；内置插件权限同样可见、可撤销（撤销后可能自动停用）。

### 4.7 版本、兼容与隔离

- `apiVersion` 整数：宿主只加载 `apiVersion <= 支持上限` 的插件；新 API 通过递增版本引入。
- `engines.oen` 语义化范围校验；不满足则禁用并显示原因，不尝试"半运行"。
- 贡献点 schema 变更走版本化；废弃字段至少保留两个次版本并输出警告。
- 插件私有数据在 `plugin-data/<id>/`；卸载默认保留用户数据（可勾选彻底删除）。
- 边界：Lua VM 提供内存/调用预算与错误隔离，但不是 OS 级安全边界（见 §7.2）。

### 4.8 插件管理体验（参考 ttt 的成熟做法）

- **插件视图**（活动栏入口 / `Ctrl+Shift+X`）：顶部搜索 + 分类筛选（全部、已安装、已启用、已停用、可更新、主题、语言支持、语言包、AI、界面、其他）；
  列表展示图标、名称、描述、版本、作者、启用状态；详情页展示贡献摘要、权限列表、仓库链接、启用/禁用/更新/卸载/重载按钮。
- **安装**：索引安装 / Git URL / 本地目录（开发）；安装后立即弹出权限确认；无代码插件安装即生效，含代码插件按需激活。
- **开发者**：`Developer: Reload Plugin`、`Show Plugin Output`、`Plugins: Install from Directory`。
- **故障呈现**：插件行显示错误徽标；通知提供"查看输出/禁用插件/重试"动作。

## 5. 插件分类与首批规划

### 5.1 语言包（界面本地化）

- 内容：`plugin.json` 的 `locales` 指向消息目录；无代码、无权限；按消息键回退英文，单条缺失不影响整体。
- 运行时：设置中切换显示语言；安装后提示重载生效；支持缓存离线使用；不做自动后台下载（显式点击更新）。
- 首批：内置英文；官方语言包仓库提供 `zh-CN`、`zh-TW`、`ja`、`ko` 等（按需安装）；插件自带文案由插件自己负责。
- 验收：切换 `zh-CN` 后菜单、命令面板、设置、插件面板、通知全部来自目录；缺失键回退英文并记录警告。

### 5.2 编程语言支持

每个语言一个插件，通常声明式为主 + 少量 Lua 胶水。建议随包内容：

| 能力 | 贡献方式 | 说明 |
| --- | --- | --- |
| 语法与编辑规则 | `languages`/`snippets` | TextMate 语法、注释/括号/缩进、自动闭合、片段 |
| 语言服务器 | `lspServers` | 宿主按根标记懒启动、诊断/补全/悬停/定义/重命名/格式化；缺失时静默降级 |
| 运行环境探测 | Lua + `process.exec` | 检测运行时/版本，缺失时提示安装指引 |
| 格式化/静态检查 | `formatters`/`linters` 或 LSP | 保存时/手动触发，结果可预览并单步撤销 |
| 运行/构建/测试 | `tasks`（group: build/test/run） | 在终端/任务服务执行；问题匹配器把输出转诊断；测试视图中转交 `testAdapters` |
| AI 辅助挂钩 | `ai.contextProviders`（语言侧） | 提供语言结构、测试命令、最佳实践提示模板；不直接调用模型 |
| 调试 | `debugAdapters`（预留） | v1 只冻结字段与键位，不验收 |

首批内置：`oen.lang-go`（复用现有 gopls/语法/任务思路作为参考实现）、`oen.lang-ts`（TS/TSX/JS/JSX）、`oen.lang-python`、`oen.lang-markdown`（语法；预览由常见扩展提供）。
验收：打开对应文件才激活；无语言服务器时静默可用；禁用插件后扩展名回退纯文本且其命令/任务消失。

### 5.3 AI 功能

- **核心零 AI**：核心不含模型客户端、提示词、密钥或遥测。
- 贡献点与 API：
  - `ai.providers`：模型提供者（OpenAI 兼容 / Anthropic / 本地 Ollama 等由插件自行实现，端点与密钥由用户配置，密钥支持环境变量或本地设置并明文警示）；
  - `ai.chatParticipants`：右侧辅助栏聊天视图的参与者与斜杠命令，流式输出、停止、重试、引用（`#file`、`#selection`、`#diagnostics`）；
  - `ai.completionProviders`：编辑器行内幽灵补全（防抖、取消、与 LSP 补全互斥/优先级）；
  - `ai.inlineActions`：行内编辑（解释、重构、修复、生成测试），先展示 diff 预览，应用为**单个撤销步骤**；
  - `ai.contextProviders`：显式提供上下文的扩展点（选区、文件、诊断、搜索命中、终端输出），必须声明敏感级别并申请对应权限；
  - `ai.tools` / `ai.mcpServers`：函数调用与 MCP（stdio/HTTP），每个工具调用受 `process.exec`/`network.http` 权限和白名单约束，执行前可要求确认；
  - 模型调用统一走 `net` 服务；上下文发送前在 UI 明确展示将发送的内容范围。
- 首批：只交付**可选官方参考插件**（如 `oen.ai-demo`，默认禁用、无内置密钥，用于演示与集成测试）与假提供者测试夹具；真实模型接入由用户选择第三方插件。
- 验收：用假提供者测试流式聊天、取消、补全、内联 diff 应用/拒绝、单步撤销、权限拒绝路径；断网/超时错误可恢复且不阻塞编辑。

### 5.4 界面定制

- 可贡献：活动栏容器与图标、侧边栏视图（树/列表/自定义单元格）、面板标签与视图、状态栏左右项、
  编辑器标题/菜单/上下文菜单项、命令与键位、设置 schema、欢迎页条目、快速输入（交互式选择）。
- 视图 API：提供标准控件（标签、按钮、输入、列表、树、键值表、徽标）与受限的 Canvas 绘制；
  视图状态由宿主管理（焦点、滚动、尺寸），插件只描述内容与事件回调。
- 边界：v1 不提供任意布局重排、整屏自绘、替换核心壳层的 API；不支持的干预通过设置/主题令牌完成。
- 验收：示例插件同时贡献侧栏视图 + 状态项 + 资源管理器右键菜单 + 设置项；禁用后全部消失；主题切换后自动换肤。

### 5.5 主题与图标

- **与 ttt 一比一对齐**（T9）：内置主题同名同数量、完整 token 架构、主题插件、实时预览、自定义主题目录、
  78 套扩展艺术主题包、图标覆盖与字体图标开关。文件格式使用本项目语义令牌（见 §3.5），不直接沿用 ttt JSON 结构；
  如移植 ttt 资产按 MIT 许可保留署名。
- **默认视觉**：额外内置 `lazyvim` 主题作为默认外观（视觉语言来自 LazyVim：圆角浮层、胶囊状态元素、
  bufferline 风格标签、渐变大字欢迎页），信息架构与功能呈现对齐 ttt。
- **内置主题集（对齐 ttt 22 套）**：`aurora`、`bubblegum`、`default-dark`、`default-light`、`dracula`、
  `high-contrast-dark`、`high-contrast-light`、`hotline`、`monokai`、`neon-dark`、`nord`、`one-dark`、`patagonia`、
  `rainy-day`、`rainy-day-dark`、`solarized-dark`、`solarized-light`、`turbo-vision`、`ukiyo-e`、`vermeer`、
  `virtru-dark`、`zenith`；加 `lazyvim` 共 23 套随二进制内置。
- **扩展主题包**：对齐 ttt 的 78 套艺术主题（`01-vermeer` … `78-acid` 等），作为可选主题包提供下载/安装入口，
  不增大基础二进制。
- 主题 token 覆盖（对齐 ttt）：`default`/`success`/`danger`/`warning`/`conflict` 等语义色、完整语法 token、
  diff 全子项（含 merge 的 `diff.current`/`diff.incoming` 强调色与背景）、terminal ANSI 16 色、边框/按钮、
  `editor.highlight`/`editor.highlightStrong`/`editor.note`、继承规则与例外、`bold`/`italic`、空 `fg`/`bg` 使用终端原生色。
- 图标主题：`icons-nerd`（Nerd Font 字形，行为等价 ttt `appearance.icons: nerd-font` + `icon overrides` 用户覆盖）
  与 `icons-plain`（纯 ASCII/Unicode 回退），支持文件/扩展名/特殊文件名/目录开合与用户覆盖。
- 验收：主题选择器实时预览（方向键预览、Enter 应用、Esc 还原）；切换后语法、诊断、diff（含合并冲突）、
  终端 ANSI、浮层全部一致；主题缺令牌有回退；`icons-plain` 下无方块字符；插件主题禁用保留、卸载移除。

### 5.6 常见扩展

| 插件 | 类型 | 能力 | 阶段 |
| --- | --- | --- | --- |
| `oen.explorer` | 一方内置 | 文件树视图、完整 CRUD/Trash/筛选/紧凑目录/隐藏与忽略/跟随活动文件、git 徽标与状态色、跟随当前文件 | P3 |
| `oen.search` | 一方内置 | 侧边栏搜索视图：rg 驱动、大小写/正则、包含/排除 glob、多根、防抖与选区预填、跨文件替换、结果树 | P3 |
| `oen.scm-git` + `oen.scm-jj` | 一方内置 | 完整 Git/JJ：staging/丢弃/提交/历史/详情/Blame/gutter/diff/合并冲突/PR/远端操作/仓库监听 | P5 |
| `oen.terminal` | 一方内置 | 完整终端模拟器（VT/PTY/24-bit/scrollback/选择复制/链接/shell integration/快捷键转发）、面板与编辑器标签 | P4 |
| `oen.problems` / `oen.output` / `oen.references` | 一方内置 | 问题聚合（多服务器诊断）、输出通道（LSP/debug/插件/formatter）、引用结果列表 | P4（框架）/P6（LSP 数据） |
| `oen.tasks`（附加） | 一方内置 | 任务运行、测试视图、问题匹配器（ttt 无内建任务系统，属超出对齐的附加能力） | P9 |
| `oen.themes` / `oen.icons` / `oen.locales` | 一方内置/按需 | 主题集（22+1）与 78 扩展包、图标主题与覆盖、语言包目录与更新 | P8/P9 |
| `oen.welcome` / `oen.whichkey` | 一方内置 | 欢迎页（收藏/最近/快捷入口）、和弦提示（LazyVim 视觉） | P8 / 可选 |
| 社区常见 | 第三方 | 书签、TODO 扫描、项目/会话管理、HTTP 客户端、取色器、Vim 模式、Docker、数据库等（对齐 ttt 社区插件能力） | P9 生态 |

边界：上述常见扩展全部以插件形式存在（一方内置也走清单与 API）；核心只提供视图槽位、任务、SCM、终端、搜索等服务库与贡献点。

### 5.7 核心 / 内置插件 / 第三方 矩阵

| 能力 | 核心 | 一方内置插件 | 第三方可替换/扩展 | 禁用后 |
| --- | --- | --- | --- | --- |
| 文本编辑/撤销/多光标/查找替换 | ✅ | — | 按键/命令扩展 | 可用 |
| 工作台布局/命令面板/快速输入/设置 UI/通知 | ✅ | — | 主题、视图、状态项、命令 | 可用 |
| 插件宿主/权限/清单管理 | ✅ | — | — | 安全模式下不加载 |
| 欢迎页/which-key 提示 | — | ✅ | 可替换视图 | 空态简版 |
| 文件资源管理器 | — | ✅ | 自定义视图/额外操作 | 仍可用快速打开 |
| 工作区搜索 | — | ✅ | 其他搜索提供者 | 仅缓冲区查找 |
| Git / 终端 / 任务 / 问题 / 输出 | — | ✅ | SCM/任务提供者 | 对应面板隐藏 |
| 语法/语言支持/LSP/测试 | — | ✅ 语言插件 | 任意语言插件 | 纯文本可编辑 |
| 主题/图标/语言包 | 默认主题+引擎 | ✅ 主题集/图标/语言包 | 任意主题包 | 默认外观英文 |
| AI | 仅贡献点与 API | 可选参考插件 | 任意 AI 插件 | 无 AI 入口 |

## 6. 体验目标

### 6.1 总体目标

- **交互接近 VS Code**：五区布局、命令面板、`Ctrl+P` 快速打开、设置 UI、键位编辑、插件管理、问题/输出/终端面板的组织方式与术语一致。
- **视觉只借 LazyVim**：圆角浮层、胶囊徽标、bufferline 风格标签、渐变大字欢迎页、精致的选中态与提示；不引入 Neovim 模式/leader 导航习惯。
- **主题与功能呈现参考 ttt**：内置主题集命名与规模、插件分类与筛选、权限确认对话框、语言包管理、输出通道、主题实时预览、插件开发重载流程。
- **终端优先**：全键盘可达；鼠标增强；在 80×24 到 200×60 之间布局自适应不重叠；Windows Terminal 为主要目标终端。

### 6.2 关键用户旅程

1. **启动**：`oen .` 打开工作台（资源管理器 + 欢迎页标签）；`oen path/file.go` 直接打开文件标签；无插件安全模式下仍可用。
2. **打开**：`Ctrl+P` 快速打开（文件；`>` 切命令、`:` 跳行、`@` 跳符号）；文件不存在时可创建。
3. **编辑**：非模态直接输入；多光标、注释切换、查找替换条（`Ctrl+F`/`Ctrl+H`）、保存（`Ctrl+S`）；撤销重做稳定。
4. **命令**：`Ctrl+Shift+P` / `F1` 列出核心与已启用插件命令（`Go: Run Test` 这类 `分类: 名称`），显示键位，最近使用优先。
5. **搜索**：`Ctrl+Shift+F` 打开侧边栏搜索视图，输入即搜（异步、可取消），按文件分组的命中树，`Enter` 跳转；替换全部需确认且为单步撤销。
6. **插件管理**：`Ctrl+Shift+X` 打开插件视图：搜索、分类、详情、安装（索引/Git URL/本地）、权限确认、启用/停用、更新、卸载、重载、查看输出。
7. **设置**：`Ctrl+,` 打开设置 UI：搜索设置项、分组表单、插件设置 schema、`在 settings.json 中编辑`；`Ctrl+K Ctrl+S` 打开键位编辑。
8. **语言支持**：打开 Go/TS/Python 文件自动激活对应插件：高亮、补全/悬停/定义/诊断、格式化、任务与测试；语言服务器缺失时无报错阻塞。
9. **终端与问题**：`` Ctrl+` `` 切换终端面板；诊断聚合到问题面板，状态栏显示错误/警告计数并可点击跳转。
10. **AI（可选）**：安装 AI 插件后右侧辅助栏出现聊天视图或启用行内补全；首次使用明确权限与上下文范围；内联修改以 diff 预览并可单步还原。
11. **主题**：`Ctrl+K Ctrl+T` 实时预览主题，`Enter` 应用；所有区域同步换肤。

### 6.3 默认键位（VS Code 习惯，可改）

| 键位 | 动作 | 备注 |
| --- | --- | --- |
| `Ctrl+P` | 快速打开文件 | 输入 `>`/`:`/`@` 切换模式 |
| `Ctrl+Shift+P` / `F1` | 命令面板 | 全局可用 |
| `Ctrl+Shift+E` / `F` / `G` / `X` | 资源管理器 / 搜索 / 源代码管理 / 插件 | 同时展开侧边栏 |
| `Ctrl+B` / `Ctrl+J` | 切换主侧边栏 / 底部面板 | |
| `` Ctrl+` `` | 切换终端面板 | |
| `Ctrl+,` | 设置 | |
| `Ctrl+K Ctrl+S` | 键位编辑 | 和弦键位 |
| `Ctrl+K Ctrl+T` | 主题选择器 | 和弦键位 |
| `Ctrl+F` / `Ctrl+H` | 缓冲区查找 / 替换 | |
| `F3` / `Shift+F3` | 下一个 / 上一个匹配 | 查找条内同样生效 |
| `Ctrl+Shift+F` | 工作区搜索视图 | |
| `Ctrl+S` / `Ctrl+Shift+S` | 保存 / 另存为 | |
| `Ctrl+N` / `Ctrl+W` / `Ctrl+Tab` | 新建 / 关闭标签 / 切换标签 | |
| `Ctrl+Z` / `Ctrl+Y`（或 `Ctrl+Shift+Z`） | 撤销 / 重做 | |
| `Ctrl+C/V/X/A`、`Ctrl+/` | 复制/粘贴/剪切/全选/注释切换 | |
| `F12` / `Shift+F12` / `F2` / `Ctrl+Space` | 定义/引用/重命名/补全 | 依赖语言插件，无命令时忽略 |
| `Ctrl+Shift+B` / `F5`(预留) | 运行生成任务 / 调试 | 仅当插件提供对应命令 |
| `Alt+Click` / `Ctrl+D` | 添加光标 / 选中下一个同词 | 终端支持范围内 |
| `Esc` | 关闭浮层 / 返回编辑区 / 清除选区 | 逐层退出 |
| `Ctrl+Q` | 退出（有未保存修改需二次确认） | |

所有键位写入键位编辑 UI 与文档；Windows Terminal 无法传递的组合键会标注并在键位编辑器中给出替代建议。
内置 **`ttt` 键位预设**（`keymap.preset: "ttt"`）：一键还原 ttt 默认快捷键与 `Ctrl+K` 和弦（`Ctrl+P` 命令面板、`Ctrl+K P` 快速打开、`Ctrl+T` 终端、`Ctrl+R` 替换等），保证迁移用户零成本；命令集合与语义两者完全一致。

### 6.4 一致性规则（验收清单）

1. 任何可执行动作都以命令 ID 存在，并至少在命令面板中可见（上下文命令可在不适用时灰显说明原因）。
2. 所有选择/输入交互复用 `quickinput` 原语，不各自实现列表与输入。
3. 所有颜色来自主题令牌；评审中新增硬编码颜色视为缺陷。
4. 所有面向用户的英文基础文案进 i18n 目录；插件自带文案由插件提供目录键。
5. 插件生命周期变化（安装/启用/停用/重载）后，工作台各区域（菜单、侧栏、状态栏、键位、设置、主题）在同一帧内保持一致。
6. 插件错误统一走"通知 + 输出通道 + 插件行错误徽标"三件套。
7. 鼠标可达的每个操作都有键盘路径；状态信息不只用颜色表达（同时用图标/文本）。
8. 异步操作有进度/可取消/过期丢弃；失败给出可操作提示，不弹裸异常。
9. 设置项在设置 UI 与 `settings.json` 双向一致；插件设置必须声明 schema。
10. 关闭/禁用插件后不残留视图、状态项、键位或后台进程（终端/语言服务器/任务随所有者释放）。

### 6.5 视觉原则

- **借鉴 LazyVim 的部分**：圆角浮层与面板、胶囊形状态元素/标签、bufferline 风格标签栏（强调色竖条、脏点、关闭）、渐变大字 Logo 欢迎页、细腻的选中/悬浮态、which-key 风格和弦提示（可选插件）。
- **参考 ttt 的部分**：内置主题集的命名与数量级、明暗/高对比度分类、插件面板的分类与详情结构、权限审批呈现、语言包管理、输出通道、主题实时预览。
- **不照搬的部分**：Neovim 模式切换、leader-first 导航、ttt 的源码与主题文件格式/资产；主题数据统一使用本项目语义令牌。
- 默认外观为 `lazyvim` 主题 + 圆角边框；终端不支持 24-bit 色时按令牌 RGB 最近似回退到 256 色，并在关于信息中提示。

### 6.6 性能与质量目标

| 指标 | 目标（参考设备：Windows Terminal / 常见 Linux 终端，1080p） |
| --- | --- |
| 核心冷启动到首帧 | ≤ 100 ms（安全模式无插件） |
| 基线启动（内置插件已启用，仅解析清单） | ≤ 250 ms |
| 按键到重绘 p95 | ≤ 33 ms（1 万行 Go 文件、开启语法高亮） |
| 插件懒激活 | p95 ≤ 150 ms（简单 Lua 插件） |
| 工作区搜索 | 输入后 UI 不阻塞；可取消；过期结果不落屏；默认上限 500 条可配 |
| 空闲 CPU | ≈ 0%；无未使用定时器空转 |
| 常驻内存 | 基线 ≤ 80 MB（不含外部语言服务器/终端进程） |
| 大文件 | > 2 MB 默认关闭高亮；> 20 MB 只读保护并提示；编辑与滚动保持可用 |
| 可访问性 | 全键盘可达；`icons-plain` 无依赖；最小 80×24 不重叠 |

## 7. 实现边界

### 7.1 v1 边界

- **功能边界 = ttt 功能全集**：§12 矩阵 T1–T11 的每一项都在 v1 范围内（按 P2–P10 分阶段交付），
  包括多根工作区、最多 16 个编辑组、完整 Git/Diff/合并编辑器/PR/jj、完整 DAP 调试器、终端模拟器、Apps、
  欢迎页/更新、22+78 主题、31 语言包、120+ 语法、23+ 语言服务器目录、完整插件 Widget/面板/TS SDK 能力面。
- 允许的实现差异仅限 §12.0 列出的 5 条（默认键位与 `ttt` 预设、视觉 LazyVim 化、`oen` 插件 API 命名与兼容层、
  配置/元数据目录 `.oen` 与迁移、主题文件内部格式重建）；除此之外不得以"设计选择"为由简化行为或删减边缘能力。
- 平台：优先 Windows 10+（Windows Terminal）、Linux、macOS；FreeBSD/Android Termux 作为 P10 评估项，
  不阻塞三桌面平台验收。
- 插件分发：静态社区索引 + Git URL + 本地目录 + 系统目录共享批准（对齐 ttt），不做在线市场后台与付费体系。
- 第三方插件与一方内置插件均可禁用；启用/禁用、权限、主题、语言包等状态必须跨重启保留。

### 7.2 安全边界（必须如实告知用户）

- 权限体系是**应用层能力沙箱**，不是 OS 级隔离；获得 `process.exec` 的插件可以运行白名单程序，获得 `network.http` 的插件可以访问白名单主机。
- Lua VM 通过禁用危险标准库、指令预算、调用超时检测与错误隔离降低风险，但无法完全阻止恶意插件消耗 CPU/内存（无 OS 进程隔离）。
- 高风险能力（进程、网络、终端、剪贴板读取、工作区写入）默认不授予，必须用户显式批准；权限扩大重新确认；内置插件同样可撤销。
- 工作区本地插件默认不可信；安装第三方插件时展示来源与权限，不提供"全部信任"一键开关。
- 插件更新若新增权限，视为权限扩大处理；卸载保留数据需提示位置。

### 7.3 平台与终端边界

- Windows 10+ 优先支持 Windows Terminal（24-bit 色、鼠标、常见组合键）；传统 conhost 允许降级使用但可能颜色/按键受限；Git Bash mintty 不保证。
- 部分终端会截获 `Ctrl+Shift+*`、`Ctrl+Tab` 等组合键，键位编辑器支持改键并在冲突时提示。
- Nerd Font 非必需：默认安装 `icons-nerd`；字形缺失时可切换，用户也可随时切换到 `icons-plain`。
- 不依赖系统外部服务；所有外部工具（Git、rg、gopls、go、python 等）缺失时对应插件静默降级并给出引导。

### 7.4 规模边界

- 默认启用插件数建议 ≤ 50；启动只解析清单，超过阈值时在输出中提示启动耗时分解。
- 单插件内存与调用预算由宿主限制并在超限时停用该插件；插件文件数/体积在安装时校验上限（防止恶意大包）。
- 工作区默认跳过 `.git`、`node_modules`、构建输出等目录（与现有 finder 规则一致）。

### 7.5 API 与兼容承诺

- `apiVersion` v1 内向插件承诺：已发布贡献点字段与 `oen.*` API 语义不破坏性变更；新增字段可选；废弃先告警、两个次版本后移除。
- 主题令牌名与设置键一经发布不改名；如需调整提供别名迁移。
- 插件清单未知字段保留但告警；宿主拒绝加载 `apiVersion` 更高的插件并在 UI 说明原因。
- 核心内部包（`workbench`、`plugin` 内部实现）不属于外部 API；第三方只依赖清单、`oen` API 与主题/配置格式。

## 8. 里程碑路线图

### P0 现有原型资产（已完成，作为迁移基础）

| 已有资产 | 说明 | 新方案去向 |
| --- | --- | --- |
| `core` / `editor` | 文档、撤销、选区、智能括号 | 核心编辑内核 |
| `ui` / `term` | Canvas、宽字符、圆角框、事件循环 | 工作台渲染基础 |
| `theme` | 语义样式雏形 + Catppuccin 主题 | 主题引擎 + `lazyvim` 默认主题 |
| `syntax` | textmate-go 语法高亮 + 行缓存 | 语法引擎（语法数据改插件提供） |
| `lsp` | stdio JSON-RPC + 补全/悬停/定义/诊断 | `services/lsp` + 语言插件 |
| `git` | 分支、状态、HEAD 基线 diff | `scm-git` 插件后端 |
| `finder` / `search` | 工作区遍历、rg + Go 搜索 | 搜索插件与工作区服务 |
| `app` | 单体内核（bufferline/explorer/dashboard/which-key/grep 浮层等） | 拆分为 `workbench` + 内置插件；视觉原语保留 |
| 编辑器查找替换原语 | `FindAll` / 单步 `ReplaceMatches` | 核心编辑命令（UI 接线在 P2） |

旧计划中未完成的能力（查找条 UI、问题面板、终端、软换行、多光标、会话恢复、主题选择器等）不再按旧 M 编号推进，统一并入下方 P2–P10（以 §12 对齐矩阵编号为准）。

### P1 插件内核 MVP（已完成，2026-12-19）

状态：已完成。提交：`4736427`（清单/校验/权限模型）、`8d935e9`（注册表/状态存储）、`c0d594f`（发现）、`4c4cb62`（Lua 运行时）、`8797208`（管理器/输出/夹具）、`48b7f7b`（App 接线与安全模式）及本次文档提交。

目标：先立"插件优先"的地基，用最小代价走通完整插件闭环。

已落地：

- `internal/plugin`：`plugin.json` 清单解析/校验（未知字段与未支持贡献点告警；`apiVersion`/`engines.oen` 判定）；权限模型（`true`/`false`/作用域列表，子集授权、路径作用域）；贡献点注册表（原子注册、按插件整体撤销）；`plugins.json` 状态与授权持久化（损坏自动备份恢复）；四级发现（用户 > 工作区 > 系统；工作区默认未信任不加载；内置 `fs.FS`）；内置插件首次发现自动预授权。
- Lua 运行时（`gopher-lua`，纯 Go）：仅开放 base/table/string/math，移除 `dofile/loadfile/load/loadstring`，无 io/os/package/debug；`require("oen")` 提供 `commands.register/execute`、`ui.notify`、`workspace.root/readFile/writeFile/list`、`storage.get/set`、`log`/`print`；每次回调 2s 执行预算（超时中断死循环并停用插件）；权限网关拒绝并记录输出；工作区路径防穿越与符号链接逃逸；每插件私有文件存储；嵌套命令调用共享外层预算。
- 管理器：审批队列（同意/拒绝/权限扩大重新确认）、启动插件与懒激活（隐式 `onCommand`/`onView` 与 `Trigger`）、`Enable/Disable/Refresh`、连续 3 次失败或超预算自动停用、`--safe-mode`、输出通道（按插件 ID 归档、环形缓冲）。
- App 接线：启动加载插件；模态权限确认框（Enter/y 允许，Esc/n 拒绝，期间屏蔽其他按键与鼠标）；命令面板（`Ctrl+K c` 与 `F1`）列出插件命令及 `Plugins: Reload Plugins` / `Plugins: Show Output`；`--safe-mode` / `--disable-plugins` 启动参数；`NewWithOptions` 暴露 Builtin/SystemDir/TrustWorkspace 装配口。
- 夹具插件（`internal/plugin/testdata/plugins`）：声明式主题、声明式语言包、视图/状态栏贡献、启动型 Lua 命令（存储计数 + 通知）、懒激活、越权读取、作用域读写、激活崩溃；死循环插件在测试内动态生成。

验收：安装并启用夹具插件后命令出现在命令面板并可执行；越权调用被拒绝并提示；禁用后命令与视图立即消失；
报错插件不影响编辑器；安全模式零插件加载；全部自动化测试通过。

交接给 P2–P10（P1 明确未包含，详见 §12 与 §8）：

- 插件视图/状态栏项在界面中的渲染（当前在注册表与管理器中生效，尚无视图宿主）；插件管理侧栏视图；Output 面板。
- `internal/quickinput` 独立包抽取（当前复用既有 palette 浮层 + App 级审批框）。
- `plugins/` 一方插件源码目录与 `go:embed` 内置插件（管理器已支持 `Builtin fs.FS`，App 装配口已留）。
- 其余贡献点（语言、LSP、AI、键位、菜单等）的清单结构与消费。

> 阶段编排说明：原 P2–P6 已按 **ttt 功能一比一对齐矩阵（§12）** 重排为 P2–P10。每个阶段完成的硬标准 =
> 对应 T 编号全部通过验收并有自动化测试/编号冒烟用例；任何 T 编号不得被静默移出当前阶段。

### P2 VS Code 化工作台 + 核心编辑对齐（T1、T2，命令/键位/设置/浮层/菜单框架）

目标：工作台骨架与编辑器基础能力达到 ttt 同等水平。

- 工作台：菜单条、活动栏、主侧边栏、编辑区、底部面板、状态栏、右侧辅助侧边栏；通知/对话框/右键菜单/焦点栈/鼠标。
- 键位：`when` 上下文、多段和弦、键位编辑 UI、`ttt` 键位预设；命令注册表与命令面板、快速输入统一原语（`internal/quickinput`）。
- 设置：JSONC 设置 + 用户/工作区作用域 + schema 驱动设置 UI + 格式化校验；配置损坏提示与备份。
- 编辑：T1 全部（多光标整套、行操作与文本变换、注释切换、折叠、软换行与语言覆盖、查找替换条含正则/大小写/异步扫描计数/
  Stop/替换全部、跳转行、滚动命令、括号匹配与配色、自动 indent/dedent/auto closing/auto surround、缩进检测与
  `.editorconfig`、外部变化重载、链接、大文件保护、标签 pin/reopen/move）。
- 分屏与会话：T2 全部（最多 16 组、共享文档多视图、拖拽换组、分隔调整、焦点切换、会话恢复与清理）。
- 验收：键盘/鼠标分别完成 ttt editor.md 与 reference/keybindings.md 中全部编辑与分屏操作；
  快照覆盖各区域；`--safe-mode` 下基础编辑可用；T1/T2 全部编号勾选。

#### P2 进度（2026-12-20，已完成）

已完成并有自动化测试（提交 `6bbdebe`、`7d7e110`、`7ce7a00`、`7b1b870`、`32b0646` 及本次文档提交）：

- **键位系统** `internal/keymap`：和弦与多段序列解析（含 `+`、`,` 键与修饰顺序规范化）、`when` 表达式
  求值（`&&` `||` `!` `()` `==` `!=`、字符串/数字/布尔/上下文键）、前缀等待与提示、用户
  `keybindings.json` 覆盖与 `"-"` 删除、**VS Code 默认预设**与 **ttt 键位预设**（按 ttt reference
  映射，保留 VS Code 预设下的旧 P0 Ctrl+K 别名）、which-key 和弦提示浮层、键位表查看面板（只读）。
- **命令注册表**：全部命令单一入口（`runCommand` / 命令面板 / 键位 / 插件桥）；命令面板显示当前快捷键，
  合并插件命令与管理命令；`Ctrl+Shift+P`、`Ctrl+P`、`F1`、ttt `Ctrl+P`/`Ctrl+K P` 等。
- **编辑器内核**：多光标全套（Ctrl+D、Ctrl+K L、Ctrl+K U、Alt+Click、Alt+Shift+↑/↓、Alt+Shift+←/→、
  Alt+Shift+I、Escape 折叠、`N cursors` 状态）与多光标单步撤销；行操作（Alt+↑/↓、Ctrl+K K、
  Ctrl+Enter、上方插行、复制行、Ctrl+K J）；文本变换（大小写/标题、升/降序、反转、去重、修剪尾随空白、
  选区拆行）；注释切换（按语言前缀/包裹）；单词导航/删除与智能 Home；括号匹配高亮与 Ctrl+K M；
  缩进折叠（Ctrl+K [ / 0 / 9，折叠行隐藏渲染、跳行跳过、折叠摘要）；正则/大小写查找替换与批量单步撤销；
  自动缩进/反缩进/括号引号配对；缩进检测与 `.editorconfig`（glob/继承/root/ResolvedIndent）；
  大文件高亮关闭/只读保护。
- **查找替换条**：Ctrl+F / Ctrl+R / Ctrl+H，选区预填、Alt+C / Alt+R / Alt+X、F3 / Shift+F3、
  正则捕获组替换、替换当前/全部单步撤销、大文件异步分批扫描与取消、999999 计数上限与 `+`、
  无效正则提示、替换行保留内容。
- **导航与滚动**：跳转行 Ctrl+G（`:line`，越界钳制并提示）；scrollLineUp/Down 与 scrollUp/Down。
- **外部变化**：文件监听自动重载（上限 `autoReloadMaxMB`）、脏缓冲冲突 `↻ Reload` 指示与
  Reload File from Disk；修改自动清折叠。
- **标签**：pin、Close Others / Close All / Close All Saved（ttt 语义：保留 pinned 与脏标签）、
  Reopen Closed Tab、Move Left/Right、Next/Prev、拖拽组内排序。
- **分屏与会话**：最多 16 编辑组（左右/上下二叉分割树）；新组独立未命名占位编号，打开文件替换未编辑占位、
  编辑后占位保留为独立标签；共享文档多视图（Open to the Side、Explorer File to Side、
  Move to Other Group：共享 Doc/History/保存状态、独立光标与滚动）；跨组拖拽（标签中心定位、落编辑区追加、
  Esc 取消、pin/未保存/撤销/视图随标签移动、空源组移除）；分隔线拖拽与 Equalize Sizes、
  活动组竖向边框高亮（`highlightActiveSplit` 可关）、分隔线首内容列点击命中；焦点 Ctrl+K ←/→/↑/↓、
  F6/Shift+F6 循环（编辑组→侧栏→面板）、点击组切换；会话恢复（`restoreTabs`、`sessions/`、
  每会话 128 标签 / 32 会话 / 30 天清理、布局/组/焦点/标签/光标/Top/pin、不存 untitled/undo，
  显式 CLI 文件跳过恢复、`Session: Clear Saved Tabs`、关闭全部清空记录）。
- **工作台脚手架**：底部面板占位（Problems / Output / Terminal）、菜单条开关（横条呈现，下拉菜单待 P8）、
  状态栏新增 N cursors / 缩进 / READ ONLY / ↻ Reload、通知、设置面板（部分开关回写 `settings.json`）。
- **配置**：`keymapPreset`、`wordWrap`/`wordWrapColumn`/`wordWrapBreak`/`languageOverrides` 解析、
  `autoIndent`/`autoDedent`/`autoClose`、`showMenuBar`、`showPanel`、`autoReload`/`autoReloadMaxMB`、
  `largeFileHighlightMB`/`largeFileReadOnlyMB`、`showLineNumbers`/`showIndentGuides`、`restoreTabs`、
  `highlightActiveSplit`、`tabBarStyle`、`bracketPairColorization`、`fullLineSelection`；`config.Save`。

第二批已完成（2026-12-20，提交 `32b0646`）：

- **软换行**（T1-12）：`internal/ui/wrap.go` 分段算法（word/character、断点集合、宽字符、tab 制表位、空格留边、
  超长 token 溢出断行、`WrapRowOf` 边界规则）；App 侧 wrap 布局缓存（版本/折叠签名/宽度/模式/tab 宽度失效）、
  多行渲染（行号只出现在首行、续行 `↪` 标记、活动行背景覆盖所有折行、选区/搜索/折叠摘要跨行）、
  光标屏幕映射、鼠标点选映射、上下/翻页按视觉行移动并保持目标显示列、滚动命令（scrollLine/scrollUp/Down）
  按视觉行工作、状态栏滚动百分比、大文件 20000 行以上回退单行模型；每语言覆盖与 markdown 默认换行生效。
- **括号对配色**（T1-10）：`internal/editor/colorize.go` 跨行栈式深度（错配/未匹配规则、深度 mod 8），
  渲染按深度 8 色着色并保留选区背景；`bracketPairColorization` 设置即时生效。
- **自动包围**（T1-18）：`internal/editor/surround.go`，有选区时输入括号/引号包裹选区并保持内部选中，
  多光标同时包裹/混合裸光标插入单步撤销。
- **链接交互**（T1-17 编辑器部分）：`internal/editor/links.go` 识别 HTTP(S) URL 与 `path:line[:col]` 文件引用
  （Windows 盘符、`./`/`../`、尾部标点/括号修剪、排除时间与版本号、相对路径解析）；Ctrl+悬停下划线、
  Ctrl+点击文件引用在编辑器打开并定位到行列、URL 用平台默认浏览器打开（`openURLFunc` 可注入），
  失败提示 toast。
- **右键上下文菜单**：标签菜单（Split Right/Down、Close Split、Open to the Side、Move to Other Group、
  Pin/Unpin、Close Tab/Others/All Saved、Move Left/Right、Copy Path）与编辑器菜单（Cut/Copy/Paste/Select All、
  Toggle Comment、Uppercase/Lowercase、Find/Find and Replace、Go to Line、Go to Definition、Command Palette），
  支持键盘 Up/Down/Enter/Esc、鼠标点选、外部点击关闭；渲染在浮层最上层。
- **标签栏样式**（T1-23 部分）：`extended`（常规单行标签条）、`hidden`（仅细分隔线，无鼠标标签目标，
  键盘/面板/关闭等标签操作仍可用）、`auto-hide`（指针移到标签条顶边展开、离开收起）。
- **设置体系**（`internal/config/workspace.go`、`schema.go`）：工作区 `.oen/settings.json` 作用域（全指针 overlay
  仅覆盖显式键，嵌套 `lsp`/`languageOverrides` 按项合并，损坏回退用户设置）、`SaveScoped` 仅写入差异键、
  `RemoveWorkspace`；用户 `settings.json` 损坏时备份到 `settings.json.bak` 并由 `LoadWithStatus` 报告，
  启动 toast 提示；schema 条目（编辑↔外观↔文件↔键位分组、枚举/范围，第三批后共 29 项），`GetSetting` 显示值。
- **设置面板重写**：完全由 schema 驱动（布尔切换、枚举循环、数值/字符串输入校验并回写 `settings.json`），
  新增 `Preferences: Open Settings (JSON)`、`Preferences: Open Workspace Settings (JSON)`、
  `Preferences: Open Keyboard Shortcuts (JSON)`（缺失时自动创建并打开）、`Preferences: Reload Settings`。
- **CLI**：启动按 `config.LoadWithStatus` + `LoadScoped(root)` 加载用户与工作区设置，损坏提示通过
  `Options.SettingsNotice` 进入启动 toast。

第三批已完成（2026-12-20，提交 `133e9b7` 及本次 links.native / 文档提交）：

- **工作台壳层（活动栏 + 侧栏视图 + 辅助侧栏）**：左侧 4 列活动栏（Explorer / Search / Source Control /
  Run and Debug / Extensions，底部 AI 辅助栏开关与 Settings）；点击活动图标切视图/再点当前图标隐藏，
  顶栏下方活动栏贯穿 body；`Ctrl+Shift+E/F/G/D/X`（vscode 与 ttt 预设均绑定）；侧栏统一标题头；
  侧栏宽度拖拽（边界列起拖、最小 16/最大 80）并在松手时写回 `explorerWidth` / `settings.json`；
  非 Explorer 视图：Search（输入即打开预填查询的实时 grep，Enter 打开空查询）、Source Control
  （当前分支 + 按路径排序的变更文件列表，状态徽标、Enter/点击打开、`r` 刷新）、Run and Debug（P7 占位）、
  Extensions（插件列表、状态点、版本、Enter/点击启停、错误/待审批状态）；鼠标滚轮与点击行选择。
  右侧辅助栏（AI 占位）：`Ctrl+Alt+B` 或底栏 AI 图标开关，宽度 22..1/3 屏，不抢占焦点、吞掉点击；
  内容明确标注 AI 能力由插件提供（P9 平台）。
- **键位编辑 UI**：`Ctrl+K Ctrl+S` / Open Keyboard Shortcuts 的键位面板变为可编辑——Enter 打开输入框
  （预填当前键序列，支持多段如 `ctrl+k ctrl+s`；输入框新增 Ctrl+U 清空、Ctrl+A/Ctrl+E 行首行尾），
  保存到 `keybindings.json`（`internal/keymap/edit.go`：Load/SaveUserFile 原子写、Upsert/Remove/AddUnbind/
  RemoveUnbind/HasUserOverride）；编辑默认绑定时自动为旧键写入 `-` 解绑项（旧键不再同时生效）；
  冲突时警告"also assigned to …"；Delete 删除选中快捷键（用户项移除，默认项写解绑项恢复）；
  "Reset All Custom Keybindings…" 二次确认后清空用户覆盖；无键位绑定/未注册命令仍以调色板行呈现。
- **缩进选择器**：点击状态栏缩进项（Spaces: N / Tabs: N）或 `Change Indentation…` 打开 7 项选择面板；
  `internal/editor/reindent.go` 的 `Reindent(useTabs, tabSize)`（按显示列/旧缩进单位折算、空白行清空、
  单步撤销、光标内容列保持）先于 `SetIndent` 执行；只读文件拦截；状态栏立即更新。
- **gutter / 语法 / 选区**：`gutterStyle`（`minimal`=digits+1、`compact`=digits+3、`extended`=digits+5，
  ttt 宽度；extended 增加折叠列 chevron；minimal 无 git bar/sign）；`syntaxHighlight` 开关与
  `View: Toggle Syntax Highlighting`；`fullLineSelection` 关闭时仅高亮换行处 1 格、开启时延伸到右边缘。
- **links.native**：`linksNative` 设置（默认 false）开启后，编辑器文本中 HTTP(S) URL 的单元格附加
  tcell `Style.Url`（OSC 8，由外层终端负责悬停/点击），App 不再自启浏览器；`path:line[:col]` 文件引用
  在 native 模式下仍由编辑器打开并定位行列。
- **系统剪贴板**：`internal/clipboard`（Windows 直接调用 Win32 `CF_UNICODETEXT`，无 cgo/外部依赖；
  macOS pbpaste/pbcopy；Linux 按序回退 wl-paste/wl-copy、xclip、xsel；其它平台 ErrUnavailable）；
  App `copy/cut/paste` 接入系统剪贴板并保留进程内回退缓冲，粘贴时 CRLF→LF；测试使用内存后端。
- **配置**：`gutterStyle`、`syntaxHighlight`、`linksNative` 进入 schema、工作区 overlay、SaveScoped 差异、
  设置面板即时生效；`ShowTrailingNewline` 默认值保持现状（见下）。
- **测试**：clipboard（含可选真实往返）、keymap 编辑 17 例、editor reindent 13 例、App 活动栏/视图切换/
  辅助栏/缩进选择/键位编辑/系统剪贴板/gutter/语法/fullLineSelection/OSC8/侧栏拖拽宽度持久化。

第四批 P2 收尾（2026-12-20，已完成；提交见本次文档更新前的代码提交）：

- **`internal/quickinput` 独立包**：泛型 `List[T]`（NewList/Filter/Type/Backspace/Move/Selected/SetItems/ReplaceAll/Clear，
  基于 finder.Fuzzy 并回填匹配位置）、`Input`（光标/插入/删除/Home/End/Clear/String）、`Confirm`
  （标题/消息/选项/Choose/OptionAt）；App 的 `Palette` 嵌入 `*quickinput.List[PaletteItem]`，`InputBox`
  嵌入 `*quickinput.Input`，键位/过滤/移动/输入编辑由该包实现（上下文菜单仍为 App 层原语）。
- **工作区 overlay 删除语义**：`lsp` 条目值为 `""` 删除该键（基 map 不修改）；`languageOverrides` 条目为
  JSON `null` 删除该语言覆盖（显式 `{}` 仍保留空覆盖）；`SaveScoped` 对缺失的 base 键输出 `"key": ""`
  与 `"lang": null`，`LoadScoped(SaveScoped(...))` 可往返删除；未知键忽略、损坏回退不变。
- **尾随换行显示**：`showTrailingNewline` 默认 true（schema 默认 On）；`core.LoadDocWithTrailingNewline`
  在 false 时丢弃文件末尾换行产生的合成空行，`editor.LoadWithTrailingNewline` + App `loadBuffer` 在
  打开/重载/会话恢复时按设置加载；false 时保存按缓冲区实际行写出（不自动补末尾换行），用户自行在末尾
  插入空行则写出换行；切换设置作用于之后打开或重载的文件（与 ttt 的 buffer 级行为一致）；未引入
  `insertFinalNewline`（P8 外观/保存选项时再评估）。
- **底部面板真实内容与交互**：Problems 聚合所有打开标签页诊断（路径/行/列/消息、严重级图标，活动标签优先），
  `Enter`/双击跳转并聚焦编辑器（自动展开折叠）；Output 显示插件输出通道（`[`/`]` 或 ←/→ 切通道、`c` 清空
  当前通道、无输出/空通道提示）；Terminal 仍为 P4 占位；`Tab`/`Shift+Tab` 或 `p`/`o`/`t` 切面板标签，
  `Esc` 返回编辑器；鼠标点击面板标签、滚轮滚动、Problems 行点选与双击跳转；新增 `Panel: Show Problems/Output/
  Terminal`、`Panel: Focus Bottom Panel` 命令与 `plugin.OutputStore.ClearChannel`。
- **菜单条下拉菜单**：File/Edit/Selection/View/Go/Run/Terminal/Help 八套菜单（含快捷键标注与全部命令入口），
  鼠标点击顶栏标题或在菜单条隐藏时用 `menu.*` 命令 / ttt 预设 `Alt+F/E/S/V/O/H` 打开；复用上下文菜单浮层
  （Up/Down/Enter/Esc、点击外部关闭），打开时顶栏对应标题高亮。Options 菜单提供 Editor/Appearance/Files/
  Keymap/General 分类（打开对应分组的设置面板）与常用开关（Word Wrap、Tab Bar Style、Gutter Style、
  Full Line Selection、Show Trailing Newline、Syntax Highlighting、Links Native、Menu Bar、Indentation、
  Settings JSON）。完整嵌套 Options 子菜单仍按 §12 T9 在 P8 交付。
- **标签栏三样式与 More 菜单**：`extended` 为 3 行（顶边 active tab 圆角框、标签行、基线），`hidden` 为 1 行分隔条
  （编辑器多出 2 行，无 tab/More 鼠标目标）；活动组边框从标签栏下方开始绘制避免覆盖标签框；`auto-hide`
  悬停顶边 50ms 展开为 3 行、离开条带+1 格 grace area 100ms 后收起；菜单或标签拖拽期间保持展开；
  焦点延伸/分隔线拖拽/标签拖拽/右键菜单命中均按条带高度与范围处理；聚焦条带右侧 `⋮` More 按钮打开
  Tab Actions 菜单（仅 Split Right / Split Down / Close Split）；屏幕高度 <9 时回退单行。
- **测试**：quickinput 30 例、workspace overlay 删除/往返 6 例、core/editor trailing newline 若干例、
  App p2d_test（Problems/Output 交互、菜单与 Options/ttt Alt 快捷键、More 菜单/grace/菜单保持/高度、
  showTrailingNewline 打开重载保存、auto-hide 时序）；既有测试更新为 3 行标签行/菜单后条带位置。

P2 结论：P2 范围内功能与验收项已完成。仅余明确归属后续阶段的项目（不阻塞进入 P3）：

- Options 完整嵌套子菜单（P8，矩阵 T9）；右侧辅助栏表单配置与输入（P9）；底部 Terminal 真实终端（P4）；
  Markdown 预览/diff/终端共用链接（P6/P5/P4）；语言模式选择器（P6）；大文件阈值基准测试（P10 性能门禁）；
  `insertFinalNewline` 保存选项与首条缩进参考线高亮（P8 外观选项）。
- 键位编辑暂无独立的"新增命令绑定"入口（可编辑现有行或手改 `keybindings.json`）。

### P3 工作区、资源管理器、导航与搜索（T3、T4）

目标（全部）：多根工作区与 `.oen` 工作区文件、CLI 打开语义（多根/文件/行:列/单文件窗口）；资源管理器全功能
（CRUD、Duplicate 命名、Trash 三平台、Open in Terminal、Reveal+autoReveal、compact folders、hidden/gitignored、
git 状态颜色与 dim staged、筛选 `/`/Search in Folders、侧边栏布局持久化）；快速打开（`?` 帮助主题、最近命令历史）、
命令面板历史与帮助、Outline 入口（符号数据 P6 接入）、克隆仓库；侧边栏搜索视图与 ripgrep（rg 缺失时 Go 回退）、
分组计数、选区预填、防抖、大小写/正则、包含/排除 glob、多根、跨文件替换、展开折叠/清除/帮助。

#### P3 第一批已完成（2026-12-20，提交见本次文档更新前的代码提交）

- **资源管理器 CRUD（T3 部分）**：
  - `New File…`（`a` 键 / 右键菜单 / 命令，默认在选中目录或选中文件的父目录；名称支持 `a/b.txt` 子路径并自动建父目录；
    拒绝绝对路径与 `..` 穿越；创建后打开文件并选中树行）、`New Folder…`（`A` 键；空目录也会出现在树中）。
  - `Rename…`（`F2`；禁止路径分隔符与穿越、冲突检测；有未保存缓冲区位于目标下时阻止；重命名目录会级联更新
    所有打开标签的路径/语言/高亮/git diff；选中新路径）、`Duplicate`（`d`；ttt 命名 `name copy.ext`、
    `name copy 2.ext`…，复制文件保留权限、递归复制目录；保持选中原项以便连续复制生成 copy 2）、
    `Delete (Trash)…`（`Delete`；输入 `yes` 确认；调用 `internal/trash` 移动到系统回收站/废纸篓/XDG Trash；
    先阻止脏缓冲区；成功后关闭被删路径下的标签并刷新树与 git）、`Copy Path`（`y`，写入系统剪贴板）、`Refresh`（`r`）。
  - Explorer 右键菜单（非根行含全部操作，根行仅 New File/New Folder/Copy Path/Refresh）；树渲染支持空目录
    （`finder.WalkDirs` 与 `buildTree` 显式补目录）；操作失败均有 toast 提示。
  - `internal/trash`：Windows `SHFileOperationW(FO_DELETE, FOF_ALLOWUNDO|FOF_NOCONFIRMATION|FOF_SILENT|FOF_NOERRORUI)`
    （shell32 不可用/失败包装 `ErrUnavailable`）；macOS `osascript` Finder delete（argv 传路径避免注入）；
    Linux 优先 `gio trash`，否则手写 XDG Trash（`$XDG_DATA_HOME/Trash` files/info、名称去重、`.trashinfo`、跨文件系统 copy+remove）；
    `Available()`。App 通过 `a.trashMove` 注入便于测试，不静默永久删除。
- **快速打开与命令历史（T3 部分）**：
  - 命令面板 MRU：`runCommand` 成功后记录命令 ID（最多 8 条，去重移到最前），命令面板空查询时最近使用命令排在最前；
    历史持久化到 `<config>/state.json`（原子写，缺失/损坏忽略，下次启动加载）。
  - `?` 帮助主题：在 Find File（`Ctrl+P`）或命令面板输入 `?` 自动切换到 “Help Topics” 面板，含快捷键、命令面板、
    快速打开、实时搜索、跳转行、定义跳转、多光标、查找替换、Search/Source Control/Extensions 视图、Explorer 操作、
    设置、菜单条、标签栏样式等 15 个主题，可继续输入过滤并回车执行。
- **侧边栏 Search 正式视图（T4 部分）**：
  - 输入框内联编辑（侧栏聚焦时直接键入/Backspace；选中单行文本后打开 Search 视图自动预填并搜索）；
    选项条可点击或快捷键：`Aa`（Alt+C 大小写）、`.*`（Alt+R 正则）、`inc`（Ctrl+I 包含 glob）、
    `exc`（Ctrl+E 排除 glob）、`✕` 清空；摘要行显示 `Searching…`/`N results in M files`/`No results`/`Error: …`。
  - 150ms 防抖异步搜索（序号丢弃过期结果；`searchOptsFn` 可注入测试）；结果按文件分组树（文件头 + 匹配行，
    文件头 `▾/▸` 折叠展开、匹配计数、匹配 rune 高亮、行:列 前缀），键盘 ↑↓/PgUp/PgDn/←→/Enter/Esc 与
    鼠标点击 chip/行/chevron/双击跳转/滚轮；命中进入文件时保留折叠状态。
  - 跨文件替换：`sidebar.searchReplace` 命令或 Search 视图 `Ctrl+H` 触发；查询为空先提示查找词，再提示替换词；
    `search.ReplaceWithOptions` 字面量/正则（`$1` 捕获）/smart-case/Include/Exclude；替换后自动刷新树、git、
    重载对应干净打开标签并立即刷新当前 Search 结果；脏缓冲区不覆盖并提示 “unsaved buffer(s) left untouched”。
  - `internal/search` 扩展（队友产出）：`Options{Regex,CaseSensitive,WholeWord,Include,Exclude,Max}`、`GlobMatch`
    （`*`/`?`/字符类/`**` 跨目录、无 `/` 模式同时匹配 basename、反斜杠归一）、`FindWithOptions`/`FindChecked`
    （无效正则报错；字面量无 glob 用 rg，其余 Go 回退；位置/列号按 rune 计算；rg 路径跳过 `finder.SkipDir` 目录）、
    `ReplaceWithOptions`（原子写、保留权限位与换行、跳过二进制/超大文件、统计 Files/Matches/Skipped/Errors）。
  - `internal/quickinput.List.Filter` 修正：空查询保持调用方顺序（不再被 Fuzzy 按分数/长度/字母重排），
    命令 MRU 与文件遍历顺序得以保留。
- **测试**：search 新增 Options/GlobMatch/Replace 用例；trash 平台测试与交叉编译；App p3_test 覆盖 Explorer
  CRUD/右键菜单/脏保护/重命名重定向/连续复制命名/回收站注入、帮助主题与命令历史持久化、Search 视图
  结果树/选项/折叠/glob/正则错误/预填/跳转/防抖时序/替换流程与 toast、空目录建树（通过新建空目录选中断言）。

#### P3 第二批已完成（2026-12-20）

- **多根工作区（T3-02）**：
  - `App` 增加 `roots`/`rootNames`/`workspaceFile`（`roots[0]` 与既有 `root` 保持一致，单根路径全部沿用旧逻辑）。
    `workspace.go`：`workspaceRoots`、`rootForPath`（嵌套根取最长匹配，保持独立）、`SetWorkspaceFolders`、
    `addWorkspaceFolder`/`removeWorkspaceFolder`（重复路径忽略、禁止移除最后一个根）、`expandedKey`（根 0 仍为
    bare 相对路径，根 >0 用 `\x00<root>\x00` 前缀，删除根 0 时迁移前缀键）、`workspaceSessionKey`。
  - Explorer 树每个根一行可折叠分组（`TreeNode.Root`/`TreeRow.Root`），目录展开状态按根隔离，根右键菜单含
    Add/Remove Folder to Workspace、Add/Remove Favorite、Reveal、hidden/compact/gitignored 开关；快捷打开/激活/重命名/
    复制/删除/新建均按行所属根解析绝对路径；`openExplorerFileToSide` 同步修正。
  - 快速打开（`Ctrl+P`）跨根列出文件（Detail 前缀根名），最近文件优先且不重复，Run 打开对应根绝对路径。
  - Search 侧栏与实时 grep 跨所有根：`search.Match.Root` 标记来源根（`internal/search` 仅新增字段，单根语义不变），
    侧栏结果树在多根时插入根分组头行（可折叠，摘要显示 `N folders`），文件折叠键 `itoa(root)+":"+path`（单根仍为
    `path`），Enter/点击跳转用 `openLocationInRoot`；跨根替换 `replaceInFiles` 逐根 `ReplaceWithOptions` 聚合、
    按绝对路径重载干净标签；grep 浮层按总上限 500 条聚合各根命中。
  - Git：`gitByRoot` 缓存每根 branch/isGit/entries；`refreshGit`/`refreshGitAsync` 遍历所有根；多根时
    `applyActiveGit` 在 `syncGroup`/切换标签/分组/鼠标切组/缓冲区切换后把活动标签所在根的 branch/entries 镜像到
    状态栏字段；`updateGitDiff` 按标签所属根计算；Changes 视图多根时每仓库一个根头行 + 文件行（单根仍直接读
    `gitEntries`，注入式测试不受影响）；Explorer 徽标读取行所属根的状态。
- **工作区文件（T3-03）**：`internal/config/workspacefile.go`——`{"folders":[{"path":"app","name":"可选"}]}` JSONC，
  `LoadWorkspaceFile` 相对工作区文件目录解析、去重、跳过不存在/非目录、无有效根报错；`SaveWorkspaceFile` 原子写、
  路径尽量存为相对（slash）并省略默认 name。App：`OpenWorkspaceFile`、`SaveWorkspaceAs`（命令
  `workspace.saveAs`/`workspace.openWorkspace`）、工作区显示名取文件名；多根会话以 `workspace:<file>` 为键落盘/恢复。
- **CLI 打开语义（T3-01、T3-13）**：`cmd/oen/launch.go` + `main.go` 重写——`--workspace <file>`、`--welcome`
  （跳过会话恢复）、`--safe-mode`/`--disable-plugins`、`--version`/`-h`；位置参数任意混用文件夹/文件，文件支持
  `file:line`、`file:line:col`（`splitLocation`：字面存在优先、从右剥离数字后缀、保留 Windows 盘符、
  `weird:12` 这类真实文件优先），`--workspace` 的 folders 与位置 folder 参数去重；`-` 或「stdin 为管道且无位置参数且
  非 --welcome」读取 stdin 打开未保存 untitled 标签（`App.OpenUntitledText`）；仅文件参数进入单文件窗口
  （`App.SetSingleFileFiles`：工作区根=首文件目录、Explorer/快速打开只列显式文件、不写会话）；`App.OpenFileAt` 打开并定位。
- **Explorer 扩展（T3-06/08/09/12）**：
  - `compactFolders`（默认开，state.json 持久化）：`compactTree` 把单子目录链折叠为 `a/b/c` 单行（`CompactName`），
    展开/折叠/过滤/图标仍按顶层 rel；关闭后恢复逐级行。
  - hidden 切换：`finder.WalkOpts`/`WalkDirsOpts`（includeHidden 时显示除 `.git` 外的点目录）；`explorer.toggleHidden`。
  - git-ignored 切换：`git.Ignored`（`git ls-files -z --others --ignored --exclude-standard`）+
    `filterIgnoredPaths`（隐藏被忽略文件及内容全被忽略的目录）；`explorer.toggleGitIgnored`，默认显示（关闭）。
  - `/` 内联筛选：`treeFilter`/`treeFilterEditing`，`filterNode` 生成裁剪树（保留祖先上下文行，直接命中行标
    `FilterMatch`，绘制时上下文行 dim），跨根过滤，选中首个直接命中；编辑态 Up/Down/Enter（打开并保留筛选）/Esc
    （清空）/Backspace；继续 Esc 清空。
  - `Reveal in File Manager`：`defaultReveal`（Windows `explorer /select,`、macOS `open -R`、Linux `xdg-open`），
    `revealFunc` 可注入；`autoReveal`（Follow Active File，默认开）在打开/切标签/切组/缓冲区切换时定位树行且不抢焦点；
    根收藏 `favoriteFolders`；`state.json` 新增 `recentFiles`、`sidebarView`、`sidebarVisible`、`explorer{showHidden,
    compactFolders,autoReveal,hideGitIgnored}`、`expanded`（按工作区键存展开键列表）、`favoriteFolders`、
    `searchDebounceMs`（损坏仍忽略）。`toggleTreeDir`/`showSidebarView`/`selectActivityView`/`toggleSidebar` 触发落盘。
- **Search 增强（T4-02/03/04/05/06）**：
  - `search.Options.WholeWord` 实装：字面量 `occurrencesWholeWord`（词=字母/数字/下划线）、正则包裹 `\b(?:…)\b`、
    rg 加 `--word-regexp`、`ReplaceWithOptions` 同步；侧栏新增 `ab` 芯片（Alt+W）。
  - 内联替换行：`searchView.ReplaceOpen/Replace/Focus`，`Ctrl+H` 打开并聚焦替换输入，`Tab` 在查找/替换输入间切换，
    替换行 `Enter` 执行 `replaceInFiles`，`Esc` 先关替换行；`searchInputRects` 支持点击切换焦点；`searchReplaceFlow`
    在 Search 视图可见且有查询时走内联行，否则保留 prompt 流程（空查询流程不变）。
  - 命令 `search.clear`/`search.collapseAll`/`search.expandAll`/`search.help`/`search.configureDebounce`（持久化
    debounce，默认仍 150ms 以保持既有测试时序）。
- **快速打开/导航（T3-05/10/11）**：`recordRecentFile`（OpenPath 调用，最多 12 条持久化），Find File 空查询最近文件在前、
  工作区列表去重；`view.outline` 入口占位（符号数据 P6）；`git.Clone` + `git.clone` 命令（URL→目标目录两步输入，
  异步克隆，成功加入工作区，失败 toast，`cloneFn` 可注入）。
- **测试**：`cmd/oen/launch_test.go`（混用参数、重复根、`--workspace`/`--welcome`/`-`/错误、`file:line[:col]`、
  Windows 盘符、stdin 判定）；`config/workspacefile_test.go`（相对路径往返、JSONC/重复/缺失/绝对回退）；
  `git_test.go` 增 `Ignored`/`Clone` 参数校验；`app/p3b_test.go`（多根树/折叠/快捷打开/增删根、多根搜索分组/折叠/跳转/
  替换/grep、两 git 仓库分支跟随与 Changes 分组、工作区文件保存/重启恢复/多根会话、Explorer compact/hidden/reveal/
  autoReveal/favorites/`/`筛选与 state 恢复、整词/内联替换/芯片/焦点/命令/debounce 持久化、最近文件/克隆/单文件窗口/
  stdin untitled/OpenFileAt/命令注册、gitignored 隐藏与持久化）。既有测试仅更新 Search 芯片数 5→6。

#### P3 第三批已完成（2026-12-20）

- **侧栏标题样式与视图操作按钮（T3-12、T3-08）**：`sidebarTitleStyle`（`label` / `label-icon` / `icon`，state.json
  持久化，命令 `view.cycleSidebarTitleStyle` 循环）；`drawSidebarHeader` 绘制标题并在右侧对齐可点击操作按钮
  （几何 `sidebarActionRects`，点击先于树/列表命中）：Explorer = New File、New Folder、Refresh、Collapse All
  （`collapseAllFolders`，多根折叠根组）、Filter（`/`）；Search = Clear、Collapse All、Expand All、Help；
  Source Control = Refresh；Extensions = Reload。点击标题空白行聚焦侧栏。`explorer.toggleUseTrash` 持久化。
- **嵌套根独立**：`nestedRootRels` + `filterNestedPaths`——父根目录的 Explorer 树、快速打开、搜索/替换（每根
  `searchOptionsForRoot` 追加 `<nested>/**` 排除）与实时 grep（按嵌套前缀剔除命中）都不再包含嵌套根下的文件；
  嵌套文件只归属更深根（`rootForPath` 最长匹配），`SetWorkspaceFolders` 去重仍忽略 `nested/.` 这类重复。
- **Search 内联 Include/Exclude 与焦点循环（T4-02）**：`searchView` 增加 `IncludeOpen`/`ExcludeOpen`，焦点常量
  `searchFocusQuery/Replace/Include/Exclude`；`Ctrl+I`/`Ctrl+E` 与点击 `inc`/`exc` 芯片改为展开并聚焦内联输入行
  （不再弹 prompt）；输入即防抖搜索，Backspace 逐字删除，Enter 回到查找输入；`Tab`/`Shift+Tab`（Backspace 键
  `KeyBacktab`）在可见输入（查找→替换→包含→排除）间循环；`searchInputRects`/`searchInputIDs` 供点击聚焦；
  `Esc` 一次关闭全部次级输入行并回到查找输入，再按才离开侧栏。
- **单条替换与异步替换（T4-04）**：
  - `internal/search.ReplaceAt`：按 1-based 行/列只替换一个匹配（字面量/整词/正则 `$1` 展开、保留 CRLF 与权限、
    原子写）；替换输入中 `Alt+Enter` 或 `Search: Replace Current Match` 语义调用 `replaceCurrentSearchMatch`
    （选中匹配行；文件头/根行给出提示；脏缓冲保留并标记 `diskChanged`）。
  - `internal/search.ReplaceWithOptionsContext(ctx, …)`：逐文件检查取消并返回部分结果 + `ctx.Err()`；
    `ReplaceWithOptions` 委托之。App `startReplaceInFiles`（替换行 `Enter`）在 goroutine 中逐根执行，进度写入
    Search 摘要行（`Replacing in <root> (i/n)… · Esc cancel`），`Esc` 调 `cancelReplace()` 在文件间取消，
    完成回调 `finishReplace` 统一重载干净标签、刷新树/git/结果并弹出成功/取消/跳过汇总；`replaceFn` 可注入测试。
    同步 `replaceInFiles` 保留给 prompt 流程与直接调用测试。
- **Explorer 删除/复制补全（T3-07）**：`useTrash` 开关（默认开，state.json 持久化，命令/根右键菜单
  `explorer.toggleUseTrash`）；关闭后 Delete 输入 `yes` 确认永久删除（`os.RemoveAll`，不调用回收站后端，toast 警告）；
  `copyTree` 保留符号链接（`Readlink`+`Symlink`，不再静默跳过）。
- **测试**：`internal/search/extra_test.go`（整词字面量/正则/替换、`ReplaceAt` 字面量/整词/正则捕获/错误路径、
  取消上下文）；`app/p3c_test.go`（侧栏标题样式循环与持久化/动作按钮点击/折叠全部/搜索视图动作、内联
  include/exclude/Tab 循环/Backtab/点击聚焦/单条替换/异步进度与 Esc 取消、多根嵌套非 ASCII 验收夹具：树/快速打开/
  搜索分组列号/筛选/跨根替换、useTrash 永久删除与持久化、目录复制保留符号链接）。既有 `p3b` 内联替换用例改为等待
  异步完成 toast。
- **矩阵签收**：§12.3 T3-01/02/03/05/06/07/11/13 标为完成，T3-08/09/10/12/14 标为部分并注明随后续阶段/余项；
  §12.4 T4-01/02/03/05/06 标为完成，T4-04 标为部分（无预览确认与跨文件撤销，取消为文件间粒度）。

#### P3 仍待完成（均为后续阶段项或细节余项）

- Open in Terminal（P4 终端）；Explorer 图标显示开关与 staged 条目 dim（T3-09 余项）；快速打开预览标签语义
  （T3-10 余项）；侧栏/面板顺序自定义（T3-12 余项）；Search 结果预览确认与跨文件撤销、大文件逐文件进度百分比
  （T4-04 余项）；欢迎页收藏/最近（P8）；Outline 真实符号（P6）；单实例 reuseWindow（P10）；断点/Watch 持久化
  （P7）。
- 验收：多根/嵌套根/忽略文件/未跟踪文件/非 ASCII 路径夹具已由 `TestMultiRootNonASCIIAndNestedRootAcceptance` 等覆盖。

### P4 终端、面板与外部应用（T5）

- 完整终端模拟器（PTY/VT 转义/24-bit/256 色/alternate screen/scrollback/鼠标滚轮/Shift+PgUp/PgDn/选择复制粘贴/
  Ctrl+V 行为/终端选择样式/padding_x/shell 与 args）、面板与编辑器终端标签、重命名、关闭与退出策略、
  shell integration（OSC133/bash rcfile）、快捷键转发（SendNextKey/forwardShortcuts/Ctrl+F6）、
  终端链接与 OSC8 native、终端 ANSI 主题联动。
- 底部/右侧面板框架（Terminal/Problems/References/Output/插件面板）、停靠切换、taller/shorter、
  focus/restoreVisibility、面板标签顺序。
- Output 面板多通道（LSP 日志、debug:<target>、formatter、插件输出、search/update、清空/切换）。
- Apps 侧栏全功能（配置模型、{file}/{dir}/{workspace} 占位符、location editor|panel、keepOpen、Open With、
  Open Current File With、运行中聚焦、Add App/Remove App、App: 命令、侧边栏/面板焦点循环）。
#### P4 第一批已完成（2026-12-20）—— 终端内核与终端面板

- **依赖**：`github.com/eugenioenko/xterm-go v0.1.3`（纯 Go headless VT/xterm 模拟器，VT500/xterm.js 移植）与
  `github.com/aymanbagabas/go-pty v0.2.3`（跨平台 PTY/ConPTY）。
- **`internal/terminal` 终端内核（T5-01/04/08 基础）**：
  - `palette.go`：`Palette{Ansi[16],Fg,Bg,Cursor,SelectionBg,SelectionFg}`、`DefaultPalette`、`IndexedColor`
    （16 调色板 / 16-231 6×6×6 立方 / 232-255 灰阶）、`ResolveColor`（default/palette/RGB）、`StyleFor`（粗体/
    暗淡/斜体/下划线/删除线/闪烁/inverse/invisible）。
  - `keys.go`：`EncodeKey(ev, appCursor)`——tcell v3 的 `KeyCtrlA..KeyCtrlZ` 常量映射 C0 字节、rune/Ctrl/Alt
    组合、光标 CSI `[A..H/F` 与 DECCKM SS3 `OA..OF`、修饰键 `CSI 1;m X`、`~` 系列（Insert/Delete/PgUp/
    PgDn/F5-F12）、F1-F4 SS3、Tab/Backtab（`[Z`）、Enter/Backspace/Escape；`BracketedPaste`（剥离内容里的
    `[201~`）、`NormalizePaste`（换行→CR）。
  - `session.go`：`Backend` 接口（PTY 或内存 loopback）、`Options`、`Session`；`New` 解析 shell/args 启动 go-pty
    （`ptyBackend` 的 waiter goroutine `cmd.Wait` 回收进程，并在 150ms drain 宽限后关闭 ConPTY 以解除 Windows 上
    `Read` 的阻塞）；`NewWithBackend`/`LoopbackBackend`（`Emit`/`Input`/`TakeInput`/`LastSize`/`Killed`）供测试；
    `OnData` 把模拟器应答（DSR 等）回写后端；OSC 标题/响铃回调；`View` 锁内快照（Line/LineAt/YBase/YDisp/Cursor/
    AltScreen/AppCursor/BracketedPaste/Modes/LinkData）；`Resize`（下限 2×1，同步 emulator+PTY）、`ScrollLines/
    ScrollToBottom/ScrollToTop/ScrollToLine/AtBottom`、`Paste`、`EncodeKey`、`WriteInput`、`Title/Alive/Done/ExitErr/
    Close`（幂等，Kill+Close，OnExit 仅触发一次）。`ResolveShell`（空 shell：Windows `%COMSPEC%`→cmd；Unix
    `$SHELL`→/bin/bash→zsh→sh）、`SplitCommandLine`（支持引号；反斜杠仅转义空白/引号/反斜杠，保留 Windows 路径）、
    `buildEnv`（强制 `TERM=xterm-256color`、`COLORTERM=truecolor` 并去重）。
  - `session_test.go`：loopback 渲染/SGR 颜色（16/256/RGB/粗体/下划线/DSR 应答）、alt screen/标题/scrollback/
    resize/title、bracket paste/输入/Close Killed/OnExit、EncodeKey 全表、shell 解析与 env、真实 PTY 执行命令并退出
    （Windows ConPTY 实测通过）。
- **配置与主题**：`config.Settings.Terminal TerminalSettings`（`terminal.{shell,args,padding_x,scrollback,
  ctrlVPastes,forwardShortcuts,selectionStyle,shellIntegration}`；默认 padding_x=1、scrollback=1000、
  selectionStyle=background，`CtrlVPastesOn/ForwardShortcutsOn/ShellIntegrationOn`）；normalize 负值归零；
  `schema_test` 将 `terminal` 列为结构化字段；workspace overlay/`SaveScoped`（`terminalOverlay`/`terminalSave`/
  `terminalDiff`）。`theme.Theme` 新增 `TerminalAnsi[16]`、`TerminalFg/Bg/Cursor/SelectionBg/Fg`（由调色板派生，
  每次绘制读取，主题切换实时生效）。
- **App 终端面板（T5-02/04/09 部分）**：
  - `terminal.go`：`termTab`（sess/name/number/exited/exitErr/lastCols/lastRows）、`termSelection`；`newTermSession`
    可注入工厂（默认 `terminal.New` 使用终端设置与工作区根目录 cwd）；`newTerminalTab`、`onTerminalExit`（标记
    exited+toast）、`restartTerminalTab`、`closeTerminalTab/closeAllTerminals`、`toggleTerminal`（Ctrl+T 半屏显示并
    聚焦/已聚焦则隐藏回编辑器）、`toggleTerminalFullscreen`（Alt+T 全屏/再按隐藏）、`renameTerminalPrompt`、
    `panelHeightFor`（终端半屏 `bodyH/2`、自定义 `panelHeight`、全屏 `bodyH`、其余旧默认）、`adjustPanelHeight`
    （`panel.taller`/`panel.shorter` ±2 行）、`termPalette`、`handleTerminalKey`（Shift+PgUp/PgDn 半页滚动；已退出
    时 Enter 重启；Ctrl+V/Ctrl+Shift+V 粘贴受 `ctrlVPastes` 控制；Ctrl+C/Ctrl+Shift+C 有选区复制否则 ^C；其他键
    回 live、清选区并 `EncodeKey` 转发）、`terminalPaste`、`termSelectedText/copyTermSelection`（按绝对行索引跨行
    提取，wrapped 行不插换行）、`terminalViewportCell/startTermSelection/updateTermSelection`、
    `scrollTerminalToBar/terminalScrollBy`。
  - `terminal_draw.go`：左侧竖排标签栏（`termTabRects`，序号+名称、运行/退出变暗、底部 `^K T new` 提示）、
    `padding_x` 自适应（窄面板减半）、normal 缓冲右侧保留 1 列滚动条（alt screen 释放为文本列）、主题色逐格渲染
    （宽字符续格跳过）、`selectionStyle` background/invert 选区高亮、焦点块状光标、滚动条 thumb（按 YBase/YDisp
    比例，`termScrollRect`）、`[process exited — press Enter to restart]` 提示行、空态占位
    “No terminal sessions.”。
  - `panel.go`：Terminal 标签有活动会话时所有未命中全局键位的按键交由 `handleTerminalKey`；空态 Enter 新建终端；
    滚轮上/下滚动 3 行并聚焦面板；点击竖排标签切换；点击/拖拽滚动条；文本区按下开始选区拖拽。`mouse.go`：
    `termSelecting`/`termScrollDrag` 进行中拖拽在通用命中之前处理。`render.go`：`panelHeightFor`、全屏
    `ph=bodyH`（编辑器高度 0，drawEditor 已守卫）、`geom.fullBodyH`、面板隐藏时清空终端几何。
  - 命令：`terminal.toggle`、`terminal.fullscreen`、`terminal.new`、`terminal.close`、`terminal.closeAll`、
    `terminal.rename`、`panel.taller`、`panel.shorter`；键位：vscode 预设新增 `ctrl+t`、`alt+t`、`ctrl+k t`
    （ttt 预设原有 `ctrl+t→terminal.toggle`、`alt+t→terminal.fullscreen`、`ctrl+k t→terminal.new` 现已对应实现命令）。
  - `app/p4_test.go`：3 个测试（开关半屏/全屏/自定义高度/竖排标签/新建/重命名/方向键与 Ctrl 编码/粘贴与
    ctrlVPastes=off/Shift+PgUp/滚轮/滚动条点击与拖拽/任意键回 live/关闭全部/占位符+Enter 新建；选区复制/无选区 ^C/
    跨行选区/多标签独立选区/进程退出提示+Enter 重启；主题调色板接线）。`p2d_test` 终端占位文案更新。
- **P4 状态**：T5-01..T5-13 已实现并完成矩阵签收（T5-08 的边框令牌统一随 P8 主题令牌；见 §12.5）。

#### P4 第二批（一）：终端内核增强与结构化设置

- **Shell integration（T5-06 内核）**：`internal/terminal/shellint.go` 生成 bash `--rcfile` 脚本（先加载
  `~/.bashrc`，包装 `PROMPT_COMMAND`/`PS1`/`PS0` 输出 OSC 133 A/B/C/D 且保留原提示符与 PROMPT_COMMAND
  重建结果），缓存到 user cache；`IntegrateShell` 仅对 bash 且未显式传 args 时加 `--rcfile <script> -i`，
  fish 原生、其他 shell 与自定义 args 不变。`Options.ShellIntegration` 接入 `terminal.New`；`Session` 注册
  OSC 133 handler 记录提示符起始绝对行与 A/B/C/D 状态，resize 前在提示符等待输入时按光标位移清除旧提示符
  （运行命令期间不清输出），`PromptActive()` 供测试/调试；App `startTerminalSession` 传入
  `terminal.shellIntegration`。
- **鼠标上报**：`terminal/mouse.go`/`mouse_map.go` 暴露 `View/Session.MouseTracking()` 与
  `Session.SendMouse(col,row,button,action,mods)`，经 xterm-go `TriggerMouseEvent` 按 DEC 追踪模式
  （NONE/X10/VT200/DRAG/ANY）过滤并以 SGR（1006）/legacy 编码回写 PTY（滚轮 64/65，修饰键、拖拽 32）。
- **进程组终止（T5-13 内核）**：`terminate_unix.go` 向会话进程组发 SIGHUP（go-pty Setsid 使 PID 即 PGID，
  交互 shell 向作业传播 HUP），150ms 内未退出则 SIGKILL 整组；`terminate_windows.go` 用
  `taskkill /PID <pid> /T /F` 终止整个进程树并回退 `Process.Kill`；`ptyBackend.Kill` 改走
  `terminateProcess`，waiter goroutine 关闭 `exited` 通道。
- **结构化设置（ttt JSON 形态）**：`config.Settings` 新增 `keyboard{modifierKey}`（control/control+super/super）、
  `panel{position,restoreVisibility}`（bottom/right）、嵌套 `links{native}`（优先于兼容保留的扁平
  `linksNative`）、`applications[]`（name/command/args/command-text/icon/openWith/cwd/location/
  padding_x/keepOpen，normalize 去空白、校验枚举、忽略非法/重名项）；`AppConfig.LocationOrDefault/
  KeepOpenOn/PaletteLabel/PaddingFor`、`Settings.FindApp/ModifierSuper/ModifierNeedsCtrl`。workspace overlay/
  SaveScoped 支持这四个块（applications 按值 diff，默认恢复时删除 overlay）；`schema_test` 将其列为结构化块。
  `internal/terminal/integration_test.go` 覆盖 bash rcfile/OSC133 resize 清理/鼠标 SGR+legacy/OSC8 链接单元格；
  `internal/config/p4_settings_test.go` 覆盖 JSON 形态、normalize、优先级与 workspace 往返。

#### P4 第二批（二）：上下文菜单增强与表单对话框原语

- **上下文菜单**：`contextMenu` 升级为树形（`Sub`/`Parent`/`ParentIdx`），`menuItem` 新增 `Separator`、
  `Disabled`、`Checked`、`Radio`、`Submenu`；`menuMetrics`/`menuFirstSelectable`/`moveMenuSel` 跳过分隔线与
  禁用项并循环选择；`openSubmenu` 按父项右侧展开（空间不足向左翻转）并钳制在屏内；`handleMenuKey` 支持
  Up/Down、Right 打开子菜单、Left 关闭子菜单、Enter 激活（子菜单项打开子菜单，叶子项关闭整棵菜单后执行）、
  Escape 逐层关闭；`mouseMenu`/`menuAtPoint` 命中当前最深菜单并支持点击父项展开子菜单；`drawMenuTree`
  递归绘制复选 ✓/单选 ●/子菜单 ▸/分隔线，Tab 右键菜单加入 Rename Terminal…（终端标签）。
- **表单对话框**：`formdialog.go` 新增模态 `formDialog`（`formText`/`formBool`/`formEnum` 字段、
  Description、Submit/Cancel 按钮、Error 行），`openForm` 统一排他打开并锁定其他浮层；键盘支持
  Tab/Shift+Tab/Up/Down 切换字段与按钮、文本编辑（左右/Home/End/Delete/Backspace/Ctrl+U）、枚举 ←/→ 循环、
  布尔 Space/Enter/←/→ 切换、Enter 在末字段或 Submit 按钮提交、Escape 取消；`OnSubmit` 返回 error 时保留对话框
  并显示校验错误；鼠标支持点击字段聚焦/切换、枚举左右半区前进后退、按钮提交/取消；`drawForm` 居中布局并记录
  字段与按钮矩形；`App.form` 接入 key/mouse/render/positionCursor。`p4_menu_test.go` 覆盖子菜单/分隔线/
  复选标记/键盘与鼠标/禁用跳过、表单编辑/校验/提交/鼠标切换/取消；`p2b_test.go` 的菜单 Down 计数适配分隔线。

#### P4 第二批（三）：面板停靠/标签顺序、References 与多通道 Output

- **面板标签模型（T5-09）**：`panelTabDefs()` 生成内置 Problems/Output/Terminal/References 加插件
  `contributes.views[location="panel"]` 面板（注册表视图按 id 排序）；`state.json` 新增 `panelOrder`/
  `panelTab`/`panelVisible`/`panelPosition`/`panelHeight`/`panelWidth`；`panelOrder` 始终恢复并保留未知插件 id，
  `panel.position` 仅作无 state 时默认，`panel.restoreVisibility` 为真才恢复可见与标签（恢复 Terminal 且无面板终端时
  启动 shell、焦点留编辑器）；`panel.toggle`/select/move/dock/resize 即时 `saveState`。
- **停靠（T5-09）**：`panelDock` bottom/right；`render.go` 右侧停靠时面板放在编辑区右侧（宽度 `panelWidthFor`：
  自定义 `panelWidth` 或半数、24..avail-20 钳制），编辑器宽度收缩、高度保持 body；全屏占用整个编辑区；窄面板标签改紧凑
  标题并去掉右侧提示；`panel.taller/shorter` 在右侧停靠时按 2×delta 调整宽度并钳制；命令 `panel.dockRight/
  dockBottom/toggleDock/moveTabLeft/moveTabRight/references/clearOutput`，Terminal/View 菜单与面板标签右键菜单
  （Move Tab Left/Right、Dock Panel Right/Bottom 单选标记、Show Panel、终端/输出快捷项）接入。
- **References（T5-09）**：`internal/lsp.Client.References`（`textDocument/references` +
  `includeDeclaration`，initialize capability `references`，返回 `lsp.Location`）；`editor.findReferences`
  （Ctrl+Shift+R / Ctrl+L R）异步查询、过期序号丢弃、注入点 `findReferencesFn`、`applyReferences` 展示
  `References (N)` 面板与源码预览；`panelReferences` 键盘 j/k/Up/Down/PgUp/PgDn/Enter、单双击跳转并聚焦编辑器，
  `r` 快捷键切换；无结果占位。
- **插件面板（T5-09）**：`panelPlugin` 标签显示贡献标题、所属插件与 view id 提示；选中标签触发
  `onView:<view-id>` 事件激活懒插件；测试夹具 `fixture-panel`（location=panel）。
- **Output 多通道（T5-10）**：`plugin.ManagerOptions.Output` 共享 App `OutputStore`（`App.outputs`），统一面板读取；
  `output.go` 的 `logOutput`/`logSearchOutput`/`logFormatterOutput`/`logDebugOutput`（`debug:<target>`）/
  `logUpdateOutput`，换行拆分多行，LSP 启动/缺失/日志、search 替换结果/失败已实际接入；`clearActiveOutputChannel`；
  Output 面板行按文本宽度 `ui.WrapLine` 折行（续行 `↪` 标记）并记录 `geom.panelOutputRows`；跟随模式
  `panelFollow` 默认开（新行自动滚到底），滚轮/键盘上移关闭跟随（新行不再抢视口），`f` 切换、`c` 清空当前通道、
  `[ ]`/←→ 切通道；空态保留 `No output yet`。
- **测试**：`p4_panel_test.go` 覆盖右侧停靠几何/终端行数/滚动条位置/切换回底部、标签右移左移与 state.json 持久化、
  `restoreVisibility` 开关、共享 OutputStore 五类通道渲染、长行折行、跟随/滚动/`f`/`c`/空态、References 查找注入/
  预览/键盘与鼠标跳转/空态/lsp 缺失日志、插件面板标签与面板标签右键菜单停靠；`p2d_test.go` 面板标签数 3→4。

#### P4 第二批（四）：编辑器终端标签、快捷键转发、终端链接与鼠标上报

- **编辑器终端标签（T5-03）**：`Tab.Term *termTab` + 空 scratch `Buf`（`Lang="terminal"`）；`termTab` 扩展
  `editorTab/cwd/editorName/icon/paddingX/keepOpen/appName/appKey/launch/closed` 与每标签视口几何
  (`textX/textY/textCols/textRows/scrollRect`)；`spawnTerminal(termTabSpec)` 统一面板/编辑器启动，
  `newEditorTerminalTab`、`panel.toggle`/`terminal.newInEditor` 命令与 Terminal 菜单；编辑器终端用
  `drawTerminalContent` 共享渲染（主题 ANSI、光标、选区、滚动条、exited 提示），标签条显示终端/应用图标与名称，
  状态栏 `TERMINAL` 模式徽标；终端聚焦时 `positionCursor` 隐藏外层光标。关闭标签（Ctrl+W/Close Others/Close All
  Saved/Close All Tabs/removeTab）停止进程；进程退出自动关闭编辑器标签（"程序退出自动关闭"），`keepOpen` 时保留
  输出并显示重启提示，Enter 重启同 launch；`terminal.moveToPanel`/`moveToEditor` 在面板与编辑器之间搬运同一会话
  （保留名称、选区清空、关闭 split 时组回收）；编辑器标签右键菜单加 Rename Terminal…/Move Terminal to Panel/Kill
  Terminal；退出编辑器 `Run` 时 `closeAllTerminalSessions` 兜底清理全部会话（T5-13）。
- **快捷键转发（T5-05）**：`keymap` 新增 `terminal.sendNextKey`（`ctrl+k`，`when terminalFocus`）、
  `terminal.toggleShortcutForwarding`（`ctrl+f6`）与 `WhenTerminalFocus`；`keyContext` 增加 terminalFocus 且
  editorTextFocus 排除终端标签；`keyContextForTerminal` 屏蔽编辑器/侧栏作用域。`handleKey` 终端聚焦时走
  `handleTerminalFocusedKey`：Ctrl+F6 两种模式均可用；Ctrl+K 武装后 Ctrl/Alt/Super 组合直接按终端编码发送
  （绕过保留快捷键、终端本地剪贴板与滚动），普通/Shift 键先用该前缀解析全局和弦（命中则运行），否则仅发送续键
  （如 Ctrl+K K 发送 `k`、Ctrl+K L 发送 `l`）；`forwardShortcuts` 开启时除 Ctrl+F6 外全部按键交给
  `handleTerminalKey`（保留本地粘贴与 Shift+PgUp/PgDn）；默认下全局单和弦优先、编辑器作用域命令/前缀透传
  （Ctrl+D/Z/Left 等）。点击/切换标签/分组/面板/打开浮层/清 pending 取消武装；`forwardOverride` 实现 Ctrl+F6
  会话级切换（不改保存默认、无关设置变更保留、保存默认变更时 reloadSettings 清除）。
- **keyboard.modifierKey**：`chordForEvent` 按 `control`/`control+super`/`super` 把物理 Ctrl/Super 映射到
  Ctrl 绑定（定义不变），findbar/主键路由改用该策略。
- **终端剪贴板 Super 边角（T5-04）**：`ModifierSuper` 时 Super+V/Super+Shift+V 粘贴（即使 `ctrlVPastes=false`）、
  Super+C 有选区复制/无选区不发送中断；Ctrl+C 无选区仍发 `^C`；粘贴清选区并回 live；`EncodeKey` 支持
  Ctrl+Alt 等组合与 F1–F12 既有编码。
- **鼠标上报（T5-04/05）**：`terminal.SendMouse` 支持 SGR/SGR_PIXELS 与 legacy 编码、滚轮上下左右、拖拽/移动
  （VT200/DRAG/ANY 由 xterm-go 过滤）、修饰键（Shift/Alt/Ctrl）与释放；App `handleTerminalMouse` 仅对 SGR 编码
  进行转发/指针捕获（按下后拖拽/释放跟踪、离开网格钳制），非 SGR 保持本地选择/滚动；Ctrl/Super+click 优先链接，
  无链接时保持本地选择；滚轮在 SGR 下上报否则本地滚动；ANY 模式移动上报。
- **终端链接（T5-07）**：`termlink.go` 采样可见视口（含 wrapped 行与 OSC8 扩展属性）检测三类链接：OSC 8 显式
  目标（优先级最高，校验 scheme/host、拒绝 javascript/相对/控制字符）、跨行折行 HTTP(S) URL（括号/尾随标点
  平衡裁剪）、相对/绝对文件路径 + `:line(:col)`（按终端 cwd 解析并 `os.Stat` 校验文件）；Ctrl+click（或
  modifierKey 允许时 Super+click）打开文件到行列/浏览器（`openURLFunc` 可注入），Ctrl 悬停添加下划线
  (`termLinkHover` 按缓冲绝对行列记录)。`links.native` 开启时把 OSC8 目标与检测到的普通 HTTP(S) URL 作为 cell
  Style.Url 输出（OSC 8 转发给外层终端），不本地打开网页、不把 OSC8 标签当文件路径；本地 `file://` OSC8 目标在
  回退模式下本地打开；纯文件路径在两种模式下都能在编辑器打开。链接命中优先于 SGR 鼠标转发。
- **测试**：`p4_terminal_test.go` 覆盖编辑器终端渲染/输入/重命名/跨分屏移动/面板往返/关闭杀进程/退出自动关闭/
  keepOpen 重启、全局与编辑器作用域快捷键分流/Ctrl+K 续键与强制键/点击取消/`forwardShortcuts` 直通与本地粘贴
  滚动/Ctrl+F6 会话切换与设置重载、Super 粘贴复制/Super 模式修饰键、编辑器终端文件链接悬停下划线与跳转/折行
  URL/OSC8 优先级与 file:///native 转发、SGR 点击拖拽滚轮修饰键/Ctrl+click 本地选择/非 SGR 回退、ttt 预设
  Ctrl+K P 与 Ctrl+K Ctrl+P。

#### P4 第二批（五）：Apps 侧栏、Open With 与 App 命令

- **Apps 侧栏（T5-11）**：活动栏第 6 个视图 `sidebarApps`（`apps` 持久化，活动栏 6 顶部图标 + 2 底部动作，hit
  rects 8 个）；视图标题/图标修饰随标题样式；`sidebarActions` 提供 Add App / Remove App；`filteredApps` 按名称
  子串过滤（`appsQuery`，`/` 或点击搜索栏进入内联编辑，Backspace/Ctrl+U/Enter/Esc）；列表行显示应用图标、名称、
  命令参数与 location 徽标（panel 为 ⇥），右侧 `⋮`、选中高亮；空态显示 `No apps configured.` 与 `+ Add App`
  按钮（记录 `geom.appsAddRect`/`appsSearchRect`/`sideRowRects`）；键盘 j/k/Up/Down/PgUp/PgDn、Enter/o/Space
  启动、Delete/Backspace 移除、a 打开 Add App、Esc 回编辑器；鼠标单击选中、双击启动、点击 `⋮` 或右键行打开
  Run App / Open Current File With… / Remove App / Add App… 菜单。
- **Add/Remove App**：`openAddAppDialog` 用模态表单收集 Name/Command/Arguments/Command text/Icon/Directory/
  Location(editor|panel)/Padding X/Show in Open with/Keep open（openWith 与 keepOpen 默认勾选，location 默认
  editor；Arguments 用 `terminal.SplitCommandLine` 解析，Padding X 校验非负整数）；校验必填与重名、保存失败保留
  表单并显示错误；成功写 settings.json 并刷新命令表；`removeAppByName` 先保存后生效，失败回滚定义，运行中的终端
  不受影响，命令/Open with 菜单即时消失；`promptRemoveApp` 提供命令面板移除入口。
- **App 启动与生命周期**：`resolveAppLaunch` 替换 `{file}/{dir}/{workspace}`（args 与 cwd；含 `{file}` 的 arg 在无
  文件时省略，静态参数保序；无文件时 dir=cwd=workspace；文件时 dir=所在目录，目录时 dir=目录自身；工作区取拥有
  该路径的根）；cwd 校验存在；`termTabSpec` 携带 appName/appKey/icon/paddingX/keepOpen/launch（直接可执行
  `terminal.Options.Command`，不再经 shell 拆分）；键含 `{file}` 或 Open With 时按 app+path 区分终端，否则按 app；
  `findRunningAppTerminal` 命中存活会话时 `focusTerminalTab` 聚焦（编辑器组/面板）而不重复启动；退出后再次启动
  新建运行并保留旧 keepOpen 输出标签；`location=panel` 进入停靠 Terminal 面板，`editor` 默认编辑器终端标签；
  `keepOpen=false` 的编辑器与面板 app 标签退出自动关闭，`keepOpen=true` 保留输出并 Enter 重启；`reloadSettings`
  的 `applyAppTerminalSettings` 按新 applications[] 刷新已有 app 终端 padding。
- **Open With 与 App 命令（T5-12）**：`commandTable()` 追加动态 `apps.run:<name>` 命令（Title `App: <command-text>`
  否则 `App: <name>`，Glyph 应用图标，可被 keymap 绑定并出现在命令面板）；`File: Open Current File With…`
  （`file.openWith`，picker 列出全部 apps、以 configured name 搜索，使用当前保存文件路径，活动为 app/terminal 标签
  时回退 `lastFileTab`，未保存文档启动但不带 `{file}` 参数）；Explorer 右键 `Open with` 子菜单（openWith 应用 +
  分隔线 + Add App…，支持文件/文件夹/多根根行，点击路径不改动当前文本标签，按 app/path 独立终端）；补充
  `Explorer: Open in Terminal`（按选中行目录/文件父目录打开 Terminal 面板标签）；View/File 菜单与
  `sidebar.apps`/`apps.add`/`apps.remove` 命令接入。
- **测试**：`p4_apps_test.go` 覆盖 Apps 活动栏入口/空态/搜索/键盘与鼠标、Add App 默认值/校验/重名/持久化、
  App 命令与命令面板、运行中聚焦与新运行保留旧标签、keepOpen 退出、⋮ 菜单移除与 settings 同步且不关闭运行终端、
  占位符（文件/目录/工作区/无文件省略/非法 cwd）、location=panel、App 终端 padding、Explorer Open with 文件/文件夹
  与不切换当前文件、Open Current File With 全量列表/app 标签在前回退 last file、筛选与 Delete 移除、Open in Terminal；
  `p2c_test.go` 活动栏数量 7→8；`internal/lsp/lsp_test.go` gopls 集成补充 `References` 断言。

- 验收：真实 shell（bash/zsh/fish 或可用的 Windows shell）交互测试；VT 转义夹具与 PTY 集成测试；T5 编号勾选。

### P5 源代码管理、Diff、合并与 PR（T6）

- Git 变更面板全流程（staged/unstaged、目录级、a/u/d/D、帮助、多根分组、内联提交与历史消息分页、Pull/Push/Sync/
  New Branch/Refresh、watcher 与轮询、每个仓库菜单）；提交历史与详情（分页、树、控件导航、折叠展开）。
- Diff 视图（同标签 `(diff)`/`(staged)` 可编辑、Unified/Split、Changes Only/Full File、上下文缺口、语法高亮叠加、
  双侧 Find、Word Wrap、High Contrast、gutter highlight/signs/colored、滚动条 marks、compact/extended、Current Changes、
  Next/Prev file/hunk、Toggle Inline Diff、默认选项与上下文行数配置）。
- 合并冲突编辑器（Text/Two Column/Three Column、Results 可编辑、reviewed 计数、批量接受、Swap/Keep Neither/
  Mark Resolved/Reset/Finish+stage、草稿恢复、工具栏位置、布局默认、F6/Space 等键盘）。
- Git gutter（index 基线、未暂存清空、unmerged 回退 HEAD、滚动条 1/8 标记可点击、开关）、Explorer 状态颜色、
  状态栏分支与 Blame（作者/相对时间/摘要）。
- GitHub PR 评审（CLI URL / URL+本地目录、Changes 面板、diff、PR 打开/关闭、永久链接、认证/错误提示）。
- Jujutsu：自动检测、单区 Changes、jj commit/restore/undo、历史/change id/bookmarks、gutter/diff 基线、
  不支持的 Git 操作禁用；SCM provider 抽象（Baseline/Change/History/Revision/Committer/Discarder）。
- **P5 状态**：T6-01..T6-17 已实现并完成测试（见下方四批记录与 §12.6 矩阵）；真实 jj 仓库冒烟在无 jj 环境自动 Skip，
  PR 评审/认证使用本地 HTTP 夹具与 `gh`/环境变量 token 路径覆盖。

#### P5 第一批：SCM 内核、Changes 面板、gutter 与 Blame

- **Git SCM 内核（`internal/git/scm.go`）**：`RepoRoot`/`HasHead`/`Head`/`ShortHead`、`Changes`（`Change{Path,
  OrigPath, X, Y, Code, Staged, Unstaged, Untracked, Unmerged}`，porcelain v1 `-z --untracked-files=all`）、
  `IsUnmergedPath`、`Stage`/`Unstage`/`StageAll`/`UnstageAll`（unborn 仓库也可用）、`DiscardPath`（未跟踪删除、
  已跟踪恢复 index 版本）、`CreateCommit`（空消息拒绝）、`Log(dir, limit, skip)` 分页（短哈希/作者/邮箱/时间/父/
  主题）、`CommitFiles`/`CommitDiff`/`FirstParent`、`ShowIndex`/`ShowRef`/`FileAt`（index/HEAD/任意提交基线）、
  `CreateBranch`、`Pull`/`Push`/`Fetch`（`classifyNet` 规范化输出，`IsAuthFailure` 识别认证/权限/限流错误）、
  `RemoteURL`、`Blame`（作者/邮箱/时间/摘要/哈希）、`RelativeTime`（just now / N days ago 等）、`MetadataStamp`
  （index、HEAD、FETCH_HEAD、packed-refs、logs/HEAD 及 refs/logs 遍历的大小+mtime 戳）。
- **Diff 模型（`internal/git/diff.go`）**：`DiffText(old, new)` 产出 `DiffRow{Kind: DiffEqual/DiffAdd/DiffDelete,
  OldNo, NewNo, OldText, NewText}` 的统一行序列；`DiffStats`、`CollapseDiff(full, context)`（把连续未变行折叠为
  `DiffGap{FullStart, FullEnd, Gap}` 缺口行，首尾同样折叠）、`SplitRows`（左右配对，缺口/空行占位对齐）、
  `HunkStarts`、`Similarity`；`LineDiff`/`DiffLines` 保留给编辑器 gutter。
- **结构化配置与主题**：`config/scm.go` 增加 `editor`（`diffMode` split/unified、`diffContext` changes/full、
  `diffWordWrap`、`diffHighContrast`、`diffEmphasizeCollapsedRows`、`diffSigns`、`diffSignsColor`、`diffGutterHighlight`、
  `diffColorGutterNumbers`、`diffScrollbarGitMarks`、`gitGutter`、`scrollbarGitMarks`、`mergeConflictView` text/
  two-column/three-column、`mergeToolbarPosition` top-left/top-right/bottom-left/bottom-right）、`explorer`（`gitStatusColors`、
  `dimStagedGitColors`、`showHidden`、`showGitIgnored`、`autoReveal`、`compactFolders`、`useTrash`）、`git`
  （`fileView` list/tree、`pollInterval` 秒）、`scm`（`providers`，`ProviderEnabled` 语义）；默认值函数与指针可空
  布尔（默认 true）保持 ttt 语义；schema 新增对应键 + `schema_test` 归类 nestedKeys；工作区 overlay 支持 `editor`/
  `explorer`/`git`/`scm` 逐字段合并；`theme.go` 新增 `GitConflict`、Diff/合并/Blame 令牌（`DiffAddedBg`/
  `DiffRemovedBg`/`DiffAddedFg`/`DiffRemovedFg`/`DiffAddedGutterBg`/`DiffRemovedGutterBg`/`DiffAddedSign`/
  `DiffRemovedSign`/`DiffGap`/`DiffGapEmph`/`DiffHunkHeader`/`DiffCurrent*`/`DiffIncoming*`/`Blame`/`BlameAuthor`）
  与 `blendHex` 线性混色。
- **Source Control 面板（`changes.go`/`changes_draw.go`/`workbench_shell.go`）**：`changeModel()` 生成行模型：
  每仓库分组（多根独立、等待同步/加载显示）、仓库级提交框（每仓库独立 `commitMsgs`/`commitCursors`）、Staged /
  Changes 两组（始终显示标题与计数、折叠状态 `changeCollapsed` 持久化）、文件行（`list` 平铺 / `tree` 目录树
  `changeTreeOpen` 记住展开，文件夹聚合后代）、最近 10 条提交（`Load older commits` 行分页，不自动加载，
  HEAD 变化重算）、冲突标记提示。提交框：Enter 提交 staged（空消息提示且保持焦点），Up/Down 翻阅历史提交消息
  （跨页时自动 `loadOlderCommits`，到最旧边界停住），编辑消息后停止循环并记住原稿，提交成功后清空并刷新；
  另一仓库有 staged 时给提示。暂存/取消暂存：Space/按钮/右键、目录批量、`a` 全部暂存、`u` 全部取消；未合并文件
  暂存需输入 `y` 确认；丢弃：`d` 行/目录、`D` 当前仓库 Changes 全部、✕ 按钮、右键，均二次确认（未跟踪删除、
  已跟踪恢复，unmerged 跳过）。远端与分支：Pull/Push/Sync/New Branch…/Refresh、每组与侧栏标题 `⋮` 菜单、
  命令面板 `git.*`、成功/失败 toast 与认证错误提示、同步后重载相关标签与历史；`?` 帮助浮层。键盘 j/k/Up/Down/
  PgUp/PgDn/Home/End、Enter/Space、←/→ 折叠展开、Tab 焦点在提交框/列表、鼠标点击/双击/右键/按钮命中矩形。
- **仓库监听与 gutter/Blame/Explorer**：`workspace.go` 每根 `rootGitState{branch, head, isGit, entries, changes,
  commits, historyLoaded, historyDone, stamp}`，`refreshGitWith` 同步、`refreshGitAsync` 异步、`applyActiveGitState`
  让多根状态随活动标签切换；`gitTick` 每秒检查 `MetadataStamp` 变化立即异步刷新，可见 Changes 侧栏或 diff 标签时
  另按 `git.pollInterval` 轮询工作区；HEAD 变化时重置并重载历史。`updateGitDiff` 采用 index 基线：未跟踪全加、
  unmerged 对 HEAD、其他 `ShowIndex` 回退 `ShowRef HEAD`，暂存后工作树==index 自动清空 gutter 标记，编辑后即时
  重算。编辑器 gutter 受 `gitGutter` 控制；右侧 1 列滚动条（可点击跳转/拖动轨道）在 `scrollbarGitMarks` 下用
  1/8 子格方块绘制 add/modify/delete 标记并记录 `editorScrollMarks`（点击标记跳行）。Explorer 行按
  `explorerGitStatus` 着色（M/A/U/D/R/! → 语义色，文件夹取优先级最高的后代状态，`dimStaged` 临时变暗），文件仍
  保留徽标列；`blame.go` 按 root/路径/行缓存并异步调用 `git blame`（>2MB 跳过），状态栏在当前文件标签后显示
  作者 · 相对时间 · 提交摘要，光标移动刷新。
- **测试**：`internal/git/scm_test.go`（stage/unstage/discard/commit、空提交/空消息、分页、提交文件与 diff、
  ShowIndex/ShowRef、分支、blame、metadata stamp、认证错误识别、diff 文本/折叠/分割/hunk/统计/相对时间）；
  `internal/app/p5_changes_test.go`（Changes 面板渲染与暂存全流程、提交框、丢弃确认与 unmerged 跳过、gutter index
  基线/滚动条标记/Blame、历史分页与提交框翻阅、轮询检测外部修改、本地 bare remote 远端操作与认证错误、Explorer
  状态色与 dimStaged、目录级操作）；旧 `p2c_test.go`/`p3b_test.go` 适配新行模型。

#### P5 第二批：Diff 视图、Current Changes 与提交详情

- **Diff 标签与模型（`diffview.go`）**：`Tab.Diff *diffState` 表示四类视图：`diffWorktree`（工作树—index，标签
  `name (diff)`，附着在文件自身标签上、可编辑并可随时关闭）、`diffStaged`（index 内容独立标签 `name (staged)`，
  与 `(diff)` 可并存）、`diffCommit`（只读提交详情）、`diffCurrentChanges`（只读 Current Changes 聚合）。每文件
  `diffFile` 保存 base/cur、统一 diff 行、二进制/缺失标记、`expanded` 缺口集合、`collapsed` 折叠与两侧独立的
  语法高亮器；`refreshDiffData` 重建数据同时保留每文件 UI 状态；`ensureDiff` 生成缓存显示模型 `displayRow`
  （meta 头、工具条、文件头、缺口、diff 行、二进制提示）与 `diffControl` 列表（Collapse all、Expand all、文件头、
  缺口），支持每标签覆盖 layout/context/wordWrap/highContrast 与全局设置/上下文行数。
- **渲染（`diffdraw.go`）**：Unified：旧/新双行号栏、`+`/`−` 符号或 legacy 竖条（`diffSigns`/`diffSignsColor`）、
  `diffGutterHighlight` 行号/gutter 底色、`diffColorGutterNumbers`、高对比语义前景、语法 Span 叠加 diff 底色、
  当前行标记、搜索命中（当前项加粗下划线）；Split：左右两栏 + 分隔线、各自语法高亮、等宽换行（`wrapDiffRuneRanges`
  按显示宽度切段，两侧行高取最大并补齐）、可编辑侧光标位置；`diffEmphasizeCollapsedRows` 强化缺口；折行/滚动条
  列（滑块 + `diffScrollbarGitMarks` 1/8 子格变更标记并记录可点击 `scrollMarks`）；几何 `rowRects`/`hitControls`/
  `splitX`/`scrollRect`/`cursorX/Y` 供鼠标与终端光标使用。
- **编辑、导航与查找（`diffkeys.go`）**：可编辑 diff 的新侧直接编辑真实缓冲区（删除行只读并提示），在缺口行输入
  会先展开再落键；保存/重载/暂存后自动重算 diff；切换行/分屏/保存/恢复已处理。方向键/PgUp/PgDn/Home/End 移动
  显示行并同步缓冲区光标（split 左栏聚焦时只读导航，点击左栏或越界提示）；只读标签 Tab/Shift+Tab 循环控件、
  Enter/Space 激活（Collapse all / Expand all / 文件头折叠 / 缺口展开）、Esc 清除选择、j/k/h/l 行/文件导航；
  `diff.nextChange`/`prevChange`（跨缺口与增删行）、`nextFile`/`prevFile`；查找条在 diff 标签内搜索两侧
  （`diffSearchFiles` 支持大小写/正则等 FindOptions），双侧匹配高亮、跳转保持两侧行号映射，替换在 diff 中禁用
  并提示；鼠标命中：控件按下、文件头折叠、缺口展开、行选择、左/右栏聚焦、滚动条标记跳转。
- **聚合视图、提交详情与命令**：`openCurrentChanges` 以 HEAD 为基线聚合全部未提交文件（重命名、未跟踪、删除、
  缺失/二进制处理）；`openCommitDetailsView` 打开 `Commit <short>` 只读标签，meta 头为 `hash  author · subject`，
  文件头带状态与 `+n −n` 统计，可折叠/展开缺口并支持工具条/控件/键盘/鼠标导航；`toggleInlineDiff` 在文件标签
  上开关 `(diff)`；`openFileFromDiff`/`diff.open`/`diff.currentChanges` 等命令、View 菜单条目、Options →
  `Diff Views`（Layout/Context 单选 + Word Wrap/High Contrast/Emphasize/Gutter Highlight/Signs/Colored Signs/
  Color Numbers/Diff Scrollbar Marks + Merge Conflict View/Toolbar Position 子菜单）与 `Git Files`（List/Tree、
  Git Gutter、Scrollbar Git Marks、Explorer Git Status Colors、Dim Staged、Poll Interval）菜单，设置变更与
  标签级开关经 `invalidateDiffViews` 重排全部 diff 标签；命令面板上限 200→500 以容纳新增/插件/动态应用命令。
- **测试**：`internal/app/p5_diff_test.go`（(diff)/(staged) 标签开关与标题、编辑保存重算、缺口展开与 full/changes
  切换、在缺口上输入先展开、导航与 Current Changes 聚合、提交详情控件、双侧查找与跳转、语法/高亮/符号/滚动条
  渲染断言、Diff Options 菜单与内联开关、只读标签控件与鼠标）。

#### P5 第三批：合并冲突编辑器

- **模型与草稿格式（`mergeview.go`）**：`Tab.Merge *mergeState`，`parseMergeLines` 解析 >=7 宽度的冲突标记、
  可选 `|||||||` base 区与 `ttt:edited-result` 草稿区（`base-lines=N` 定位被搬移的 `%%%%%%%` base 区并恢复
  base 行）；`mergeBlock` 保存 `current`/`incoming`/`base`、`selCurrent`/`selIncoming`/`neither`/`incomingFirst`/
  `custom`/`manualEdited`/`reviewed` 与标签；`mergeBlockResult` 规则：未选时 Results 显示 Current，只选一侧取
  该侧，两侧都选按 `incomingFirst` 顺序拼接，`neither` 为空，`custom` 使用手改结果；`buildPreview` 计算
  `previewLines` 与每块行区间 `ranges`；`mergeBlockMarkers`/`serializeLines` 写回标记并内嵌 `ttt:edited-result`
  草稿（含 `base-lines` 与 `%%%%%%%` 原始 base 区，无损往返）；`writeMergeBuffer` 把序列化结果同步到真实文件
  缓冲区（dirty，普通 Save 保留标记与草稿）；`flushMergeResultEdits` 把 Results 缓冲区手工编辑按前缀/后缀与
  块边界映射回块/段落，标记 `custom`/`manualEdited`、清 `reviewed`、重建 ranges；`syncMergeResultBuf` 刷新
  Results 缓冲区并保持光标；`mergeSnapshot`/`pushUndo`/`mergeUndoAction` 每次动作前快照（上限 200）；`mergeReset`
  回到打开时初始快照（块、段落、预览、区间、cur/focus/滚动）。`openMergeConflict`（Changes 面板 Enter/点击冲突
  行触发）读文件并打开标签，二进制拒绝并提示，缺少标记提示并以普通文件打开，视图取 `mergeConflictView` 默认
  （two-column），toast 提示冲突数与视图/工具栏位置。
- **三视图渲染（`mergedraw.go`）**：工具栏按 `mergeToolbarPosition`（top/bottom × left/right）绘制 `View ▾`/
  `↶ 重置`/`✓ Finish`/`⋮` 按钮并登记命中。Two Column：上方左右为完整文件投影的 Incoming / Current 面板
  （普通段+各块替换、冲突块着色、每块首行 gutter 复选框表示是否选中该侧、标题栏 `☑/☐ Incoming <label>` /
  `Current <label>` 作为全选状态与 Accept All 命中、聚焦面板高亮、自动滚动跟随当前冲突），下方 Results 面板：
  标题行 `Results`（聚焦显示 `Results*`）、`n/m reviewed`、`◀ 当前/总数 ▶` 切换箭头、`Mark Resolved`/`✓ Resolved`
  按钮，正文带行号、当前冲突区间底色、可编辑光标。Three Column：Incoming | Results | Current 三栏并排（各自
  自动滚动、聚焦高亮、分隔线）。Text：内联显示原始区段，冲突行按 current/incoming 着色，标记行上渲染
  `Accept Current` / `Accept Incoming` 按钮（已选带 ✓），可滚动。仅渲染一条路径，命中信息 `hits`、`srcRects`、
  `resRect`/`textRect` 记录供鼠标与光标定位。
- **交互与命令（`mergekeys.go`）**：Results 聚焦时按缓冲区编辑键处理（字符/换行/Tab/退格/删除/选区方向键等，
  每次编辑前快照、编辑后 `flushMergeResultEdits`，光标移动同步当前冲突）；Incoming/Current 聚焦时 j/k/Up/Down/
  PgUp/PgDn 切换或滚动，Space/Enter 切换当前块该侧选中；`F6`/`Shift+F6` 在两列（Incoming→Current→Results）
  或三列（Incoming→Results→Current）间轮转，到边界后交回应用原有 F6 焦点循环；工具栏 View/⋮ 菜单打开
  Text/Two/Three、Undo、Mark Resolved、Accept Both、Swap Order、Keep Neither、Reset、View 子菜单、Toolbar
  Position 子菜单、Complete Merge；鼠标支持工具栏按钮、Results 头部箭头与 Mark Resolved、头部 Accept All、
  内联 Accept 按钮、来源面板点击选块与 gutter 复选框切换、Results 点击定位行列、Text 视图滚动、滚轮按聚焦
  面板滚动；`editor.undo`/`editor.redo` 经 `undoCommand`/`redoCommand` 路由到合并快照；复制/剪切/粘贴作用于
  Results 缓冲区并走快照与映射；Save = `mergeSave`（写回带标记/草稿的文件并刷新 git），
  `mergeFinish`（只把 Results 写入磁盘、保存并 `git.Stage`，清空 `Tab.Merge`，刷新状态与历史）；
  `mergeAcceptSide`/`mergeToggleSide`/`mergeAcceptAll`（全选侧再按一次变为 Keep Neither）/`mergeSwapOrder`/
  `mergeKeepNeither`/`mergeMarkResolved`/`mergeReset`/`mergeReviewedCount`；命令 `merge.prevConflict`/
  `nextConflict`/`acceptCurrent`/`acceptIncoming`/`acceptBoth`/`acceptAllCurrent`/`acceptAllIncoming`/`swapOrder`/
  `keepNeither`/`markResolved`/`reset`/`finish`/`complete`/`viewText`/`viewTwo`/`viewThree`；Options → Diff Views
  内 Merge Conflict View / Merge Toolbar Position 子菜单即时生效。
- **降级**：二进制冲突提示并在普通文件视图处理；无冲突标记文件提示；缺失一侧显示空投影；文件不在工作区报错；
  `mergeFinish` 仅限合并标签，非合并标签仍走普通保存。
- **测试**：`internal/app/p5_merge_test.go`（打开默认两列与所见行/计数、Text 内联 Accept 按钮、三列布局顺序、
  reviewed 计数、Accept All Incoming/Current 全选与再点清除、Finish 保存并暂存后文件与 git 状态、gutter 复选框/
  Swap Order 顺序/双向选择/Keep Neither/Undo/Reset 与 Undo 反转/Mark Resolved/手改 Results 草稿与 Save 盘上
  `ttt:edited-result`、重开恢复草稿、Accept 覆盖草稿、无标记与二进制降级、工具栏位置与 F6 轮转、Text 视图重置）。

#### P5 第四批：GitHub PR 评审、永久链接与认证、Jujutsu 与 SCM provider 抽象

- **SCM 提供者抽象（`internal/scm`）**：`Provider` 组合 `BaselineReader`/`ChangeReader`/`HistoryReader`/
  `RevisionReader`/`Committer`/`Discarder`，另有 `Undoer`（jj undo）与 `Name/Branch/RepoRoot/Blame/Ignored/
  MetadataStamp/SupportsStaging`；`ErrNotSupported`/`IsNotSupported`；`MatchProvider(dir, enabled)`、`Detect(dir,
  enabled)`（从 dir 上溯最近的 `.jj`/`.git`；非 colocated 的 `.jj` 直接忽略，colocated 在 `scm.providers` 启用且
  `jj` 可用时优先 jj、否则回退 git；纯 git 走 git）、`FindRepoRoot`、`Available`/`AnyAvailable`、`Git()`/`JJ()`；
  `gitprovider.go` 把 `internal/git` 能力适配为 Provider，`jj.go` 实现 jj（分支 `bookmark @ change_id.short()`、
  历史 `jj log --no-graph -r ::@- -T 模板` 填 `ChangeID`/`Bookmarks`、`jj diff --summary -r @`（M/A/D/R/C/T，
  重命名 `->`/`=>`/`{old => new}`）、`jj file show -r @-`、`jj commit -m`、`jj restore`、`jj undo`、`jj file
  annotate` Blame（失败回退默认 annotate 正则）、Ignored/RemoteURL 委托 git、MetadataStamp 扫描 `.jj`
  （跳过 store/op_store/index）+ git 戳；Pull/Push/Fetch/CreateBranch/Stage/Unstage 返回不支持）；
  `SetJJRunnerForTest`/`JJAvailable` 测试钩子；`git.Commit` 增加 `ChangeID`/`Bookmarks` 字段。
- **双 provider 接入（App）**：`rootGitState` 增加 `provider`/`providerName` 并缓存检测结果；`workspace.go` 的
  `detectSCM`/`rootSCM`/`providerIsJj`/`anyJjRoot`；`loadRootGitState`/`refreshGit`/`refreshGitAsync`/`gitTick`/
  `updateGitDiff` 全部经 Provider（Branch/Changes/Log/CreateCommit/DiscardPath/Blame/Ignored/RemoteURL/
  MetadataStamp）；`diffview.go` 的 `refreshDiffData`/`openDiffTabForChange`/`openCurrentChanges`/
  `openCommitDetailsView` 走 Provider（ShowRef/ShowIndex/CommitFiles/FirstParent/FileAt/Changes），提交详情对 jj
  显示 `ChangeID (Bookmarks)`；`blame.go`、`explorer.go`、`mergeview.go` 改经 Provider（jj 合并完成只保存结果并
  提示不 stage）。
- **Jujutsu 交互**：Changes 面板对 jj 只生成单区 `Changes`（无 Staged；仓库行 `jj · ` 前缀，提交框占位
  `Message (Enter to jj commit)`），commit 行显示 change id 前 7 位与 `Bookmarks · subject`；隐藏
  stage/unstage 按钮，footer `c commit · d restore · z undo · ? help`；Space/s/a/u 等暂存键给出说明或
  `rejectGitOnly`；`d`/`D`/✕ 走 `jj restore` 且确认文案提示 `jj undo` 可回退；`z`/命令 `git.jjUndo` 执行
  `jj undo`；Pull/Push/Sync/New Branch 拒绝并提示 Git-only；仓库/标题菜单对 jj 仅保留 Undo Last Operation、
  Refresh 与 GitHub 项；`showGitHelp` 增加 jj 条目。
- **GitHub 客户端与认证（`internal/github`）**：`Client{BaseURL, HTTP, Token}`、`ResolveToken`（`GITHUB_TOKEN`→
  `GH_TOKEN`→`gh auth token`，缓存 + `ResetTokenCache`）、`Authorization: Bearer`、`X-GitHub-Api-Version:
  2022-11-28`；`ParsePRURL`/`IsPRURL`（https/www/无 scheme 的 github.com/o/r/pull/N，忽略 `/files`、查询与
  片段）；`GetPR`（`PR` + `StatusLabel()` merged>closed>draft>state）、`ListPRFiles`（per_page=100 分页，
  `PRFile.ChangeCode()`）、`FileContent`（raw Accept、404→未找到）；`APIError` 分类与提示（限流含重置时间
  HH:MM、401 提示设置 token 或 `gh auth login`、403 提示 token scopes、404 not found）。
- **永久链接**：`ParseRemote`（https/ssh scp/ssh:///git://，去 `.git`）、`RemoteInfo.Permalink`
  （`WebBase/o/r/blob/<sha>/<path>#Lx[-Ly]`）、`BuildPermalink`（校验 sha/path/github host）；命令
  `github.copyPermalink`（选区行区间或当前行→剪贴板 + toast）、`github.openPermalink`（默认浏览器）；无提交/
  文件未提交/无 origin 分别 toast 提示。
- **GitHub PR 评审（App）**：`prReview` + `OpenPRURL`（解析、去重、异步 `GetPR`+`ListPRFiles`、loading/error/
  loaded toast）；Changes 面板每个 PR 显示 `PR #N · Title`（✕ 关闭）、meta 行（状态·作者·head→base·+A −D·
  N files）与文件行（M/A/D/R 徽标），激活打开并定位聚合 PR diff 标签 `PR #N`（meta 头、按 base/head SHA 拉取
  双侧原文、NUL 判二进制、逐文件重建 diff 与语法高亮，请求错误仅 toast 不影响编辑）；命令 `github.openPR`/
  `github.openPRDiff`/`github.closePR`/`github.copyPermalink`/`github.openPermalink` + View 菜单 + 仓库/标题
  菜单入口 + PR 行右键菜单；CLI `oen <PR URL> [目录]`（`launchSpec.PRURL`，启动后调用 `OpenPRURL`）。
- **测试**：`internal/scm/scm_test.go`（检测优先级/colocated/非 colocated 忽略/providers 过滤/jj 适配变更·历史·
  提交·restore·undo·blame）、`internal/github/github_test.go`（PR URL 解析、remote+permalink、HTTP 夹具
  GetPR/ListPRFiles/FileContent、401/403/404/限流错误、token 解析）、`internal/app/p5_scm_test.go`（fake jj
  runner：单区面板/禁用 git-only/commit/restore/undo/非 colocated 忽略/`scm.providers` 强制 git）、
  `internal/app/p5_github_test.go`（permalink 选区与错误分支、HTTP 夹具 PR 加载/面板行/PR diff 内容/关闭）、
  `cmd/oen/launch_test.go` 增加 PR URL 解析。

- 验收：在真实 git 仓库（含多根、冲突、重命名、未跟踪、子目录）与 jj 仓库夹具上跑通；PR 用本地 HTTP 夹具或录制的
  GitHub API 响应测试；T6 编号勾选。

### P6 语言支持、LSP 与工具链（T7，含 Problems/References/Outline 数据接入）

- 120+ 内置 TextMate 语法（沿用 textmate-go 并补齐 ttt 内置语法清单）、外部语法与语法插件、语言模式选择器（每标签）。
- LSP 客户端扩展到 ttt `lsp-features.md` 全方法集：completion resolve/additionalTextEdits、signatureHelp、hover、
  definition/implementation/typeDefinition、references、rename（多文件 workspace edit）、formatting/rangeFormatting、
  codeAction/source actions、inlayHint+resolve+refresh、push/pull diagnostics、workspace diagnostics。
- 多服务器（order/primary/合并/grace period/编辑所有权）、Language Tools 目录（23+ 服务器、未安装提示与安装链接、
  formatters/debug adapters 目录）、`lsp.servers` 完整字段（rootMarkers/languages/init options/settings/inlayHints/overrides）、
  服务器重启与日志通道、LSP 状态指示。
- 补全体验（自动 debounce、live filter、文档、snippet 展开与撤销分组、路径补全 `./`/`../`/绝对路径、Ctrl+Space/Ctrl+U、
  signatureHelp 触发）、hover 综合（多服务器+诊断+调试值）、多目标导航下拉、Find All References 面板、Outline 侧栏、
  重命名 saveOnRename、codeActionsOnSave、formatOnSave（外部优先、5s 超时、空输出拒绝、失败通知）。
- Problems 面板、References 面板、状态栏诊断与 LSP 指示联动；Markdown 预览（源/预览切换、rememberViewState、
  wrapWidth、未保存内容、滚动/选择/复制/折叠 details、终端图形图片按支持情况）。
- 验收：`gopls` 集成测试（不存在则 Skip）；用测试内假 LSP 服务器覆盖多服务器合并、inlay hints、pull diagnostics、
  格式化、code actions、rename、references、signatureHelp；T7 编号勾选。
- **P6 状态**：第一批已落地（语法注册表与 120+ 语法、外部语法、语言模式选择器、状态栏语言与 LSP 指示、LSP 协议方法全集
  与假服务器测试；见下方记录与 §12.7 T7-01..T7-06）；第二批已落地（autocomplete 设置、补全实时过滤/resolve/snippet/
  路径补全、Signature Help 浮层与重载循环、多结果导航下拉与 implementation/typeDefinition 命令；见下方记录与
  §12.7 T7-08/T7-09/T7-11）；第三批已落地（多服务器聚合、order/primary、providerGracePeriod、每服务器独立诊断与
  编辑所有权、按序回退与合并补全/hover/导航/references；T7-07 完成、T7-09/T7-11 收尾完成）；第四批已落地（T7-10
  诊断 UX：行内下划线范围标记、Problems 按文件分组计数与未打开文件 workspace diagnostics、hover 诊断优先、状态栏计数
  点击打开 Problems、关闭文件清理；T7-12 References 合并去重/10s 共享超时/部分失败保留成功；T7-17 Hover 综合：鼠标
  hoverDelay 与 lspHover 开关、诊断优先于多服务器文档、Markdown 渲染；T7-18 的 lspHover/lspHoverDelay 设置已落地）。
  第五批已落地（T7-13 Rename：F2 跨文件重命名、workspace edits 应用到未打开文件、lspSaveOnRename；T7-14 Code
  Actions：Ctrl+. 交互菜单、多服务器前缀与 primary 所有权、只发送自身诊断、source.organizeImports/source.fixAll、
  lspCodeActionsOnSave；T7-15 格式化：LSP Format Document/Selection、formatOnSave、外部 formatter（按语言/扩展名、
  stdin/stdout、占位符参数、5s 超时、空输出拒绝、失败通知、外部优先回退 LSP）；T7-16 Inlay Hints：默认关闭、
  inlayHints/inlayHintsByLanguage/server inlayHints 覆盖、resolve tooltip、refresh、行内渲染与光标/复制/鼠标映射避让；
  lspEnabled/lspSaveOnRename/lspCodeActionsOnSave 设置与工作区 overlay 同步落地；编辑器右键菜单新增上述 LSP 操作、
  Format/Transform 子菜单，右键点击先定位光标并保留已有选区）。第六批已落地（T7-18 服务器运维：`lsp.restartServer`
  重启 palettes、`lsp.showServerLog` 打开 `lsp` 日志、缺失服务器 toast+安装提示（每服务器只提示一次）、异常断开
  自动重启 3 次（可注入延迟）与崩溃次数耗尽标记 failed；`workspace/didChangeConfiguration` 投递 settings、
  `workspace/configuration` 默认从 settings 按 section 取值、catalog 默认初始化选项/settings 与每语言 override
  合并、`documentSymbol` 服务器能力；T7-19 Language Tools 侧栏：30 个 LSP 服务器目录（语言/扩展名/rootMarkers/
  initializationOptions/settings/inlayHints/overrides/安装链接）+ 8 个 formatter + 9 个 debug adapter 目录，PATH
  检测与缓存、启用/禁用写回 `lspServers`（清空匹配的 legacy `lsp[lang]`）并重启该语言服务器、LSP/Formatters/Debug
  三页签与右键菜单；T7-20 Outline 侧栏：`textDocument/documentSymbol` 同时兼容层级 DocumentSymbol 与扁平
  SymbolInformation，多服务器合并去重/父子/源码排序、缓存/300ms 编辑防抖刷新/3s 超时、折叠与键盘导航、点击/Enter
  跳转（UTF-16→rune）、Go to Symbol palette、Outline 行/空白右键菜单；状态栏 LSP/语言/缩进右键菜单、View/Go 菜单与
  侧栏命令）。第七批已落地（T7-21 Markdown 预览：`internal/markdown` 块/行内解析器覆盖标题/Setext、粗斜体/
  删除线/行内代码/转义/链接/自动链接/图片、fenced code、引用、嵌套与任务列表、表格、分割线及
  `<details [open]>/<summary>` 嵌套折叠（缺省 summary 补 Details）；`markdown_preview.go` 同标签源/预览切换
  （Ctrl+Shift+V、`markdown.togglePreview`、View 菜单与编辑器右键菜单）、按 Doc.Version/视口宽度/wrapWidth/
  折叠态缓存的居中自动换行布局、未保存编辑实时渲染、预览滚动（滚轮/键鼠）、键盘与鼠标选区及复制、只读保护
  （预览下 cut/paste 被拦截并提示）、details 标记点击/Enter/Space 折叠、链接 Ctrl+点击或 Enter/o（http/https/
  mailto/相对路径＋锚点）、`markdownRememberViewState` 默认开启写入 state.json 跨重启恢复默认视图、
  `markdownWrapWidth`（0..500）居中限宽、源视图光标/滚动/选区/撤销保留、搜索/大纲跳转强制源视图且不改记忆；
  `markdown_graphics.go` 按环境探测 kitty/iTerm2 图形协议并将本地图片以 cols/rows 序列绘制，无协议、远程 URL 或
  解码失败回退 `[image: alt]`＋源路径；T7-22 状态栏/命令扩展：`lineending.go` 状态栏 EOL 项（LF/CRLF）左键
  LF/CRLF palette（`editor.changeLineEnding` / Change Line Ending…）、右键 LF/CRLF 单选与编码保真信息
  （UTF-8 / UTF-8 with BOM）、切换 EOL 仅改序列化字节（保留 BOM 与内容、变更时标脏、保存字节与状态栏一致），
  语言/缩进状态菜单与 View 菜单加入 Change Line Ending…，主题新增 Markdown 预览样式，schema 新增
  `markdownRememberViewState`/`markdownWrapWidth` 与 normalize）。P6 计划内 T7-01..T7-22 全部完成（T7-02 的
  插件安装/卸载清理随插件系统批次）。另附输入卡顿性能修复（git 基线缓存、gutter diff 防抖、MetadataStamp 免
  spawn git）。

#### P6 第一批：语法注册表、语言模式选择器与 LSP 协议层

- **语法注册表（`internal/syntax`）**：新增 `registry.go`：`Grammar{ID,Name,Scope,Aliases,FileTypes,External,Plugin}`、
  `ExternalGrammar{Path,Language,Scope,FileTypes,Aliases,Plugin}`、`Registry`（`NewRegistry(externals)`、`Languages()`、
  `Warnings()`、`GrammarForLanguage`（拒绝 plaintext/text/plain）、`GrammarForPath`（语言 id → 复合后缀 → textmate-go
  `ScopeForFilename`）、`ForPath`/`ForLanguage`/`ForScope`/`LanguageForPath`、`DefaultRegistry()` 单例）。内置语法沿用
  textmate-go grammars 包的 126 个（≥120），新增内嵌 `grammars/just.tmLanguage.json`（`source.just`，fileTypes
  just/justfile，aliases justfile）。外部语法读取 `.tmLanguage.json`：去 BOM、plist 提示不支持并告警、坏 JSON/缺
  scopeName 告警、scope 规范化、缺省 id 取文件名、fileTypes 回退 raw → 继承同 id 旧语法 → `[ID]`、同 id 覆盖继承别名、
  后条目覆盖前条目、外部覆盖内置；文件名/后缀/`*.ext` glob 索引外部优先；跨语法 include 由 textmate-go 按 scope 解析，
  缺失依赖忽略。`syntax.go` 改为委托 DefaultRegistry，`Highlighter` 新增 `ID()`/`Name()`；修复新打开缓冲（文档
  version 0）首次 `Sync` 被跳过导致首帧无高亮的问题（增加 `synced` 标记）。
- **配置（`internal/config`）**：`GrammarConfig{Path,Language,Scope,FileTypes,Aliases,Plugin}`（camelCase）与
  `editor.grammars`（`EditorOptions.Grammars`）；加载时归一化（去空 path、language 小写 trim、清理空列表项）；
  `GrammarsForWorkspace(root)` 把相对路径拼到工作区根并返回拷贝；工作区 overlay 中 `editor.grammars` 整体替换用户列表，
  缺省继承用户列表。
- **语言模式与状态栏（`internal/app`）**：新文件 `language.go`：按配置构建语法注册表并把告警写入 Output 的 `syntax`
  通道；`resolveLanguage`（空=自动、`plaintext`→`text`、否则按 id 查语法）；`applyTabLanguage`/
  `refreshAllTabLanguages`；`openLanguagePicker`（palette kind `language`，标题 *Change Language Mode*，固定项
  Auto Detect/Plain Text + 按显示名排序的全部语法，Detail 显示 id / `external` / `plugin <name>`；语法高亮关闭时
  toast *Syntax highlighting is off* 不弹窗；无标签/终端标签提示）；`setTabLanguageMode`（`Tab.LangManual` 每标签持久，
  `plaintext` 归一 `text`，切换时对旧服务器 `DidClose` 并重新 `lspOpen`，toast `Language mode: <name>`；不改 LSP/wrap
  override 与 settings）。命令 `editor.changeLanguageMode`。状态栏：语言项与 LSP 指示（`LSP ` 就绪、`LSP… ` 启动中、
  `LSP ! ` 失败）可点击，分别打开语言选择器与把 Output 面板切到 `lsp` 通道（`statusLangRect`/`statusLSPRect` +
  鼠标命中）。Save As、Explorer rename（`retargetTabs`）保留手动语言模式，自动检测标签跟随新文件名；settings 重载
  重建注册表并保留手动覆盖；会话文件新增 `lang` 字段，恢复后重新应用语言模式。
- **LSP 协议层（`internal/lsp`）**：
  - 生命周期与传输：`StartWithOptions`（`Env`/`InitializationOptions`）+ `Start` 包装；`initialize` 广告完整客户端
    能力（completion resolveSupport/文档格式/kind 集合、hover、signatureHelp 参数偏移、definition/implementation/
    typeDefinition linkSupport、references、rename、formatting/rangeFormatting、codeAction literal kinds/isPreferred/
    data、inlayHint resolveSupport、diagnostic、publishDiagnostics、workspace applyEdit/configuration/workspaceFolders/
    documentChanges/inlayHint+diagnostic refreshSupport、window workDoneProgress/showMessage、positionEncodings
    utf-16）；保存 `Capabilities()`（`ServerCapabilities` 原始 provider 字段 + `Supports(name)`、
    `TextDocumentSyncKind()`、`CompletionTriggerCharacters()`、`SignatureTriggerCharacters()`、`InlayHintResolve()`、
    `DiagnosticWorkspace()`、`CodeActionKinds()`）与 `ServerInfo()`；`Close` 兼容无进程连接客户端；`Hooks` 扩展
    `OnMessage`/`OnRefresh`/`OnApplyEdit`/`OnConfiguration`；处理服务器请求 `workspace/configuration`（逐项回调）、
    `workspace/applyEdit`（归一为本地路径 `WorkspaceEdit` 并回报 applied）、`workspace/{inlayHint,semanticTokens,
    codeLens,diagnostic}/refresh`（→ `OnRefresh`）、`workspace/workspaceFolders`、`client/registerCapability`/
    `unregisterCapability`、`window/workDoneProgress/create`、`window/showMessageRequest`；通知 `publishDiagnostics`、
    `window/showMessage`（`OnMessage` + 兼容 `OnState`）、`window/logMessage`（→ `OnLog` `server: …`）；`didOpen`/
    `didChange`（全量）/`didSave`/`didClose` 保持。
  - 协议类型（`protocol.go`）：`Position`/`Range`/`TextEdit`/`WorkspaceEdit`（`Changes` 以本地路径为键，
    `DocumentChanges` 含文本编辑与 create/rename/delete 资源操作，`Empty()`/`Paths()`）；`CompletionItem` 扩展
    （`InsertTextFormat`/`SortText`/`FilterText`/`Deprecated`/`Preselect`/`AdditionalTextEdits`/`TextEdit`/`Data`）；
    `SignatureHelp`/`SignatureInformation`/`ParameterInformation`；`FormattingOptions`；`Command`/`CodeAction`；
    `InlayHint`（label 字符串或 parts 拼接、tooltip markdown/纯文本）；`DocumentDiagnosticReport`/
    `WorkspaceDiagnosticReport`；`ConfigurationItem`；`ServerInfo`；`ServerCapabilities`；UTF-16 参数偏移切片。
  - 方法（`methods.go`）：`Completion`/`CompletionTrigger`（字符触发 triggerKind 2）、`ResolveCompletion`、
    `Hover`、`DefinitionLocations`/`Definition`/`Implementation`/`TypeDefinition`（Location/[]Location/LocationLink
    均支持，带完整 range）、`References`、`Rename`、`Formatting`/`RangeFormatting`、`SignatureHelp`、
    `CodeAction`（Command 字面量归一为 CodeAction）、`InlayHints`/`ResolveInlayHint`、`DocumentDiagnostic`、
    `WorkspaceDiagnostic`。
- **测试**：`internal/syntax`（126 内置语法 + Just、外部覆盖/跨语法 include/通配/告警/后条目覆盖 5 例）、
  `internal/config`（`p6_grammars_test.go` 3 例）、`internal/app/p6_language_test.go`（状态栏语言点击→选择器→Just
  高亮、会话往返、Save As/rename 保留手动模式与自动标签跟随、Plain Text/Auto/语法关闭/无标签、工作区外部语法+告警
  通道+重载回退、LSP 指示与点击打开 Output lsp 通道，4 例）、`internal/lsp`（`protocol_test.go` 8 例覆盖每个方法、
  错误与超时；`lifecycle_test.go` 以测试二进制自身作为假 LSP 进程验证真实 stdio 握手、能力解析、stderr 转发、did*
  顺序、shutdown/exit、重启与启动/初始化失败）；gopls 集成测试仍通过。`go test ./internal/syntax ./internal/config
  ./internal/lsp` 全过；`go test ./internal/app` 仅 Windows TempDir 清理竞态 1 例偶发（`TestMouseAltClickAddsCursor`
  单跑通过）。

### P6 第二批：补全体验、Signature Help 与多目标导航

- **输入卡顿修复（性能）**：定位到已跟踪 Git 文件中每次按键都会在 `afterEdit → updateGitDiff` 同步 spawn `git show`
  （Windows 实测 ~140ms/键）。`Tab` 新增 `gitBaseline`/`gitBaselineKey`/`gitBaselineOK` 缓存 index/HEAD 基线，
  `updateGitDiff` 命中缓存不再 spawn git；`refreshGitWith`/`refreshGitAsync(changed)` 通过 `invalidateGitBaselines`
  清空缓存。编辑路径改走 `scheduleGitDiff` 120ms 防抖，`needsTimer`/`tick` 统一 `flushPendingGitDiff`，gutter diff
  离开按键关键路径。`git.MetadataStamp` 改为 `resolveGitDir` 文件系统向上查找 `.git` 目录/工作树 `gitdir:` 文件，
  避免每秒 `gitTick` 同步 spawn `git rev-parse`，仅在异常布局回退 git。复测按键耗时 ~141ms → ~37µs。
- **配置（`internal/config`）**：新增 `AutocompleteSettings{autoSuggest,signatureHelp,pathCompletion,debounce}`（布尔缺省
  true、debounce 默认 150ms，限制 10..2000ms）与 `Settings.Autocomplete`；工作区 overlay 合并/保存差分
  （`autocompleteOverlay`/`autocompleteSave`/`autocompleteDiff`）；schema 测试把结构化 `autocomplete` 列入 excluded。
- **补全 UX（T7-08，`internal/app/completion.go`/`snippet.go`/`path_completion.go`/`lsp.go`）**：
  - 自动弹出使用 `autocomplete.debounce`（默认 150ms）并受 `autocomplete.autoSuggest` 开关控制；弹窗打开期间
    `lspFlushEdit` 只同步文档不重新请求；`Ctrl+Space`/`Ctrl+U` 仍触发/关闭。
  - 实时过滤：输入标识符字符与退格不关闭弹窗，`afterEditOverlays → refilterCompletion` 按当前 token 对 `Completion.all`
    做大小写不敏感过滤（前缀优先、其次子序列），零匹配时保留弹窗与 `all`，继续输入/退格可恢复；上下键/PgUp/PgDn/
    Enter/Tab/Esc 与鼠标命中照旧。
  - `Completion` 保存未截断的 `lspItems`/`all`/`client`/`resolving`；显示选中项时若缺文档且有 `Data` 则以 500ms 超时请求
    `completionItem/resolve`，成功后回填当前项与匹配 `origin` 的可见项，失败/超时静默保留原有详情。
  - Snippet 展开：客户端能力 `snippetSupport: true`；`expandSnippet` 支持 `${1:default}`、`$1`、`${1}`、`${1|a,b|}`、
    `$0` 与 `\$ \} \\` 转义，接受后插入纯文本并把光标放到首个 tabstop（多行 offset 换算行/列），整次替换仍为单个
    撤销步骤。
  - 路径补全：`autocomplete.pathCompletion` 开关；识别 `./`、`../`、`/`、`~/`、Windows 盘符开头的 token，列出目录项
    （目录优先排序、`/` 或 `\` 尾缀、fileicons 图标），支持继续输入实时过滤、接受后替换整个 path token，目录可再续写。
- **Signature Help（T7-09，`internal/app/signature.go`）**：`(`/`,`（服务器声明 triggerCharacters 时按其集合，无声明默认
  `(`/`,`）在 `afterEditOverlays` 立即触发 `handleSignatureTrigger`：先把当前文档 `DidChange` 同步给服务器（避免等防抖
  空档），再按序尝试 `clientsForTab` 中存活服务器的 `textDocument/signatureHelp`（2s 超时；先非空结果胜出），
  `applySignatureHelp` 校验 `sigSeq`/活动标签/`editSeq`/文档版本丢弃过期回复，归一化 `activeSignature`/`activeParameter`。
  浮层显示签名 label、文档、参数文档与 `n/N` 重载指示；`Alt+Up/Down` 切换重载并夹取 activeParameter，Esc 关闭，输入
  `)`/`;`/`{`/`}` 或换行自动关闭；受 `autocomplete.signatureHelp` 开关控制。测试钩子 `signatureHelpFn` 覆盖无服务器
  场景的重载切换与关闭。
- **导航（T7-11，`internal/app/navigation.go`）**：`gotoDefinition`/`goToImplementation`/`goToTypeDefinition` 统一经
  `navigateTo(kind)` 调用 `DefinitionLocations`/`Implementation`/`TypeDefinition`（2s 超时；`navSeq` 丢弃过期回复，
  路径 clean/绝对化并去重）；单结果直接跳转（打开文件并定位到 line/col 夹取），多结果打开 `LocationPicker` 下拉
  （标题 Definitions/Implementations/Type Definitions、相对路径 `path:line:col` + 行预览、↑↓/PgUp/PgDn/Enter/Tab/Esc
  与鼠标点击行），注册 `editor.goToImplementation`/`editor.goToTypeDefinition` 命令，配合既有
  F12/Shift+F12/Ctrl+Shift+F12 绑定。多服务器 grace period 待 T7-07 多服务器聚合后接入。
- **测试**：`internal/config/autocomplete_test.go`（默认值/加载/夹取/workspace overlay 与 SaveScoped 差分）、
  `internal/app/p6_batch2_test.go`（snippet 展开表、实时过滤/退格恢复/接受撤销、snippet 光标与撤销、路径补全过滤/
  接受/目录/关闭、Signature 触发/重载夹取/关闭/开关、多结果 picker 键盘/渲染/单结果直跳/implementation+typeDefinition/
  过期回复丢弃）；更新 `internal/lsp` snippetSupport 断言；`git_diff_cache_test.go` 覆盖基线缓存与防抖刷新；
  `internal/git/scm_test.go` 覆盖无 git PATH 下 MetadataStamp 解析；gopls 集成测试通过。

### P6 第三批：多服务器聚合（T7-07，收尾 T7-09/T7-11）

- **配置（`internal/config/lsp.go`）**：新增 `lspServers`（`LSPServerConfig{id,command,languages,order,primary,rootMarkers,
  initializationOptions,env}`）与 `lspProviderGracePeriod`（默认/夹取 500ms/0..10000ms，`LSPGracePeriod()`）。规范化：
  命令必填、language 小写去重、显式 id 先预留给重复 id 丢弃、缺省 id 从首个 language 生成且避让 `-2/-3…`。
  `Settings.ServersForLanguage(lang)` 将 legacy `lsp[lang]` 作为 id=lang 的服务器（被同 id 显式条目覆盖），显式条目按
  Primary 优先 → Order 升序 → id==lang → 配置顺序稳定排序，无显式 primary 时首项标记 Primary；返回拷贝。
  工作区 overlay/save 支持 `lspServers` 整体替换（可显式空数组清空）与 grace 差分；schema 测试排除新键。
- **多实例管理（`internal/app/lsp.go` / `lsp_aggregate.go`）**：`LSPManager` 保留 primary 兼容字段（`clients`/`starting`/
  `failed`，供状态栏与旧测试）并新增 `instances[lang][id]`、`startingKeys`/`failedKeys`、客户端→server key 映射。
  `lspOpen` 为语言启动全部配置服务器（逐个 LookPath/启动，缺失或失败只影响该实例并写日志，不阻塞其他服务器）；
  `StartWithOptions` 传 `Env`/`InitializationOptions`，每个实例独立 hook（日志前缀 `[lang]` / `[lang:id]`）。每标签每
  服务器独立文档版本表 `Tab.lspVersions`（`lspSendOpenKey`/`lspFlushEdit`/`syncTabForSignature`），`lspDidChange`/
  `lspDidSave`/`lspClose`/语言切换对全部实例同步；状态栏 `lspIndicatorState` 任意实例 ready 即 ready、全部失败才 failed。
  `retireServer` 关闭实例、清除 per-server 状态与诊断并允许下次打开重启；死实例在 `lspOpen` 自动清理重启。
- **诊断聚合**：`applyServerDiagnostics(serverKey, path, diags)` 按 clean path→server→诊断分库存放，`rebuildDiagnosticsForPath`
  按 `orderedDiagnosticKeys`（provider 顺序）合并并精确去重；`clearServerDiagnostics` 仅清某实例并在 retires/重启时刷新
  受影响标签；`applyDiagnostics` 保留旧单服务器 API。
- **providerGracePeriod / 按序回退**：`queryLSPClients[T]` 并行请求全部客户端并按客户端顺序返回；多服务器时若 primary
  超过 grace 未返回则标记 Dropped（缓冲通道丢弃晚到回复；单服务器始终等满 2s 超时）。`querySignatureHelpOrdered`
  按序取首个非空签名，primary 在 grace 内返回则立即使用、超时后 secondary 可抢先且晚到 primary 丢弃。
  Signature Help（`syncTabForSignature` 同步全实例 + `clientsForTab` + grace）、导航（同 kind 合并所有服务器
  Location 后统一去重/下拉/直跳）、hover（按序合并各服务器非空文本 + `hoverSeq` 过期丢弃）、References（合并各服务器
  结果，部分失败容忍）、补全（各服务器条目按 order 合并、按 label+kind 去重、首项来自 primary，`Completion.lspClients`
  记录每项来源并让 `completionItem/resolve` 回到原服务器；选中索引改用 `Items[Sel].origin`）。`Completion` 的
  `resolveSelectedCompletion` 在 live filter 下也正确回源。
- **编辑所有权检查**：`primaryServerID`/`serverOwnsEdits(lang,id)`/`clientOwnsEdits(cl)`；`workspace/applyEdit` hook
  对非 primary 服务器直接拒绝并写 warn 日志，primary 在 workspace edit UI 接入前记录未应用并返回 false。
- **测试**：`internal/config/lsp_test.go`（顺序/primary/legacy 覆盖/规范化/夹取/overlay 与 SaveScoped 差分）、
  `internal/app/p6_multi_lsp_test.go`（测试二进制自身 `-test.run=TestHelperAppLSPProcess` 充当双假服务器：诊断按
  p→s 顺序合并、hover 双服务合并、补全合并去重与 origin 客户端归属、signature primary 优先、navigation 双结果
  picker 与跳转、编辑所有权、retire 单服务器只清其诊断且指示仍 ready；延迟 primary 测试 grace 回退 + 晚到回复丢弃
  （导航直跳 / signature 用 secondary 且不覆盖）；缺失第三个服务器不阻塞 primary）。既有语言/补全/导航/gopls 集成测试
  回归通过（Windows TempDir 清理竞态用例单独重跑通过）。

### P6 第四批：诊断 UX、Hover 综合与 References 收尾（T7-10 / T7-12 / T7-17）

- **诊断 UX（`internal/app/diagnostics.go` / `draw_editor.go` / `panel.go` / `render.go`）**：
  - 行内标记：`diagnosticSpansByLine` 把诊断展开为每行 rune 区间（多行诊断覆盖中间整行，缺失 end 按单字符），
    `diagnosticSeverityAt` 取最严重级别；编辑器绘制时对范围内每个 rune 叠加诊断前景色 + 下划线（保留选区背景与
    tab/宽字符列映射）。
  - Problems 面板：按文件分组渲染 `▾ path (N errors, M warnings…)` 计数头，诊断行缩进分组；表头行不计入
    `panelRowRects`，新增 `panelProblemItems` 映射鼠标点击到真实诊断索引；`problemWindowStart` 保证选中的诊断在
    组标题存在时仍可见可滚动。
  - 未打开文件 workspace diagnostics：服务器为 primary/ready 且能力 `diagnosticProvider.workspaceDiagnostics=true`
    时调用 `workspace/diagnostic`（10s 超时、记录 previousResultIds 支持 unchanged）；`applyWorkspaceDiagnosticReport`
    分 server 落库，`problemEntries` 合并工作区中未被打开标签覆盖的路径并以 `(workspace)` 标注，`activateProblem` 可
    打开对应文件并跳转；收到 `workspace/diagnostic/refresh` 时重新拉取。
  - 文件关闭清理：`lspClose` 调用 `clearClosedTabDiagnostics` 清空标签诊断，若同路径无其他标签打开则删除 per-server
    存储与 workspace previous id；其他未打开文件的 workspace 诊断保留。
  - 状态栏：保留错误/警告计数并记录可点击区域 `statusDiagRect`，点击打开 Problems 面板。
- **Hover 综合（`lsp.go` / `diagnostics.go` / `config`）**：诊断优先于服务器文档（`hoverDiagnosticsAt` 按严重度排序输出
  `severity [source]: message`），随后按 provider 顺序拼接多服务器非空 hover（沿用 `hoverSeq` 过期丢弃与 grace 回退）；
  无客户端时仍可显示诊断 hover。新增 `lspHover`（默认开）与 `lspHoverDelay`（默认 300ms、0..5000ms 夹取）设置及
  工作区 overlay/保存差分；鼠标移动记录单元格并按延迟调度 `tickMouseHover`，点击/修饰键/离开编辑器取消，键盘 Ctrl+K I
  仍立即请求。`hoverLines` 增加 Markdown 清理：标题/引用/列表/分隔线/强调/行内代码/链接降为可读纯文本后换行。
- **References 收尾（`references.go`）**：共享超时提升为 10s（`referenceTimeout` 可注入便于测试）；多服务器结果按
  provider 顺序合并后在 `applyReferences` 按绝对路径+line+col 去重；部分服务器失败/超时保留成功结果，全部失败且无显式
  错误（全 Dropped）时报 `context deadline exceeded`；无结果不破坏已有面板流程。
- **测试**：`internal/config/lsp_test.go` 新增 hover 默认/夹取/overlay 往返；`internal/app/p6_diag_hover_refs_test.go`
  覆盖双假服务器（扩展 `TestHelperAppLSPProcess` 支持 workspace/diagnostic 与 references 失败）：
  * `TestDiagnosticsSquiggleProblemsHoverWorkspaceAndCloseCleanup`：行内样式与范围边界、诊断优先且 p→s 顺序的 hover、
    Problems 分组计数/未打开文件条目/`(workspace)` 标注、状态栏点击打开面板、关闭文件清理与 workspace 条目保留并
    可跳转打开。
  * `TestMouseHoverDelayAndDisable`：延迟前不触发、到期触发并合并双服务器 hover、`lspHover=false` 禁止鼠标与显式请求。
  * `TestReferencesPartialFailureDedupeAndTimeout`：primary 失败保留 secondary 结果、双服务器同位置去重、共享 100ms
    注入超时快速失败。
  `go test ./internal/config`、目标 app 回归（gopls 集成、多服务器、Problems/Output、References、语言选择器、状态栏
  LSP、Diff 回归）与 `go build ./...`、`go vet`、`gofmt -l` 通过；全量 app 测试结果见 `.workbuddy` 日志（Windows
  TempDir 清理竞态单独复跑确认）。

### P6 第五批：重命名、Code Actions、格式化与 Inlay Hints（T7-13..T7-16）

- **配置（`internal/config`）**：新增 `tools.go`：`FormatterConfig{Language,Extensions,Command,Args,Env}` 与
  `Settings.FormatterFor(lang,path)`（语言小写 trim、扩展名小写加点去重、去空命令；返回克隆）；Settings 新增
  `lspEnabled`（默认 true，`LSPEnabledOn()`）、`lspSaveOnRename`（默认 false，`LSPSaveOnRenameOn()`）、
  `lspCodeActionsOnSave`（去空去重，`CodeActionsOnSaveKinds()`）、`formatOnSave`、`formatters`、`inlayHints`、
  `inlayHintsByLanguage`（空语言键丢弃、小写）；`LSPServerConfig.InlayHints *bool`；`InlayHintsOn(lang)`/
  `InlayHintsForServer(lang,id)` 优先级为服务器覆盖 > 按语言 > 全局。工作区 overlay/save/diff 支持全部新键：
  formatters 整体替换，inlayHintsByLanguage 合并覆盖，清空 formatters 写 `"formatters": []` 以覆盖用户基线，
  与用户基线相同的 false 布尔值省略；`schema_test` 排除新键。
- **LSP 补充（`internal/lsp`）**：`RuneCol(line, utf16Col)`（UTF-16 列→rune 列）；`ServerCapabilities.CodeActionResolve()`；
  `parseCodeActions` 复用并新增 `CodeActionResolve`、`ExecuteCommand`、`workspaceEditToWire`。
- **Workspace Edit（`internal/app/workspace_edit.go`）**：`applyWorkspaceEdit` 支持 `documentChanges`
  （create/rename/delete 文件操作）与 `changes`，文本编辑按 UTF-16→rune clamp；开放标签走 `editor.Edit` 单撤销步并
  `afterEdit`，未打开文件 Load→ApplyEdits→Save；先准备与校验未打开文件，再应用开放标签，再写盘，最后
  refreshTree/refreshGit；`saveTabQuiet` 仅保存脏标签并更新 mtime/diskChanged/语言、发送 didSave，不弹 toast 且不跑
  save hooks；`workspaceEditSummary` 记录 Files/Open/Written/Created/Renamed/Deleted/SavedTabs。
- **重命名（`rename.go`）**：`editor.rename` / F2 弹出输入框（初始值为光标处标识符），空名/未改名守卫；10s
  `textDocument/rename` 异步请求，seq 与标签存活校验；应用 workspace edit，`lspSaveOnRename` 控制是否静默保存
  被修改的开放标签；空编辑/无变化/服务端失败 toast + 日志；成功 toast `Renamed to <new>: N file(s) updated`。
  服务器发起的 `workspace/applyEdit` 也走同一路径（非 primary 拒绝并 warn，UI 线程应用，5s 回执等待）。
- **Code Actions（`codeactions.go`）**：`editor.codeActions`（Ctrl+.）打开交互 palette（多服务器项带 `[lang:id]`
  前缀，preferred 稳定排前，Detail 显示 kind/preferred）；请求时每个服务器只收到其自身 source 且与当前范围重叠的
  诊断；`editor.organizeImports`/`editor.fixAll` 通过 `source.organizeImports`/`source.fixAll` 直接执行；
  `lspCodeActionsOnSave` 在保存时按 kind 过滤请求（triggerKind=2、跳过非 primary 并日志）；支持
  `codeAction/resolve`（5s 异步、版本/序号校验）与命令型动作 `workspace/executeCommand`；非 primary 的 workspace
  edit 拒绝并 toast `Ignored workspace edit from non-primary server ...`；过期版本提示重新打开菜单；执行成功 toast
  `Applied: <Title>`。
- **格式化（`formatting.go`）**：`editor.formatDocument`/`editor.formatSelection`（空选区提示）/`editor.formatExternal`；
  `beginFormat` 统一驱动：非 selection 且匹配外部 formatter 时优先外部，否则 LSP；外部 formatter 通过 stdin→stdout，
  Args 展开 `{file}`/`{dir}`/`{workspace}`，工作目录为文件目录，Env 追加环境变量，默认 5s 超时
  （`formatterTimeoutOr`/App.formatterTimeout 可注入），空白 stdout 拒绝为 `formatter produced empty output`，
  非零退出带截断 stderr，失败写日志+toast；非 external-only 失败且 primary 支持 formatting 时回退 LSP 并 toast
  `External formatter failed; falling back to LSP`；成功归一 BOM/CRLF，整文相同则 `Already formatted`，否则整文
  单撤销步；`formatOnSave` 与 `lspCodeActionsOnSave` 由 `runOnSaveHooks` 在 `afterSave` 中依次执行（无 formatOnSave
  时先静默保存 code action 编辑）。
- **Inlay Hints（`inlay.go` / `draw_editor.go` / `wrap.go`）**：默认关闭；`lspOpen` 开头受 `lspEnabled` 控制；
  `requestInlayHints` 按 `InlayHintsForServer` 过滤 alive+enabled+`inlayHint` 能力服务器，请求全文范围（3s），
  过滤空 label/负行、按 `serverKey|line|char|label` 去重、上限 500，seq/tabOpen/version 过期丢弃；
  `inlayHint/resolve` 支持 Tooltip/有 Data 且能力开启时 2s 异步解析并校验序号/位置/label；处理
  `workspace/inlayHint/refresh` 按语言刷新；非 wrap 模式在 rune 前/行尾用 PopupMuted 斜体绘制并裁剪，记录
  `geom.inlayHints` 命中矩形；光标位于提示位置时隐藏且不占宽；`bufferScreenPos`/`bufferPosAt`/`ensureVisible`
  避让提示宽度；hover 命中提示时直接展示 tooltip 不请求 LSP；关闭标签/切语言清空 hints 并自增 seq。
- **右键菜单（`contextmenu.go` / `mouse.go`）**：编辑器右键菜单扩展为 Cut/Copy/Paste/Select All、Go to Definition、
  Find All References、Rename Symbol…、Show Code Actions…、Organize Imports、Fix All、Format 子菜单（Document/
  Selection/with External Formatter）、Toggle Line Comment、Transform 子菜单（Uppercase/Lowercase/Sort Lines
  Ascending/Unique Lines/Trim Trailing Whitespace）、Find…/Find and Replace…/Go to Line…/Command Palette；右键先
  将光标定位到点击单元格，若点击落在现有选区内则保留选区（Copy/Format Selection 可用）。菜单高度 22 行适配
  24 行终端。
- **测试**：`internal/config/tools_test.go`（默认值、加载归一化、FormatterFor 语言/扩展名、inlay 优先级、工作区
  overlay/保存差分）；扩展 `TestHelperAppLSPProcess` 支持 rename/formatting/rangeFormatting/codeAction/
  codeAction-resolve/executeCommand/inlayHint/inlayHint-resolve 及 refresh、自身诊断来源校验与失败注入；新增
  `p6_edit_format_inlay_test.go`、`p6_context_menu_test.go`：
  * `TestLSPRenameAcrossOpenAndUnopenedFilesAndSaveOnRename`：跨开放/未打开文件重命名、未开 saveOnRename 时脏
    缓冲且磁盘不变、开启后全部保存、未改名与服务端失败提示。
  * `TestLSPCodeActionsInteractiveResolveOwnershipAndSave`：双服务器 palette 前缀与 preferred 排序、只发送自身
    诊断、Quickfix/Resolved Action/Command 执行、非 primary edit 拒绝、organizeImports/fixAll 与 codeActionsOnSave。
  * `TestLSPFormattingSelectionAndFormatOnSave`：LSP 整文/选区格式化与 formatOnSave。
  * `TestExternalFormatterSuccessArgsEmptyFailureAndTimeout`：占位符参数、stdin/stdout、空输出拒绝、外部专用失败、
    超时、失败回退 LSP。
  * `TestInlayHintsOffByDefaultRenderMappingTooltipRefreshAndClose`、`TestInlayHintsByLanguageAndServerOverride`、
    `TestExternalFormatterMissingAndLSPDisabled`：默认关闭、resolve tooltip、渲染命中与坐标映射避让、光标隐藏、
    保存触发 refresh、关闭清理、按语言/服务器覆盖、无 formatter 提示、lspEnabled=false 不启动服务器。
  * `TestEditorContextMenuLSPActionsCaretPlacementAndSubmenus`：菜单项/子菜单、右键定位光标、选区保留/折叠、
    菜单项触发命令。
  `go vet ./...`、`go test ./internal/config ./internal/lsp`、全量 `internal/app` 回归日志见 `.workbuddy`
  （`vet-batch5.log`/`unit-batch5.log`/`app-full-batch5.log`）。

### P6 第六批：服务器运维、Language Tools 目录与 Outline 侧栏（T7-18..T7-20）

- **LSP 客户端（`internal/lsp`）**：
  - `Hooks` 新增 `OnExit func(error)`；`StartWithOptions` 在启动 goroutine 中监视连接退出，非主动 `Close` 的异常断开
    触发 `OnExit`；`StartOptions` 新增 `Settings any`，初始化完成（`initialized`）后若 Settings 非 nil 发送
    `workspace/didChangeConfiguration`；`workspace/configuration` 请求在未提供 `OnConfiguration` 时从 Settings 对象按
    点分 section（如 `gopls`、`typescript`）取值返回。
  - 客户端 capabilities 增加 `documentSymbol`（`hierarchicalDocumentSymbolSupport: true` 等）；`protocol.go` 新增
    `DocumentSymbol`（Name/Detail/Kind/Tags/Deprecated/Range/SelectionRange/Children）与 `SymbolInformation` 类型及
    `ServerCapabilities.DocumentSymbolHierarchy()`；`methods.go` 新增 `DocumentSymbols(ctx,path)` 调用
    `textDocument/documentSymbol`，按响应 shape 自动识别层级 `DocumentSymbol` 与扁平 `SymbolInformation`
    （用 `location`/`selectionRange` 探测），扁平项按 `containerName` 构造父子层级并排序。
- **服务器运维与崩溃恢复（`internal/app/lsp_ops.go`、`lsp.go`）**：
  - `LSPManager` 新增 `crashes map[string]int`（按 `lang\0id`）与 `notifiedMissing map[string]bool`；`lspOpen`
    二进制缺失时记录含安装提示与 install URL 的日志并 toast（每个服务器 key 仅提示一次）；启动使用合并后的
    `effectiveLSPInitializationOptions`（catalog 默认值 + 每语言 override，再由显式配置覆盖）与
    `effectiveLSPSettings`。
  - `OnExit` 走 `handleLSPServerExit`：retire 实例与诊断、清各标签版本、记录断开日志；最多自动重启 3 次
    （`lspRestartDelay` 默认 250ms，可注入），每次记录 `restarting (attempt N/3)`；达到上限标记 failed 并提示
    手动 `LSP: Restart Server…`。成功启动后清理 failed 状态、刷新 Outline（可见时）。
  - 命令 `lsp.restartServer` 打开重启 palette（列出当前语言已配置服务器及 `[lang:id]` 标签，选择后关闭当前实例并
    为打开该语言的标签重开）；`lsp.showServerLog`/`openLSPOutput` 打开 Output 面板并切到 `lsp` 通道；
    `OnRefresh` 新增 `documentSymbol` 分支触发 Outline 刷新。
- **Language Tools 目录（`internal/langtools/catalog.go`）**：
  - 内置 30 个 LSP 服务器：gopls、typescript-language-server、pyright、clangd、rust-analyzer、jdtls、omnisharp、
    lua-language-server、ruby-lsp、phpactor、bash-language-server、yaml-language-server、
    vscode-json/css/html/markdown-language-server、tailwindcss-language-server、texlab、terraform-ls、
    dockerfile-language-server、sqls、elixir-ls、gleam、zls、dart、vue-language-server、svelte-language-server、
    astro-ls、kotlin-language-server、sourcekit-lsp；每项包含 `Languages`（id+扩展名）、`RootMarkers`、
    `InitializationOptions`、`Settings`、`InlayHints`、`InstallURL`、`Overrides`。
  - API：`Servers/Find/LookupCommand/InstallURLForCommand/InstallHintForCommand`、
    `LanguageIDs/Extensions/Executable/InitializationOptionsFor/ToConfig`、`Formatters()`（8 项）、
    `DebugAdapters()`（9 项）、`Validate()`（≥23 服务器、唯一 id/命令/扩展名/rootMarkers、overrides 语言、
    JSON 可序列化、https 安装 URL）。
  - `config.LSPServerConfig` 新增 `Settings map[string]any json:"settings,omitempty"` 并在克隆时深拷贝
    (`cloneAnyMap/cloneAny`)。
- **Language Tools 侧栏与配置写回（`internal/app/language_tools.go`）**：
  - 侧栏视图 `languageTools`：顶部 LSP / Formatters / Debug 三页签（Tab/Backtab/1/2/3 切换），每行显示检测点
    （Found/Not found）与启用状态；底部详情含语言/扩展名/rootMarkers/命令，未检测到时显示安装链接。PATH 检测
    通过 `langToolDetected` 缓存，`r` 或菜单 Rescan PATH 重扫（`langToolsLookPath` 可注入）。
  - 启用/禁用服务器写回 settings：启用追加 `ToConfig()` 完整条目（languages/rootMarkers/initializationOptions/
    settings/inlayHints）并清空同命令匹配的 legacy `cfg.LSP[lang]` 避免重复启动；禁用移除显式条目并清空匹配的
    legacy 项；无条目时 `LSPServers = nil`。`saveSettings()` 后 `resetLanguageServersForLang` 关闭并重开该语言
    服务器。
  - 行右键菜单：Enable/Disable Server、Copy Command、Copy Install Instructions、Open Install Page、Rescan PATH；
    空白/标题菜单含三目录模式切换、Rescan PATH、Restart Language Server…、Show Language Server Log。命令
    `sidebar.languageTools`、`langtools.showLSP/showFormatters/showDebugAdapters`。
- **Outline 侧栏（`internal/app/outline.go`、`workbench_shell.go`、`explorer.go`、`mouse.go`）**：
  - 侧栏视图 `outline`：`outlineNode/outlineRow`、`mergeOutlineResults`（按 selection 起点+名字去重、合并 children、
    每层按 Line/Col/Name/Kind 排序）、`requestOutline(t,force)`（同文档缓存/加载中跳过；无客户端时区分禁用/
    未配置/未就绪；`queryLSPClients` 多服务器合并、3s 超时与 provider grace、seq 防过期；默认 300ms 编辑防抖；
    ready/切换标签/侧栏切换时刷新）、折叠状态 `outlineCollapsed`、加载/错误/空状态绘制、kind 图标与行号。
  - 交互：点击行跳转（`lsp.RuneCol` UTF-16→rune）、点折叠箭头切换；键盘 Up/Down/PgUp/PgDn、Left/Right 折叠展开、
    Enter/o/space 跳转、r 刷新、g/l 折叠/展开全部；`outline.gotoSymbol`/Outline 标题按钮打开 Go to Symbol palette
    （缓存不足时异步请求后自动弹出，列所有层级符号，Enter 跳转）；`view.outline` 改为打开侧栏。标题动作含
    Refresh/Go to Symbol/Collapse All；命令 `sidebar.outline`、`outline.gotoSymbol`。
  - Outline 行右键菜单（Go to Symbol、Collapse/Expand Children、Copy Symbol Name、Go to Symbol…、Refresh Outline）
    与空白右键菜单（Go to Symbol…、Refresh Outline、Collapse All、Expand All）。
- **状态栏/菜单/鼠标集成**：
  - 鼠标右键优先命中状态栏 `statusLSPRect`/`statusLangRect`/`statusIndentRect`：分别打开 LSP 菜单（Show Language
    Server Log、Restart Language Server…、Outline、Go to Symbol…、Language Tools、Hover Hints 开关）、语言菜单
    （Change Language Mode…/Change Indentation…/Outline/Go to Symbol…/Language Tools/Show Language Server Log）、
    缩进菜单（Change Indentation…/Change Language Mode…）。
  - View 菜单新增 Outline、Language Tools、Formatters、Debug Adapters、Restart Language Server…、Show Language
    Server Log；Go 菜单新增 Go to Symbol in Editor…；会话恢复白名单加入 outline/languageTools；无标签页与侧栏隐藏
    分支重置 Language Tools 页签命中矩形。
- **测试**：
  - `internal/langtools/catalog_test.go`：目录 `Validate()`、≥23 服务器、代表性扩展名映射（Go/TS/TSX/Python/Rust/
    C++/Java/C#/Lua/Ruby/PHP/Shell/YAML/JSON/CSS/HTML/Markdown/LaTeX/Terraform/SQL/Elixir/Zig/Dart/Vue/Svelte/
    Astro/Kotlin/Swift）、`ToConfig` 克隆不污染目录、每语言 override 合并、命令反查与安装提示、formatter/debug 目录。
  - `internal/app/p6_outline_langtools_test.go`：
    * `TestLanguageToolsCatalogSidebarDetectionAndSettings`：三页签渲染、检测缓存、行右键菜单、启用写入
      settings.json 完整字段、禁用移除显式条目、formatter/debug 目录、键盘切换与重扫、Copy Command。
    * `TestLegacyLSPDisablePersistsBlankMapping`：默认 `lsp[go]=gopls` 禁用后写空串并重载为无服务器。
    * `TestLSPCrashRecoveryRestartAndNotifications`：`workspace/didChangeConfiguration` 投递、首次 hover 令假服务器
      退出后自动重启并恢复 hover、崩溃日志、手动重启 palette、Show Server Log 打开 Output `lsp` 通道。
    * `TestMissingLSPServerNotification`：缺失二进制 toast 含 not found/Language Tools、状态 failed、日志记录。
    * `TestOutlineMultiServerMergeClickFoldPaletteContextMenu`：双假服务器层级符号合并去重与源码排序（Foo/main/
      shared，Foo→Bar，main→extra 合并）、渲染、点击 extra 跳转 7:2、点箭头折叠/展开、r 刷新、Left/Right 折叠、
      Go to Symbol palette 跳转、Outline 行/空白右键菜单、状态栏 LSP/语言/缩进右键菜单。
    * `TestOutlineFlatSymbolInformationShape`：`OEN_APP_LSP_HELPER_SYMBOLS=flat` 扁平 SymbolInformation 经
      containerName 重建嵌套。
  - `TestHelperAppLSPProcess` 扩展 `documentSymbolProvider`、`textDocument/documentSymbol`（层级/扁平模式）、
    `workspace/didChangeConfiguration`、启动/设置日志 env 与一次性崩溃 marker（`OEN_APP_LSP_HELPER_CRASH_ON`/
    `..._MARKER`、`..._SETTINGS_LOG`、`..._START_LOG`、`..._SYMBOLS`）；`p3b_test.go` 的 `view.outline` 断言更新为
    打开 Outline 侧栏并补充 `outline.gotoSymbol` 占位提示。
  - 测试结果：`go build ./...`、`go vet ./...` 通过；`go test ./internal/langtools ./internal/lsp ./internal/config`
    通过；目标 app 测试 7 例 5.08s 全过；全量 `go test ./...` 日志见 `.workbuddy/full-tests-batch6.log`。

### P7 调试器 DAP（T8）

- DAP 客户端（stdio/TCP/pipe、launch/attach、hooks、evaluateForHovers 等 override）、适配器目录与 Language Tools 集成。
- Debug 侧栏：Debug File recipes、Run & Debug（F5）、Configure 生成/编辑 `.oen/launch.json`（回退 `.vscode/launch.json`）、
  launch.json 字段/变量替换/attach 表单（PID pickProcess、address/port）。
- 断点（gutter 切换、按工作区持久化、语言过滤、验证/调整/待确认、随未保存行编辑移动、删除/重载确认、重叠处理、保存映射）。
- 会话与检视：F5/F10/F11/Shift+F11/Shift+F5、Pause、Restart（native/relaunch/reattach）、浮动工具栏停靠、
  Call Stack、Variables 分页、Watch（工作区持久化）、Evaluate Expression、变量 hover、Add to Watch、复制、Disassembly/
  Source+Disassembly、Registers、Flags、异常、`debug:<target>` 输出、integratedTerminal console。
- 验收：Delve（Go）真实调试集成测试（不存在则 Skip）+ 测试内假 DAP 服务器覆盖全套 UI 流程；T8 编号勾选。
- **P7 第一批已落地（2027-01-01）**：`internal/dap`（DAP 帧协议/Client/stdio·TCP·pipe 传输/launch/attach/initialize 能力协商/
  SetBreakpoints/Continue·Next·StepIn·StepOut·Pause/Threads·StackTrace·Scopes·Variables·Evaluate/Disconnect 与反向请求；
  `target.go` launch.json 加载、JSONC 去注释/尾逗号、`.oen` 优先回退 `.vscode`、变量替换 `${workspaceFolder}/${file}/...`
  与 `${command:pickProcess}` 展开、`BuildLaunchConfiguration` 保留未知键/表单生成、原子写与已存在不覆盖）；`config.debug.adapters`
  （command/transport/address/languages/markers/configurations/fileLaunch/overrides、provider/transport 默认值、深拷贝与
  normalize、`Settings.DebugAdapter`）；`langtools` 9 个调试适配器补齐 AdapterType/ToDebugConfig/launch 模板；App
  `debug.go`：Run & Debug 侧栏（无配置提示、会话状态/Continue/Step/Pause/Stop/Start/目标/Configure/Adapters 行、键盘与鼠标）、
  F5/Shift+F5/F10/F11/Shift+F11 命令注册与菜单、Configure 生成并打开 `.oen/launch.json`、Language Tools Debug 页启用写回
  `debug.adapters` 与 `Configure launch.json for <type>…` 右键入口、默认适配器启动（stdio/server 动态端口/listen 正则地址/tcp）、
  握手与 initialized/stopped/continued/output/terminated/exited 事件处理、栈帧抓取、`debug:<target>` Output 通道、pickProcess
  进程选择器及进程列表（Windows tasklist / Unix ps）；Run 侧栏行/空白右键菜单、编辑器右键 Debug 子菜单、Run 菜单实际命令、
  Hover 弹窗右键菜单（Copy Hover Text/Close Hover）。`p7_debug_test.go` 假 DAP 服务器覆盖侧栏/生成 launch.json/完整会话
  （initialize→launch→initialized→configurationDone→stopped→stackTrace→next→continue→disconnect）与右键/悬停菜单。
  同时修复指针悬停自动消失（鼠标离开锚点/弹窗即关闭、移入弹窗保持、20s 超时兜底、Esc/键盘 hover 不受影响）。
  余项：断点 T8-05、Restart/Detach/多线程 T8-06、Call Stack/Variables/Watch/Evaluate UI T8-07..T8-09、Disassembly/
  Registers/Flags T8-10、浮动工具栏 T8-11、集成终端 console T8-12、调试持久化 T8-13；Configure 图形表单与真实 Delve
  集成测试待后续批次。
- **冷启动性能、启动进度界面与真实右键修复（2027-01-01 追加）**：
  * 右键键位修复：tcell v3 中 `Button2` 是右键/次键、`Button3` 是中键；`mouse.go` 编辑器/全局右键、
    `changes.go` 变更行右键统一改为 `Button2`，`mouse.go` 忽略中键；`terminal_mouse.go` SGR 转发改为
    `Button1→MouseLeft`、`Button2→MouseRight`、`Button3→MouseMiddle`；7 个既有测试 Button3→Button2，
    新增 `TestRightClickUsesSecondaryButtonNotMiddle`（中键不弹菜单、右键弹编辑器/Hover 菜单）。
  * 启动快路径：`NewWithOptions` 在 `FastStartup`/`Startup` 下同步优先构建语法注册表（`buildSyntaxRegistry`），
    使首个编辑帧即带语法高亮；`loadState`/`loadKeymap` 之后不再同步执行插件 Refresh、面板恢复、工作区树扫描与
    Git/SCM 刷新。`Options.FastStartup` 将工作区树索引（`startup_bg.go` 快照 goroutine + UI 应用）、SCM 状态
    （`refreshGitAsyncDone`）与插件/面板（UI Post 队列）延迟到首帧后，状态栏显示后台进度胶囊。
  * 消除启动与开文件同步阻塞：`explorer.go` 新增 `rebuildTreeRows` 无磁盘扁平化；`revealInTree` 在快启动且树
    尚未加载时只记录展开状态不触发同步 walk，在快照已加载后也只重构行；`lsp.go` 将 `exec.LookPath` 移入
    工作 goroutine（Windows PATH 扫描可达数百 ms），缺失服务器通知/失败状态回到 UI 队列；`config.LoadScopedFrom`
    复用已加载 Settings，`cmd/oen` 不再重复解析 settings.json；`StartupProgress` 全屏启动进度（Logo/渐变/圆角阶段
    卡片：Syntax highlighting 优先标记、主题、状态、工作区，及后台 explorer/SCM/plugins、耗时、渐变进度条、
    syntax-first 提示）重绘按 25ms 节流，单文件直开跳过全屏 splash 以尽快呈现主界面，工作区启动保留 splash 与
    状态栏 HUD；`OEN_STARTUP_TRACE` 可选输出启动里程碑（不设置时零开销）。
  * 验收与实测：新增 `p8_startup_test.go` 覆盖右键/中键判别、启动阶段与 HUD 渲染、FastStartup 语法优先与延迟
    树/插件/SCM、`OpenPath` 不触发同步 walk、缺失 LSP 不阻塞打开、`LoadScopedFrom` 等价性，以及
    `TestColdStartupSingleFileFirstFrameBudget`（headless 单文件首帧 <500ms）；真实 TUI trace（release 构建
    `bin/oen.exe cmd/oen/main.go`，5 次采样）main→first-frame-shown 为 111–187ms（中位数约 138ms），进程启动
    到 main 约 103–147ms，合计约 214–334ms <500ms；旧版同步树/SCM/插件/LSP 查找导致的约 3s 冷启动已消除。
    Windows 发布构建应使用 `make build`/`-ldflags="-s -w"`（去符号后进程加载显著更快）。

### P8 主题、外观、欢迎页、帮助与更新（T9）

- 22 套 ttt 同名内置主题（按本项目语义令牌重建）+ `lazyvim` 默认主题；完整 token 架构与继承/例外/空值原生色规则；
  主题文件目录与 theme 插件（禁用保留、卸载移除）；主题选择器实时预览；78 套扩展艺术主题包与安装入口。
- 外观定制：图标覆盖与 Nerd Font/plain 开关、边框样式、标签栏样式（extended/hidden/auto-hide）、行号栏样式
  （minimal/compact/extended）、选区样式（editor/terminal/plugin）、首缩进参考线高亮、尾随换行、透明背景、动画开关、
  指针形状（OSC22）开关、滚动条字形 legacy/block、括号配色、Markdown wrap、Diff 外观开关、状态栏完整字段。
- 菜单条与 Options 全套子菜单（Appearance/Editor/Explorer/Diff Views/Git Files/Markdown/Terminal/Code Assist），
  所有开关即时生效并写回 settings；alt 菜单加速键、隐藏菜单条时仍可弹出。
- 欢迎页（LazyVim 视觉 + ttt 结构：Logo、快捷菜单、Favorites/Recent、版本/链接）、关于对话框、Help 主题与
  changes/explorer/search 快捷键帮助面板、统一通知/Toast/确认框/抽屉视觉。
- **毛玻璃 / 背景模糊 UI（2027-01-01 用户议程，排入 P8 首批与主题令牌/外观开关同批落地）**：
  跨平台终端背景模糊/亚克力能力探测与安全降级（Windows Acrylic/Mica 层级、macOS vibrancy、Linux 合成器/KDE 模糊；
  终端不支持时仅保留半透明/纯色回退）；主题新增半透磨砂表面令牌（侧栏、面板、浮层、context menu、hover/toast、
  palette 背板）与边框高光/阴影；外观设置新增 `appearance.glassBlur` / 模糊强度 / 透明度 / 回退策略开关并即时生效、
  写入 settings 与工作区 overlay；状态栏/欢迎页/浮层统一磨砂视觉并补齐快照测试与低能力终端回归。
- 应用内更新（startupCheck、daily/everyLaunch、lastUpdateCheckAt 落 state.json、Check for Updates 对话框、
  显式安装与重启、失败静默）。
- 验收：主题遍历快照测试（23 套内置 + 插件主题）；Options 每个开关有状态回写与生效测试；T9 编号勾选。

### P9 插件系统与生态全量对齐（T10，含 AI 附加扩展点）

- 清单补齐：grammars/themes/locales/lsp/formatter 等声明在安装期落盘登记；TypeScript/JSX → Lua SDK 与脚手架；
  可选 `require("ttt")` 兼容加载层（映射到等价 `oen` API，不保证 ABI 级完全兼容，覆盖 ttt 文档列出用法）。
- 安装/管理全流程：插件面板（All/Featured/Plugins/Language/LSP/Formatter 分类、Installed 列表、详情、启用/停用/更新/
  卸载/重载、从 URL/本地/索引安装、⋮ 菜单、社区标识）、系统目录 + 共享管理员批准、plugins.enabled、选择样式、
  许可证/来源提示；语言包 31 语言目录（下载/切换/回退英文/自动更新/commit 缓存）与设置界面。
- 权限全集（对齐 ttt 权限表）：panel.*、commands、keybindings、editor.read/write、fs.read/write、system.exec/env、
  terminal.control/read/palette、network.http/rpc、events.file/editor、settings/settings_keys、storage、
  clipboard.read、input、screen.read；审批/扩权重新确认/共享批准。
- Lua API 全量：`oen.register` 等价（sidebar/bottom/drawer/editor tabs/自定义编辑器/file handlers/commands/keybindings/
  events）、命令调用与列表、状态项、剪贴板、插件目录/平台信息、定时器/debounce、install/uninstall 钩子、markdown()、
  json/regex/text 模块、graphics()、通知/确认/信息面板/toast/dialog/drawer、command_line 模块、terminal 模块、
  open_file/open_diff/open_readonly/open_changes/refresh_changes、模块化 Widget API（Label/Title/Key-Value/Tree/List/
  Button/Checkbox/Input/VStack/HStack/ScrollView/Box/Divider/Dropdown/Progress/Table/Tabs/Pager/Markdown/Image）
  与事件/焦点/主题令牌体系。
- 插件开发者体验：单插件热重载、插件测试夹具/`--plugin` 调试、开发者文档、错误日志与禁用策略。
- 附加（超越 ttt，不抵扣任何 T 项）：AI 扩展点（providers/chat participants/completion providers/inline actions/
  context providers/tools/MCP）与可选官方参考插件（默认禁用、无密钥）。
- 验收：将 ttt 文档/社区列出的代表性插件场景（主题、语言包、语法、侧栏面板、底部面板、抽屉、编辑器标签、终端、
  文件处理器、命令/键位、文件存储、定时器）以夹具插件验证；T10 编号勾选；旧 P1 夹具继续通过。

### P10 平台、发布与对齐验收（T11）

- CLI 全集（多根、`--workspace`、`--welcome`、stdin/`-`、PR URL、file:line:col、`--exec` 等）与单实例 reuseWindow（IPC）。
- `keyboard.modifierKey`（control+super/super）与 macOS Command 配置支持；Super 快捷键标签。
- 跨平台构建与发行（Windows/Linux/macOS 压缩包、版本注入、安装脚本/包管理器评估、FreeBSD/Termux 评估）、
  应用内更新落地、关于/版本信息、配置/工作区目录从 `~/.config/ttt`、`.ttt/` 的导入迁移工具。
- 性能基准（启动、按键延迟、万行文件、大文件阈值、终端吞吐、搜索取消、插件懒激活）、崩溃恢复、安全模式、
  低色/无 Nerd Font 终端回归；文档、截图/GIF、插件作者指南与 API 参考。
- 对齐验收：按 §12 矩阵逐项勾选 T1–T11 全部编号（自动化测试优先，无法自动化的提供编号手工冒烟脚本）；
  未勾选项不得发布 v1.0。

## 9. 测试与验收

- **单元测试**：`go test ./...` 覆盖 core/editor、workbench 状态与布局、keymap when/和弦/冲突、theme 令牌回退、i18n 占位符、插件清单校验、权限判定、服务库。
- **契约测试**：`internal/plugin/testdata` 中的 Lua 夹具插件验证贡献注册、懒激活、权限拒绝、错误隔离、禁用撤销、热重载。
- **架构守卫**：AST 导入测试强制 §2.1 依赖禁令与"workbench 不导入具体功能包"。
- **渲染快照**：`ui.Canvas` 帧文本/样式断言覆盖工作台各区域与浮层；保留 `OEN_DUMP=1` 目测工具。
- **集成测试（可选依赖自动 Skip）**：`gopls`、`git`、`rg`、PTY；AI 用假提供者；不依赖网络。
- **性能基准**：冷启动（到首个可交互/语法高亮主界面帧的预算 ≤500ms，单文件直开与工作区启动均纳入回归）、按键延迟、万行文件滚动/高亮、搜索取消、终端吞吐、插件懒激活；P10 发布门禁起强制通过。
- **对齐验收套件**：T1–T11 每项至少一个自动化测试或带编号手工冒烟步骤（记录在对应阶段的验收清单）；功能行为以 ttt 文档/实现为基准做对照回归（只读引用，不运行 ttt 代码）。
- **手工冒烟**：`bin/oen.exe .` → 打开 Go 文件 → 多光标/查找替换 → `Ctrl+Shift+P` 运行任务 → `Ctrl+Shift+X` 安装本地插件 → 主题切换 → `Ctrl+Q`。
- **质量门禁**：`gofmt -l cmd internal` 干净、`go vet ./...`、`go test ./...` 全绿；无网络环境下可构建与测试。

## 10. Git 与文档规范

- 提交身份：仓库配置 `Aoan2011 <226623169@qq.com>`；不覆盖身份、不加 AI 署名。
- Conventional Commits（英文祈使句），一个提交只做一件事：代码 + 测试 + 文档同步；docs 类提交同样说明动机与范围。
- 提交前检查 `git status`，显式 `git add <路径>`；不改写已有提交（不 `--amend`、不 `--force`）、不 `--no-verify`。
- 每个提交必须 `gofmt` 干净、相关测试通过、可独立编译；远程仓库为 `origin` → `https://github.com/Aoan2011/One-Editor-New`（默认分支 `main`，SHA-256 对象格式）：只做 fast-forward 推送，不 `--force`、不改写远程历史；远程前进时先合并/整合再推送；本地与远程同步使用带提交元数据保真的桥接脚本（见 `.workbuddy/` 草稿区，不入库）。
- `plan.md` 为产品与架构的唯一事实来源：范围、模块边界、贡献点、里程碑变化必须同步更新；插件 API/清单变更同时更新契约测试与文档。
- 只读参考目录 `ttt/` 永不提交，不复制其源码/资产进入本仓库。
- 实验性未接线草稿不提交，暂存于 `.workbuddy/`（gitignore）或独立分支。

## 11. 风险与对策

| 风险 | 影响 | 对策 |
| --- | --- | --- |
| "接近 VS Code"范围失控 | 工期膨胀、核心再次变重 | 每阶段只验收 §6.4 一致性清单与 §7.1 边界；新能力默认先做插件 |
| 插件 API 过早固化或频繁破坏 | 第三方生态受损 | `apiVersion` + 契约测试 + 一方插件先吃狗粮；废弃走两版本窗口 |
| 插件权限/安全被误解 | 用户信任风险 | UI 明确"应用层能力边界"；高风险能力显式审批；工作区信任；安全模式；不夸大沙箱 |
| Lua 插件性能/死循环 | UI 卡顿 | 懒激活、调用预算、耗时操作强制异步、超限停用、性能基准 |
| 单体内核迁移成本高 | 新旧逻辑纠缠 | 绞杀式迁移：先建命令/贡献点/宿主，再逐个把 `app` 功能改成内置插件适配层，用依赖禁令测试防回流 |
| 终端组合键/渲染差异 | 体验不一致 | VS Code 键位可改 + 键位冲突提示；24-bit 回退；`icons-plain`；Windows Terminal 优先并在 README 说明 |
| 生态冷启动 | 没有插件可用 | 一方内置插件即示例；脚手架 + 文档 + 社区索引；参考实现开源 |
| AI 隐私/合规 | 数据泄露、依赖外部服务 | 核心零 AI、零遥测；上下文显式展示；权限白名单；无内置密钥；可完全卸载 |
| 主题与视觉漂移 | 区域风格不统一 | 只允许主题令牌；主题一致性测试；默认 `lazyvim` 主题评审基准 |
| 对齐范围巨大（≈ttt 全部功能与插件面） | 工期长、半成品风险 | 以 §12 T 编号为唯一验收口径，阶段门禁逐项勾选；先做垂直闭环（命令→面板→数据→测试）；禁止以"v1 边界"削减 ttt 功能 |
| 对齐过程中 ttt 继续演进 | 基准漂移 | 每阶段开始重扫 ttt `docs-web/` 与 `internal/app` 功能面更新矩阵；记录对齐基准提交；新功能进入下一阶段而非遗忘 |
| DAP/终端模拟器/合并编辑器复杂度高 | 质量与稳定性风险 | 独立服务层 + 假服务器/PTY/VT 夹具测试 + 真实工具集成测试（可 Skip）+ 分阶段验收（先只读检视再编辑类能力） |
| 插件 API 面扩张到 ttt 全量 | 兼容与安全风险 | 权限网关与 Widget 宿主统一模型；API 版本化 + 契约测试；危险能力仍逐项授权；可选 `require("ttt")` 层只做能力映射 |
| 键位与用户习惯冲突 | 迁移成本 | VS Code 默认键位 + 内置 `ttt` 键位预设一键切换；键位编辑 UI 标注差异；全部命令可改键 |

## 12. ttt 功能一比一对齐矩阵

### 12.0 对齐定义与允许差异

- **对齐基准**：`ttt/`（只读参考）在 `docs-web/src/content/docs/` 中描述的全部用户可见能力、默认 `config/settings.json`
  与 `config/keybindings.json` 暴露的开关/命令，以及 `internal/app`、`internal/plugin`、`internal/dap`、`internal/terminal`、
  `internal/scm`、`internal/lsp`、`internal/search` 等实现的功能面。
- **对齐 = 存在对应功能且行为等效**：语义、边界条件、状态持久化、错误处理与降级路径与 ttt 等效；不要求内部实现、
  插件 API 命名、默认键位与像素级视觉一致。矩阵每一项都有阶段编号；**不允许被静默移出当前阶段或删除**。
- **状态列**：`已有` = 已提交且有测试；`部分` = 原型/子集可用；`无` = 尚未实现。P0/P1 已完成资产在矩阵中标注
  `已有`/`部分`，其余全部由 P2–P10 交付并在完成时更新为 `已有`。
- **允许的差异（仅限以下 5 条）**：
  1. 默认交互采用 §6.3 的 VS Code 习惯键位；同时内置 `ttt` 键位预设（`keymap.preset: "ttt"`）一键还原 ttt 默认快捷键
     与 `Ctrl+K` 和弦（`Ctrl+P` 命令面板、`Ctrl+K P` 快速打开、`Ctrl+T` 终端、`Ctrl+R` 替换等）。命令集合与语义两者完全一致。
  2. 视觉按 LazyVim 设计语言重绘（圆角、胶囊、bufferline 风格标签、渐变欢迎页），但信息架构、区域划分、交互流程对齐 ttt/VS Code。
  3. 插件 API 以 `oen` 命名提供与 ttt Lua API 等价的全套能力；P9 提供可选 `require("ttt")` 兼容加载层（能力映射，不保证 ABI 完全一致）。
  4. 配置目录为 `~/.config/one-editor-new/`，工作区元数据目录为 `.oen/`（对应 ttt 的 `.ttt/`）；P10 提供从 ttt 配置/工作区的导入迁移工具。
  5. 主题按 ttt 同名同数量内置，使用本项目语义令牌格式重建；若直接移植 ttt 主题 JSON 资产，按 ttt LICENSE 保留署名。
- **验收**：每个 T 编号在所属阶段结束前必须有自动化测试或带编号手工冒烟步骤；相关提交需在 `plan.md` 勾选并把状态改为 `已有`。
  未勾选完对应阶段全部 T 编号不得进入下一阶段发布门禁（§8）。

### 12.1 T1 编辑器基础与核心编辑（→ P2，外观项 P8）

| 编号 | ttt 功能 | 现状 | 阶段 | 验收要点 |
| --- | --- | --- | --- | --- |
| T1-01 | 非模态基础编辑（输入/删除/换行/Tab/保存） | 已有 | P2 | 回归测试保持全绿 |
| T1-02 | 光标、选区、鼠标点选/拖选、Shift 扩展选区 | 已有 | P2 | 与 ttt editor.md 行为一致 |
| T1-03 | 撤销/重做：合并输入、多光标/替换全部单步、Undo/Redo 命令 | 完成（P2） | P2 | 多光标与替换全部各为单步 |
| T1-04 | 剪贴板：系统剪贴板、Ctrl+C/X/V、全选、fullLineSelection 选项 | 已有 | P2 | 跨行选区含换行高亮单元（`internal/clipboard` + 内存回退；默认仅高亮换行 1 格，fullLineSelection 延伸右边缘） |
| T1-05 | 多光标全套：Ctrl+D、Ctrl+K L 全选出现、Ctrl+K U 撤销游标、Alt+Click、Alt+Shift+↑/↓、Alt+Shift+←/→、Alt+Shift+I 按行拆分选区、状态栏 "N cursors"、Escape 折叠为单光标、撤销分组、软换行/折叠行跟随 | 完成（P2） | P2 | 每项有自动化测试；折叠行跳过 |
| T1-06 | 行操作：Alt+↑/↓ 移动行或选区、Ctrl+K K 删除行、Ctrl+Enter 下方插行、插入上方行、复制行、Ctrl+K J 合并行 | 完成（P2） | P2 | 选区多行时整体移动/复制 |
| T1-07 | 文本变换：大写/小写/标题大小写、升序/降序排序、反转、去重、修剪尾随空白、选区拆为多行 | 完成（P2） | P2 | 选区为空时作用于当前行/全文件（与 ttt 一致） |
| T1-08 | 注释切换 Ctrl+/（当前行或选区，按语言配置注释符号） | 完成（P2） | P2 | 多语言注释符号来自语言配置 |
| T1-09 | 单词导航/删除：Ctrl+←/→、Ctrl+Shift+←/→、Alt+Backspace、Alt+Delete、Ctrl+Delete、Ctrl+Home/End、Shift+Home/End、Home 先非空再列 0 | 完成（P2） | P2 | Unicode 词边界与行尾行为 |
| T1-10 | 括号匹配高亮、Ctrl+K M 跳转匹配括号、括号对配色开关与命名色 | 完成（P2） | P2 | 配色使用主题命名色 |
| T1-11 | 代码折叠：缩进折叠 Ctrl+K [ 切换、Ctrl+K 0 全折叠、Ctrl+K 9 全展开、折叠行渲染 | 完成（P2） | P2 | 折叠后跳行/滚动/搜索定位正确 |
| T1-12 | 软换行：wordWrap、wordWrapColumn、wordWrapBreak（word/character）、languageOverrides（Markdown 默认换行）、显示宽度计算、大文件阈值 | 完成（P2） | P2 | 每个字段独立解析：语言覆盖 > 全局 > 默认 |
| T1-13 | 缓冲区查找替换条：Ctrl+F / Ctrl+R、替换行展开折叠且保留内容、Alt+C 大小写、Alt+R/Alt+X 正则、F3/Shift+F3、异步分批流式扫描与 Stop、`1/50+` 与 999999+ 上限、编辑/关闭取消、替换当前/全部替换单步撤销、单行选区预填 | 完成（P2） | P2 | 大文件扫描可中断；替换全部单步撤销 |
| T1-14 | 跳转行 Ctrl+G（`:line` 输入） | 完成（P2） | P2 | 超出范围钳制并提示 |
| T1-15 | 滚动命令：scrollLineUp/Down（保持光标）、scrollUp/Down（联动光标，scrollLines 或半屏）、可绑定键位 | 完成（P2） | P2 | 光标屏幕行保持 |
| T1-16 | 外部文件变化：watcher、未修改自动重载、大文件 Reload 状态提示、未保存修改重载确认、autoReloadMaxMB | 完成（P2） | P2 | 外部写入自动刷新且不覆盖未保存 |
| T1-17 | 链接交互：Ctrl+悬停/点击、`path:line:col` 打开、HTTP(S) 浏览器打开、links.native（OSC8）、markdown/diff/terminal 共用设置 | 部分（编辑器完成，Markdown/diff/终端待接入） | P2/P4-P6 | 编辑区先验收，终端/diff 随阶段接入 |
| T1-18 | 缩进与自动编辑：autoIndent（`{([`/`:` 增级）、autoDedent、auto closing、auto surround、`.editorconfig`、内容自动检测、缩进模式/大小状态栏切换 | 已有 | P2 | `.editorconfig` 夹具覆盖；状态栏点击切换缩进并单步撤销 |
| T1-19 | 行号与当前行、gutter style（minimal/compact/extended）、行号开关、缩进参考线/首条高亮、尾随换行显示、语法高亮开关 | 部分（尾随换行/gutter/行号/参考线/语法开关已有；首条参考线高亮随 P8） | P2/P8 | 开关即时生效并写回设置 |
| T1-20 | 大文件保护：关闭高亮阈值、只读/提示阈值、自动重载上限、编辑/滚动仍可用 | 部分（保护已实现；阈值基准随 P10） | P2 | 阈值可配置并有基准测试 |
| T1-21 | Markdown 预览/源切换：同标签切换、未保存内容实时渲染、滚动/选择/复制/折叠 details、rememberViewState、wrapWidth、源视图光标/滚动/选区/撤销保留、搜索跳转强制源视图 | 无 | P6 | T7-21 同项，P6 验收 |
| T1-22 | 标签页：pin-on-reclick、pin 切换、Close/Close Others/Close All/Close All Saved、Reopen Closed、Move Left/Right、Next/Prev（Alt+./Alt+,）、拖拽排序、脏点、路径 pill、右键菜单 | 完成（P2） | P2 | 关闭未保存确认；pin 规则与 ttt 一致 |
| T1-23 | 标签栏样式：extended 三行 / hidden / auto-hide（悬停边缘展开）、More 菜单只留 Split Right/Down/Close Split | 已有（P2 提前交付；P8 主题快照回归） | P8 | 三种样式快照测试 |

### 12.2 T2 分屏与会话（→ P2）

| 编号 | ttt 功能 | 现状 | 阶段 | 验收要点 |
| --- | --- | --- | --- | --- |
| T2-01 | 分屏编辑器：Split Right / Split Down、最多 16 个编辑组（含网格）、新组独立未命名占位文档编号、Close Split 合并 | 完成（P2） | P2 | 16 组布局快照；未编辑占位被打开文件替换 |
| T2-02 | 共享文档多视图：同文件共享文本/撤销/保存状态，独立光标/选区/滚动；Open to the Side、Open Explorer File to Side、Move to Other Group | 完成（P2） | P2 | 两侧编辑同步、光标独立 |
| T2-03 | 标签拖拽跨组/组内位置/拖到编辑区追加/移动保持 pin、未保存、撤销历史、视图位置；Esc 取消；移走最后标签删除空组 | 完成（P2） | P2 | 鼠标拖动与命令两种路径 |
| T2-04 | 分隔线拖拽调大小、Split: Equalize Sizes、活动组边框高亮（可关） | 完成（P2） | P2 | 分隔线/第一列点击命中正确 |
| T2-05 | 组焦点：Ctrl+K ←/→/↑/↓、F6/Shift+F6 循环编辑组/侧栏/面板、点击组 | 完成（P2） | P2 | 焦点循环顺序与 ttt 一致 |
| T2-06 | 工作区会话恢复：restoreTabs 设置、sessions/ 目录、每会话最多 128 tabs/32 sessions/30 天清理、恢复布局/分隔/焦点组/标签/view 位置、不恢复 untitled/terminal/plugin tabs/undo、显式文件参数优先、Session: Clear Saved Tabs、关闭全部清空记录 | 完成（P2） | P2 | 重启恢复与清理夹具测试 |
| T2-07 | 关闭/重开标签：Close Other Tabs / Close All Tabs / Close All Saved / Reopen Closed Tab | 完成（P2） | P2 | 重开栈行为 |

### 12.3 T3 工作区、资源管理器与导航（→ P3）

| 编号 | ttt 功能 | 现状 | 阶段 | 验收要点 |
| --- | --- | --- | --- | --- |
| T3-01 | CLI 打开语义：多个文件夹/文件参数混用、`file:line:col` 定位、`--workspace <file>`、`--welcome`、stdin 管道/`-` 生成未保存标签 | 完成（P3；PR URL/`--exec` 等见 T11） | P3 | 每种参数形态有测试 |
| T3-02 | 多根工作区：explorer/search/changes 每根分组、Add/Remove Folder to Workspace、嵌套根独立、重复路径忽略、状态栏分支随活动文件所在根切换 | 完成（P3） | P3 | 两根仓库夹具测试 |
| T3-03 | 工作区文件：`folders` 相对路径 JSON、Save Workspace As、`--workspace` 加载、`.oen` 目录迁移（P10） | 完成（P3；目录迁移 P10） | P3 | 保存后重启/换目录加载 |
| T3-04 | 单实例 reuseWindow（与 T11-02 同项，P10 统一验收，不阻塞 P3 其余项） | 未做（P10） | P10 | 见 T11-02 |
| T3-05 | 克隆仓库：Git Clone 对话框（URL、目标目录、错误/进度） | 完成（P3） | P3 | 本地仓库夹具克隆 |
| T3-06 | Explorer 树：目录优先排序、展开折叠、Enter/方向键、多根分组、紧凑目录 compactFolders、侧栏/键盘/鼠标操作 | 完成（P3） | P3 | 多根+紧凑目录快照 |
| T3-07 | Explorer 文件操作：New File/Folder、Rename、Duplicate（`file copy.txt`/`copy 2.txt`/递归/symlink 保持）、Delete→系统回收站（Win 回收站/macOS Trash/Linux gio）且失败不降级、useTrash=false 永久删除确认 | 完成（P3） | P3 | 平台适配层 + 错误路径测试 |
| T3-08 | Explorer 扩展动作：Open in Terminal、Reveal Active File（autoReveal 开关）、Refresh/New File 按钮、根收藏 Add/Remove Favorite、根右键菜单 | 部分（Reveal/autoReveal/收藏/标题按钮完成；Open in Terminal 随 P4） | P3 | 不抢焦点；自动跟随 |
| T3-09 | Explorer 筛选与显示：`/` 或 Search in Folders 跨根过滤（父级上下文、Up/Down/Enter/Esc）、hidden、git-ignored、git 状态色/dim staged、图标开关 | 部分（过滤/hidden/git-ignored/状态色完成；图标开关与 dim staged 余） | P3 | 过滤匹配与上下文行 |
| T3-10 | 快速打开（Ctrl+K P）：模糊匹配、多根、`?` 帮助主题入口、预览/固定打开语义 | 部分（模糊/多根/最近/帮助完成；预览标签语义余） | P3 | 大工作区性能与匹配排序 |
| T3-11 | 命令面板：完整命令注册表、分类/最近 10 条历史、按键提示、`?` 帮助主题、执行事件、插件命令合并 | 完成（P3） | P3 | state.json 历史持久化 |
| T3-12 | 侧边栏行为：面板顺序、宽度/拖拽调整、state.json 持久化、label/label-icon/icon 标签样式、Ctrl+B 切换、Ctrl+0 聚焦、视图标题操作按钮 | 部分（宽度/持久化/标题样式/快捷键/操作按钮完成；面板顺序自定义余） | P3 | 重启恢复布局 |
| T3-13 | 单文件/无工作区窗口语义：文件参数只开文件无工作区、相对路径按文件目录解析、路径补全基准、未命名缓冲使用工作区目录 | 完成（P3；路径补全基准随 P6） | P3 | 对照 ttt editor 链接规则 |
| T3-14 | 工作区级状态：每根 git 分支、每工作区断点/Watch/会话/收藏（状态文件落盘） | 部分（每根 git/会话/展开/收藏完成；断点/Watch 随 P7） | P3 | 状态文件读写与损坏恢复 |

### 12.4 T4 搜索（→ P3）

| 编号 | ttt 功能 | 现状 | 阶段 | 验收要点 |
| --- | --- | --- | --- | --- |
| T4-01 | 侧边栏搜索视图（Ctrl+K F）：ripgrep 驱动（缺失 Go 回退）、按文件分组计数、命中高亮、多根、点击/Enter 跳转、空/无结果/错误态 | 完成（P3） | P3 | 大结果分页/截断提示 |
| T4-02 | 搜索输入体验：Ctrl+K F/R 用单行选区预填、空/多行保留、切换面板保留、debounce 350ms 可配、Tab 在 search/include/exclude 间切换 | 完成（P3；默认 debounce 150ms 可配置） | P3 | 预填行为自动化测试 |
| T4-03 | 搜索选项：Aa 大小写（Alt+C）、正则模式、include/exclude glob（`*.go`、`vendor/**`）、多根同时搜索 | 完成（P3；含整词 Alt+W） | P3 | 与 ttt search 选项逐一对照 |
| T4-04 | 跨文件替换（Ctrl+K R）：替换输入、替换当前/全部、未保存缓冲同步、结果预览/确认、可撤销 | 部分（替换当前/全部/取消/脏保护/失败统计完成；预览确认与跨文件撤销余） | P3 | 单步撤销/部分失败报告 |
| T4-05 | 结果树操作：展开/折叠全部、清除结果、搜索快捷键帮助（search.help） | 完成（P3） | P3 | 键盘完整可达 |
| T4-06 | 搜索命令齐全：search.find/replace/clear/findNext/findPrev/collapseAll/expandAll/help 等进入命令面板 | 完成（P3） | P3 | 命令 ID 对照 |

### 12.5 T5 终端、面板与外部应用（→ P4）

| 编号 | ttt 功能 | 现状 | 阶段 | 验收要点 |
| --- | --- | --- | --- | --- |
| T5-01 | 终端模拟器内核：VT 转义/xterm 兼容、PTY 管理、24-bit/256 色/RGB、alternate screen、光标、窗口 resize/SIGWINCH | 完成（P4：xterm-go+go-pty、VT/颜色/alt screen/光标/resize/真实 PTY 集成测试；平台边界见 §7.3） | P4 | VT 夹具与真实 shell 集成 |
| T5-02 | 终端面板：Ctrl+T 半屏切换、Alt+T 全屏、Ctrl+K T 新标签、左侧竖排标签栏、Close All、关闭后焦点恢复、dock bottom/right、restoreVisibility | 完成（P4：半屏/全屏/新标签/竖排标签/Close All/焦点恢复、dock bottom/right、restoreVisibility） | P4 | 多标签与尺寸变化 |
| T5-03 | 编辑器终端标签：New Terminal in Editor、独立命名、程序退出自动关闭、关闭标签终止程序、重命名、跨分屏/面板移动、标签快捷键交给程序 | 完成（P4：New Terminal in Editor、命名/重命名、退出自动关闭、关闭终止程序、跨分屏/面板移动、快捷键交终端） | P4 | 与终端面板互通 |
| T5-04 | 终端交互：scrollback 可配（默认 1000）、滚轮 3 行、Shift+PgUp/PgDn 半页、可拖滚动条、点击聚焦/按键回到 live、选择与复制粘贴（Ctrl+V / Ctrl+Shift+V / ctrlVPastes / 终端选择样式 / 鼠标）、padding_x、shell/args | 完成（P4：滚动/选区复制粘贴/ctrlVPastes/Super 粘贴、padding_x、shell/args、滚轮与 Shift+PgUp/PgDn） | P4 | 粘贴/选择/滚动逐项测试 |
| T5-05 | 快捷键转发：Ctrl+K SendNextKey、forwardShortcuts 设置、Ctrl+F6 会话级切换、全局 chord 与编辑器 chord 区分、终端焦点范围、Super/Ctrl 编码、状态通知 | 完成（P4：Ctrl+K SendNextKey、forwardShortcuts、Ctrl+F6 会话切换、全局/编辑器 chord 区分、modifierKey、状态通知） | P4 | 每个规则一条键盘测试 |
| T5-06 | Shell integration：OSC133 提示符标记、bash `--rcfile`（保留 ~/.bashrc/别名/PROMPT_COMMAND）、fish 原生、resize 清理旧提示符、args 自定义时跳过、开关 | 完成（P4：OSC133/bash --rcfile/fish 原生/resize 清理旧提示符/自定义 args 跳过/开关） | P4 | bash/fish 可用环境集成测试 |
| T5-07 | 终端链接：Ctrl+click 文件路径与 `:line:col`、换行折行 HTTP(S) URL、OSC8 标签、links.native、Super+click 行为、浏览器/文件打开 | 完成（P4：Ctrl+click 文件与 :line:col、折行 URL、OSC8 优先级/本地 file://、links.native、Super+click） | P4 | URL 跨行识别夹具 |
| T5-08 | 终端 ANSI 16 色来自主题，主题切换实时生效；padding/边框跟随主题令牌 | 部分（16 色/RGB 实时取自主题完成；边框令牌统一随 P8 主题令牌） | P4/P8 | 主题切换快照 |
| T5-09 | 底部/右侧面板：dock bottom/right、toggle、taller/shorter、focus panel/terminal/sidebar、showPanelTab、面板标签（Terminal/Problems/References/Output/插件面板）、标签顺序与持久化 | 完成（P4：dock bottom/right、toggle/taller/shorter、focus、面板标签 Terminal/Problems/References/Output/插件、顺序持久化、References 跳转） | P4 | 停靠/缩放/焦点循环 |
| T5-10 | Output 面板：通道切换/清空/自动滚动、LSP 日志、debug:<target>、formatter、插件、search/update/plugin-manager 日志、长行处理 | 完成（P4：共享 OutputStore 多通道、LSP/search/formatter/debug:<target>/update/插件、折行、跟随滚动、清空/切换） | P4 | 每类日志写入通道 |
| T5-11 | Apps 侧栏：settings `applications[]` 全字段（name/command-text/command/args/{file}/{dir}/{workspace}/icon/openWith/cwd/location/padding_x/keepOpen）、Add App/Remove App 对话框、搜索、运行中聚焦、退出保留输出、默认 editor tab | 完成（P4：applications[] 全字段、占位符、location、keepOpen、Apps 侧栏、搜索、Add/Remove App 表单、运行中聚焦） | P4 | 占位符替换与生命周期测试 |
| T5-12 | Open With 与 App 命令：Explorer 右键 Open with 子菜单、File: Open Current File With、`App: <command-text>` 命令可绑键、每个 app/path 独立终端 | 完成（P4：Explorer Open with 子菜单、Open Current File With、App: 命令可绑键、每 app/path 独立终端） | P4 | 命令/右键双入口 |
| T5-13 | 终端/应用退出清理：关闭全部终端、进程组终止、重开面板行为、SIGHUP 处理 | 完成（P4：Close All 面板终端、关闭/退出停进程、进程组 SIGHUP→SIGKILL、Windows taskkill /T、退出兜底清理） | P4 | 无僵尸进程/句柄泄漏 |

### 12.6 T6 源代码管理、Diff、合并与 PR（→ P5）

| 编号 | ttt 功能 | 现状 | 阶段 | 验收要点 |
| --- | --- | --- | --- | --- |
| T6-01 | 变更面板（Ctrl+K C）：Staged/Changes 分组、文件与目录树、徽标、Space/按钮暂存/取消暂存、a 全部暂存、u 全部取消、目录级操作、帮助 | 完成（P5：多根仓库分组、提交框、Staged/Changes 两组、list/tree、Space/按钮/右键暂存与取消、目录级、a/u、? 帮助） | P5 | 真实仓库 staging 全流程 |
| T6-02 | 丢弃更改：d 文件/目录、D 当前组全部、✕ 按钮、未跟踪删除/已跟踪恢复 HEAD、二次确认、unmerged 跳过 | 完成（P5：d/D/✕/右键、未跟踪删除、已跟踪恢复、y 二次确认、unmerged 跳过提示） | P5 | 不可逆操作确认与错误 |
| T6-03 | 内联提交框：每仓库分组独立、Enter 提交 staged、上下翻阅历史提交消息（分页加载）、编辑后停止循环、提交后清空 | 完成（P5：每仓库独立提交框、Enter 提交、空消息保持焦点、上下翻阅历史（分页加载）、编辑后停止循环、提交后清空） | P5 | 历史消息循环边界测试 |
| T6-04 | 远端与分支：Pull/Push/Sync/New Branch、Refresh、每组与全局菜单、进行中/成功/失败通知、认证错误提示 | 完成（P5：Pull/Push/Sync/New Branch/Refresh、每组与标题菜单、成功/失败/认证错误提示、本地 bare remote 测试） | P5 | 本地 bare remote 集成测试 |
| T6-05 | 仓库监听与刷新：watch index/HEAD/reflogs/refs、外部或终端操作即时反映、可见时轮询回退、HEAD 变更重载历史、手动刷新强制刷新 | 完成（P5：MetadataStamp 检测 index/HEAD/refs + 可见时按 git.pollInterval 轮询、HEAD 变化重载历史、手动刷新） | P5 | watcher + 轮询双路径 |
| T6-06 | 提交历史：每仓库最近 10 条、Load older commits 分页、不自动加载、HEAD 变刷新、点击打开详情 | 完成（P5：每仓库最近 10 条、Load older commits 分页、不自动加载、HEAD 变化刷新、点击打开详情） | P5 | 分页边界测试 |
| T6-07 | 提交详情：文件树、逐文件 diff、展开/折叠、上下文缺口、Tab/Shift+Tab 控件选择、Enter/Space 激活、Esc 清除、选择保持 | 完成（P5：Commit 详情标签、meta 头、文件头/工具条控件、Tab/Shift+Tab/Enter/Space/Esc、折叠与缺口、鼠标） | P5 | 键盘/鼠标两路径 |
| T6-08 | 差异视图模型：同标签 `(diff)`/`(staged)`、可编辑保存、实时/保存/重载/暂存后重算、Unified/Split、Changes Only/Full File、上下文缺口 `⋯ N lines ⋯` 展开、语法高亮叠加 diff 背景、+/− 行号颜色、双侧 Find、Word Wrap、High Contrast、Gutter Highlight/Signs/Colored Signs、滚动条 marks、Compact/Extended diff | 完成（P5：(diff)/(staged) 可编辑保存重算、Unified/Split、Changes/Full、缺口展开、语法叠加、+/− 行号与符号、双侧 Find、Wrap/High Contrast/Highlight/Signs/Colored/Scrollbar） | P5 | 与 ttt git.md 全部验收点对照 |
| T6-09 | Diff 导航与聚合：Next/Prev changed file、Next/Prev hunk、Current Changes 聚合视图、Open Changes/Current File/Full File/Show changes only、Toggle Inline Diff、默认布局/上下文/换行/高对比/useSplit/useUnified/useFullFile/useChangesOnly 选项 | 完成（P5：Next/Prev change 与 file、Current Changes 聚合、Open Changes/Show Original/Show changes only/Toggle Inline、Diff Views 与 Git Files 选项菜单） | P5 | 命令与 Options 开关均生效 |
| T6-10 | Git gutter：index 基线、未跟踪全加、unmerged 对 HEAD、staged 后清空、滚动条 1/8 格 marks 可点击、legacy 字形、toggle git gutter/scrollbar marks | 完成（P5：index 基线、未跟踪全加、unmerged 回退 HEAD、暂存后清空、滚动条 1/8 标记可点击跳转、legacy 字形、两个开关） | P5 | 与暂存状态联动测试 |
| T6-11 | Explorer git 状态颜色/徽标：M A D R U、文件夹取最关注后代、dimStaged 开关、gitStatusColors 开关 | 完成（P5：M/A/D/R/U/! 语义色、文件夹取最高优先级后代、dimStaged 与 gitStatusColors 开关、文件徽标） | P5 | 颜色映射使用主题语义色 |
| T6-12 | Git Blame：状态栏当前行作者/相对时间/提交摘要、异步刷新、大文件限流 | 完成（P5：状态栏当前行作者/相对时间/提交摘要、异步刷新与缓存、>2MB 跳过） | P5 | 光标移动更新时间 |
| T6-13 | 合并冲突编辑器：Text 内联 Accept Current/Incoming、Two Column/Three Column、Results 可编辑、reviewed 计数、▲/▼ 冲突导航、gutter checkbox、批量接受、Swap Order、Keep Neither、Mark Resolved、Reset、Finish 保存并 stage、`ttt:edited-result` 草稿恢复、工具栏位置、布局默认设置、F6/Space/Undo 行为、缺失版本/二进制/jj 降级 | 完成（P5：Text/Two Column/Three Column、Results 可编辑、reviewed 计数与箭头、gutter 复选框、Accept All/Current/Incoming/Both、Swap Order、Keep Neither、Mark Resolved、Reset、Finish+stage、ttt:edited-result 草稿恢复、工具栏位置、布局默认、F6/Space/Undo、二进制/缺失降级） | P5 | 冲突夹具三视图对照 |
| T6-14 | GitHub PR 评审：CLI PR URL、URL+本地目录、Changes 面板列出 PR 文件、diff 语法高亮、Open PR Diff、Close PR、PR 元数据/状态 | 完成（P5：CLI PR URL `launchSpec.PRURL`、`OpenPRURL` 异步加载、Changes 面板 PR 头/meta/文件行与 ✕ 关闭、聚合 PR diff 标签（双侧原文、二进制判定、语法叠加）、`github.openPR`/`openPRDiff`/`closePR` 命令与菜单、PR 行右键） | P5 | HTTP 夹具或录制响应测试 |
| T6-15 | GitHub 永久链接与认证：Copy GitHub Permalink、GitHub API 调用、token/gh 认证、限流/错误提示 | 完成（P5：`internal/github` Client/ResolveToken（GITHUB_TOKEN/GH_TOKEN/gh）、ParsePRURL、GetPR/ListPRFiles/FileContent、APIError 限流/401/403/404 提示；ParseRemote/Permalink/BuildPermalink；`github.copyPermalink`/`openPermalink` 命令、选区行区间、无提交/未提交/无 origin 提示） | P5 | 错误恢复不影响编辑 |
| T6-16 | Jujutsu（jj）：自动检测/colocated 优先、单区 Changes、jj commit、jj restore（可 jj undo）、历史祖先与 change ID、gutter/diff 对 working-copy parent、状态栏 bookmark/change ID、禁用 git-only 操作、非 colocated ignored 行为 | 完成（P5：`internal/scm/jj.go` 适配器；单区 Changes、`jj commit`/`jj restore`/`jj undo`、`jj log ::@-` change ID/bookmarks、基线 `@-`、状态栏 `bookmark @ change_id`、暂存/Pull/Push/Sync/New Branch 禁用提示、非 colocated 忽略；fake runner 测试） | P5 | jj 仓库夹具（无 jj 时 Skip） |
| T6-17 | SCM 提供者抽象：scm 接口（BaselineReader/ChangeReader/HistoryReader/RevisionReader/Committer/Discarder）、Providers 配置、多仓库分组、jj 适配 | 完成（P5：`internal/scm` Provider/Undoer 接口与 git/jj 适配、Detect/MatchProvider/FindRepoRoot/Available、`scm.providers` 启用与 colocated 回退、App 全链路 provider 化、多根独立检测缓存） | P5 | 双 provider 夹具 |

### 12.7 T7 语言支持、LSP 与工具链（→ P6；语法数据/基础在 P6 统一验收）

| 编号 | ttt 功能 | 现状 | 阶段 | 验收要点 |
| --- | --- | --- | --- | --- |
| T7-01 | 内置 TextMate 语法 120+ 语言（textmate-go 多行状态/增量行缓存/语法到主题 token 映射/按文件名检测） | 完成（P6 第一批：`internal/syntax/registry.go` 接入 textmate-go grammars 126 个内置语法 + 内嵌 Just 语法，按文件名/复合后缀/语言 id 检测，行级 span 缓存与主题分类映射） | P6 | 语法清单与 ttt 内置清单对照；每语言高亮快照 |
| T7-02 | 外部语法与语法插件：`editor.grammars`（path/language/fileTypes/plugin 字段、优先级、跨语法 include、缺失/无效告警到 Output、插件安装复制/卸载清理） | 部分（P6 第一批：`editor.grammars` 用户/工作区配置与 overlay、外部覆盖内置与后条目优先、跨语法 include、通配/文件名/filTypes 索引、缺失/无效告警进 Output `syntax` 通道；插件安装复制/卸载清理待插件系统批次） | P6 | 外部 zig/Justfile 语法夹具 |
| T7-03 | 语言模式选择器：状态栏/命令面板 Change Language Mode（搜索内置与外部 grammar、Auto Detect、Plain Text、tab 级持久、Save As/rename 保留、不改变 LSP/wrap override、语法关闭时不启用） | 完成（P6 第一批：`openLanguagePicker`/`setTabLanguageMode`/`editor.changeLanguageMode`，Auto Detect/Plain Text/全部语法，`Tab.LangManual` 与会话 `lang` 字段持久，Save As/rename 保留，不改 LSP/wrap/settings，语法关闭与终端标签拒绝） | P6 | 未识别扩展名文件测试 |
| T7-04 | 状态栏语言与 LSP 指示：点击语言切换；LSP 指示打开 Output | 完成（P6 第一批：`statusLangRect`/`statusLSPRect` 点击分别打开语言选择器与 Output `lsp` 通道；`LSP ` 就绪 / `LSP… ` 启动中 / `LSP ! ` 失败；与 T9-10 联动项待 P8） | P6 | 与 T9-10 联动 |
| T7-05 | LSP 传输与生命周期：JSON-RPC 2.0 Content-Length/stdio、initialize/initialized/shutdown/exit、didOpen/didChange（全量）/didClose/didSave | 完成（P6 第一批：`StartWithOptions`/`Start`/`Close`、完整客户端能力广告、`Capabilities()`/`ServerInfo()` 解析、窗口/工作区服务器请求与通知分发；假 LSP 进程测试覆盖握手/shutdown/exit/重启/失败） | P6 | 假服务器握手/重启测试 |
| T7-06 | LSP 方法全集：completion、completionItem/resolve + additionalTextEdits、signatureHelp、hover、definition、implementation、typeDefinition、references、rename（workspace edits）、formatting、rangeFormatting、codeAction、inlayHint、inlayHint/resolve、workspace/inlayHint/refresh、publishDiagnostics、pull diagnostics、workspace diagnostics | 完成（P6 第一批协议层：`protocol.go`/`methods.go` 全方法 + `WorkspaceEdit` 本地路径归一化，服务器 refresh/applyEdit/configuration 钩子，in-process 假服务器逐一覆盖；对应 UI 在 T7-08..T7-20） | P6 | 假 LSP 覆盖每个方法 |
| T7-07 | 多服务器聚合：order/primary、合并补全/诊断/hover/导航/references/outline/code actions、providerGracePeriod、签名帮助按序回退、每服务器独立诊断与重启清理、编辑所有权检查 | 完成（P6 第三批：`lspServers`（order/primary/env/init options）+ `lspProviderGracePeriod` 默认 500ms；`LSPManager` 多实例/独立文档版本与状态栏 ready/failed；`queryLSPClients`/`querySignatureHelpOrdered` grace 丢弃晚到主服务器；合并补全（label+kind 去重、每项 origin 客户端、resolve 回源）/hover/导航/references；per-server 诊断分库、按 provider 顺序合并去重、retire/重启清理；`serverOwnsEdits` + `workspace/applyEdit` 非主服务器拒绝；双假服务器测试覆盖。outline/code actions 的聚合调用点随 T7-14/T7-20 接入同一 `clientsForTab`/`queryLSPClients`） | P6 | 双假服务器聚合测试 |
| T7-08 | 补全 UX：autoSuggest、debounce 150ms、live filtering、文档/类型/函数详情、snippet 展开与撤销分组、resolve 500ms 回退、Ctrl+Space/Ctrl+U、路径补全 `./`/`../`/绝对路径（可关）、autocomplete 设置 | 完成（P6 第二批：`autocomplete` 设置块与 overlay、debounce 150ms/autoSuggest 开关、标识符/退格实时过滤与零匹配恢复、详情文档展示 + `completionItem/resolve` 500ms 超时回退、snippet 展开（`${n:…}`/`$n`/choice/转义）与单步撤销/首 tabstop 光标、`./`/`../`/绝对路径/盘符/`~/` 路径补全可关、Ctrl+Space/Ctrl+U） | P6 | snippet 撤销/路径补全测试 |
| T7-09 | Signature Help：`(`/`,` 字符触发（无 triggers 默认）、多服务器按序回退、autocomplete.signatureHelp 开关与浮层 | 完成（P6 第二批 + 第三批：`(`/`,` 触发并即时同步全部服务器文档、服务器 triggerCharacters 尊重/默认、`clientsForTab` + `querySignatureHelpOrdered` 按序回退与 providerGracePeriod 晚到主服务器丢弃、2s 超时与过期丢弃、label/文档/参数/`n/N` 浮层、Alt+↑↓ 切换 overload 并夹取参数、Esc/`)`/`;` 关闭、`autocomplete.signatureHelp` 开关、signatureHelpFn 测试、双假服务器回退测试） | P6 | 假服务器签名切换测试 |
| T7-10 | 诊断 UX：行内 squiggle 范围标记、Problems 面板分组计数、hover 内诊断、状态栏错误/警告计数、文件关闭清理、未打开文件 workspace diagnostics、多服务器合并 | 完成（P6 第四批：行内诊断范围下划线着色（多行/单字符/最严重级别）、Problems 按文件分组计数头与 `(workspace)` 未打开文件条目、悬停诊断优先于多服务器文档、gutter 符号与状态栏计数且计数可点击打开 Problems、关闭文件清空标签与无共享 per-server 诊断/workspace previous id、`workspace/diagnostic` 拉取（10s/resultId unchanged/refresh）与 `diagnosticProvider` 能力判断、多服务器 provider 顺序合并去重） | P6 | 多服务器诊断合并快照 |
| T7-11 | 导航：F12 定义、Shift+F12/Ctrl+L I 实现、Ctrl+L T 类型定义、多结果下拉选择、grace period 等待主服务器、延迟回复丢弃 | 完成（P6 第二批 + 第三批：definition/implementation/typeDefinition 全部走 `DefinitionLocations`/`Implementation`/`TypeDefinition`，所有服务器结果按 order 合并去重，单结果直跳 line/col、多结果 `LocationPicker` 下拉（键盘+鼠标、相对路径+预览、去重）、`queryLSPClients` + providerGracePeriod 等待主服务器并丢弃晚到回复、`navSeq` 过期丢弃、注册 `editor.goToImplementation`/`editor.goToTypeDefinition`、双假服务器 grace 回退测试） | P6 | 多目标下拉测试 |
| T7-12 | 引用：Ctrl+L R Find All References、References 面板、合并去重、10s 共享超时、部分失败保留成功结果 | 完成（P6 第四批：References 面板与快捷键已有；`requestReferences` 聚合全部服务器、10s 共享超时且可注入、按 provider 顺序合并后在 `applyReferences` 按绝对路径+line+col 去重、部分失败保留成功结果、全部 Dropped 报 deadline exceeded；假服务器部分失败/去重/超时测试） | P6 | 假服务器超时/失败测试 |
| T7-13 | 重命名：F2 跨文件重命名、workspace edits 应用到未打开文件、saveOnRename、冲突/失败提示 | 完成（P6 第五批：`editor.rename`/F2 输入框默认光标处标识符、10s `textDocument/rename`、seq/标签校验、`applyWorkspaceEdit`（UTF-16→rune、开放标签单撤销步、未打开文件 Load/ApplyEdits/Save、documentChanges create/rename/delete）、`lspSaveOnRename` 静默保存、空编辑/无变化/失败提示与成功文件计数 toast、服务器 `workspace/applyEdit` 同一路径且非 primary 拒绝） | P6 | 多文件编辑夹具 |
| T7-14 | Code Actions：Ctrl+. 交互选择、多服务器前缀、只发送自身诊断、source.organizeImports、source.fixAll、codeActionsOnSave、保存时动作、primary 所有权 | 完成（P6 第五批：`editor.codeActions` Ctrl+. palette（多服务器 label 前缀、preferred 排前、kind detail）、只发送自身 source 且与范围重叠诊断、`organizeImports`/`fixAll` source actions、`codeAction/resolve` 5s 异步与版本过期提示、`workspace/executeCommand`、`lspCodeActionsOnSave` triggerKind=2 保存时按 kind 过滤、非 primary workspace edit 拒绝并 toast；双假服务器测试） | P6 | 假服务器 code action 测试 |
| T7-15 | 格式化：LSP Format Document（Ctrl+L E）/Format Selection（Ctrl+L S）、formatOnSave、外部 formatter（按扩展名、stdin/stdout、{file}、5s 超时、空输出拒绝、失败通知）、外部优先回退 LSP | 完成（P6 第五批：`editor.formatDocument`/`formatSelection`/`formatExternal`、LSP formatting/rangeFormatting 整文单撤销步、`formatOnSave` 保存钩子；`formatters` 配置按语言/扩展名匹配、stdin/stdout、`{file}`/`{dir}`/`{workspace}` 参数展开、5s 超时可注入、空输出拒绝、非零退出 stderr 日志+toast、非外部专用失败回退 LSP；测试假 formatter 覆盖） | P6 | 外部 formatter 夹具（含超时/空输出） |
| T7-16 | Inlay Hints：默认关闭、inlayHints/inlayHintsByLanguage/全局覆盖、resolve tooltip、refresh 请求、行内渲染与光标/复制避让 | 完成（P6 第五批：默认关闭、`inlayHints`/`inlayHintsByLanguage`/server `inlayHints` 优先级、`textDocument/inlayHint` 3s 超时去重上限 500、`inlayHint/resolve` 2s tooltip、`workspace/inlayHint/refresh` 刷新、非 wrap 行内斜体渲染+命中矩形、光标隐藏不占宽、`bufferScreenPos`/`bufferPosAt`/ensureVisible 避让、hover 直接显示 tooltip、关闭/切语言清理；假服务器测试） | P6 | 假服务器 inlay 测试 |
| T7-17 | Hover 综合：Ctrl+K I、鼠标 hoverDelay 开关、优先级（诊断/调试值 > LSP 多服务器）、保持服务器顺序、markdown 渲染 | 完成（P6 第四批：Ctrl+K I、鼠标 hoverDelay（默认 300ms/0..5000ms）与 `lspHover` 开关（均工作区可覆盖）、悬停单元格延迟调度与点击/修饰键取消、诊断（按严重度）优先于多服务器 LSP 文档并按 provider 顺序合并、`hoverSeq` 过期丢弃、Markdown 标题/引用/列表/强调/代码/链接清理折行；调试值优先级待 P7 DAP 接入） | P6 | 综合 hover 快照 |
| T7-18 | 服务器运维：LSP: Restart Server、Show Server Log、LSP 指示、notifyAvailability/notifyMissingServer、lsp.enabled、崩溃/断连恢复、lsp.hover/providerGracePeriod/hoverDelay/saveOnRename/codeActionsOnSave 设置 | 完成（P6 第四批：`lspHover`/`lspHoverDelay` 设置、`lspProviderGracePeriod`/LSP 指示/日志通道；第五批：`lspEnabled`、`lspSaveOnRename`、`lspCodeActionsOnSave`；第六批：`lsp.restartServer` palette、`lsp.showServerLog`/Output `lsp` 通道、缺失服务器一次性 toast+安装提示、OnExit 崩溃/断连自动重启最多 3 次与耗尽 failed、`Settings` 经 `workspace/didChangeConfiguration` 投递与 `workspace/configuration` 默认取值、catalog init/settings 合并、状态栏 LSP 右键菜单；`lsp_ops.go` 假服务器崩溃/重启/缺失测试） | P6 | 重启后功能恢复测试 |
| T7-19 | Language Tools 目录：23+ LSP 服务器配置与启用、detected/Not found/安装链接、languages 扩展名映射、rootMarkers、initializationOptions/settings、inlayHints、overrides；formatter/debug adapter 目录入口 | 完成（P6 第六批：`internal/langtools/catalog.go` 30 个 LSP 服务器 + 8 formatter + 9 debug adapter，`Validate()` 数据校验，`ToConfig`/每语言 override/安装链接；`internal/app/language_tools.go` Language Tools 侧栏三页签、PATH 检测/缓存/rescan、Not found 安装提示、启用/禁用写回 settings（完整 lspServers 字段并清匹配 legacy）并重启该语言服务器；行/空白右键菜单、Copy Command/Install、Open Install Page；目录与启用写 settings 测试） | P6 | 目录数据校验 + 启用写 settings |
| T7-20 | Outline 侧栏：多服务器 documentSymbol 合并去重、父子与源码排序、点击跳转、刷新、与命令面板联动 | 完成（P6 第六批：`lsp.DocumentSymbols` 兼容层级 `DocumentSymbol` 与扁平 `SymbolInformation`；`outline.go` 多服务器 `queryLSPClients` 合并去重/父子/源码排序、缓存与 300ms 编辑防抖刷新/3s 超时、侧栏渲染与折叠/键盘/鼠标跳转、Go to Symbol palette（缓存不足异步请求）、标题动作与行/空白右键菜单；`view.outline` 打开侧栏；双假服务器符号树与扁平模式测试） | P6 | 假服务器符号树测试 |
| T7-21 | Markdown 预览：同标签切换、未保存内容实时渲染、滚动/选择/复制/折叠 details、rememberViewState 跨重启默认、wrapWidth、源视图光标/滚动/选区/撤销保留、搜索跳转强制源视图且不改记忆、图片按终端图形协议支持 | 完成（P6 第七批：`internal/markdown` 解析器含行内/块/表格/任务列表/嵌套 details；同标签源/预览切换 Ctrl+Shift+V 与命令/右键/View 菜单；缓存布局+居中 wrapWidth+未保存实时渲染；滚轮与键鼠滚动/选区/复制；预览只读拦截 cut/paste；details 折叠标记/Enter/Space；链接打开与锚点；rememberViewState 写入 state.json 跨重启默认且搜索/大纲跳转强制源视图不改记忆；源光标/滚动/选区保留；图片 kitty/iTerm2 协议检测与序列 + 文本回退） | P6 | 预览/源切换状态测试 |
| T7-22 | 状态栏/命令：changeLanguageMode、changeIndentation、changeLineEnding（LF/CRLF）、编码保真、文件类型显示 | 完成（P6 第七批：已有 changeLanguageMode/changeIndentation；新增状态栏 EOL 项（LF/CRLF）左键 palette 与右键 LF/CRLF 单选+编码保真信息、Change Line Ending… 命令与 View/语言/缩进菜单入口、仅改序列化 EOL 并保留 BOM/内容与脏标记/保存字节一致；语言项显示文件类型） | P2/P6 | 命令与状态栏 picker 测试 |

### 12.8 T8 调试器 DAP（→ P7）

| 编号 | ttt 功能 | 现状 | 阶段 | 验收要点 |
| --- | --- | --- | --- | --- |
| T8-01 | Debug 侧栏与入口：Show Debug、Debug File recipes（Delve/debugpy/PHP）、Run & Debug（F5）、Configure、目标列表、侧栏菜单 | 部分（P7 第一批：Run & Debug 侧栏会话状态/控制行/目标列表/无配置提示、F5 start·continue、Shift+F5、F10/F11/Shift+F11/Pause、Configure、目标列表与侧栏行/空白右键菜单、标题动作、Run 菜单与编辑器 Debug 子菜单、Hover 右键菜单；Debug File recipes 待后续） | P7 | 假 DAP 服务器驱动 UI 测试 |
| T8-02 | 适配器目录：Language Tools 启用写 `debug.adapters`、手动 JSON 配置、内置目录（Delve/debugpy/CodeLLDB/GDB/lldb-dap/NetCoreDbg/PHP Debug/Bash Debug/js-debug 等）、command/languages/markers/configurations/fileLaunch/overrides、detected 分组与预选 | 部分（P7 第一批：9 个调试适配器元数据/launch 模板/Validate/ToDebugConfig、`config.debug.adapters` 深拷贝与 normalize、Language Tools Debug 页启用/禁用写回与 Configure 入口、未配置适配器自动补写；detected 分组与预选、Configure 图形编辑待后续） | P7 | 目录条目校验；未安装 `Not found` |
| T8-03 | launch.json：`.oen/launch.json` 优先回退 `.vscode/launch.json`、version/configurations、Configure 表单（Launch/Attach、program/args/cwd/env/console/stopOnEntry、额外键保留）、attach 字段、`${workspaceFolder}` 等变量替换、`${command:pickProcess}`、启动前保存源文件 | 部分（P7 第一批：`.oen` 优先回退 `.vscode`、JSONC 解析/校验、version/configurations、变量展开、`${command:pickProcess}` palette 进程选择器、`BuildLaunchConfiguration` 保留未知键/字段校验、原子写与已存在不覆盖、Configure 生成 `.oen/launch.json` 并打开；图形 Configure 表单与启动前保存源文件待后续） | P7 | 表单生成 JSON 快照 |
| T8-04 | DAP 客户端：stdio/TCP/pipe 传输、握手/能力协商、launch/attach、disconnect/terminate、事件（stopped/output/terminated/breakpoint/thread/module）、hooks、provider/restart 策略 | 部分（P7 第一批：`internal/dap` Content-Length 帧/并发请求/ctx 取消/反向请求、stdio/server/listen/tcp/pipe 传输、Initialize 能力协商、Launch/Attach/ConfigurationDone、Threads/StackTrace/Scopes/Variables/Evaluate、SetBreakpoints/SetExceptionBreakpoints、Continue/Next/StepIn/StepOut/Pause、Disconnect/Terminate；App 握手与 initialized/stopped/continued/output/terminated/exited 事件、`debug:<target>` 输出；breakpoint/thread/module 事件细化、hooks、provider/restart 策略待后续） | P7 | 假 DAP 服务器协议测试 |
| T8-05 | 断点：gutter 左半点击、Toggle Breakpoint、按工作区记忆、按适配器语言过滤、验证/adjusted/pending 标记、随未保存行编辑移动、删除行/外部重载确认、重叠逐次确认、保存映射、Breakpoints 区 | 无 | P7 | 编辑映射/确认流程测试 |
| T8-06 | 会话控制：F5 start/continue、F10 stepOver、F11 stepIn、Shift+F11 stepOut、Shift+F5 stop、Pause、Detach、Restart（native/relaunch/reattach）、保存触发重生、多线程继续 | 无 | P7 | 快捷键与工具栏双路径 |
| T8-07 | 检视：Call Stack 线程/帧切换、Variables 作用域/展开/子项、分页 Load more、复制名称/值、右键菜单、拖拽分隔与折叠 | 无 | P7 | 分页与帧切换夹具 |
| T8-08 | Watch 与 Evaluate：Watch 添加/编辑/删除/子项/按工作区持久化、右键 Add to Watch、Evaluate Expression 输入与 Enter 求值、复制 | 无 | P7 | 断点暂停后表达式求值 |
| T8-09 | 变量 hover 与异常：evaluateForHovers 能力/override、hover 显示运行时值、stop reason/异常信息 | 无 | P7 | 与 LSP hover 优先级测试 |
| T8-10 | Disassembly/Registers/Flags：Source / Source+Disassembly / Disassembly 切换、指令视图、Registers/Flags 标签页 | 无 | P7 | 假服务器提供数据时显示 |
| T8-11 | 浮动工具栏与布局：角落停靠/隐藏、菜单、拖动分隔、区域折叠、View 切换 | 无 | P7 | 位置持久化 |
| T8-12 | 输出与终端集成：`debug:<target>` Output 通道、integratedTerminal console、外部终端、stdin/stdout 路由 | 无 | P7 | 输出通道与终端联动 |
| T8-13 | 调试持久化：断点位置、Watch、launch 文件、工具栏停靠、每工作区状态 | 无 | P7 | 重启恢复测试 |

### 12.9 T9 主题、外观、欢迎页、帮助与更新（→ P8）

| 编号 | ttt 功能 | 现状 | 阶段 | 验收要点 |
| --- | --- | --- | --- | --- |
| T9-01 | 内置主题 22 套（Aurora/Bubblegum/Default Dark/Default Light/Dracula/High Contrast Dark/High Contrast Light/Hotline/Monokai/Neon Dark/Nord/One Dark/Patagonia/Rainy Day/Rainy Day Dark/Solarized Dark/Solarized Light/Turbo Vision/Ukiyo-e/Vermeer/Virtru Dark/Zenith）+ 默认 `lazyvim` 主题 | 部分（lazyvim 雏形） | P8 | 23 套全部通过对比度/可读性快照 |
| T9-02 | 主题文件与完整 token 架构：自定义 themes 目录、default/success/danger/warning/conflict 语义色、语法 token、diff 全子项（含 merge current/incoming 强调）、terminal ANSI 16、边框/按钮、editor.highlight/highlightStrong/note、继承例外、bold/italic、空值原生色 | 部分（简化 palette override） | P8 | token 继承表逐条测试 |
| T9-03 | 主题插件：`plugins/<plugin>/<theme>` 命名、禁用保留、卸载移除 | 部分（仅注册表登记） | P8 | 与插件生命周期联动测试 |
| T9-04 | 主题选择器实时预览：Options > Theme / Switch Theme、方向键即时预览、Enter 确认、Esc 还原 | 无 | P8 | 光标移动实时换肤快照 |
| T9-05 | 78 套扩展艺术主题包（01-vermeer … 78-acid）可选安装入口 | 无 | P8 | 主题包安装/列表/卸载 |
| T9-06 | 图标/字体图标：`appearance.icons` nerd-font/plain、icon overrides 用户覆盖（文件/目录/扩展名）、图标主题插件 | 部分（静态 icon 表） | P8 | plain 模式无方块字符 |
| T9-07 | 外观选项：边框样式（rounded/sharp/double/ASCII 等）、标签栏样式、行号栏样式、选区样式（editor/terminal/plugin）、首缩进参考线、尾随换行、透明背景、动画开关、指针形状（OSC22）、滚动条字形 legacy/block、括号配色、Markdown wrap、diff 外观开关 | 部分 | P8 | 每个选项状态回写+生效测试 |
| T9-08 | 菜单条：File/Edit/Selection/View/Options/Help 菜单与 Alt 加速键、隐藏时仍可弹出、Alt+Shift+M 切换 | 无 | P8 | 菜单快照与按键测试 |
| T9-09 | Options 全套子菜单：Appearance/Editor/Explorer/Diff Views/Git Files/Markdown/Terminal/Code Assist 的 toggles 与 picker，即时生效并写回 settings | 无 | P8 | 与设置 UI 双向一致 |
| T9-10 | 状态栏完整：分支、诊断计数、LSP 指示、inline blame、Ln/Col、缩进 picker、语言 picker、换行 picker、Reload 提示、插件状态项、通知/更新 | 部分（原型最小字段） | P8 | 各区域字段接入快照 |
| T9-11 | 欢迎页：LazyVim 视觉（渐变大字 Logo/菜单）+ ttt 结构（快捷入口、Favorites/Recent、版本/链接）、`--welcome`/`showOnHome`、`welcome.recentFolders` 落 state.json | 部分（Dashboard 原型） | P8 | 收藏/最近交互测试 |
| T9-12 | 关于对话框：版本、平台、链接、更新入口 | 无 | P8 | 帧快照 |
| T9-13 | Help 主题与快捷键帮助面板：welcome 主题、changes/explorer/search 帮助、快捷键提示 | 无 | P8 | 每面板可打开/关闭 |
| T9-14 | 应用内更新：startupCheck、daily/everyLaunch、lastUpdateCheckAt 落 state.json、Check for Updates 对话框、显式下载安装/重启、失败静默、`--exec` 跳过 | 无 | P8 | 假更新服务器测试 |
| T9-15 | 通知/Toast/对话框/抽屉统一视觉与行为：info/warn/error、自动消失、动作按钮、历史、confirm/show_info | 部分（toast/input/审批框原型） | P8 | 统一组件快照 |

### 12.10 T10 插件系统与生态（→ P9）

| 编号 | ttt 功能 | 现状 | 阶段 | 验收要点 |
| --- | --- | --- | --- | --- |
| T10-01 | 清单规范对齐能力：plugin.json 扩展至 themes/grammars/locales/lsp/formatter 声明、install 期落盘登记、apiVersion/engines、activationEvents、permissions（对照 ttt plugin.ttt.json 字段与语义） | 部分（P1 仅 6 类贡献点） | P9 | 字段映射表 + 校验器 |
| T10-02 | 运行时：Lua 5.1 沙箱全量能力 + TypeScript/JSX→Lua SDK + 脚手架 | 部分（Lua 子集已落地） | P9 | TS 示例编译后在沙箱运行 |
| T10-03 | 安装来源与优先级：用户/工作区/系统目录、plugins.systemDir、共享管理员批准、同名优先级、手动放置、从 URL 安装、社区注册表安装 | 部分（用户/工作区/系统/内置发现已有） | P9 | 共享批准/扩权测试 |
| T10-04 | 插件面板：All/Featured/Plugins/Language/LSP/Formatter 分类、搜索、Installed 列表、详情、启用/停用/更新/卸载/重载、⋮ 菜单（Install from URL/Refresh/Help）、状态 ●/○、社区提示、更新按钮 ↑、失败提示 | 无（仅 P1 审批/重载骨干） | P9 | 面板全流程 UI 测试 |
| T10-05 | 社区注册表：community-plugins.json 字段（name/displayName/author/description/repo/path/version/tags/featured/community）、加载/缓存/刷新/错误处理 | 无 | P9 | 索引夹具 + 安装路径 |
| T10-06 | 权限全集：panel.sidebar/bottom/drawer/editor、commands、keybindings、editor.read/write、fs.read/write（作用域）、system.exec、system.env、terminal.control/read/palette、network.http/rpc、events.file/editor、settings/settings_keys、storage、clipboard.read、input、screen.read；审批/扩权重新确认/撤销/共享批准 | 部分（P1 14 项简版） | P9 | 每个权限允许/拒绝双测试 |
| T10-07 | 注册与生命周期：`oen.register` 等价（sidebar/bottom/drawer/editor tabs、commands、keybindings、file handlers、events）、on_install/on_uninstall、热重载/单插件重载、失败隔离 | 部分（commands/views 注册骨架） | P9 | ttt 文档全部注册形态夹具 |
| T10-08 | 面板/标签 API：sidebar 面板、bottom 面板、drawer、editor tab（open/focus/close）、show_panel/focus_panel、open_file/open_diff/open_readonly/open_changes/refresh_changes | 无 | P9 | 每 API 一条夹具测试 |
| T10-09 | 浮层 API：notify、open_toast/close_toast、open_dialog/close_dialog、confirm、show_info | 部分（ui.notify 已有） | P9 | 对话框按钮回调/layout 测试 |
| T10-10 | Widget API 20+ 控件：Label、Title、Key-Value List、Tree、List、Button、Checkbox、Input、VStack、HStack、ScrollView、Box、Divider、Dropdown、Progress、Table、Tabs、Pager、Markdown、Image；事件/焦点/选区样式/主题令牌 | 无 | P9 | 每控件快照/交互测试 |
| T10-11 | 模块函数：log、set_status_item/remove、exec_command/list_commands、clipboard_read/write、plugin_dir、platform/arch/version/executable_path、graphics、set_timeout/set_interval/clear、debounce、markdown()、json、regex、text、debug helpers | 部分（log/clipboard? log 已有） | P9 | 每模块夹具测试 |
| T10-12 | command_line 模块：初始化补全、提交、取消、键盘交互 | 无 | P9 | 交互序列测试 |
| T10-13 | terminal 模块：term.spawn（shell/location editor/panel）、发送文本/按键、读取屏幕、关闭、列表、聚焦 | 无 | P9 | 与终端插件联动测试 |
| T10-14 | 文件处理器：扩展名/文件名匹配、打开为自定义 tab/只读、事件、按语言高亮 | 无 | P9 | 自定义扩展夹具 |
| T10-15 | 插件类型与安装期处理：主题（禁用保留/卸载移除）、语法（复制并写 editor.grammars、卸载清理）、语言包（31 语言目录、source/tttVersion/autoUpdate/commit 缓存、Settings→Languages 下载/切换/重启/逐条回退、Update languages on upgrade）、LSP 插件（写 lsp.servers）、Formatter 插件 | 无（仅注册表占位） | P9 | 语言包/语法/主题插件夹具 |
| T10-16 | 插件状态与设置：plugins.enabled、plugins.selectionStyle、启用/审批/版本状态持久化、更新/回滚、插件数据目录与卸载清理选项 | 部分（P1 启用/授权/数据目录已有） | P9 | 重启持久化与回滚测试 |
| T10-17 | 插件开发体验：单插件热重载、插件测试工具链、`--plugin`/debugRunCurrentFileAsPlugin 等价调试入口、开发者文档 | 部分（Refresh 全量重载） | P9 | 开发夹具流程测试 |
| T10-18 | 可选 `require("ttt")` 兼容层：映射到等价 `oen` API（覆盖 ttt 文档常见调用，不保证 ABI 完全一致） | 无 | P9 | 兼容夹具（主题+面板+命令） |
| T10-19 | 附加（不抵扣对齐项）：AI 扩展点与可选参考插件（providers/chat/completion/inline actions/context/tools/MCP） | 无 | P9 | 假提供者测试；默认不启用 |

### 12.11 T11 平台、CLI、发布与对齐验收（→ P10，部分随 P3/P8）

| 编号 | ttt 功能 | 现状 | 阶段 | 验收要点 |
| --- | --- | --- | --- | --- |
| T11-01 | CLI 参数全集：多文件夹/文件、file:line:col、`--workspace`、`--welcome`、stdin/`-`、PR URL、`--exec`、`--plugin` 等价、`--version`/help、解析错误提示 | 部分（基础 folder/file/--version） | P10 | 每种参数自动化测试 |
| T11-02 | 单实例与 reuseWindow：IPC 向运行实例追加文件夹/文件（含混合参数）、bare/`--workspace` 新开、失败回退新开 | 无 | P10 | 双进程集成测试 |
| T11-03 | 键盘修饰键与 macOS：keyboard.modifierKey（control+super/super）、Super 标签、Cmd 配置指引、Super 复制粘贴终端行为 | 无 | P10 | 键位解析表测试 |
| T11-04 | 平台与构建：Windows/Linux/macOS 压缩包/安装脚本/版本注入、FreeBSD/Termux 评估、静态无 CGO | 部分（Windows 构建已有） | P10 | 三平台构建产物 |
| T11-05 | 应用内更新落地：检查、下载、校验、替换二进制、重启恢复；与 T9-14 联动 | 无 | P10 | 假更新源端到端 |
| T11-06 | 迁移工具：从 `~/.config/ttt` 导入 settings/keybindings/themes/plugins、`.ttt/` 工作区文件与 launch.json → `.oen/`；不破坏原文件；报告冲突 | 无 | P10 | 迁移夹具测试 |
| T11-07 | 状态持久化：state.json 等价（布局/面板/侧栏/最近/更新检查/会话）、损坏恢复、原子写 | 无 | P10 | 读写/损坏恢复测试 |
| T11-08 | 性能基准与回归：启动、按键延迟 p95、万行文件、大文件阈值、终端吞吐、搜索取消、插件懒激活、内存、空闲 CPU | 无 | P10 | 基准脚本纳入门禁 |
| T11-09 | 对齐验收门禁：§12 全部编号勾选、自动化测试优先、手工冒烟脚本编号化、未勾选不得发 v1.0 | 无 | P10 | 验收看板/清单 |
| T11-10 | 文档与社区：README、截图/GIF、插件作者指南与 API 参考、快捷键帮助、ttt 对照文档 | 部分 | P10 | 文档站/README 完整 |

### 12.12 当前已完成资产对照（P0–P7 第一批）

- `已有`：`core`/`editor` 文档模型、撤销、选区、智能括号配对、CRLF/BOM 原子保存（T1-01/T1-02 等基础）；
  `internal/search`（rg + Go 回退）与工作区实时 grep 浮层（T4-01 原型）；`editor` 查找替换原语；
  `internal/plugin` P1 内核（清单/校验/权限/注册表/状态/发现/Lua 沙箱/管理器/输出/审批/安全模式，对应 T10 子集）；
  原型级语法、LSP 基础、Git 状态、Finder、主题引擎。
- P2（已完成，T1/T2）：工作台壳层（菜单条 + 八套下拉菜单、活动栏与侧栏视图、底部面板、状态栏、辅助侧栏）、
  `keymap` 键位系统与键位编辑 UI、命令注册表与命令面板、设置体系（用户/工作区/schema UI/损坏备份）、`quickinput`、
  多光标、行操作、文本变换、注释切换、括号匹配与配色、折叠、软换行、查找替换条、跳转行、滚动命令、外部变化重载、
  链接交互（编辑器）、自动缩进/包围/`.editorconfig`、大文件保护、标签（pin/close others/reopen/move/拖拽）、
  分屏（最多 16 组、共享文档多视图、跨组拖拽、分隔拖拽）、会话恢复、Problems/Output 面板、系统剪贴板、`links.native`。
- P3（已完成，T3/T4）：多根工作区与嵌套根独立、`.oen` 工作区文件、CLI 打开语义、Explorer（CRUD/Trash/永久删除/
  compact/hidden/git-ignored/`/`筛选/Reveal/autoReveal/收藏/标题按钮）、快速打开（最近文件/`?` 帮助）、
  命令面板 MRU、侧栏标题样式（label/label-icon/icon）、Search 侧栏（分组/选项/整词/内联 Include-Exclude/内联替换/
  异步替换取消/跨根/折叠清除帮助命令/可配 debounce）、Git Clone、Outline 占位、单文件窗口、stdin/untitled。
- P4 第一批（部分，T5）：`internal/terminal`（xterm-go + go-pty、Palette/键编码/Session/LoopbackBackend）、
  `terminal.*` 设置与工作区 overlay、主题派生的 ANSI 16 色、终端面板（Ctrl+T 半屏 / Alt+T 全屏 / 竖排标签 /
  新建重命名关闭 / 滚动条拖拽 / 滚轮与 Shift+PgUp/PgDn / 鼠标选区复制粘贴 / 退出重启 / padding_x）。余项见 §8 P4。
- P5 第一至三批（T6-01..T6-13）：`internal/git` 扩展 SCM（暂存/丢弃/提交/分页日志/分支/远端/Blame/index·HEAD 基线/
  MetadataStamp）与 diff 模型（LCS 行、上下文折叠、split 配对、hunk、相似度）；`config` 新增 `editor`/`explorer`/
  `git`/`scm` 结构化块与 overlay、schema 键；主题新增 diff/merge/blame 语义令牌；重写 Source Control 面板
  （多根分组、提交框与历史翻阅、Staged/Changes、list/tree、暂存/丢弃/目录级/确认、远端操作、历史分页）；
  编辑器 gutter 改 index 基线、滚动条 1/8 标记可点击、Explorer 状态着色与 dim-staged、状态栏异步 Blame、
  MetadataStamp+轮询刷新；Diff 标签族（(diff)/(staged) 可编辑、Current Changes、提交详情）含 Unified/Split、
  Changes/Full 缺口展开、语法高亮叠加、高对比、gutter 高亮/符号/行号色、折行、滚动条 marks、双侧查找、导航与
  Diff Views/Git Files 选项菜单；合并冲突编辑器（Text/Two Column/Three Column、Results 可编辑、reviewed 计数、
  冲突导航/复选框/批量接受、Swap Order、Keep Neither、Mark Resolved、Reset、Finish+stage、`ttt:edited-result`
  草稿保存与重开恢复、工具栏位置、F6/Space/Undo）。
- P5 第四批（T6-14..T6-17）：`internal/scm` 提供者抽象（Provider 组合 Baseline/Change/History/Revision/Committer/
  Discarder 接口 + Undoer，Detect/MatchProvider/FindRepoRoot/Available，git 与 jj 适配器，`scm.providers` 过滤、
  colocated 优先 jj、非 colocated `.jj` 忽略）；App 全链路 provider 化（Changes/提交/丢弃/分支/远端/Blame/
  gutter/diff/合并完成/忽略规则，jj 单区面板、`jj ·` 前缀、change ID/bookmarks 历史、`jj commit`/`jj restore`/
  `jj undo`、git-only 操作禁用与专用菜单/帮助）；`internal/github`（Client、ResolveToken 环境变量/`gh`、PR URL 解析、
  GetPR/ListPRFiles/FileContent、APIError 限流与认证提示、ParseRemote/Permalink/BuildPermalink）；GitHub PR 评审
  （`OpenPRURL` 异步加载、Changes 面板 PR 头/meta/文件行与 ✕、聚合 PR diff 标签双侧原文与二进制判定、命令/菜单/
  右键/CLI PR URL）；Copy/Open GitHub Permalink（选区行区间、错误 toast）。P5（T6-01..T6-17）全部完成。
- P6 第一批（T7-01..T7-06）：`internal/syntax` 语法注册表（textmate-go 126 个内置语法 + 内嵌 Just 语法、外部
  `.tmLanguage.json` 加载/覆盖/别名继承/通配与后缀索引/跨语法 include/告警，`DefaultRegistry` 单例与 `Highlighter`
  `ID()`/`Name()`/首次 `Sync` 修复）；`config` `editor.grammars`（`GrammarConfig` 归一化、`GrammarsForWorkspace`、
  工作区 overlay 整体替换）；App 语言模式（`language.go`：`editor.changeLanguageMode`、*Change Language Mode*
  palette、Auto Detect/Plain Text/全部语法、`Tab.LangManual` 每标签与会话持久、Save As/rename/settings 重载保留、
  语法关闭拒绝、告警进 Output `syntax` 通道）与状态栏（可点击语言项 + `LSP `/`LSP… `/`LSP ! ` 指示点击打开 Output
  `lsp` 通道）；`internal/lsp` 协议层（`StartWithOptions`、完整客户端能力、`Capabilities()`/`ServerInfo()`、
  `protocol.go` 类型、`methods.go` 全方法：completion/trigger/resolve、signatureHelp、hover、
  definition/implementation/typeDefinition（Location/LocationLink）、references、rename 归一化 WorkspaceEdit、
  formatting/rangeFormatting、codeAction、inlayHints/resolve、publish/pull document/workspace diagnostics，
  服务器 refresh/applyEdit/configuration/workspaceFolders 请求钩子与 showMessage/logMessage 通知）。T7-01..T7-06
  完成（T7-02 插件安装复制/卸载清理待插件系统批次）；T7-07..T7-22 待 P6 后续批次。
- P6 第二批（T7-08/T7-09/T7-11 部分）：`config.AutocompleteSettings`（autoSuggest/signatureHelp/pathCompletion/debounce，
  工作区 overlay 与保存差分）；补全 UX（150ms 可配 debounce、autoSuggest 开关、实时过滤/退格恢复、resolve 500ms 回退、
  snippet 展开与单步撤销/首 tabstop 光标、`./`/`../`/绝对路径/盘符/`~/` 路径补全可关、`snippetSupport: true`）；
  Signature Help（`(`/`,` 触发、即时文档同步、服务器 triggerCharacters、多客户端顺序回退框架、2s 超时与过期丢弃、
  浮层与 Alt+↑↓ overload 切换、Esc/`)` 关闭、开关）；导航（definition/implementation/typeDefinition 单结果直跳、
  多结果 `LocationPicker` 键盘+鼠标下拉、优先路径与预览、去重、`navSeq` 过期丢弃）；附带输入卡顿修复（git baseline
  缓存、gutter diff 120ms 防抖、MetadataStamp 免 spawn git）。T7-07 多服务器聚合、T7-10 诊断 UX、T7-12..T7-22
  待后续批次；T7-09/T7-11 的多服务器部分待 T7-07 后收尾。
- P6 第三批（T7-07 完成，T7-09/T7-11 收尾）：`config` `lspServers`/`lspProviderGracePeriod`（规范化、order/primary 排序、
  legacy `lsp[lang]` 兼容与同 id 覆盖、工作区 overlay/差分）；`LSPManager` 多实例（`instances`/`startingKeys`/
  `failedKeys`/client→key）、每标签每服务器文档版本、`retireServer` 清理重启、状态栏任一 ready 即 ready；per-server
  诊断分库与 provider 序合并去重；`queryLSPClients` 并行聚合 + grace 丢弃晚到 primary、`querySignatureHelpOrdered`
  按序回退；合并补全（order、label+kind 去重、每项 origin 客户端、resolve 回源、live filter 选中 origin 修正）、
  合并 hover（`hoverSeq`）、合并导航、合并 references（容忍部分失败）；`serverOwnsEdits`/`clientOwnsEdits` 与
  `workspace/applyEdit` 非主服务器拒绝；双假服务器（测试二进制 `TestHelperAppLSPProcess`）聚合与 grace 回退测试。
  T7-10 诊断 UX、T7-12..T7-22 待后续批次。
- P6 第四批（T7-10/T7-12/T7-17 完成，T7-18 部分）：`diagnostics.go` 行内诊断范围样式、Problems 分组计数头与
  `(workspace)` 未打开文件条目、`workspace/diagnostic` 拉取与 refresh/resultId、关闭文件清理、状态栏诊断计数可点击；
  Hover 诊断优先 + 多服务器文档按序合并 + Markdown 清理、`lspHover`/`lspHoverDelay` 设置与鼠标延迟 hover；
  References 10s 共享超时、去重、部分失败保留成功；`p6_diag_hover_refs_test.go` 假服务器测试覆盖。余项：T7-13..T7-16、
  T7-18 其余运维项、T7-19..T7-22 待后续批次。
- P6 第五批（T7-13..T7-16 完成，T7-18 部分）：`config/tools.go`（`FormatterConfig`/`FormatterFor`、`lspEnabled`、
  `lspSaveOnRename`、`lspCodeActionsOnSave`、`formatOnSave`、`formatters`、`inlayHints`、`inlayHintsByLanguage`、
  server `inlayHints` 优先级与工作区 overlay/差分）；`lsp` `RuneCol`/`CodeActionResolve`/`CodeActionResolve` 方法/
  `ExecuteCommand`/`workspaceEditToWire`；`workspace_edit.go`（WorkspaceEdit 跨开放/未打开文件应用、documentChanges
  create/rename/delete、`saveTabQuiet`、服务器 `workspace/applyEdit` 统一路径）；`rename.go`（F2 Rename Symbol）；
  `codeactions.go`（Ctrl+. 多服务器 palette、自身诊断过滤、organizeImports/fixAll、codeAction/resolve、
  executeCommand、codeActionsOnSave、primary 编辑所有权）；`formatting.go`（LSP 整文/选区格式化、外部 formatter
  参数展开/stdin-stdout/超时/空输出拒绝/回退 LSP、formatOnSave）；`inlay.go` + `draw_editor.go`/`wrap.go`/`render.go`
  （默认关闭、按语言/服务器开关、resolve tooltip、refresh、行内渲染/命中/坐标映射避让/光标隐藏/hover tooltip）；
  `registry.go` 7 个命令；编辑器右键菜单新增 LSP/Format/Transform 分组与右键定位光标；`config/tools_test.go`、
  `p6_edit_format_inlay_test.go`、`p6_context_menu_test.go` 及 `TestHelperAppLSPProcess` 协议分支测试。余项：T7-18
  其余运维项、T7-19..T7-22 待后续批次。
- P6 第六批（T7-18 完成，T7-19/T7-20 完成）：`internal/lsp` `OnExit` 退出监视、`Settings` 经
  `workspace/didChangeConfiguration` 投递、配置 section 读取、`documentSymbol` 能力与
  `DocumentSymbols`（层级/扁平兼容）；`lsp_ops.go` 缺失服务器一次性通知与安装提示、崩溃/断连自动重启（最多 3 次）、
  手动重启 palette、Show Server Log、状态栏 LSP/语言/缩进右键菜单；`internal/langtools` 30 个 LSP 服务器 + 8
  formatter + 9 debug adapter 目录与 `Validate`；`language_tools.go` Language Tools 侧栏三页签、PATH 检测缓存、
  启用/禁用写回 `lspServers`（清匹配 legacy）并重启服务器、行/空白右键菜单与复制/打开安装入口；
  `outline.go` Outline 侧栏多服务器符号合并去重/排序、缓存与防抖刷新、折叠/键盘/鼠标跳转、Go to Symbol palette、
  行/空白右键菜单；`config.LSPServerConfig.Settings` 深拷贝；View/Go 菜单与 `sidebar.outline`/`sidebar.languageTools`/
  `langtools.show*`/`outline.gotoSymbol`/`lsp.restartServer`/`lsp.showServerLog` 命令；`internal/langtools/catalog_test.go`
  与 `p6_outline_langtools_test.go`、`TestHelperAppLSPProcess` 新协议分支。余项：T7-21 Markdown 预览、T7-22
  状态栏/命令扩展仍待后续批次。
- P6 第七批（T7-21/T7-22 完成）：`internal/markdown/markdown.go` + `markdown_test.go` 块/行内解析、表格、
  任务列表与嵌套 `<details [open]>/<summary>` 折叠模型（默认闭合，缺 summary 自动补 Details）；`markdown_preview.go`
  同标签源/预览切换（Ctrl+Shift+V、`markdown.togglePreview`、View/菜单/编辑器右键）、缓存换行布局（居中、
  wrapWidth、粗斜/删除线/代码/引用/列表/表格/分割线/图片占位样式）、未保存实时渲染、键盘与鼠标滚动/选区/复制、
  预览只读 cut/paste 拦截、details 折叠点击/键盘、链接打开与锚点、rememberViewState 持久化与搜索/大纲跳转强制源视图、
  源状态保留；`markdown_graphics.go` kitty/iTerm2 协议探测、本地图片尺寸/序列（PNG base64 分块/OSC1337）与文本回退，
  `term.Screen.WriteRaw`；`lineending.go` 状态栏 EOL pill、LF/CRLF palette、右键单选+编码信息、EOL 切换/脏标记/BOM 保真、
  `editor.changeLineEnding` 命令与 View/语言/缩进菜单入口；`config` `MarkdownSettings`
  （`rememberViewState` 默认 true/`wrapWidth` 0..500）与 schema/GetSetting/normalize；`theme` Markdown 样式；
  `state.go` `markdownView`；`keymap/defaults.go` 两预设 Ctrl+Shift+V；`p7_markdown_test.go` 4 例（预览渲染/折叠/
  选择复制/源只读与状态保留、快捷键/跨重启记忆/搜索强制源/wrapWidth、鼠标滚轮/拖拽/Ctrl+点击/右键、EOL 状态栏
  palette/菜单/保存字节、图形协议与回退）。P6 计划内条目全部完成（T7-02 插件安装/卸载清理随插件系统批次）。
- P7 第一批（T8-01..T8-04 部分完成，2027-01-01）：`internal/dap/{protocol,transport,client,target}.go` 与
  `dap_test.go`（Content-Length 帧 DAP Client、stdio/ConnectNetwork 重试/ConnectPipe 命名管道、ReverseHandler、
  Initialize/Launch/Attach/ConfigurationDone/SetBreakpoints/SetExceptionBreakpoints/Continue/Next/StepIn/StepOut/Pause/
  Threads/StackTrace/Scopes/Variables/Evaluate/Terminate/Disconnect；launch.json 查找/JSONC/变量展开/pickProcess/
  Encode·Write·Create/BuildLaunchConfiguration）；`config/debug.go`（`DebugSettings`/`DebugAdapterConfig`/provider 与
  transport 默认值/深拷贝/normalize/`Settings.DebugAdapter`，schema excluded）；`langtools` 9 个调试适配器
  AdapterType/ToDebugConfig/launch 模板；`app/debug.go` Run & Debug 侧栏（会话状态/Continue/Step/Pause/Stop/Start/
  目标/Configure/Adapters、标题动作、键盘/鼠标/右键）、`debug.configure` 生成/打开 `.oen/launch.json`、Language Tools
  Debug 页启用写 `debug.adapters` 与 Configure 入口、默认适配器启动与 DAP 事件/栈帧/`debug:<target>` 输出/pickProcess
  进程选择器；`registry.go` 注册 `debug.*` 命令与 Run 菜单接入；编辑器右键 Debug 子菜单；`p7_debug_test.go` 假 DAP
  服务器全套会话测试。附带修复：指针 hover 离开锚点/弹窗自动消失、移入弹窗保持、20s 超时兜底；Hover 弹窗右键
  Copy Hover Text/Close Hover。P8 议程新增毛玻璃/背景模糊 UI（见 §8 P8）。
- 冷启动性能/启动进度/右键修复追加（2027-01-01）：`cmd/oen/main.go` 接入 `StartupProgress` 与 `FastStartup`
  （单文件直开跳过全屏 splash、工作区显示阶段进度与状态栏后台 HUD；`OEN_STARTUP_TRACE` 可选里程碑）；新增
  `internal/app/startup.go`（启动进度 UI/阶段/HUD/spinner/渐变进度条）、`startup_bg.go`（后台树快照/延迟 SCM/
  插件/面板）、`startup_trace.go`（opt-in trace）、`p8_startup_test.go`；`internal/config/workspace.go`
  `LoadScopedFrom` 去重读取；`internal/app/app.go` `Options.Startup/FastStartup`、快路径语法优先、首帧后延迟任务、
  `needsTimer` 后台 spinner；`explorer.go` `rebuildTreeRows` + fast `revealInTree` 不触发同步 walk；`lsp.go`
  `exec.LookPath` 异步化；`workspace.go` 快路径跳过同步树/SCM 并加 `treeGen` 防陈旧快照；`plugins.go`
  `newPluginManager`；`render.go` 状态栏后台启动进度胶囊；右键修复 `mouse.go`/`changes.go`/`terminal_mouse.go`
  （Button2 右/次键、Button3 中键）与相关测试更新。`TestColdStartupSingleFileFirstFrameBudget` 门禁 500ms，
  真实 trace main→首帧 111–187ms（中位数约 138ms，5 次采样；详见 §8 P7 追加记录）。
- 迁移提示：P2 起把 `internal/app` 中硬编码的 LazyVim/Neovim 式交互（leader/which-key/grep 浮层等）替换为
  §6.3 默认键位 + `ttt` 键位预设；已提交的查找替换原语与搜索服务分别在 T1-13/T4 中复用；P1 夹具插件持续作为回归基线。

