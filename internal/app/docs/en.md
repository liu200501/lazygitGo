## Highlights

The features worth remembering. The later chapters have the details.

### The history of just these lines

In the **Editor**, select a few lines, right-click and choose **History of these lines**: only the commits that changed them, each with its change. It answers "why is this code like this" faster than blaming the whole file.

### Stage and discard by line

Click line numbers in a diff to stage, discard or copy just those lines, so two unrelated edits become two clean commits.

### Edit inside the diff

Spot a problem while reviewing? Fix it right there and press `Cmd/Ctrl+S`.

### Know about conflicts before merging

The merge dialog lists the files that would conflict, without touching the working tree.

### Committed on the wrong branch

Right-click the current branch, **Move unpushed commits to new branch**.

### Undo mistakes

`z` undoes and `Z` redoes. With the **Safety Journal** on, discards, resets and rebases keep restore points.

### One palette for everything

`Cmd/Ctrl+Shift+P` finds commands, branches, commits, files and repositories.

### Search the changed code

**Search code changes** finds the commit that added or removed some code.

### Custom patches

Lift files, hunks or lines out of any old commit, without rewriting history.

### Secrets and huge files are stopped

A private key, token, `.env` or a file over 10 MB is pointed out before you commit.

### Several things at once

**Worktrees** check out branches side by side; **Agent tasks** give each coding agent its own.

### Git and jj

jj repositories work too; colocated ones switch between jj and Git from the title bar.

## Getting started

lazygitGo is a desktop Git client: history, diffs and conflicts are visual, and everything still works from the keyboard. Git must be installed.

### Open a repository

| To | Do this |
| --- | --- |
| Open a local repository | **Browse folder** on Home, or pick a recent one |
| Open another tab | `Cmd/Ctrl+T` |
| Clone a remote | **Clone repository** on Home, or press `C` |
| Open a plain folder | Open it like a repository. It opens in the **Editor** and offers **Initialize Git**; nothing is created unless you accept |
| Work on a remote Linux host | **Open SSH** on Home, then choose or edit a profile |
| Watch several repositories | **Overview** on Home |
| Open from a system terminal | `lazygitGo .` or `lazygitGo "path/to/repository"` |

**Resume my workspace** in **Settings → Behavior** reopens each repository on its last page, with its filters, selection and scroll position.

On macOS, if the `lazygitGo` command is missing, run **Install the lazygitGo terminal command** from the Command Palette.

### Three entry points worth remembering

1. **Command Palette** `Cmd/Ctrl+Shift+P`: nearly every action is here.
2. **Context menus** (keyboard: `Shift+F10`): files, commits and branches each have their own.
3. **Shortcut list** `F1`: complete and searchable. `?` shows the current page only.

## The window

### Title bar

The repository name, branch and state, with the Command Palette, Fetch, Pull, Push, refresh, external editor, theme and settings buttons. Without a remote, Pull and Push are disabled; add one under the remotes on the Branches page.

### Sidebar

Switches between Overview, Editor, Changes, History, Graph, Branches, Stash, Tags, Worktrees, Submodules, Reflog, Compare refs and Pull Request.

- Keys `1`–`9` and `0` jump between them.
- Choose which pages show in **Settings → Workspace → Workspace sections**. **Agent tasks** is hidden by default.

### Status bar

- Left: a repository folder badge; click to copy the path. A deep path is shortened, and hovering it shows all of it. A failed action shows one line here; click it for the full output.
- Right: resource use and running work, then terminal, activity and recovery, Git host settings, keyboard shortcuts, documentation (the compass) and the command log.

Right-click the status bar to hide or restore its buttons.

### Tabs

One tab per repository. `Cmd/Ctrl+W` closes it, `Ctrl+Tab` / `Ctrl+Shift+Tab` switch.

## Command Palette and keys

### Command Palette

Press `Cmd/Ctrl+Shift+P`, type, and press `Enter`. A destructive command only opens its confirmation. `Ctrl+B` pins a command.

Start with a symbol to search something else:

| Prefix | Searches |
| --- | --- |
| `>` | Commands only |
| `@` | Local and remote branches; Enter checks out |
| `#` | Commits by message, hash, author, branch and path, for example `#fix by:alice branch:main` |
| `/` | Changed files and files the editor has indexed |
| `~` | Recent repositories |
| `!` | A shell command run in the repository root |

### Keys that work widely

| Keys | Action |
| --- | --- |
| `p` / `P` | Pull / push |
| `z` / `Z` | Undo / redo (Git repositories) |
| `F5` | Refresh |
| `j` / `k` or arrows | Move in a list |
| `/` | Search the current list |
| `Tab` / `F6` | Move between controls / panels |
| `Ctrl+,` | Settings |
| `Ctrl+L` | Command log |
| `:` | Run a one-off command |
| `Esc` | Close or go back |

Uppercase means **Shift + letter**. Keys follow the focused panel. Change them in **Settings → Commands** and the shortcut list.

## Committing changes

Open **Changes**. Files are listed as staged and unstaged, with the diff beside them.

### The basic flow

1. `Space` stages or unstages the chosen file, `a` stages all.
2. `c` opens the commit form.
3. `Ctrl+Enter` commits; `A` amends the last commit with what is staged.
4. `P` pushes.

### Commit only some lines

Click line numbers in the diff (Shift-click for a range), then **Stage**. Or press `m` for **Select changes** to work hunk by hunk or line by line: stage, discard (after confirmation) or copy as a patch.

### Edit in the diff

Click the code on the new side of an unstaged diff and type. `Cmd/Ctrl+S` saves, `Esc` leaves editing.

### Other actions

| Keys | Action |
| --- | --- |
| `d` | Discard the file's changes |
| `s` | Stash changes |
| `i` / `I` | Add to `.gitignore` / exclude locally |
| `b` | Blame |
| `e` | Open in the built-in editor |
| `y` / `Y` | Copy relative / absolute path |
| `r` / `R` | Mark reviewed / next unreviewed |
| `Alt+J` / `Alt+K` | Next / previous changed file |
| `Ctrl+I` / `M` | Apply a patch file / mailbox patch |

Checking several files brings up the batch bar.

If the staged changes look like a key or token, include `.env`, or a file over 10 MB, you are asked before the commit.

## History and graph

- **History**: the commits of the current branch, with their files and diffs.
- **Graph**: the branch graph, for the current branch or all branches.

The files you open stay as tabs above the diff: a click previews a file, a double click keeps it. **Zen mode**, the button at the top right of a diff, shows the diff on its own in a large window. Turn off **Settings → Behavior → Show tabs above diffs** for more room.

The filter takes message, author, branch and path; keep the ones you repeat under **Saved filters**. **Search code changes** searches the changed code itself.

### Rewrite history

Select a commit and press a key, or use its context menu. Each action is confirmed first.

| Keys | Action |
| --- | --- |
| `r` | Reword |
| `e` | Pause on this commit to edit it, then **Continue** |
| `s` / `f` | Squash / fixup into the older commit |
| `F` / `S` | Create a fixup commit / apply fixups |
| `d` | Drop |
| `Ctrl+J` / `Ctrl+K` | Reorder |
| `t` | Revert |
| `C` then `V` | Copy commits, then cherry-pick on the target branch |
| `n` / `T` | Branch / tag from here |
| `Space` | Check out this commit |
| `y` | Copy the hash |

Select several with checkboxes or `Ctrl+Space`, then use **Batch actions**. Rewrites need consecutive commits on the current branch.

### Bisect

Right-click a bad commit to start, naming a good revision. Mark each tested commit **Good** (`g`), **Bad** (`b`) or **Skip** (`k`); `R` resets.

Or let a command do the testing: enter it under **Test command** and press **Run tests**. Exit 0 means good, 1–124 bad, 125 skip, and anything else stops. It runs in the repository root on each checkout, so use only commands you trust.

### Custom Patch

`Ctrl+B` on a commit or historical file adds it to the basket. `B` reviews it; then export it, apply it to the working tree or send it to another worktree. History is not rewritten.

