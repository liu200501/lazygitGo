<p align="center">
  <img src="docs/icon.png" width="96" alt="lazygitGo icon">
</p>

<h1 align="center">lazygitGo</h1>

<p align="center">
  <strong>A lightning-fast, feature-rich native client for Git and Jujutsu: light on memory, built for very large repositories, with a visual history and a built-in code editor.</strong>
</p>

<p align="center">
  <a href="https://github.com/FleetingEcho/lazygitGo/releases"><img alt="Release" src="https://img.shields.io/github/v/release/FleetingEcho/lazygitGo?display_name=tag&color=2f81f7"></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-3fb950"></a>
  <img alt="Platforms" src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-8957e5">
  <img alt="Go" src="https://img.shields.io/badge/built%20with-Go-00add8">
</p>

<p align="center">
  <a href="https://github.com/FleetingEcho/lazygitGo/releases"><b>Download</b></a> ·
  <a href="#install">Install</a> ·
  <a href="#what-you-can-do">Features</a> ·
  <a href="#keyboard-first">Shortcuts</a> ·
  <a href="docs/guide.md">Guide</a> ·
  <a href="README-CN.md">简体中文</a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/graph.png">
    <source media="(prefers-color-scheme: light)" srcset="docs/screenshots/graph.png">
    <img src="docs/screenshots/graph.png" alt="lazygitGo Graph: contributors, commit activity, languages, branch health, code changes and the working tree">
  </picture>
</p>

## Why lazygitGo?

lazygitGo is a native desktop client for Git and Jujutsu that stays quick and
light on very large repositories. It opens the Linux kernel (1.5 million
commits) in 29 ms and holds about 38 MB doing so. Beside the usual staging,
branches and history it adds what you want to *see*: the commit graph,
line-by-line staging, conflict resolution next to the diff and pull request
review, with a code editor and terminal in the same window.

