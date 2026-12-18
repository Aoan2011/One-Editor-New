# one-editor-new 开发计划（plan.md）

> 更新日期：2026-12-18 ｜ 当前版本：v0.1.0（`bin/oen.exe`）
> 品牌：one-editor-new ｜ 技术栈：Go 1.26 + tcell v3 + textmate-go

## 1. 定位

一个**从 0 自研**的、LazyVim 观感的轻量终端编辑器：单静态可执行文件、零运行时依赖、
开箱即 Catppuccin Mocha + Nerd Font 图标，非模态编辑（不做 NORMAL/INSERT 模式切换）。

设计原则：

1. **观感对齐 LazyVim**：dashboard、bufferline、全高 Explorer、混合行号、胶囊状态栏、
   圆角浮层、leader/which-key、补全双栏文档。
2. **轻量**：一个二进制、无后台常驻、默认只依赖系统已有的 `git` 和语言服务器（可选）。
3. **自研内核**：文档模型、撤销栈、渲染画布、JSON-RPC/LSP 客户端全部自己实现，
   只复用底层库（tcell 终端、textmate-go 语法、displaywidth 宽度）。
4. **可回归**：核心逻辑与渲染都能在无终端环境下测试（Canvas 快照 + 事件驱动）。
5. **工作区约定**：`ttt/` 是只读参考代码，被 `.gitignore` 忽略，不参与构建。

## 2. 架构

```
cmd/oen            命令行入口：参数解析、工作目录/文件、启动事件循环
internal/term      tcell 屏幕封装（打开/尺寸/事件队列/刷新/光标）
internal/ui        Cell Canvas：宽字符 Put、截断 Fit、圆角 Box、RowText 测试辅助
internal/theme     调色板 JSON 覆盖式主题；语义化 tcell.Style（侧栏/标签/状态栏/浮层/语法/图标色）
internal/core      文档模型：rune 位置、CRLF/BOM 安全原子保存、可合并 undo/redo 历史
internal/editor    可编辑 Buffer：光标/目标列、选区、智能括号引号、撤销重做
internal/syntax    TextMate 语法高亮（按文件名选 grammar，按行缓存 span）
internal/lsp       Content-Length JSON-RPC + LSP 客户端（completion/hover/definition/publishDiagnostics）
internal/git       git CLI 封装：分支、porcelain 状态、HEAD 基线行级 diff（gutter 标记）
internal/finder    工作区遍历（跳过依赖/构建目录）+ 带命中位置的模糊匹配
internal/fileicons nvim-web-devicons 风格字形表
internal/config    JSONC 设置（OEN_CONFIG_DIR 可重定向）
internal/app       App 壳层：标签/侧栏/焦点、键位与 leader、调色板、LSP 接线、
                   异步 git 刷新、鼠标、整帧渲染（render.go / overlays.go / explorer.go ...）
```

数据流：`事件 → App 状态变更 → Render(canvas) → Flush(tcell) → Show`。
所有需要回到 UI 线程的异步结果（LSP、git）都经 `App.Post(fn)` 投递到事件循环串行执行。

## 3. 里程碑

### 已完成（v0.1）

| 里程碑 | 内容 | 提交（示例） |
| --- | --- | --- |
| M0 基线 | 模块、Canvas、屏幕封装、core 文档与撤销、Buffer | `fb585d2` `71c0619` |
| M1 主题 | Catppuccin Mocha 语义样式、调色板覆盖加载 | `6e665bb` |
| M2 语法 | textmate-go 高亮、行缓存、Go 等语言分类断言 | `ed29797` |
| M3 工具 | 模糊查找、图标表、git 分支/状态/行 diff | `2d8b73e` `9ec6354` |
| M4 壳层 | bufferline、Explorer、编辑区（混合行号/gutter/参考线/选区）、状态栏、Dashboard、which-key、调色板、鼠标 | `e3fb66c` |
| M5 LSP | stdio JSON-RPC 客户端 + gopls 集成测试；补全弹窗（双栏文档/类型图标/一次撤销）、悬停、跳定义、诊断计数与符号 | `5bb5cfe` `67f2a86` |
| M6 打磨 | 智能括号/引号配对、点击空白关闭弹窗、git 徽标渲染测试、Windows exe 与 `oen.cmd` | `adb29d1` `d04d14c` `591b791` |