### Compare two revisions

Open **Compare refs** (or press `W`) and choose two branches, tags or commits.

### File and line history

File context menus offer history and blame. In the editor, select lines, right-click and choose **History of these lines**.

## Branches, remotes and tags

### Branches

| Keys | Action |
| --- | --- |
| `Space` | Check out |
| `n` | New branch |
| `M` | Merge into current |
| `r` | Rebase current onto it |
| `f` / `F` | Fast-forward / force checkout |
| `R` | Rename |
| `d` | Delete |
| `u` | Unset upstream |
| `Shift+G` | Open its pull request in the browser |

A merge can be default, fast-forward only, merge commit or squash. Before you confirm, the dialog says whether a fast-forward is possible and which files would conflict (Git 2.38 or newer).

Also in a branch's menu:

- **Move unpushed commits to new branch** (current branch) fixes "I committed on the wrong branch".
- **Rebase onto latest (with backup)** (current branch) updates it from its base and keeps a backup.
- **Backup** copies a branch under a new name without switching to it.

At the top of the list, **Select multiple branches** deletes several local or remote branches at once, **Sync stack** previews and updates stacked branches together, and **Delete stale branches** appears when an upstream is gone.

### Remotes

On the **Remote** heading of the Branches page, one button adds a remote and `⋯` fetches, edits, opens or removes each one.

On a remote branch, `Space` asks and then checks out a detached HEAD; for a local branch use **Fetch and checkout** in its menu. `u` sets it as the upstream.

The app fetches in the background while idle; set the interval and pruning in **Settings → Behavior**.

### Tags

`n` creates, `d` deletes, `P` pushes the chosen tag, `A` pushes all. Several tags can be selected.

## Stash, worktrees and submodules

### Stash

Press `s` in Changes. On the **Stash** page: `Space` applies, `g` pops, `d` drops, `r` renames.

### Worktrees

Several checkouts of one repository, for working on branches side by side.

`n` new, `Space` open, `e` external editor, `t` terminal, `m` move, `l` lock, `r` repair, `p` prune, `d` remove, `Shift+D` force remove (confirmed separately; check the path and uncommitted changes).

**Send file to worktree** copies a change to another worktree. Conflicts are checked before anything is written.

### Submodules

`n` adds, `u` updates, `d` deletes.

## Resolving conflicts

When a merge, rebase or cherry-pick conflicts:

1. Open the conflicted file in **Changes**.
2. For each hunk take current, incoming or both, compare with the base, or edit the result.
3. Stage each resolved file.
4. Press **Continue**, or **Abort** to give up.

| Keys | Action |
| --- | --- |
| `F7` / `Shift+F7` | Next / previous conflict |
| `Alt+1` / `Alt+2` | Keep current / ancestor |
| `Alt+3` / `Alt+4` | Keep incoming / both |
| `Alt+Z` | Undo the last choice |

Choose icons, labels or guided mode in **Settings → Behavior**.

## Undo and recovery

- **Undo / redo**: `z` / `Z` for the latest eligible Git operation. In a jj repository use **Undo** and **Redo** in the **Operation log**.
- **Reflog**: see earlier states; create a branch, check out or reset from them.
- **Safety Journal**: restore points around commits, merges, discards, resets and more, each undoable. It is off by default; turn it on from **Activity & recovery** or Settings.

Undo refuses when the repository has changed since, so newer work is not overwritten.

The **command log** (`Ctrl+L`) records every Git command and its output. The **Activity Center** (`Cmd/Ctrl+Shift+A`) gathers commands, tasks and notices from all repositories.

## Pull requests

GitHub, GitLab, Bitbucket and Gitea / Forgejo, self-hosted servers included.

1. Open **Git hosting settings** in the status bar and enter the server, project and token. Tokens are kept in the system keychain. GitHub and GitLab can reuse your `gh` / `glab` login.
2. Open **Pull Request** in the sidebar to filter requests and read their discussions, diffs and checks.
3. `Shift+G` on a branch opens its request in the browser.