It is built on [Lazygit](https://github.com/jesseduffield/lazygit)'s Git command
layer, so the operations are ones you already trust.
[Jujutsu (jj)](https://github.com/jj-vcs/jj) repositories open in the same window.

|  |  |
| --- | --- |
| 🎯 **Precise commits** | Stage, unstage, discard or stash individual lines across hunks. The rest of your changes stay untouched. |
| 🥋 **Jujutsu too** | Read and change `.jj` and colocated repositories: working-copy changes, rewrites, bookmarks and the operation log. A colocated repository switches between jj and Git. |
| 🌳 **Visual history** | Follow the commit graph and file history. Cherry-pick, squash, fix up, drop and reorder commits in batches. |
| 🧩 **Safer conflicts** | Resolve each hunk beside the diff with Keep HEAD, Take Incoming or Both, compare Base, Current and Incoming, edit the result, and undo or reset before staging. |
| 🔀 **Review PRs in the app** | List and filter pull and merge requests, then read their discussions, diffs and checks in the app. |
| 🏢 **Your own Git host** | GitHub, GitLab, Bitbucket and Gitea / Forgejo, including GitHub Enterprise, self-managed GitLab, Bitbucket Data Center and Codeberg. One form holds the server, project, issue links and web address, and **Test connection** checks it. |
| 🛟 **Recovery built in** | Reflog, a durable Safety Journal and per-file conflict recovery. Risky actions explain themselves and ask first. |
| 💻 **One workspace** | A code editor, search, terminal and SSH workspaces sit beside your repository tabs. |
| 🪶 **Light on memory** | A native Go app, not a browser shell. It holds about 40 MB after opening the Linux kernel repository, and a million-commit history stays in the hundreds of megabytes. See [Performance](#performance). |
| 🌏 **Your language** | The whole interface is translated into seven languages: English, 简体中文, 繁體中文, 日本語, **한국어 (Korean, new)**, Español and Français. Switch any time in **Settings → Appearance**. |

## Performance

We measured a Linux kernel checkout at commit `741be8d29b7e`
(1,510,586 commits, 97,398 tracked files, 6.7 GiB in `.git`). After one
warm-up run, we took the median of five runs with a warm cache.

**What is timed.** The time from asking lazygitGo's repository layer for the
data to having it parsed and ready to show. Most of it is Git's own
time, because lazygitGo runs the `git` command and parses its output. Drawing
the window is not included.

| Step | Time |
| --- | ---: |
| Open the repository | 29 ms |
| Load the first 300 commits in History | 43 ms |
| Scroll to the next 300 commits | 46 ms |
| Load 300 commits at depth 5,000 | 95 ms |
| Search commit messages | 38 ms |
| Load the newest commit, its files and the first file’s diff | 95 ms |
| Open the Graph (300 commits in topological order) | 693 ms |
| Load the first 300 commits for `Makefile` | 114 ms |
| Load the first 300 commits for `Makefile`, following renames | 1.125 s |

Git may need to walk the entire history to order the Graph or follow
renames. The file history drawer shows results for the current path first,
then updates the list when Git finishes following renames in the background.

**Memory.** The same repository, driven through the app's own pages in a test
window with the app's garbage-collector setting (`GOGC=50`). *RAM* is what the
status bar shows: the memory the lazygitGo process itself holds (Go heap, stacks
and runtime). The `git` processes it starts are separate and are not counted.
*Peak* is the highest value seen while the step ran.

| Step | RAM | Peak |
| --- | ---: | ---: |
| Process start, no repository | 33 MB | |
| Repository open (Code page) | 38 MB | 37 MB |
| Overview, with contributors and activity | 66 MB | 88 MB |
| History, first page | 49 MB | 88 MB |
| History scrolled to 102,400 commits | 112 MB | 112 MB |
| History scrolled to 302,400 commits | 216 MB | 216 MB |
| History scrolled to 802,400 commits | 334 MB | 452 MB |
| After leaving History for Code | 39–50 MB | |

Reading more history never starts over: each page reads only the commits after
the ones shown. Leaving History or the Graph stops the read at once, keeps the
newest 1,000 rows and gives the rest back, so the memory drops within seconds
instead of staying at the scrolled depth.

Tested with lazygitGo `519244e`, Git 2.56.0 and Go 1.27.3 on a MacBook
with an Apple M3 Pro (12 cores, 18 GB) running macOS 27.2.1. The repository
already had a split commit-graph. [Benchmark method and earlier results](docs/performance.md#opening-a-very-large-repository).

## Install

Install [Git](https://git-scm.com/), then download the package for your system from the [releases page](https://github.com/FleetingEcho/lazygitGo/releases). For Jujutsu repositories, also install [jj](https://github.com/jj-vcs/jj).

| System | Package |
| --- | --- |
| macOS | `.dmg`: `-arm64` for Apple silicon, `-amd64` for Intel, or the one with no suffix for both (about twice the size) |
| Windows (AMD64, ARM64) | setup executable |
| Linux (AMD64, ARM64) | `.deb` (`sudo apt install ./lazygitgo_*.deb`) or archive |

**macOS first launch.** The app is not yet notarized, so macOS may say it cannot be verified or is damaged. It is not damaged. Drag it to Applications, then choose **Open Anyway** in **System Settings → Privacy & Security**, or run `xattr -cr /Applications/lazygitGo.app` once. A build you make yourself shows no prompt: see [Build from source](#build-from-source).

Then open a local repository, choose **Open SSH** for a remote Linux one, or **Clone** on Home. From a terminal, `lazygitGo .` opens a folder in the running window ([details](docs/guide.md#open-a-repository-from-the-terminal)). [ripgrep](https://github.com/BurntSushi/ripgrep) is optional and speeds up content search.

> **Compatibility.** Verification is tied to the Git and SSH versions in its logs. **Git 2.32 has not been verified.** See [version and capability evidence](docs/verification.md#version-and-capability-evidence).

## What you can do

### Commit exactly what you mean

- Stage, unstage, discard or stash single lines and hunks, in unified, side-by-side or image diffs.
- Fix code right inside the diff and save, without opening another editor.
- Be warned before committing a private key, a token, `.env` or a very large file.
- Collect files, hunks or lines from old commits into a **Custom Patch**, or send changes to another worktree. Apply and export patch and mailbox files.

### Understand history

- Commit list and branch graph with filters by message, author, branch and path, and search through the changed code itself.
- In Graph, use **Sort graph** to switch between **Date order** (the default) and **Topological order**. Date order shows newer commits first while keeping parents below their children. Topological order keeps each branch’s commits together. The app remembers your choice.
- **History of these lines:** select lines in the editor and list only the commits that changed them.
- File history that follows renames, blame in a tab or in the editor, bisect, and Compare refs.
- Author details: press an author or a contributor for their photo, email address and share of the history, and count their commits over any period.

### Reshape history safely

- Reword, squash, fixup, drop, reorder, edit an older commit, cherry-pick and revert, one commit or many at once.
- Rebase `--onto`, a real Rebase TODO editor, and push for branches stacked on each other.
- Move unpushed commits to a new branch when they landed on the wrong one.

### Branches, tags, stashes and worktrees

- See before merging whether it can fast-forward and which files would conflict.
- Batch actions on branches, tags, stashes, commits and reflog entries; background fetch and cleanup of branches whose upstream is gone.
- Manage remotes, stashes, submodules and linked worktrees: open, lock, move, repair and prune.
- Clone in full, blobless, treeless or shallow form, with sparse folders if you like.

### Resolve conflicts and recover

- A side-by-side resolver with Base, Current and Incoming, a guided mode and checks before you continue.
- Undo and redo, Reflog, an optional **Safety Journal** with restore points, and recovery of each file's original conflict.

### Work with Jujutsu

- Open `.jj`-only and colocated repositories; switch a colocated one between jj and Git from the title bar.
- Describe and commit the working-copy change; move, split or discard single hunks and lines.
- Rebase, squash, split, restore, abandon, duplicate, absorb and parallelize changes.
- Push bookmarks after a dry run, undo and redo from the operation log, and manage workspaces and sparse paths.
- Over SSH, only colocated repositories open with jj. See the [limits](docs/guide.md#jj-repositories).

### Review pull requests on your own Git host

- List, filter and read pull and merge requests with their discussions, diffs and checks. The review is read-only.
- GitHub, GitLab, Bitbucket, Gitea and Forgejo, self-hosted servers included. Tokens stay in the system keychain.

### Code without leaving the app

- An editor with language servers, formatting, Markdown preview and editing, and quick open.
- Content search through a Zoekt index, ripgrep or a built-in scanner.
- A terminal docked on any side, and SSH workspaces where Git, files, search and terminals run on the remote Linux host.

### See the state at a glance

- An Overview page with contributors, commit heat map, code changes and branch health, and another that watches several repositories together.
- A Command Palette (`Ctrl/Cmd+Shift+P`) for commands, branches, commits, files and repositories, an Activity Center, and a log of every Git command.

### Automate and customize

- Agent tasks in isolated worktrees with a local CLI and RPC, and custom commands with placeholders and shortcuts.
- Rebindable shortcuts, built-in and custom colour themes, and seven interface languages: English, 简体中文, 繁體中文, 日本語, 한국어, Español and Français.
- A searchable user guide inside the app: the compass in the status bar.

Every workflow is described in the [guide](docs/guide.md).

## Screenshots

<table>
  <tr>
    <td width="50%"><a href="docs/screenshots/overview.png"><img src="docs/screenshots/overview.png" alt="Overview: contributors, commit activity, languages, branch health and the working tree"></a><br><sub>Overview</sub></td>
    <td width="50%"><a href="docs/screenshots/contributor.png"><img src="docs/screenshots/contributor.png" alt="Author details over a commit: a large photo, the email address and their share of the history"></a><br><sub>Author details</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/changes.png"><img src="docs/screenshots/changes.png" alt="Changes: staged and unstaged files, a commit box and a side-by-side diff"></a><br><sub>Changes</sub></td>
    <td width="50%"><a href="docs/screenshots/history.png"><img src="docs/screenshots/history.png" alt="History with the commit list, changed files and a side-by-side diff"></a><br><sub>History</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/graph.png"><img src="docs/screenshots/graph.png" alt="Commit graph with changed files and diff"></a><br><sub>Commit graph</sub></td>
    <td width="50%"><a href="docs/screenshots/branches.png"><img src="docs/screenshots/branches.png" alt="Branches: local and remote lists, the chosen branch's commits and a diff"></a><br><sub>Branches</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/compare_refs.png"><img src="docs/screenshots/compare_refs.png" alt="Compare refs: commits only in one ref, changed files and the diff"></a><br><sub>Compare refs</sub></td>
    <td width="50%"><a href="docs/screenshots/worktree.png"><img src="docs/screenshots/worktree.png" alt="Linked worktrees with the chosen worktree's uncommitted changes and diff"></a><br><sub>Worktrees</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/editor.png"><img src="docs/screenshots/editor.png" alt="Code editor with a file tree, open tabs and syntax highlighting"></a><br><sub>Editor</sub></td>
    <td width="50%"><a href="docs/screenshots/blame_in_editor.png"><img src="docs/screenshots/blame_in_editor.png" alt="Blame in the built-in editor, with a commit card over the blamed line"></a><br><sub>Blame in the editor</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/command_palette.png"><img src="docs/screenshots/command_palette.png" alt="Command Palette"></a><br><sub>Command Palette</sub></td>
    <td width="50%"><a href="docs/screenshots/keyboard_shortcuts.png"><img src="docs/screenshots/keyboard_shortcuts.png" alt="Searchable keyboard shortcut list"></a><br><sub>Keyboard shortcuts</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/commit_context_menu.png"><img src="docs/screenshots/commit_context_menu.png" alt="Commit context menu: custom patch, copy, rewrite history, reset, bisect, cherry-pick and compare"></a><br><sub>Commit menu</sub></td>
    <td width="50%"><a href="docs/screenshots/file_context_menu.png"><img src="docs/screenshots/file_context_menu.png" alt="Commit file context menu: open in the editor, blame in a tab or in the editor, find file histories"></a><br><sub>File menu</sub></td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/github_light_theme.png"><img src="docs/screenshots/github_light_theme.png" alt="GitHub light theme"></a><br><sub>Light theme</sub></td>
    <td width="50%"><a href="docs/screenshots/high_contrast_dark_theme.png"><img src="docs/screenshots/high_contrast_dark_theme.png" alt="High-contrast dark theme"></a><br><sub>High-contrast dark theme</sub></td>
  </tr>
</table>

<p align="center"><sub>Screenshots show the Linux kernel repository, plus a temporary worktree of it for the Worktrees view.</sub></p>

## Keyboard first

Press `?` for help on the current panel and `F1` for the searchable shortcut
reference. Uppercase means **Shift + letter**. Git keys follow the focused
panel, and text fields keep normal typing.

| Keys | Action |
| --- | --- |
| `Ctrl/Cmd+Shift+P` | Command Palette (`@` `#` `/` `~` `!` modes) |
| `Space` | Stage or unstage, including selected diff lines |
| `c` / `Ctrl+Enter` | Compose in the commit form / submit a commit |
| `p` / `P` | Pull / push |
| `z` / `Z` | Undo / redo eligible operations |
| `Ctrl+P` / `Ctrl+Shift+F` | Quick open / search contents in Editor |

[All shortcuts →](docs/guide.md#keyboard)

## Safety by design

- Consequential actions explain themselves and ask first. Force push uses a lease.
- History edits and recovery use **compare-and-swap** checks, so a stale view is refused instead of overwriting newer work.
- Check commands and `AssistCommand` helpers are **trusted local commands, not a sandbox**. Nothing runs unless you configure it.

Details: [operation recovery, history and assisted review](docs/guide.md#operation-recovery-history-and-assisted-review).

## Documentation

| | |
| --- | --- |
| [Guide](docs/guide.md) | Common workflows, Command Palette, Overview, recovery, shortcuts, development |
| [Agent workspaces](docs/agent-workspaces.md) · [Automation](docs/agent-automation.md) | Isolated task worktrees and the local CLI/RPC |
| [Verification](docs/verification.md) | CI matrix, tested Git versions and their limits |
| [Performance](docs/performance.md) | Large-repository refresh behaviour and measurements |
| [Release notes](docs/releases/) | What changed in each version |

## Build from source

Requires Go **1.27.3** and Git. On Linux, packages use GTK 3 and AppIndicator.

```sh
git clone https://github.com/FleetingEcho/lazygitGo.git
cd lazygitGo
make                  # macOS and Linux: run in development mode
make build            # macOS and Linux: build into build/
go tool mygo build -platform windows/amd64   # build the Windows installer
```

Without `make`, use `go tool mygo dev` and `go tool mygo build`. `make help` lists the other commands, such as `make test` (packages with uncommitted changes) and `make clean`.

Before opening a pull request:

```sh
make check && make full-test
```

New UI strings go through `tr(...)` and need a translation in every catalog under
`internal/app/i18n*.go`. See [Development](docs/guide.md#development) and
[Publishing signed updates](docs/guide.md#publishing-signed-updates).

**Architecture in brief:** the app is written in Go. [MyGo](https://github.com/egoist/mygo)
renders the native UI, and Lazygit provides the Git command layer. Views schedule
work and display repository snapshots, and MyGo's headless tester drives clicks,
typing, focus and layout in tests.

---

<p align="center">
  <a href="LICENSE">MIT License</a> · Built with <a href="https://github.com/egoist/mygo">MyGo</a> and <a href="https://github.com/jesseduffield/lazygit">Lazygit</a> ·
  <a href="https://github.com/FleetingEcho/lazygitGo/issues">Report an issue</a>
</p>
