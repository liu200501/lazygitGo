<p align="center">
  <img src="docs/icon.png" width="96" alt="lazygitGo 图标">
</p>

<h1 align="center">lazygitGo</h1>

<p align="center">
  <strong>极速、功能丰富的原生 Git 与 Jujutsu 客户端：占用内存低，为超大仓库而生，有可视化的提交历史和内置代码编辑器。</strong>
</p>

<p align="center">
  <a href="https://github.com/FleetingEcho/lazygitGo/releases"><img alt="Release" src="https://img.shields.io/github/v/release/FleetingEcho/lazygitGo?display_name=tag&color=2f81f7"></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-3fb950"></a>
  <img alt="Platforms" src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-8957e5">
  <img alt="Go" src="https://img.shields.io/badge/built%20with-Go-00add8">
</p>

<p align="center">
  <a href="https://github.com/FleetingEcho/lazygitGo/releases"><b>下载</b></a> ·
  <a href="#安装">安装</a> ·
  <a href="#你可以做什么">功能</a> ·
  <a href="#键盘优先">快捷键</a> ·
  <a href="docs/guide.md">指南（英文）</a> ·
  <a href="README.md">English</a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/graph.png">
    <source media="(prefers-color-scheme: light)" srcset="docs/screenshots/graph.png">
    <img src="docs/screenshots/graph.png" alt="lazygitGo graph">
  </picture>
</p>

## 为什么选择 lazygitGo？

lazygitGo 是 Git 和 Jujutsu 的原生桌面客户端，在超大仓库上依然轻快、省内存。
打开 Linux 内核（150 万个提交）只要 29 ms，占用约 38 MB。除了常规的暂存、分支和历史，
它把适合“看”的部分做成了可视化：提交图、按行暂存、在差异旁解决冲突、评审 PR，
代码编辑器和终端也在同一个窗口里。