In the app, requests are mainly for reading and review.

## Jujutsu (jj)

Both `.jj`-only repositories and colocated ones with `.git` work. Install jj first.

### Switch between jj and Git

The **Jujutsu-repo** badge in the title bar shows jj is in use. In a colocated repository, choose **Open with Git** from the badge; it becomes **Git-repo**, which switches back. The choice is remembered per repository. A `.jj`-only repository always uses jj.

### Everyday work

- **Changes** shows the working-copy commit `@`; there is no staging area. **Describe** edits the description, **Commit** finishes the change and starts a new one.
- **Select changes** above a diff moves hunks or lines into the parent, splits them into a new change or discards them.
- **Rewrite change** in a commit's menu: rebase, squash, split, abandon, duplicate, absorb and more.
- **Bookmarks** replaces Branches and **Operation log** replaces Reflog, with undo and redo.
- To publish, create or move a bookmark, choose **Push bookmark**, and confirm the dry-run output.

The badge menu also manages workspaces, sparse paths and jj diagnostics. To add jj to a Git repository, run **Set up jj here** from the Command Palette.

## Editor and search

### Editor

- `Cmd/Ctrl+P` quick open, `Cmd/Ctrl+S` save, `Cmd/Ctrl+W` close the file tab.
- Syntax highlighting, language servers (**Settings → LSP**), blame, Markdown preview and editing.
- Right-click the file tree to create, rename or delete; drag to move.
- Right-click code for **Format Document**; `Cmd/Ctrl+Alt+C` copies a line reference.

### Search the workspace

`Cmd/Ctrl+Shift+F` in the editor, with case, whole word, regular expression and folder filters. Local repositories are indexed with Zoekt by default; turn it off or exclude folders in **Settings → Editor**.

## Terminal and SSH

### Terminal

`` Ctrl+` `` or the status bar button. Dock it bottom, left, right or top; use tabs and splits; `Ctrl+F` searches inside. Shells keep running while it is hidden.

### SSH workspaces

Add a profile with **Open SSH** on Home: ssh-agent, private key or password. Git, files, search and terminals run on the remote host. A new host key must be confirmed.

## Agent tasks

Give each coding agent its own worktree.

1. Show **Agent tasks** in **Settings → Workspace → Workspace sections**.
2. `n` creates a task, `r` launches or resumes it, `o` opens its worktree.
3. Review the changes in the app.

A local CLI and RPC are available for automation.

## Overview

### Repository overview

The first sidebar page answers "what needs doing": pending items, working tree state, contributors, commit heat map, code changes and branch health (merged, stale, far behind).

### Several repositories

**Overview** on Home shows recent commits of several repositories together. It only reads; nothing is changed or fetched.

## Settings

Press `Ctrl+,` or use the title bar button.

| Page | Contents |
| --- | --- |
| Appearance | Theme, accent, interface language, Home background |
| Typography | Fonts, sizes, spacing, radius |
| Behavior | Diff display, background fetch, shortcuts |
| Editor | Built-in or external editor |
| LSP | Language servers |
| Workspace | Pages and their order, toolbar buttons, terminal position, start page |
| Cache | Search indexes and avatars |
| Commands | Custom commands |
| SSH profiles | SSH connections |
| Updates | Version and updates |

**Custom commands** expand `{{branch}}`, `{{commit}}`, `{{file}}`, `{{root}}` and more, and can have shortcuts.

If a very large repository is slow, run **Optimize repository performance** from the Command Palette.

## Common questions

**An action failed. Why?** Click the red line in the status bar, or open the command log with `Ctrl+L`.

**A shortcut does nothing?** Check that no text field has focus, press `?` to see the panel's keys, and check shortcuts are on in Settings.

**A page or button is gone?** Restore it in **Settings → Workspace**; status bar buttons also by right-click.

**The Pull Request page asks for setup?** Nothing is broken; configure a Git hosting account.

**macOS says the app is damaged?** It is not notarized yet. Move it to Applications, then choose **Open Anyway** in **System Settings → Privacy & Security**.
