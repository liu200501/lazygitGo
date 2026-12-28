<p align="center">
  <img src="docs/icon.png" width="96" alt="lazygitGo 图标">
</p>

<h1 align="center">lazygitGo</h1>

<p align="center">
  <strong>极速、功能丰富的原生 Git 与 Jujutsu 客户端，内置为编程 Agent 打造的终端</strong>
</p>

<p align="center">
  <a href="https://github.com/FleetingEcho/lazygitGo/releases"><img alt="Release" src="docs/release.svg"></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-3fb950"></a>
  <img alt="Platforms" src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-8957e5">
  <img alt="Go" src="https://img.shields.io/badge/built%20with-Go-00add8">
</p>

<p align="center">
  <a href="https://github.com/FleetingEcho/lazygitGo/releases"><b>下载</b></a> ·
  <a href="#安装">安装</a> ·
  <a href="#功能">功能</a> ·
  <a href="README.md">English</a> ·
  <a href="README-TW.md">繁體中文</a>
</p>

<p align="center">
  <img src="docs/demo/terminals.gif" alt="在分屏终端里运行编程 Agent，旁边就是仓库">
</p>

<p align="center">
  <img src="docs/demo/demo.gif" alt="lazygitGo 使用演示">
</p>

## lazygitGo 是什么？