Git 操作建立在 [Lazygit](https://github.com/jesseduffield/lazygit) 的命令层之上，
所以做的是你已经信任的那些操作。[Jujutsu（jj）](https://github.com/jj-vcs/jj) 仓库也在同一个窗口里打开。

|  |  |
| --- | --- |
| 🎯 **精确提交** | 跨多个差异块，按行暂存、取消暂存、丢弃或储藏，其余修改保持不动。 |
| 🥋 **支持 Jujutsu** | 读写 `.jj` 仓库和与 Git 共存的仓库：工作副本改动、历史改写、书签和操作日志。共存仓库可在 jj 与 Git 之间切换。 |
| 🌳 **直观历史** | 沿着提交图和文件历史追踪变化，批量拣选、压缩、修正、丢弃和重排提交。 |
| 🧩 **更安全的冲突处理** | 在差异旁用 Keep HEAD、Take Incoming 或 Both 逐块解决，对照 Base、Current 和 Incoming，编辑结果，暂存前还能撤销或重置。 |
| 🔀 **在应用内评审 PR** | 列出和筛选拉取请求与合并请求，在应用内查看讨论、差异和检查。 |
| 🏢 **你自己的 Git 服务器** | 支持 GitHub、GitLab、Bitbucket 和 Gitea / Forgejo，包括 GitHub Enterprise、自建 GitLab、Bitbucket Data Center 和 Codeberg。一个表单管理服务器、项目、议题链接和网页地址，**测试连接**可检查结果。 |
| 🛟 **内置恢复能力** | 引用日志、持久的安全日志和单文件冲突恢复。有风险的操作会先说明后果并请求确认。 |
| 💻 **一个工作区** | 代码编辑器、搜索、终端和 SSH 工作区，与仓库标签页并排使用。 |
| 🪶 **占用内存低** | 原生 Go 应用，不是浏览器套壳。打开 Linux 内核仓库后只占约 40 MB，上百万条提交的历史也只在几百 MB 之内。见[性能](#性能)。 |
| 🌏 **你的语言** | 整个界面已翻译成七种语言：English、简体中文、繁體中文、日本語、**한국어（韩语，新增）**、Español 和 Français，可随时在 **设置 → 外观** 中切换。 |

## 性能

本次测试使用 Linux 内核仓库（HEAD 为提交 `741be8d29b7e`，共 1,510,586 个提交、97,398 个已跟踪文件，`.git` 占 6.7 GiB）。预热一次后，在热缓存下运行 5 次，取中位数。

**测的是什么。** 从向 lazygitGo 的仓库层请求数据，到数据解析完毕、可以显示的时间。其中大部分是 Git 自己的耗时，因为 lazygitGo 运行 `git` 命令并解析输出。窗口绘制的时间不在其中。

| 步骤 | 耗时 |
| --- | ---: |
| 打开仓库 | 29 ms |
| 加载 History 首屏（300 条提交） | 43 ms |
| 滚动加载下一页（300 条提交） | 46 ms |
| 跳过 5,000 条提交后加载 300 条 | 95 ms |
| 按提交信息搜索 | 38 ms |
| 读取最新提交、文件列表及首个文件的 diff | 95 ms |
| 打开 Graph（按拓扑顺序加载 300 条提交） | 693 ms |
| 加载 `Makefile` 的前 300 条历史记录 | 114 ms |
| 追踪重命名并加载 `Makefile` 的前 300 条历史记录 | 1.125 s |

Git 按拓扑顺序排列提交或追踪文件重命名时，可能需要遍历整个提交历史。为减少等待，文件历史面板会先显示当前路径的记录，等后台追踪完重命名后再更新列表。

**内存。** 同一个仓库，在测试窗口里通过应用自己的页面操作，并使用应用自身的垃圾回收设置（`GOGC=50`）。*RAM* 即状态栏显示的数值：lazygitGo 进程自身占用的内存（Go 堆、栈和运行时）；它启动的 `git` 进程是独立的，不计入。*峰值*是该步骤期间出现过的最高值。

| 步骤 | RAM | 峰值 |
| --- | ---: | ---: |
| 进程启动，未打开仓库 | 33 MB | |
| 打开仓库（代码页） | 38 MB | 37 MB |
| 概览（含贡献者和活动） | 66 MB | 88 MB |
| History 首屏 | 49 MB | 88 MB |
| History 滚动到 102,400 条提交 | 112 MB | 112 MB |
| History 滚动到 302,400 条提交 | 216 MB | 216 MB |
| History 滚动到 802,400 条提交 | 334 MB | 452 MB |
| 离开 History 回到代码页之后 | 39–50 MB | |

继续向下读取历史时不会从头再读：每一页只读取已显示提交之后的部分。离开 History 或 Graph 会立即停止读取，只保留最新的 1,000 行并归还其余内存，所以几秒内内存就会回落，而不是停在滚动到的深度。

测试使用 lazygitGo `519244e`、Git 2.56.0 和 Go 1.27.3，运行于搭载 Apple M3 Pro（12 核、18 GB 内存）的 MacBook 上，系统为 macOS 27.2.1。仓库已有分层 commit-graph。[测试方法与早期结果](docs/performance.md#opening-a-very-large-repository)（英文）。

## 安装

先安装 [Git](https://git-scm.com/)，再从[发布页](https://github.com/FleetingEcho/lazygitGo/releases)下载适合你系统的安装包。要使用 Jujutsu 仓库，还需安装 [jj](https://github.com/jj-vcs/jj)。

| 系统 | 安装包 |
| --- | --- |
| macOS | `.dmg`：Apple 芯片选 `-arm64`，Intel 选 `-amd64`，不带后缀的两种都能用（体积约大一倍） |
| Windows（AMD64、ARM64） | 安装程序 |
| Linux（AMD64、ARM64） | `.deb`（`sudo apt install ./lazygitgo_*.deb`）或压缩包 |

**macOS 首次打开。** 应用目前还没有经过 Apple 公证，macOS 可能提示无法验证或已损坏，实际并没有损坏。把它拖进“应用程序”后，到 **系统设置 → 隐私与安全性** 点击 **仍要打开**，或在终端执行一次 `xattr -cr /Applications/lazygitGo.app`。自己编译的应用不会弹出提示，见[从源码构建](#从源码构建)。

然后打开本地仓库，点击 **打开 SSH** 操作远程 Linux 仓库，或在首页点击 **克隆**。在终端里用 `lazygitGo .` 可以在已运行的窗口中打开目录（[详情（英文）](docs/guide.md#open-a-repository-from-the-terminal)）。可选安装 [ripgrep](https://github.com/BurntSushi/ripgrep) 加快内容搜索。

> **兼容性。** 验证结论只适用于日志中记录的 Git 和 SSH 版本。**Git 2.32 目前尚未验证。** 详见[版本与能力验证范围（英文）](docs/verification.md#version-and-capability-evidence)。

## 你可以做什么

### 准确提交你想提交的内容

- 在统一、左右对照或图片差异里，按行、按代码块暂存、取消暂存、丢弃或储藏。
- 直接在差异里改代码并保存，不用切到别的编辑器。
- 提交前发现私钥、令牌、`.env` 或超大文件会先提醒。
- 从旧提交里挑文件、代码块或几行组成**自定义补丁**，或把改动发送到另一个工作树。可应用和导出补丁与邮件补丁。

### 看懂历史

- 提交列表和分支图，可按说明、作者、分支、路径过滤，也能搜索改动过的代码本身。
- 在提交图中，使用**提交图排序**切换**日期顺序**（默认）和**拓扑顺序**。日期顺序优先显示较新的提交，父提交始终位于子提交下方。拓扑顺序将同一分支的提交排在一起。应用会记住你的选择。
- **所选行的历史：** 在编辑器里选中几行，只列出改过它们的提交。
- 跟随重命名的文件历史、在标签页或编辑器里 blame、二分查找、比较引用。
- **作者信息：** 点提交作者或贡献者，查看头像、邮箱和在历史中的占比，还能按任意时间段统计提交数。

### 安全地整理历史

- 改说明、squash、fixup、丢弃、重排、编辑较早的提交、cherry-pick 和 revert，单个或批量。
- `rebase --onto`、真实的 Rebase TODO 编辑器，以及层叠分支的一并推送。
- 提交错分支时，把未推送的提交移到新分支。

### 分支、标签、储藏与工作树

- 合并前就能看到能否快进、哪些文件会冲突。
- 分支、标签、储藏、提交和引用日志支持批量操作；后台自动 fetch，批量清理上游已删除的分支。
- 管理远程、储藏、子模块和关联工作树：打开、锁定、移动、修复、清理。
- 克隆可选完整、blobless、treeless 或浅克隆，也可只检出指定目录。

### 解决冲突与找回

- 左右对照的解决器（Base、Current、Incoming）、引导模式，继续前先做检查。
- 撤销与重做、引用日志、可开启的**安全日志**恢复点，以及每个文件原始冲突的恢复。

### 使用 Jujutsu

- 打开只有 `.jj` 的仓库和共存仓库；共存仓库在标题栏切换 jj 与 Git。
- 编辑描述、提交工作副本改动；按代码块或按行移动、拆分、丢弃。
- rebase、squash、拆分、恢复、abandon、duplicate、absorb、parallelize。
- 先 dry-run 再推送书签，在操作日志里撤销重做，管理工作区和 sparse 路径。
- 通过 SSH 时只有共存仓库能用 jj 打开。限制见[指南](docs/guide.md#jj-repositories)（英文）。

### 在自己的 Git 服务器上看拉取请求

- 列出、筛选并查看拉取请求与合并请求的讨论、差异和检查。应用内评审为只读。
- 支持 GitHub、GitLab、Bitbucket、Gitea 和 Forgejo，含自建服务器。令牌保存在系统钥匙串。

### 不离开应用也能写代码

- 编辑器支持语言服务器、格式化、Markdown 预览与编辑、快速打开。
- 内容搜索使用 Zoekt 索引、ripgrep 或内置扫描器。
- 终端可停靠在任意一边；SSH 工作区里 Git、文件、搜索和终端都在远程 Linux 主机上运行。

### 一眼看清状态

- 仓库概览页显示贡献者、提交热力图、代码增减和分支健康；另有多仓库概览。
- 命令面板（`Ctrl/Cmd+Shift+P`）查命令、分支、提交、文件和仓库，还有活动中心和每条 Git 命令的日志。

### 自动化与自定义

- 在独立工作树里运行的 Agent 任务及本地 CLI/RPC，带占位符和快捷键的自定义命令。
- 可改键的快捷键、内置与自定义配色，以及七种界面语言：English、简体中文、繁體中文、日本語、한국어、Español 和 Français。
- 应用内置可搜索的使用文档：点状态栏的指南针。

各个工作流的说明见[指南](docs/guide.md)（英文）。

## 截图

<table>
  <tr>
    <td width="50%"><a href="docs/screenshots/overview.png"><img src="docs/screenshots/overview.png" alt="概览：贡献者、提交活动、语言、分支健康和工作区"></a><br><sub>概览</sub></td>
    <td width="50%"><a href="docs/screenshots/contributor.png"><img src="docs/screenshots/contributor.png" alt="提交上的作者信息：大头像、邮箱地址以及在历史中的占比"></a><br><sub>作者信息</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/changes.png"><img src="docs/screenshots/changes.png" alt="变更：已暂存和未暂存的文件、提交框与左右对照的差异"></a><br><sub>变更</sub></td>
    <td width="50%"><a href="docs/screenshots/history.png"><img src="docs/screenshots/history.png" alt="历史：提交列表、变更文件与左右对照的差异"></a><br><sub>历史</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/graph.png"><img src="docs/screenshots/graph.png" alt="提交图、变更文件与差异"></a><br><sub>提交图</sub></td>
    <td width="50%"><a href="docs/screenshots/branches.png"><img src="docs/screenshots/branches.png" alt="分支：本地与远程列表、所选分支的提交和差异"></a><br><sub>分支</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/compare_refs.png"><img src="docs/screenshots/compare_refs.png" alt="比较引用：只在某个引用里的提交、变更文件与差异"></a><br><sub>比较引用</sub></td>
    <td width="50%"><a href="docs/screenshots/worktree.png"><img src="docs/screenshots/worktree.png" alt="关联工作树及所选工作树的未提交更改与差异"></a><br><sub>工作树</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/editor.png"><img src="docs/screenshots/editor.png" alt="带文件树、多标签页和语法高亮的代码编辑器"></a><br><sub>编辑器</sub></td>
    <td width="50%"><a href="docs/screenshots/blame_in_editor.png"><img src="docs/screenshots/blame_in_editor.png" alt="内置编辑器里的 blame，被追溯的行上方显示提交卡片"></a><br><sub>编辑器内的 blame</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/command_palette.png"><img src="docs/screenshots/command_palette.png" alt="命令面板"></a><br><sub>命令面板</sub></td>
    <td width="50%"><a href="docs/screenshots/keyboard_shortcuts.png"><img src="docs/screenshots/keyboard_shortcuts.png" alt="可搜索的快捷键列表"></a><br><sub>快捷键</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/commit_context_menu.png"><img src="docs/screenshots/commit_context_menu.png" alt="提交右键菜单：自定义补丁、复制、改写历史、重置、二分查找、挑选与比较"></a><br><sub>提交菜单</sub></td>
    <td width="50%"><a href="docs/screenshots/file_context_menu.png"><img src="docs/screenshots/file_context_menu.png" alt="提交文件右键菜单：在编辑器中打开、在标签页或编辑器中 blame、查找文件历史"></a><br><sub>文件菜单</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/github_light_theme.png"><img src="docs/screenshots/github_light_theme.png" alt="GitHub 浅色主题"></a><br><sub>浅色主题</sub></td>
    <td width="50%"><a href="docs/screenshots/high_contrast_dark_theme.png"><img src="docs/screenshots/high_contrast_dark_theme.png" alt="高对比度深色主题"></a><br><sub>高对比度深色主题</sub></td>
  </tr>
</table>

<p align="center"><sub>截图中展示的是 Linux 内核仓库，工作树视图使用它的一个临时工作树。</sub></p>

## 键盘优先

按 `?` 查看当前面板的帮助，按 `F1` 打开可搜索的完整快捷键列表。大写字母表示 **Shift + 字母**。
Git 快捷键作用于当前聚焦的面板，文本输入框保留正常输入。

| 按键 | 操作 |
| --- | --- |
| `Ctrl/Cmd+Shift+P` | 命令面板（`@` `#` `/` `~` `!` 模式） |
| `Space` | 暂存或取消暂存，也适用于选中的差异行 |
| `c` / `Ctrl+Enter` | 在提交表单中编写 / 提交更改 |
| `p` / `P` | 拉取 / 推送 |
| `z` / `Z` | 撤销 / 重做支持的操作 |
| `Ctrl+P` / `Ctrl+Shift+F` | 在编辑器中快速打开 / 搜索内容 |

[全部快捷键（英文）→](docs/guide.md#keyboard)

## 安全设计

- 有重要影响的操作会先说明后果并请求确认；强制推送使用租约保护。
- 历史编辑与恢复都使用 **CAS（比较并交换）** 校验：现场已变化时会拒绝执行，而不是覆盖较新的工作。
- 检查命令和 `AssistCommand` 都是**用户信任的本地命令，不是沙箱**；未经你配置，不会运行任何命令。

详见[操作恢复、历史与辅助审查（英文）](docs/guide.md#operation-recovery-history-and-assisted-review)。

## 文档

| | |
| --- | --- |
| [指南](docs/guide.md) | 常用工作流、命令面板、概览、恢复、快捷键、开发（英文） |
| [Agent 工作区](docs/agent-workspaces.md) · [自动化](docs/agent-automation.md) | 独立的任务工作树与本地 CLI/RPC（英文） |
| [验证说明](docs/verification.md) | CI 矩阵、已验证的 Git 版本及其范围（英文） |
| [性能](docs/performance.md) | 大型仓库的刷新行为与实测数据（英文） |
| [发布说明](docs/releases/) | 各版本的变化（英文） |

## 从源码构建

需要 Go **1.27.3** 和 Git。Linux 安装包依赖 GTK 3 与 AppIndicator。

```sh
git clone https://github.com/FleetingEcho/lazygitGo.git
cd lazygitGo
make                  # macOS 和 Linux：开发模式运行
make build            # macOS 和 Linux：构建到 build/
go tool mygo build -platform windows/amd64   # 构建 Windows 安装包
```

没有 `make` 时用 `go tool mygo dev` 和 `go tool mygo build`。`make help` 列出其他命令，例如 `make test`（测试有未提交改动的包）和 `make clean`。

提交拉取请求之前：

```sh
make check && make full-test
```

新增的界面文字需用 `tr(...)` 包裹，并在 `internal/app/i18n*.go` 的每个语言目录中补充翻译。
详见[开发](docs/guide.md#development)与[发布签名更新](docs/guide.md#publishing-signed-updates)（英文）。

**架构概览：** 应用使用 Go 开发，由 [MyGo](https://github.com/egoist/mygo) 渲染原生界面，
Lazygit 提供 Git 命令层。界面负责发起任务并展示仓库快照；MyGo 的无窗口测试工具可以模拟点击、输入、焦点移动，并检查布局。

---

<p align="center">
  <a href="LICENSE">MIT 许可证</a> · 基于 <a href="https://github.com/egoist/mygo">MyGo</a> 和 <a href="https://github.com/jesseduffield/lazygit">Lazygit</a> 构建 ·
  <a href="https://github.com/FleetingEcho/lazygitGo/issues">问题反馈</a>
</p>
