<p align="center">
  <img src="docs/icon.png" width="96" alt="lazygitGo icon">
</p>

<h1 align="center">lazygitGo</h1>

<p align="center">
  <strong>A lightning-fast, feature-rich native client for Git and Jujutsu, with a terminal built for coding agents.</strong>
</p>

<p align="center">
  <a href="https://github.com/FleetingEcho/lazygitGo/releases"><img alt="Release" src="docs/release.svg"></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-3fb950"></a>
  <img alt="Platforms" src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-8957e5">
  <img alt="Go" src="https://img.shields.io/badge/built%20with-Go-00add8">
</p>

<p align="center">
  <a href="https://github.com/FleetingEcho/lazygitGo/releases"><b>Download</b></a> ·
  <a href="#install">Install</a> ·
  <a href="#features">Features</a> ·
  <a href="README-CN.md">简体中文</a> ·
  <a href="README-TW.md">繁體中文</a>
</p>

<p align="center">
  <img src="docs/demo/terminals.gif" alt="Coding agents in split terminals, with the repository beside them">
</p>

<p align="center">
  <img src="docs/demo/demo.gif" alt="lazygitGo in use">
</p>

## What is lazygitGo?

A native desktop client for Git and [Jujutsu (jj)](https://github.com/jj-vcs/jj) that stays quick and light on very large repositories: it opens the Linux kernel (1.5 million commits) in 25 ms on macOS and about 120 ms on Windows, holding under 100 MB.

You get the commit graph, line-by-line staging, conflict resolution next to the diff and pull request review, with a code editor and terminal in the same window. It also opens repositories on an SSH host, in a Docker or Podman container, or inside WSL.

It can also look the way you like, which makes the working day a little more fun: more than 30 themes, fourteen animated backgrounds from falling snow to an ink landscape, or a picture of your own behind the panels. Colors, fonts, corners and spacing are yours to change, and you can [make your own themes and effects](#make-it-yours).

## Screenshots

Click a picture to see it in full size. The snow, the lanterns, the ink landscape, the medieval country, the cherry blossom and the falling leaves are six of the fourteen [background effects](#make-it-yours).

<table>
  <tr>
    <td colspan="2" valign="top"><a href="docs/screenshots/Terminals.png"><img src="docs/screenshots/Terminals.png" alt="Terminals: coding agents side by side, with the repository's changes next to them"></a><br><sub><b>Terminals</b>: coding agents side by side, with the repository's changes next to them</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><a href="docs/screenshots/Changes.png"><img src="docs/screenshots/Changes.png" alt="Changes: stage by file, hunk or line beside the diff"></a><br><sub><b>Changes</b>: stage by file, hunk or line beside the diff</sub></td>
    <td width="50%" valign="top"><a href="docs/screenshots/Graph.png"><img src="docs/screenshots/Graph.png" alt="Graph: follow one branch line, with the commit's diff next to it"></a><br><sub><b>Graph</b>: follow one branch line, with the commit's diff next to it</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><a href="docs/screenshots/Code.png"><img src="docs/screenshots/Code.png" alt="Editor: split files, blame on the line and a terminal at the side"></a><br><sub><b>Editor</b>: split files, blame on the line and a terminal at the side</sub></td>
    <td width="50%" valign="top"><a href="docs/screenshots/PR.png"><img src="docs/screenshots/PR.png" alt="Pull requests: description, commits, changes and checks"></a><br><sub><b>Pull requests</b>: description, commits, changes and checks</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><a href="docs/screenshots/Issue.png"><img src="docs/screenshots/Issue.png" alt="Issues: search, read and comment beside the code"></a><br><sub><b>Issues</b>: search, read and comment beside the code</sub></td>
    <td width="50%" valign="top"><a href="docs/screenshots/Homepage.png"><img src="docs/screenshots/Homepage.png" alt="Home: open a folder, an SSH host, a container or WSL"></a><br><sub><b>Home</b>: open a folder, an SSH host, a container or WSL</sub></td>
  </tr>
  <tr>
    <td colspan="2" valign="top"><a href="docs/screenshots/Light_theme.png"><img src="docs/screenshots/Light_theme.png" alt="Light themes: every page has them, here a pull request's changes"></a><br><sub><b>Light themes</b>: every page has them, here a pull request's changes</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><a href="docs/screenshots/Light_ink.png"><img src="docs/screenshots/Light_ink.png" alt="Ink landscape by day: a background effect in a light theme"></a><br><sub><b>Ink landscape by day</b>: a background effect in a light theme</sub></td>
    <td width="50%" valign="top"><a href="docs/screenshots/Dark_ink.png"><img src="docs/screenshots/Dark_ink.png" alt="Ink landscape by night: the same effect in a dark theme"></a><br><sub><b>Ink landscape by night</b>: the same effect in a dark theme</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><a href="docs/screenshots/Snow.png"><img src="docs/screenshots/Snow.png" alt="Snow: it falls and piles up while you review a pull request"></a><br><sub><b>Snow</b>: it falls and piles up while you review a pull request</sub></td>
    <td width="50%" valign="top"><a href="docs/screenshots/Medieval.png"><img src="docs/screenshots/Medieval.png" alt="Medieval country: a village, a castle and the people who live there"></a><br><sub><b>Medieval country</b>: a village, a castle and the people who live there</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><a href="docs/screenshots/cherry_blossom_1.png"><img src="docs/screenshots/cherry_blossom_1.png" alt="Cherry blossom from below: look up from under the tree as the petals come down"></a><br><sub><b>Cherry blossom from below</b>: look up from under the tree as the petals come down</sub></td>
    <td width="50%" valign="top"><a href="docs/screenshots/cherry_blossom_2.png"><img src="docs/screenshots/cherry_blossom_2.png" alt="Cherry blossom at eye level: petals drift past and cover the ground"></a><br><sub><b>Cherry blossom at eye level</b>: petals drift past and cover the ground</sub></td>
  </tr>
  <tr>
    <td width="50%" valign="top"><a href="docs/screenshots/leaves_1.png"><img src="docs/screenshots/leaves_1.png" alt="Falling leaves from below: maple branches overhead, with the sky behind them"></a><br><sub><b>Falling leaves from below</b>: maple branches overhead, with the sky behind them</sub></td>
    <td width="50%" valign="top"><a href="docs/screenshots/leaves_2.png"><img src="docs/screenshots/leaves_2.png" alt="Falling leaves at eye level: an autumn wood with leaves deep on the ground"></a><br><sub><b>Falling leaves at eye level</b>: an autumn wood with leaves deep on the ground</sub></td>
  </tr>
</table>

## lazygitGo and Lazygit

**[Lazygit](https://github.com/jesseduffield/lazygit) handles many of the core Git operations. lazygitGo builds a complete desktop client on top.** Lazygit is a popular terminal interface for Git; we compile its well-tested command code into the app as a Go library, so there is nothing extra to install.

**On top of Lazygit's operations**

| | Lazygit carries out | lazygitGo adds |
| --- | --- | --- |
| **Commits** | Stage, unstage, discard, amend, fixup, revert, and the patches behind staging by line | Picking lines across hunks in a visual diff, editing inside it, warnings about secrets and large files |
| **History** | Interactive rebase, reword, squash, drop, reorder, cherry-pick | A preview of what a rewrite affects, a visual rebase plan, absorb, recovery through the Safety Journal |
| **Branches** | Checkout, merge, fast-forward, fetch, pull | Conflict prediction before a merge, drag and drop in the Graph, push review, stack sync, batch actions |
| **Stashes, tags, worktrees, submodules** | The basic commands | A page for each, search and filters, worktrees that take your changes and `.env` along |

**What lazygitGo brings beyond that**

- **Review and issues:** pull requests, CI logs and issues, inside the app.
- **Code:** an editor with language servers, a Markdown editor and Flit, our own search engine.
- **Understanding history:** the commit graph, blame, line and function history, and search through changed code.
- **Many repositories at once:** Workbench and Overview.
- **Work anywhere:** a terminal, SSH hosts, Docker and Podman containers, and WSL.
- **Guard rails:** hooks that check a commit or push before it happens.
- **Scale:** loading tuned for histories with more than a million commits.
- **Jujutsu:** support for jj repositories, which run on `jj` itself.
- **A look of your own:** themes, animated background effects and your own picture behind the panels.
- **Seven languages:** English, 简体中文, 日本語, 한국어 and three more.

## Git client comparison

These are our impressions of typical workflows. We haven’t tested all six clients side by side. Features can vary by version and plan.

🟢 Strength · 🟡 Partial coverage or restrictions · ⚪ Outside the main focus · — Native support unconfirmed · ? Pending evaluation

| Capability | lazygitGo | GitKraken | Fork | Tower | GitHub Desktop | Lazygit |
| --- | :---: | :---: | :---: | :---: | :---: | :---: |
| Everyday Git | 🟢 | 🟢 | 🟢 | 🟢 | 🟡 | 🟢 |
| Advanced history editing | 🟢 | 🟢 | 🟢 | 🟢 | 🟡 | 🟢 |
| Line staging | 🟢 | 🟢 | 🟢 | 🟢 | 🟢 | 🟢 |
| Undo and recovery | 🟢 | 🟢 | 🟡 | 🟢 | 🟡 | 🟡 |
| Pull requests and issues | 🟢 | 🟢 | 🟡 | 🟢 | 🟡 | 🟡 |
| Multi-repository workflows | 🟢 | 🟢 | 🟡 | 🟡 | 🟡 | 🟡 |
| Remote development | 🟢 | 🟡 | ⚪ | ⚪ | ⚪ | 🟡 |
| Jujutsu support | 🟢 | — | — | — | — | — |
| Built-in code editor | 🟢 | 🟡 | 🟡 | 🟡 | ⚪ | ⚪ |
| Keyboard navigation | 🟢 | 🟡 | 🟢 | 🟢 | 🟡 | 🟢 |
| Ease of learning | ? | 🟢 | 🟢 | 🟢 | 🟢 | 🟡 |
| Enterprise integrations | 🟡 | 🟢 | 🟡 | 🟢 | 🟡 | 🟡 |
| Free and open source | 🟢 | 🟡 | ⚪ | ⚪ | 🟢 | 🟢 |

## Platform support

Where pull requests and issues work in the app. Self-hosted servers are included.

| | GitHub | GitLab | Gitea / Forgejo | Bitbucket | Gerrit |
| --- | :---: | :---: | :---: | :---: | :---: |
| **Pull requests**: read, comment, approve, merge | ✓ | ✓ | ✓ | ✓ | ✓ |
| Open a new request | ✓ | ✓ | ✓ | ✓ | Push for review |
| Read CI logs, re-run checks | ✓ | ✓ | ✓ | Cloud only | — |
| Merge once checks pass | ✓ | ✓ | ✓ | Data Center only | — |
| Inbox across repositories | ✓ | ✓ | ✓ | — | — |
| **Issues**: list, search, read, comment, create, close, reopen | ✓ | ✓ | ✓ | — | — |
| Set an issue's labels, assignees and milestone | ✓ | ✓ | ✓ | — | — |

A repository can also name another issue tracker, so that `ABC-123` in a commit links to Jira, for example. A request's code opens in a new worktree with one click.

## Features

### Changes and history

- **Precise commits.** Stage, discard or stash single lines and hunks, edit code inside the diff, and tick off files as you review them. Secrets, `.env` files and files of 10 MB or more are flagged first.
- **Diffs.** Side by side or unified, folded by function if you like, with moved lines marked, whitespace hidden, and images before and after.
- **Commit graph.** Filter by message, author, path or time. Drag a branch onto another to merge or rebase. Compare any two commits or refs.
- **Where code came from.** Blame, the history of selected lines or one function, file history across renames, a search for the commits that changed a piece of code, and bisect that can run your test command.
- **Reshape history.** Reword, squash, fixup, drop, reorder, absorb, cherry-pick and revert, one commit or many; interactive rebase and `rebase --onto`.
- **Conflicts.** Resolve beside the diff with Base, Current and Incoming, step by step if you want. A solution can be reused when the same conflict returns.
- **Recovery.** Undo, redo, Reflog and a **Safety Journal** that can bring back discarded lines and files or the state before a hard reset.

### Pull requests and issues

- **One inbox.** Requests waiting for your review, yours and those assigned to you, from every repository in one list.
- **Review in one go.** Collect comments on lines, suggest changes and send them all with one verdict.
- **Through to the merge.** Create a request, read its CI logs, re-run what failed, and merge it now or once the checks pass.
- **Its code in one click.** Open a request in a worktree of its own, also from a fork. Your current work stays as it is.
- **Issues.** Read, write and comment beside the code, and set labels, assignees and milestones.

What works on which server is in [Platform support](#platform-support).

### Branches, worktrees and remotes

- **Branches.** See before merging whether it fast-forwards and which files would conflict. Pin and group branches, push or sync a whole stack, and find squash-merged ones to delete together.
- **Worktrees.** A new one can take your uncommitted changes along, copy ignored files such as `.env` and run a setup command.
- **Push with a review.** Look over the commits, files and warnings first, or push only up to a chosen commit.
- **Clone and create.** Pick from the repositories of your GitHub, GitLab or Gitea / Forgejo account, or put a local one online. Full, blobless, treeless and shallow clones.
- **Set up without a terminal.** Home finds or installs Git, asks who you are, signs in to GitHub and makes SSH keys.
- **Identities and signatures.** A name, email and signing key per folder or server, and GPG or SSH signatures checked.
- **Git LFS.** Track large files, pull and push them, prune old versions after a preview, and lock files that cannot be merged ([details](docs/guide.md#git-lfs)).

### Code, terminal and remote hosts

- **Workbench.** Every repository on your machine, with its worktrees and branches, on one page to search, filter and compare.
- **Editor.** More than 30 language servers, most of which the app can download, with completion, rename, quick fixes and a Problems list. Stay on a server's latest version or pick another, insert your own snippets, and format with Prettier, Ruff or any other command. Markdown can be edited as rich text.
- **Markdown.** Complete links to files with `[[` and people or days with `@`, check spelling with the system's dictionaries, sort tables, and export a document as one HTML file with its local pictures. READMEs show as on GitHub, with their badges, GIFs and videos ([details](docs/guide.md#writing-markdown)).
- **[Flit code search](#flit-code-search).** Plain text or regular expressions across local, SSH and container code. The index updates as you or an AI assistant edit.
- **Terminal.** Fast, built on libghostty, the core of [Ghostty](https://github.com/ghostty-org/ghostty). On any side of the window, with tabs, and panes you split and drag where you want them. Shells can keep running in the background after you close the app, and one page shows the terminals of every repository with the coding agents in them. Its design follows [herdr](https://github.com/herdrdev/herdr), whose way of working fits everyday development so well that we did not want to invent another. What an agent is doing is told by herdr's own rules, which are under the Apache License 2.0 ([notices](THIRD_PARTY_NOTICES.md)).
- **Terminals that come back.** After a restart, your tabs, splits and folders return, and coding agents go on with their conversation. A shell on an SSH host with Python 3 outlives a lost connection: lazygitGo connects again and shows what you missed. Closed something by mistake? Up to 48 earlier layouts are kept.
- **Hands on the keyboard.** A copy mode with the keys of vi, and a tmux-like prefix key if you turn one on. You choose the keys that follow it.
- **SSH and containers.** Work in a folder on a remote Linux host or in a running Docker or Podman container, with no extra service to install there ([details](docs/guide.md#repositories-in-containers)).
- **WSL on Windows.** Git runs inside the distribution, with its own identity, keys and hooks ([details](docs/guide.md#repositories-inside-wsl)).
- **Jujutsu.** Open `.jj` and colocated repositories: describe, commit, rebase, squash, split, absorb and push bookmarks ([limits over SSH](docs/guide.md#jj-repositories)).

### Part of your desktop

- **System notifications.** Know when a long action ends, somebody asks for your review or your checks finish. Meanwhile the Dock or taskbar shows progress and the computer stays awake.
- **Links.** A `lazygitgo://` link on a web page or in a chat opens a repository, branch, commit, pull request or issue in the app ([format](docs/guide.md#open-a-repository-from-a-link)).
- **Always at hand.** Show or hide the window with a global shortcut, and open the app when you log in.
- **After sleep.** SSH and container connections that were lost are made again, and your drafts stay.
- **Settings to go.** Export your preferences to a file without passwords or tokens. An import shows what changes and can be undone.

### Make it yours

- **Command Palette and keys.** Reach every action, branch, commit, file and setting from one box, rebind the keys and add commands of your own.
- **Themes.** More than 30 light and dark ones, or one of your own. Set the accent color, fonts, corners, shadows and the space between panels too.
- **Background effects.** Fourteen animated scenes behind the window: space to drift or fly through, rain, snow that piles up, cherry blossom, falling leaves, bubbles, fireflies, sky lanterns, an aurora, a sky that follows the hour and the weather, an ink landscape, a medieval country, power lines and fireworks.
- **Your own picture.** Put a PNG, JPEG, GIF, WebP or BMP behind Home, and behind open repositories too.
- **Panels that let it through.** Choose how strongly the picture shows and how solid Home's panels are, down to fully clear. One button leaves only the background on screen.
- **Effects of your own.** Write a small shader in the built-in editor with a live preview, or copy a prompt and let an AI write it. It is checked before it runs, for code that would hold up the graphics card and for quick flashing, and cannot read files or use the network ([details](docs/guide.md#your-own-background-effects)).
- **A tidy Home.** Move repositories you would rather not show to **More**, a folded row at the end of the recent list.
- **Seven languages.** English, 简体中文, 繁體中文, 日本語, 한국어, Español and Français.

The [guide](docs/guide.md) explains the workflows in detail.

## Built for AI-assisted work

When an AI writes part of your code, the Git client is where you check it, reshape it and take it back. lazygitGo has no built-in model and sends your code to no AI service.

- **Give it room.** Start an agent in a worktree of its own, with `.env` copied and your setup command run.
- **Pick up where it was.** Claude Code, Codex, OpenCode, Pi and Grok return to the same conversation after a restart. Copilot, Cursor, Droid, Qwen Code and others do too, once you install a small hook from the settings ([details](docs/guide.md#conversations-of-other-agents)).
- **Let agents work together.** With the `lazygitgo` command, an agent or a script can split the terminal, start another agent, give it a task and read its answer. A skill you can install teaches them how ([commands](docs/guide.md#let-scripts-and-agents-use-the-terminals)).
- **Check it.** Tick off files as you review them; a file that changes again loses its tick. Search only the added or removed lines.
- **Talk about it.** Copy a reference such as `src/app.go:12-20`, a selection, a function or a file's changes, ready to paste to an assistant.
- **Take it back.** Discard single lines, hunks or files. The Safety Journal keeps a copy of what you discard for 7 days.

| Hooks | |
| --- | --- |
| **When** | Before a push, a commit or a branch deletion: notify, ask first or block |
| **Built-in checks** | About twenty: secrets and key files, conflict markers, large files, `wip` commits, message format, protected branches and more |
| **Your own rules** | A regex, globs, words, an expression (`total > 20 && !newBranch`) or your own command, such as a linter or test run |
| **Written by AI** | *Copy AI prompt*, paste the returned JSON into *Import hooks*, then **Test hooks** on the current branch |
| **Outside the app** | Install them as Git hooks so scripts and agents are checked too. `--no-verify` still skips them, so protect important branches on the server |

## Performance

On the Linux kernel’s 1.53 million commits, the first read of 300 commits in Graph order on Windows dropped from 1.09 s to **306 ms**, a **72% reduction**. In the MyGo UI test, the Overview commit list was ready in **471 ms**, down from 581 ms (median of three runs, excluding app startup).

The machines used an Apple M3 Pro and an AMD Ryzen 7 9800X3D. Windows timings come from the second of two runs at `e1f12a2a`. Except for the first Graph read, timings are warm-cache medians of five samples. The Graph optimization requires Git 2.41 or later and a commit-graph file.

| | macOS | Windows |
| --- | ---: | ---: |
| Open the repository | 25 ms | 119 ms |
| Load the first 300 commits | 31 ms | 56 ms |
| Scroll to the next 300 commits | 31 ms | 57 ms |
| Load the newest commit, its files and first diff | 165 ms | 234 ms |
| First read of 300 commits in Graph order | 726 ms | **306 ms** |
| Memory with the repository open | 96 MB | 79 MB |
| Memory after scrolling through 851,200 commits | 142 MB | 118 MB |

Table timings run until the data is ready to show and leave out drawing the window. Memory is that of the lazygitGo process, without the `git` processes it starts. The two machines ran different versions and kernel commits, so the columns do not compare the systems alone. [Method and other measurements](docs/performance.md#opening-a-very-large-repository)

### Flit code search

**Flit** is lazygitGo’s own search engine, written in Go and kept in [a repository of its own](https://github.com/FleetingEcho/flit). [How Flit works](docs/flit.md)

| All results in the same kernel | macOS | Windows |
| --- | ---: | ---: |
| `spin_lock_irqsave` (16,000 matches) | 71 ms | 207 ms |
| `properties`, ignoring case (39,000 matches) | 249 ms | 456 ms |
| `内存管理` | 12 ms | 18 ms |
| `static .*_probe\(`, a regular expression | 259 ms | 462 ms |
| A word in 2 GiB of logs | 25 ms | 36 ms |
| Build the kernel's index (about 120 MB) | 12.7 s | 19.3 s |

[Every query, large files and method](docs/performance.md#flit-code-search)

## Install

Download the package for your system from the [releases page](https://github.com/FleetingEcho/lazygitGo/releases). Without [Git](https://git-scm.com/) on the computer, Home helps you install it, set your name and email, and connect an account ([details](docs/guide.md#set-up-git)). For Jujutsu repositories, also install [jj](https://github.com/jj-vcs/jj).

| System | Needs | Package |
| --- | --- | --- |
| macOS | macOS 13 or later | `.dmg`: `-arm64` for Apple silicon, `-amd64` for Intel, or the one with no suffix for both (about twice the size) |
| Windows (AMD64, ARM64) | Windows 10 or 11 | setup executable |
| Linux (AMD64, ARM64) | GTK 4.14 or later, as in Ubuntu 24.04, Debian 13 or Fedora 40 | `.deb` (`sudo apt install ./lazygitgo_*.deb`) or archive |

**From a terminal.** A script can do it instead. It checks the download and installs for your user, without administrator rights. On macOS the app then opens without the prompt described below.

```sh
# macOS and Linux
curl -fsSL https://github.com/FleetingEcho/lazygitGo/releases/latest/download/install.sh | sh
```

```powershell
# Windows
irm https://github.com/FleetingEcho/lazygitGo/releases/latest/download/install.ps1 | iex
```

**macOS first launch.** The app is not yet notarized, so macOS may say it cannot be verified or is damaged. It is not damaged. Drag it to Applications, then choose **Open Anyway** in **System Settings → Privacy & Security**, or run `xattr -cr /Applications/lazygitGo.app` once. A build you make yourself shows no prompt: see [Build from source](#build-from-source).

Then open a local repository, choose **SSH or Docker** for a remote Linux one or one in a Docker or Podman container ([details](docs/guide.md#repositories-in-containers)), or **Clone** on Home. On Windows, a repository inside WSL opens like any local folder, from its `\\wsl.localhost\...` path ([details](docs/guide.md#repositories-inside-wsl)). From a terminal, `lazygitgo .` opens a folder in the running window ([details](docs/guide.md#open-a-repository-from-the-terminal)). Home and `lazygitgo` also take addresses such as `ssh://user@host/path`, `docker://container/path` and `wsl://Ubuntu/path`.

**Updates.** The app checks for new versions and, once you agree, downloads and installs the signed update. A `.deb` install is updated through APT after its checksum is verified. See **Settings → Updates**.

> **Compatibility.** Verification is tied to the Git and SSH versions in its logs. **Git 2.32 has not been verified.** See [version and capability evidence](docs/verification.md#version-and-capability-evidence).

## Keyboard first

Press `?` for help on the current panel and `F1` for the searchable shortcut reference. Uppercase means **Shift + letter**. Git keys follow the focused panel, and text fields keep normal typing.

| Keys | Action |
| --- | --- |
| `Ctrl/Cmd+Shift+P` | Command Palette. Start with `@` for branches, `#` for commits, `/` for files, `^` for a file's history, `%` for pull requests, `~` for recent repositories, `,` for settings or `!` for a shell command |
| `Ctrl/Cmd+P` | Find a file from any page |
| `Ctrl/Cmd+Shift+F` | Search contents in Editor |
| `Space` | Stage or unstage, including selected diff lines |
| `c` / `Ctrl+Enter` | Compose in the commit form / submit a commit |
| `p` / `P` | Pull / push |
| `z` / `Z` | Undo / redo eligible operations |
| ``Ctrl+` `` | Show or hide the terminal |
| `Ctrl+Shift+Space` | Copy mode in the terminal |

[All shortcuts →](docs/guide.md#keyboard)

## Safety by design

- Consequential actions explain themselves and ask first. Force push uses a lease.
- History edits and recovery use **compare-and-swap** checks, so a stale view is refused instead of overwriting newer work.
- The **Safety Journal** saves staging, discarded lines and files, hard resets and Continue, Skip or Abort by default. **Full** adds a recovery point before most actions, which can be slow in large repositories.
- The **command log** (`Ctrl+L`) lists every Git command the app ran, with its output.
- Hooks, custom commands, formatters, bisect tests and worktree setup are **trusted local commands, not a sandbox**. Nothing runs unless you configure it.
- Tokens stay in the system keychain. Crash logs stay on your computer; **Export diagnostics** saves a report that you can read before you share it. **Report a problem** fills in a GitHub issue that you look over first.

Details: [operation recovery and history](docs/guide.md#operation-recovery-history-and-assisted-review).

## Documentation

The app carries its own searchable documentation, in every interface language: the compass button in the status bar.

| | |
| --- | --- |
| [Guide](docs/guide.md) | Common workflows, Command Palette, Overview, recovery, shortcuts, development |
| [How Flit works](docs/flit.md) | What the code search indexes, how a query runs and its limits |
| [Recovery](docs/operation-recovery.md) | Restore points, their checks and what cannot be undone |
| [Verification](docs/verification.md) | CI matrix, tested Git versions and their limits |
| [Performance](docs/performance.md) | Large-repository refresh behaviour and measurements |
| [Release notes](docs/releases/) | What changed in each version |

More on this page: [lazygitGo and Lazygit](#lazygitgo-and-lazygit) · [Git client comparison](#git-client-comparison) · [Platform support](#platform-support) · [Shortcuts](#keyboard-first)

## Build from source

Requires Go **1.27.5** and Git. On Linux, packages need GTK 4.14 or later and AppIndicator.

```sh
git clone https://github.com/FleetingEcho/lazygitGo.git
cd lazygitGo
```

**Windows** — Double-click [make.cmd](make.cmd) in the repository root to start development mode, or use PowerShell or Command Prompt. The first run downloads Go dependencies. Keep the terminal open for live reload.

```powershell
.\make.cmd
.\make.cmd help
.\make.cmd build
.\make.cmd test PKG=./internal/app RUN=Theme
```

**macOS and Linux** — Run `make` for live reload, `make help` to list commands and `make build` to build into `build/`.

Windows supports [the same targets](docs/guide.md#development-shortcuts) without installing Make. Replace `make` with `.\make.cmd`, including for `test` to test changed packages. Before opening a pull request, run `.\make.cmd check test` on Windows or `make check test` on macOS and Linux, and read [Contributing](CONTRIBUTING.md).

You can also use `go tool mygo dev` and `go tool mygo build` on all platforms, after `go run ./scripts/containerhelper` (the helper embedded for containers). Use `go tool mygo build -platform windows/amd64` for a Windows AMD64 installer.

New UI strings go through `tr(...)` and need a translation in every catalog under `internal/app/i18n/`. See [Development](docs/guide.md#development) and [Publishing signed updates](docs/guide.md#publishing-signed-updates).

**Architecture in brief:** the app is written in Go. [MyGo](https://github.com/egoist/mygo) renders the native UI, and Lazygit provides the Git command layer. Views schedule work and display repository snapshots, and MyGo's headless tester drives clicks, typing, focus and layout in tests.

## Thanks

Great thanks to these open source projects: [MyGo](https://github.com/egoist/mygo), [Lazygit](https://github.com/jesseduffield/lazygit), [Ghostty](https://github.com/ghostty-org/ghostty) and [herdr](https://github.com/herdrdev/herdr).

---

<p align="center">
  <a href="LICENSE">MIT License</a> · Built with <a href="https://github.com/egoist/mygo">MyGo</a> and <a href="https://github.com/jesseduffield/lazygit">Lazygit</a> · <a href="THIRD_PARTY_NOTICES.md">Third-party notices</a> ·
  <a href="https://github.com/FleetingEcho/lazygitGo/issues">Report an issue</a>
</p>