当前能力清单：Dashboard（渐变 ONE logo + 菜单）、单行 bufferline（图标/脏点/关闭/目录胶囊）、
全高 Explorer（chevron/图标/git 徽标/键盘鼠标）、混合行号、光标行、缩进参考线、选区、
水平滚动、TextMate 语法、LSP 补全/悬停/定义/诊断、git gutter、模糊文件/缓冲区/命令/键位面板、
`Ctrl+K` leader + which-key、JSONC 设置、palette 主题、鼠标拖选/滚轮/点击。

### 后续里程碑

| 里程碑 | 目标 | 验收标准 |
| --- | --- | --- |
| M7 搜索 | 工作区 grep（`rg` 存在时调用，缺失时纯 Go 回退）与缓冲区查找替换 | `Ctrl+K /` 或面板项可输入查询；结果可跳转；替换可撤销 |
| M8 诊断 | Problems 浮窗/面板 + 行内诊断消息 | `Ctrl+K p` 列出当前文件诊断（不与现有 `x` 关闭缓冲区冲突）；Enter 跳转；空态提示 |
| M9 终端 | 底部终端面板（PTY） | ``Ctrl+` `` 切换；输入输出正常；退出恢复焦点 |
| M10 编辑体验 | 软换行开关、多光标、行移动/复制、注释切换、缩进/反缩进选区 | 每项有单测；键位进 which-key/键位面板 |
| M11 会话 | 最近文件、打开标签与光标位置恢复（`.oen/session.json`） | 重启后恢复；无权限/损坏文件时静默降级 |
| M12 外观 | 主题选择器、非 Nerd Font 图标降级（`appearance.icons: plain`）、bufferline 溢出箭头与拖拽排序 | 设置 `icons: plain` 全部使用 ASCII 回退字形 |
| M13 LSP 扩展 | TS/Python 实测与 languageId 校正、签名帮助、代码动作、格式化 | 每种语言一条可自动跳过的集成测试 |
| M14 发布 | 版本注入、release 构建脚本（Windows/Linux/macOS）、README 截图/GIF | 一条命令产出三平台压缩包 |

## 4. 测试与验证

- `go test ./...`：core/editor/theme/syntax/finder/git/lsp/app/config/ui 全绿。
- 渲染测试不依赖终端：`newTestApp` + `ui.NewCanvas` 渲染文本/样式断言；`OEN_DUMP=1 go test ./internal/app -run TestDump -v` 可打印整帧文本用于目测。
- LSP 集成测试需要本机有 `gopls`，否则 `t.Skip`；覆盖补全、接受、撤销、诊断、悬停、定义。
- `go vet ./...` 与 `gofmt -l cmd internal` 必须干净；本机无 `make` 时直接用 `go build`。
- 手工冒烟：`bin\oen.exe .` → 打开 Go 文件 → 输入 `fmt.` 触发补全、`Ctrl+K k` 悬停、`Ctrl+K d` 跳定义、`Ctrl+S` 保存、`Ctrl+Q` 退出。

## 5. Git 规范

- 提交身份使用仓库配置 `Aoan2011 <226623169@qq.com>`，不覆盖、不加 AI 署名。
- Conventional Commits（英文祈使句），一个提交只做一件事，代码 + 测试 + 文档同步。
- 每个提交必须 `gofmt` 干净、相关测试通过、可独立编译；提交前 `git status` 检查，显式 `git add <路径>`。
- 不 `--amend` 已有提交、不 `--no-verify`；本仓库为独立本地仓库，无上游 remote。
- 只读参考目录 `ttt/` 永不提交；其中的历史提交与新仓库无关。

## 6. 风险与边界

- **Nerd Font 依赖**：当前默认字形为 Nerd Font；M12 提供 plain 降级前，非 Nerd 终端图标会显示为方块。
- **Windows 终端差异**：推荐 Windows Terminal（24-bit 色）；传统 conhost 颜色可能降级；Git Bash mintty 不保证鼠标/按键。
- **LSP 覆盖**：仅 Go/gopls 实测；其他语言的 server 命令为默认配置，可能需用户覆盖 `lsp` 设置或修正 languageId。
- **大文件性能**：LCS 行 diff 超过 400 万格自动退化为首尾裁剪；超长行 2 万 rune 截断高亮；未做虚拟化以外的特殊优化。
- **单光标 / 无软换行**：v0.1 限制，已在 M10 排期。
- **配置目录**：`~/.config/one-editor-new`（`OEN_CONFIG_DIR` 可重定向），与 ttt 的配置互不干扰。