Git 和 [Jujutsu（jj）](https://github.com/jj-vcs/jj) 的原生桌面客户端，在超大仓库上依然轻快、省内存：打开 Linux 内核（150 万个提交）macOS 上只要 25 ms，Windows 上约 120 ms，占用不到 100 MB。

提交图、按行暂存、在差异旁解决冲突、评审 PR，代码编辑器和终端都在同一个窗口里。SSH 主机、Docker 或 Podman 容器以及 WSL 里的仓库也能打开。

它还能变成你喜欢的样子，让每天的工作和开发多一点乐趣：30 多套主题，从飘雪到水墨山水的 14 种动态背景，也可以把自己的图片放在面板后面。颜色、字体、圆角和间距都能调，还能[自己做主题和特效](#按你的习惯)。

## 界面截图

点击图片可以查看原图。图中的飘雪、孔明灯、水墨山水、中世纪领地、樱花和落叶是 14 种[背景特效](#按你的习惯)中的六种。

<table>
  <tr>
    <td colspan="2" valign="top"><a href="docs/screenshots/Terminals.png"><img src="docs/screenshots/Terminals.png" alt="终端：编程 Agent 分屏运行，旁边就是仓库的改动"></a><br><sub><b>终端</b>：编程 Agent 分屏运行，旁边就是仓库的改动</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><a href="docs/screenshots/Changes.png"><img src="docs/screenshots/Changes.png" alt="改动：在差异旁按文件、代码块或行暂存"></a><br><sub><b>改动</b>：在差异旁按文件、代码块或行暂存</sub></td>
    <td width="50%" valign="top"><a href="docs/screenshots/Graph.png"><img src="docs/screenshots/Graph.png" alt="提交图：沿着一条分支线看历史，旁边就是提交的差异"></a><br><sub><b>提交图</b>：沿着一条分支线看历史，旁边就是提交的差异</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><a href="docs/screenshots/Code.png"><img src="docs/screenshots/Code.png" alt="编辑器：文件分屏、行内追溯，侧边是终端"></a><br><sub><b>编辑器</b>：文件分屏、行内追溯，侧边是终端</sub></td>
    <td width="50%" valign="top"><a href="docs/screenshots/PR.png"><img src="docs/screenshots/PR.png" alt="拉取请求：描述、提交、改动和检查"></a><br><sub><b>拉取请求</b>：描述、提交、改动和检查</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><a href="docs/screenshots/Issue.png"><img src="docs/screenshots/Issue.png" alt="议题：在代码旁搜索、阅读和评论"></a><br><sub><b>议题</b>：在代码旁搜索、阅读和评论</sub></td>
    <td width="50%" valign="top"><a href="docs/screenshots/Homepage.png"><img src="docs/screenshots/Homepage.png" alt="主页：打开文件夹、SSH 主机、容器或 WSL"></a><br><sub><b>主页</b>：打开文件夹、SSH 主机、容器或 WSL</sub></td>
  </tr>
  <tr>
    <td colspan="2" valign="top"><a href="docs/screenshots/Light_theme.png"><img src="docs/screenshots/Light_theme.png" alt="浅色主题：每个页面都支持，图中是拉取请求的改动"></a><br><sub><b>浅色主题</b>：每个页面都支持，图中是拉取请求的改动</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><a href="docs/screenshots/Light_ink.png"><img src="docs/screenshots/Light_ink.png" alt="水墨山水·日：浅色主题下的背景特效"></a><br><sub><b>水墨山水·日</b>：浅色主题下的背景特效</sub></td>
    <td width="50%" valign="top"><a href="docs/screenshots/Dark_ink.png"><img src="docs/screenshots/Dark_ink.png" alt="水墨山水·夜：同一特效在深色主题下的样子"></a><br><sub><b>水墨山水·夜</b>：同一特效在深色主题下的样子</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><a href="docs/screenshots/Snow.png"><img src="docs/screenshots/Snow.png" alt="飘雪：评审拉取请求时，雪在窗口里落下、积起来"></a><br><sub><b>飘雪</b>：评审拉取请求时，雪在窗口里落下、积起来</sub></td>
    <td width="50%" valign="top"><a href="docs/screenshots/Medieval.png"><img src="docs/screenshots/Medieval.png" alt="中世纪领地：村庄、城堡，还有住在那里的人"></a><br><sub><b>中世纪领地</b>：村庄、城堡，还有住在那里的人</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><a href="docs/screenshots/cherry_blossom_1.png"><img src="docs/screenshots/cherry_blossom_1.png" alt="樱花·仰望：站在树下抬头，看花瓣飘落"></a><br><sub><b>樱花·仰望</b>：站在树下抬头，看花瓣飘落</sub></td>
    <td width="50%" valign="top"><a href="docs/screenshots/cherry_blossom_2.png"><img src="docs/screenshots/cherry_blossom_2.png" alt="樱花·平视：花瓣从眼前飘过，铺满地面"></a><br><sub><b>樱花·平视</b>：花瓣从眼前飘过，铺满地面</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><a href="docs/screenshots/leaves_1.png"><img src="docs/screenshots/leaves_1.png" alt="落叶·仰望：头顶是枫树枝叶，背后是天空"></a><br><sub><b>落叶·仰望</b>：头顶是枫树枝叶，背后是天空</sub></td>
    <td width="50%" valign="top"><a href="docs/screenshots/leaves_2.png"><img src="docs/screenshots/leaves_2.png" alt="落叶·平视：秋天的树林，地上积着厚厚的落叶"></a><br><sub><b>落叶·平视</b>：秋天的树林，地上积着厚厚的落叶</sub></td>
  </tr>
</table>

## lazygitGo 与 Lazygit

**[Lazygit](https://github.com/jesseduffield/lazygit) 负责许多核心 Git 操作，lazygitGo 在此之上做成了一个完整的桌面客户端。** Lazygit 是一款很受欢迎的 Git 终端界面工具；我们把它久经考验的命令代码作为 Go 库编译进应用，你不需要另外安装。

**在 Lazygit 的操作之上**

| | Lazygit 负责执行 | lazygitGo 增加了 |
| --- | --- | --- |
| **提交** | 暂存、取消暂存、丢弃、修订、fixup、revert，以及按行暂存背后的补丁处理 | 在可视化差异里跨代码块选行、直接改代码，提交前提醒密钥和大文件 |
| **历史** | 交互式变基、改说明、压缩、丢弃、重排、cherry-pick | 改写前预览影响、可视化变基计划、吸收、通过安全日志找回 |
| **分支** | 检出、合并、快进、获取、拉取 | 合并前预测冲突、在提交图里拖拽合并或变基、推送前审阅、分支栈同步、批量操作 |
| **储藏、标签、工作树、子模块** | 基础命令 | 各自的页面、搜索和筛选，新建工作树时带上改动和 `.env` |

**lazygitGo 还提供**

- **评审与议题：** 在应用里处理拉取请求、CI 日志和议题。
- **写代码：** 带语言服务器的编辑器、Markdown 编辑器，以及自研的 Flit 搜索引擎。
- **看懂历史：** 提交图、逐行追溯、行与函数的历史，还能搜索改动过的代码。
- **同时管理多个仓库：** 工作台和概览。
- **在哪里都能工作：** 终端、SSH 主机、Docker 和 Podman 容器、WSL。
- **提前把关：** 钩子在提交或推送之前先做检查。
- **超大仓库：** 加载过程专门为上百万提交的历史优化。
- **Jujutsu：** 支持 jj 仓库，由 `jj` 本身执行。
- **自己的外观：** 主题、动态背景特效，还能把自己的图片放在面板后面。
- **7 种界面语言：** 简体中文、繁體中文、English、日本語、한국어等。

## Git 客户端对比

下表是我们对常见工作流的主观评价。我们尚未对六款客户端进行同条件实测，具体功能可能因版本和套餐而异。

🟢 强项 · 🟡 部分覆盖或有限制 · ⚪ 非主要能力 · — 未确认原生支持 · ? 待评估

| 能力 | lazygitGo | GitKraken | Fork | Tower | GitHub Desktop | Lazygit |
| --- | :---: | :---: | :---: | :---: | :---: | :---: |
| Git 基础操作 | 🟢 | 🟢 | 🟢 | 🟢 | 🟡 | 🟢 |
| 高级历史改写 | 🟢 | 🟢 | 🟢 | 🟢 | 🟡 | 🟢 |
| 按行暂存 | 🟢 | 🟢 | 🟢 | 🟢 | 🟢 | 🟢 |
| 操作恢复 | 🟢 | 🟢 | 🟡 | 🟢 | 🟡 | 🟡 |
| PR 与议题管理 | 🟢 | 🟢 | 🟡 | 🟢 | 🟡 | 🟡 |
| 多仓库管理 | 🟢 | 🟢 | 🟡 | 🟡 | 🟡 | 🟡 |
| 远程开发环境 | 🟢 | 🟡 | ⚪ | ⚪ | ⚪ | 🟡 |
| Jujutsu 支持 | 🟢 | — | — | — | — | — |
| 内置代码编辑器 | 🟢 | 🟡 | 🟡 | 🟡 | ⚪ | ⚪ |
| 键盘操作 | 🟢 | 🟡 | 🟢 | 🟢 | 🟡 | 🟢 |
| 新手友好度 | ? | 🟢 | 🟢 | 🟢 | 🟢 | 🟡 |
| 企业生态 | 🟡 | 🟢 | 🟡 | 🟢 | 🟡 | 🟡 |
| 免费开源 | 🟢 | 🟡 | ⚪ | ⚪ | 🟢 | 🟢 |

## 平台支持

应用在各平台上支持的拉取请求（PR）和议题（Issue）功能，均包含自建服务器。

| | GitHub | GitLab | Gitea / Forgejo | Bitbucket | Gerrit |
| --- | :---: | :---: | :---: | :---: | :---: |
| **拉取请求**：查看、评论、批准、合并 | ✓ | ✓ | ✓ | ✓ | ✓ |
| 新建请求 | ✓ | ✓ | ✓ | ✓ | 推送以供评审 |
| 查看 CI 日志、重跑检查 | ✓ | ✓ | ✓ | 仅 Cloud | — |
| 检查通过后自动合并 | ✓ | ✓ | ✓ | 仅 Data Center | — |
| 跨仓库收件箱 | ✓ | ✓ | ✓ | — | — |
| **议题**：列出、搜索、阅读、评论、新建、关闭、重开 | ✓ | ✓ | ✓ | — | — |
| 设置议题的标签、负责人和里程碑 | ✓ | ✓ | ✓ | — | — |

仓库还可以指定别的议题平台，比如让提交里的 `ABC-123` 链接到 Jira。点一下就能在新工作树里打开请求的代码。

## 功能

### 改动与历史

- **精确提交。** 按行、按代码块暂存、丢弃或储藏，直接在差异里改代码，看过的文件逐个标记为已审阅。提交前发现密钥、`.env` 或 10 MB 以上的文件会提醒。
- **差异。** 并排或统一显示，可以标出移动过的行、隐藏空白改动，图片显示改动前后。
- **提交图。** 按说明、作者、路径或时间筛选。把一个分支拖到另一个分支上就能合并或变基。任选两个提交或引用比较。
- **代码的来历。** 逐行追溯（blame）、所选行或某个函数的历史、跨越重命名的文件历史，查找哪些提交改过某段代码，二分查找还能自动运行你的测试命令。
- **整理历史。** 改说明、squash、fixup、丢弃、重排、吸收、cherry-pick、revert，单个或批量；支持交互式变基和 `rebase --onto`。
- **冲突。** 在差异旁对照 Base、Current、Incoming 解决，需要时有分步引导。同样的冲突再出现时可以沿用上次的解决方式。
- **找回。** 撤销、重做、引用日志，以及**安全日志**：丢弃的行、硬重置之前的状态都能找回。

### 拉取请求与议题

- **一个收件箱。** 等你审查的、你发起的和指派给你的请求，所有仓库的都在一个列表里。
- **一次审完。** 先攒好各行的评论和修改建议，再连同结论一起提交。
- **一路到合并。** 新建请求、查看 CI 日志、重跑失败的检查，立即合并或等检查通过后自动合并。
- **一键打开代码。** 在单独的工作树里打开请求的代码，来自复刻（fork）的也行，手头的工作不受影响。
- **议题。** 在代码旁边阅读、新建和评论，还能设置标签、负责人和里程碑。

各平台支持的功能见[平台支持](#平台支持)。

### 分支、工作树与远程

- **分支。** 合并前就知道能否快进、哪些文件会冲突。可以固定和分组，推送或同步整个分支栈，找出已压缩合并的分支一起删除。
- **工作树。** 新建时可以带上未提交的改动、复制 `.env` 这类被忽略的文件，并运行一条准备命令。
- **推送前审阅。** 先看清提交、文件和警告，也可以只推送到选定的提交为止。
- **克隆与新建。** 从你的 GitHub、GitLab 或 Gitea / Forgejo 账号里挑选仓库，或把本地仓库放到线上。支持完整、blobless、treeless 和浅克隆。
- **无需终端即可设置。** 首页会查找或安装 Git、询问你的名字、登录 GitHub，并创建 SSH 密钥。
- **身份与签名。** 为文件夹或服务器单独设置姓名、邮箱和签名密钥，并验证 GPG 或 SSH 签名。
- **Git LFS。** 跟踪、拉取和推送大文件，预览后清理旧版本，还能锁定无法合并的文件（[详情（英文）](docs/guide.md#git-lfs)）。

### 代码、终端与远程主机

- **工作台。** 一个页面看到本机所有仓库及其工作树和分支，可以搜索、筛选和比较。
- **编辑器。** 支持 30 多种语言服务器，大多可以由应用下载，提供补全、重命名、快速修复和问题列表。语言服务器可以用最新版，也可以指定版本；可以插入自己的代码片段，用 Prettier、Ruff 或任何命令格式化。Markdown 可以用富文本方式编辑。
- **Markdown。** 输入 `[[` 补全文件链接，输入 `@` 补全人名或日期；用系统词典检查拼写，按列给表格排序，还能把文档连同本地图片导出为一个 HTML 文件。README 的徽章、GIF 和视频显示得和 GitHub 一样（[详情（英文）](docs/guide.md#writing-markdown)）。
- **[Flit 代码搜索](#flit-代码搜索)。** 用文本或正则搜索本地、SSH 和容器里的代码。你或 AI 助手改文件时索引随之更新。
- **终端。** 基于 [Ghostty](https://github.com/ghostty-org/ghostty) 的核心 libghostty，性能出色。可停靠在窗口任意一边，支持标签页和分屏，分屏可以拖到任意位置。关闭应用后，终端可以继续在后台运行；一个页面就能管理所有仓库的终端，以及在其中运行的编程 Agent。终端的设计参考了 [herdr](https://github.com/herdrdev/herdr)，它的操作方式很贴合日常开发习惯。判断 Agent 在做什么，用的也是 herdr 的识别规则，这些规则采用 Apache 2.0 许可证（[第三方声明](THIRD_PARTY_NOTICES.md)）。
- **终端会回来。** 重启电脑后，标签页、分屏和所在文件夹都会恢复，编程 Agent 也会接着原来的对话。SSH 主机上只要有 Python 3，断线后终端会继续运行，重连后还能看到断线期间的输出。误关了也不怕，最多保留 48 份之前的布局。
- **手不离键盘。** 复制模式的按键和 vi 一样；喜欢 tmux 的话，还可以开启前缀键，后面跟的按键也能自定义。
- **SSH 与容器。** 在远程 Linux 主机或运行中的 Docker、Podman 容器里的文件夹中工作，不用在那边额外安装服务（[详情（英文）](docs/guide.md#repositories-in-containers)）。
- **Windows 上的 WSL。** Git 在发行版内运行，使用它自己的身份、密钥和钩子（[详情（英文）](docs/guide.md#repositories-inside-wsl)）。
- **Jujutsu。** 打开 `.jj` 仓库和共存仓库：编辑描述、提交、变基、squash、拆分、吸收和推送书签（[SSH 限制（英文）](docs/guide.md#jj-repositories)）。

### 融入你的桌面

- **系统通知。** 耗时操作结束、有人请你审查或检查有了结果时会通知你。操作进行时，程序坞或任务栏显示进度，电脑也不会休眠。
- **链接。** 点一下网页或聊天里的 `lazygitgo://` 链接，就能在应用里打开仓库、分支、提交、拉取请求或议题（[格式（英文）](docs/guide.md#open-a-repository-from-a-link)）。
- **随时唤出。** 用全局快捷键显示或隐藏窗口，也可以在登录时自动打开应用。
- **休眠之后。** 断开的 SSH 和容器连接会重新接上，草稿不会丢。
- **带走设置。** 把偏好导出成文件，不含密码和令牌。导入前能看到会改动什么，之后也能撤销。

### 按你的习惯

- **命令面板与按键。** 所有操作、分支、提交、文件和设置，都能从同一个输入框找到；按键可以修改，也可以添加自己的命令。
- **主题。** 30 多套浅色和深色主题，也可以自己做一套。强调色、字体、圆角、阴影和面板间距都能调。
- **背景特效。** 窗口背后有 14 种动态场景：星星、下雨、会积起来的雪、樱花、落叶、气泡、萤火虫、孔明灯、极光、随时段和天气变化的天空、水墨山水、中世纪领地、电力和花火大会。
- **图片背景。** 把 PNG、JPEG、GIF、WebP 或 BMP 图片放在主页背后，也可以让打开的仓库同样显示。
- **背景穿透面板。** 图片的浓淡和主页面板的不透明度都能调，面板可以调到完全透明。点一个按钮就能只留下背景。
- **自定义特效。** 在内置编辑器里写一小段着色器，边写边预览；也可以复制提示词让 AI 来写。运行前会检查它是否拖慢显卡、是否快速闪烁；特效不能读取文件，也不能联网（[详情（英文）](docs/guide.md#your-own-background-effects)）。
- **清爽的主页。** 不想展示的仓库可以移到“更多”里，它折叠在最近列表的末尾。
- **7 种语言。** English、简体中文、繁體中文、日本語、한국어、Español 和 Français。

各个工作流的详细说明见[指南](docs/guide.md)（英文）。

## 为 AI 协作而生

当 AI 写了你的一部分代码，Git 客户端就是你检查它、整理它、并在出错时收回它的地方。lazygitGo 没有内置模型，也不会把你的代码发给任何 AI 服务。

- **给它空间。** 让智能体在单独的工作树里干活，`.env` 会复制过去，准备命令也会运行。
- **接着聊。** 重启后，Claude Code、Codex、OpenCode、Pi 和 Grok 会回到原来的对话。Copilot、Cursor、Droid、Qwen Code 等在设置里装一个小钩子后也可以（[详情（英文）](docs/guide.md#conversations-of-other-agents)）。
- **让 Agent 互相协作。** 通过 `lazygitgo` 命令，Agent 或脚本可以分屏、启动另一个 Agent、给它派任务并读取回答。装上附带的 skill，Agent 就知道怎么用（[命令（英文）](docs/guide.md#let-scripts-and-agents-use-the-terminals)）。
- **检查它。** 看过的文件标记为已审阅，内容再变就会自动取消标记。还可以只搜索新增或删除的行。
- **和它沟通。** 复制 `src/app.go:12-20` 这样的行位置，或者选中内容、某个函数、一个文件的改动，直接粘贴给助手。
- **收回它。** 丢弃单行、代码块或整个文件。安全日志会保留丢弃的行；设为**完整**级别时，整个文件也会保留。

| 钩子 | |
| --- | --- |
| **时机** | 推送、提交或删除分支之前：只通知、先询问，或直接阻止 |
| **内置检查** | 约二十项：密钥和密钥文件、冲突标记、大文件、`wip` 提交、提交信息格式、受保护分支等 |
| **自定义规则** | 正则、通配符、关键词、表达式（`total > 20 && !newBranch`）或你自己的命令，比如 linter 或测试 |
| **让 AI 来写** | *复制 AI 提示词*，把返回的 JSON 粘贴到 *导入钩子*，再用**测试钩子**在当前分支上试跑 |
| **应用之外** | 安装为 Git 钩子，脚本和智能体的操作也会被检查。`--no-verify` 仍可跳过，重要分支请在服务器端保护 |

## 性能

在拥有 153 万次提交的 Linux 内核仓库中，Windows 首次读取提交图前 300 条记录耗时从 1.09 秒降至 **306 ms**，缩短了 **72%**。MyGo 界面测试中，概览页的提交列表从 581 ms 提前到 **471 ms** 就绪（3 次中位数，不含应用冷启动）。

以下数据来自 Apple M3 Pro 和 AMD Ryzen 7 9800X3D。Windows 耗时取 `e1f12a2a` 两轮复测的第二轮，首次读取单列，其余耗时为热缓存下 5 次的中位数。提交图加速需要 Git 2.41 及以上版本和 commit-graph 文件。

| | macOS | Windows |
| --- | ---: | ---: |
| 打开仓库 | 25 ms | 119 ms |
| 加载前 300 条提交 | 31 ms | 56 ms |
| 滚动加载后 300 条提交 | 31 ms | 57 ms |
| 读取最新提交、文件列表及首个文件的差异 | 165 ms | 234 ms |
| 首次读取提交图前 300 条记录 | 726 ms | **306 ms** |
| 打开仓库后的内存 | 96 MB | 79 MB |
| 滚动浏览 851,200 条提交后的内存 | 142 MB | 118 MB |

表中耗时计算到数据可以显示为止，不含窗口绘制。内存为 lazygitGo 进程自身的占用，不含它启动的 `git` 进程。两台机器的应用版本和内核提交不同，所以两列不能单纯当作系统之间的对比。[测试方法与其他测量结果（英文）](docs/performance.md#opening-a-very-large-repository)

### Flit 代码搜索

**Flit** 是 lazygitGo 自己的代码搜索引擎，用 Go 编写，有[独立的仓库](https://github.com/FleetingEcho/flit)。[Flit 是如何工作的](docs/flit-CN.md)

| 在同一个内核仓库中返回全部结果 | macOS | Windows |
| --- | ---: | ---: |
| `spin_lock_irqsave`（1.6 万处匹配） | 71 ms | 207 ms |
| `properties`，忽略大小写（3.9 万处匹配） | 249 ms | 456 ms |
| `内存管理` | 12 ms | 18 ms |
| `static .*_probe\(`，正则表达式 | 259 ms | 462 ms |
| 在 2 GiB 日志中查找一个词 | 25 ms | 36 ms |
| 建立内核索引（约 120 MB） | 12.7 秒 | 19.3 秒 |

[全部查询、大文件与测试方法（英文）](docs/performance.md#flit-code-search)

## 安装

从[发布页](https://github.com/FleetingEcho/lazygitGo/releases)下载适合你系统的安装包。电脑上没有 [Git](https://git-scm.com/) 也没关系，首页会帮你安装、填写名字和邮箱并连接账号（[说明](docs/guide.md#set-up-git)）。要使用 Jujutsu 仓库，还需安装 [jj](https://github.com/jj-vcs/jj)。

| 系统 | 要求 | 安装包 |
| --- | --- | --- |
| macOS | macOS 13 或更高版本 | `.dmg`：Apple 芯片选 `-arm64`，Intel 选 `-amd64`，不带后缀的两种都能用（体积约大一倍） |
| Windows（AMD64、ARM64） | Windows 10 或 11 | 安装程序 |
| Linux（AMD64、ARM64） | GTK 4.14 或更高版本，如 Ubuntu 24.04、Debian 13 或 Fedora 40 | `.deb`（`sudo apt install ./lazygitgo_*.deb`）或压缩包 |

**从终端安装。** 也可以用脚本完成。它会校验下载的文件，只为当前用户安装，不需要管理员权限。在 macOS 上用这种方式安装，打开时不会出现下面说的提示。

```sh
# macOS 和 Linux
curl -fsSL https://github.com/FleetingEcho/lazygitGo/releases/latest/download/install.sh | sh
```

```powershell
# Windows
irm https://github.com/FleetingEcho/lazygitGo/releases/latest/download/install.ps1 | iex
```

**macOS 首次打开。** 应用目前还没有经过 Apple 公证，macOS 可能提示无法验证或已损坏，实际并没有损坏。把它拖进“应用程序”后，到 **系统设置 → 隐私与安全性** 点击 **仍要打开**，或在终端执行一次 `xattr -cr /Applications/lazygitGo.app`。自己编译的应用不会弹出提示，见[从源码构建](#从源码构建)。

然后打开本地仓库，点击 **SSH 或 Docker** 操作远程 Linux 主机或 Docker、Podman 容器里的仓库（[详情（英文）](docs/guide.md#repositories-in-containers)），或在主页点击 **克隆**。在 Windows 上，WSL 里的仓库用它的 `\\wsl.localhost\...` 路径像本地文件夹一样打开（[详情（英文）](docs/guide.md#repositories-inside-wsl)）。在终端里用 `lazygitgo .` 可以在已运行的窗口中打开目录（[详情（英文）](docs/guide.md#open-a-repository-from-the-terminal)）。主页和 `lazygitgo` 也接受 `ssh://user@host/path`、`docker://container/path`、`wsl://Ubuntu/path` 这样的地址。

**更新。** 应用会检查新版本，经你同意后下载并安装带签名的更新。用 `.deb` 安装的版本会在核对校验和之后通过 APT 更新。见 **设置 → 更新**。

> **兼容性。** 验证结论只适用于日志中记录的 Git 和 SSH 版本。**Git 2.32 目前尚未验证。** 详见[版本与能力验证范围（英文）](docs/verification.md#version-and-capability-evidence)。

## 键盘优先

按 `?` 查看当前面板的帮助，按 `F1` 打开可搜索的完整快捷键列表。大写字母表示 **Shift + 字母**。Git 快捷键作用于当前聚焦的面板，文本输入框保留正常输入。

| 按键 | 操作 |
| --- | --- |
| `Ctrl/Cmd+Shift+P` | 命令面板。以 `@` 开头找分支，`#` 找提交，`/` 找文件，`^` 看文件历史，`%` 找拉取请求，`~` 找最近的仓库，`,` 找设置，`!` 运行 Shell 命令 |
| `Ctrl/Cmd+P` | 在任意页面查找文件 |
| `Ctrl/Cmd+Shift+F` | 在编辑器中搜索内容 |
| `Space` | 暂存或取消暂存，也适用于选中的差异行 |
| `c` / `Ctrl+Enter` | 在提交表单中编写 / 提交更改 |
| `p` / `P` | 拉取 / 推送 |
| `z` / `Z` | 撤销 / 重做支持的操作 |
| ``Ctrl+` `` | 显示或隐藏终端 |
| `Ctrl+Shift+Space` | 终端里的复制模式 |

[全部快捷键（英文）→](docs/guide.md#keyboard)

## 安全设计

- 有重要影响的操作会先说明后果并请求确认；强制推送使用租约保护。
- 历史编辑与恢复都使用 **CAS（比较并交换）** 校验：现场已变化时会拒绝执行，而不是覆盖较新的工作。
- **安全日志**默认保存暂存、丢弃的行、硬重置，以及继续、跳过和中止操作。**完整**级别会在大多数操作前再加一个恢复点，在大型仓库里可能很慢。
- **命令日志**（`Ctrl+L`）列出应用运行过的每条 Git 命令及其输出。
- 钩子、自定义命令、格式化程序、二分查找的测试和工作树的准备命令都是**用户信任的本地命令，不是沙箱**；未经你配置，不会运行任何命令。
- 令牌保存在系统钥匙串。崩溃日志只留在你的电脑上；**导出诊断信息**会生成一份报告，你可以先看过再决定是否分享。

详见[操作恢复与历史（英文）](docs/guide.md#operation-recovery-history-and-assisted-review)。

## 文档

应用自带可搜索的使用文档，界面的每种语言都有：点击状态栏上的指南针按钮。

| | |
| --- | --- |
| [指南](docs/guide.md) | 常用工作流、命令面板、概览、恢复、快捷键、开发（英文） |
| [Flit 是如何工作的](docs/flit-CN.md) | 代码搜索会索引什么、查询如何执行，以及它的限制 |
| [恢复](docs/operation-recovery.md) | 恢复点、恢复前的校验，以及哪些操作无法撤销（英文） |
| [验证说明](docs/verification.md) | CI 矩阵、已验证的 Git 版本及其范围（英文） |
| [性能](docs/performance.md) | 大型仓库的刷新行为与实测数据（英文） |
| [发布说明](docs/releases/) | 各版本的变化（英文） |

本页的其他内容：[与 Lazygit 的关系](#lazygitgo-与-lazygit) · [Git 客户端对比](#git-客户端对比) · [平台支持](#平台支持) · [快捷键](#键盘优先)

## 从源码构建

需要 Go **1.27.5** 和 Git。Linux 安装包需要 GTK 4.14 或更高版本，以及 AppIndicator。

```sh
git clone https://github.com/FleetingEcho/lazygitGo.git
cd lazygitGo
```

**Windows**：双击仓库根目录的 [make.cmd](make.cmd) 启动开发模式，或在 PowerShell、命令提示符中运行以下命令。首次运行会下载 Go 依赖。开发时请保持终端开启。

```powershell
.\make.cmd
.\make.cmd help
.\make.cmd build
.\make.cmd test PKG=./internal/app RUN=Theme
```

**macOS 和 Linux**：运行 `make` 启动开发模式，`make help` 查看命令，`make build` 构建到 `build/`。

Windows 无需安装 Make。把 `make` 换成 `.\make.cmd` 即可使用[同样的目标](docs/guide.md#development-shortcuts)，包括自动测试改动包的 `test`。提交拉取请求前，Windows 运行 `.\make.cmd check test`，macOS 和 Linux 运行 `make check test`，并阅读[贡献说明](CONTRIBUTING.md#中文)。

所有平台都可直接用 `go tool mygo dev` 启动，或用 `go tool mygo build` 构建（先运行一次 `go run ./scripts/containerhelper`，生成嵌入应用的容器辅助程序）。构建 Windows AMD64 安装包可用 `go tool mygo build -platform windows/amd64`。

新增的界面文字需用 `tr(...)` 包裹，并在 `internal/app/i18n/` 的每个语言目录中补充翻译。详见[开发](docs/guide.md#development)与[发布签名更新](docs/guide.md#publishing-signed-updates)（英文）。

**架构概览：** 应用使用 Go 开发，由 [MyGo](https://github.com/egoist/mygo) 渲染原生界面，Lazygit 提供 Git 命令层。界面负责发起任务并展示仓库快照；MyGo 的无窗口测试工具可以模拟点击、输入、焦点移动，并检查布局。

## 致谢

非常感谢这些开源项目：[MyGo](https://github.com/egoist/mygo)、[Lazygit](https://github.com/jesseduffield/lazygit)、[Ghostty](https://github.com/ghostty-org/ghostty)、[herdr](https://github.com/herdrdev/herdr)。

---

<p align="center">
  <a href="LICENSE">MIT 许可证</a> · 基于 <a href="https://github.com/egoist/mygo">MyGo</a> 和 <a href="https://github.com/jesseduffield/lazygit">Lazygit</a> 构建 · <a href="THIRD_PARTY_NOTICES.md">第三方声明</a> ·
  <a href="https://github.com/FleetingEcho/lazygitGo/issues">问题反馈</a>
</p>
