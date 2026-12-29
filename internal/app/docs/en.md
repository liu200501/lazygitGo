## Highlights

The features worth remembering. The later chapters have the details.

### The history of just these lines

Select lines in the **Editor**, right-click and choose **History of these lines**, or run **Search line history** from the Command Palette and pick a file and lines, or paste `path/to/file.go:12-30`. You get only the commits that changed those lines, each with its change. It answers "why is this code like this" faster than blaming the whole file.

### Search file history

Run **Search file history** from the Command Palette, or type `^` in it, and choose a file: every commit that changed it, each with its diff, also from before it was renamed.

### Search the changed code

**Search code changes** finds the commits that added, changed or removed a piece of code. Paste one line or several; differences in whitespace are ignored unless you ask otherwise, and you can limit the search to a path, which is followed back through renames.

### Stage and discard by line

Click line numbers in a diff to stage, discard or copy just those lines, so two unrelated edits become two clean commits.

### Edit inside the diff

Spot a problem while reviewing? Fix it right there and press `Cmd/Ctrl+S`.

### Know about conflicts before merging

The merge dialog lists the files that would conflict, without touching the working tree.

### Committed on the wrong branch

Right-click the current branch, **Move unpushed commits to new branch**.

### Undo mistakes

`z` undoes and `Z` redoes. The **Safety Journal** also keeps discarded lines and files and the state before a hard reset.

### One palette for everything

`Cmd/Ctrl+Shift+P` finds commands, branches, commits, files and repositories.

### Custom patches

Lift files, hunks or lines out of any old commit, without rewriting history.

### Secrets and huge files are stopped

A private key, token, `.env` or a file over 10 MB is pointed out before you commit.

### Several things at once

**Worktrees** check out branches side by side.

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
| Keep a repository out of sight | On Home, open the `…` menu of its row and choose **Move to More**, or check several and move them together. They go under **More**, a folded row at the end of the list. While it is folded, the count, the filter, the command palette, the tray and the lists of repositories to add leave them out. More folds again when you open a repository from it. **Move back to the list** undoes it. This hides names from view; it does not protect the folders. |
| Open a plain folder | Open it like a repository. It opens in the **Editor** and offers **Initialize Git**; nothing is created unless you accept |
| Work on a remote Linux host | **SSH or Docker** on Home, then choose or edit a profile |
| Watch several repositories | **Workbench** on Home |
| Open from a system terminal | `lazygitgo .` or `lazygitgo "path/to/repository"` |

**Resume my workspace** in **Settings → Behavior** reopens the repositories that were open when the app starts, and each one on its last page, with its filters, selection and scroll position. It is on by default. Pane sizes and folds are always remembered.

On macOS, if the `lazygitgo` command is missing, run **Install the lazygitGo terminal command** from the Command Palette.

### Three entry points worth remembering

1. **Command Palette** `Cmd/Ctrl+Shift+P`: nearly every action is here.
2. **Context menus** (keyboard: `Shift+F10`): files, commits and branches each have their own.
3. **Shortcut list** `F1`: complete and searchable. `?` shows the current page only.

## The window

### Title bar

The repository name, branch and state, with the Command Palette, Fetch, Pull, Push, refresh, external editor, theme and settings buttons. Without a remote, Pull and Push are disabled; add one under the remotes on the Branches page.

### Sidebar

Switches between Overview, Editor, Changes, History, Graph, Branches, Stash, Tags, Worktrees, Submodules, Reflog, Safety Journal, Compare refs, Pull Request, Issues and Terminal.

- Keys `1`–`9` and `0` jump between them.
- Choose which pages show in **Settings → Workspace → Workspace sections**.

### Status bar

- Left: a repository folder badge; click to copy the path. A deep path is shortened, and hovering it shows all of it. A failed action shows one line here; click it for the full output.
- Right: resource use and running work, then terminal, activity and recovery, Git host settings, keyboard shortcuts, documentation (the compass) and the command log. Click the memory figure for details, with CPU and GPU memory listed apart. **Status bar refresh** there is **Follow activity** (less memory when idle) or **Live**.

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
| `^` | Files, to open their history |
| `%` | Pull and merge requests loaded on the Pull Request page |
| `~` | Recent repositories |
| `,` | Settings, by name |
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
| `;` | Show a letter on every button and panel; press it to move the focus there. `;1` sidebar, `;2` list, `;3` details, `;4` content, `;5` toolbar. `Ctrl+;` works while typing |
| `Enter` / `Y` | Answer a question. One that can lose work takes `Y`; `Enter` stays on Cancel |
| `t` | In a diff: switch between staged and unstaged |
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

The `⋯` menu of Changes groups everything else: **Commit**, **Stash**, **Patches and downloads**, **Clean up and discard** and **Sections and files**.

If the staged changes look like a key or token, include `.env`, or a file over 10 MB, you are asked before the commit.

### The right name and email

Open **Settings → Git identities** to give a folder (`~/work`) or a server (`gitlab.com`, `gitlab.com/team`) its own name, email and signing key. The rules are saved in your own Git configuration after you review the lines, so the terminal follows them too. Server rules need Git 2.36 or newer. SSH keys are not changed.

Click your name at the bottom of the sidebar to see who this repository commits as and why, or to choose another identity for it alone. If the email does not fit the repository's server, a notice above the commit message offers the right one.

### Absorb staged changes

Fixing something an earlier commit got wrong? Stage the fix, then choose **Absorb staged changes** under **⋯ → Commit** or from the Command Palette. A preview shows the commit that last touched each hunk's lines; you can send a hunk to a newer commit or keep it staged. Only unpushed commits are offered unless you tick **Include pushed commits (needs a force push)**. Files on disk are not changed, and Undo takes it back.

### Split changes into several commits

Did several things at once? Choose **Split into several commits** under **⋯ → Commit** or from the Command Palette. Files are grouped by their names and by what was committed together before. Move files between the commits, join, reorder or leave some out, write the messages, then make them all at once. If anything is staged, only that is divided. A file always goes into one commit as a whole.

### Fold a diff by function

The **Fold diffs by function** button above a diff shows each changed function as one line with its name and line counts. Click a line to read its changes. It works for common languages; changes outside a function stay visible.

## History and graph

- **History**: the commits of the current branch, with their files and diffs.
- **Graph**: the branch graph, for the current branch or all branches.

The files you open stay as tabs above the diff: a click previews a file, a double click keeps it. **Zen mode**, the button at the top right of a diff, shows the diff on its own in a large window. Turn off **Settings → Behavior → Show tabs above diffs** for more room.

Commit types such as `feat:` and `fix:` show as colored tags. If your team writes titles its own way, add your own tags under **Settings → Behavior → Custom commit tags → Manage commit tags**: set what the titles start with, such as `MR!`, then write the tag and choose its color. The start, text and color of the recognized types can be changed there too. Each tag has a switch to turn it off.

The filter takes message, author, branch and path; keep the ones you repeat under **Saved filters**. **Search code changes** searches the changed code itself.

**Search code changes** ignores whitespace by default (turn **Ignore whitespace** off to match exactly), takes several pasted lines, and with a path follows the file back through renames. Files in UTF-16 and legacy encodings are searched too. A filtered commit list holds at most 100,000 rows. Past that, **Load newer** and **Back to newest** appear.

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


**Change dates**: in the context menu, or in **Batch actions** for a run. Move the dates by an amount (`+2h`, `-1d 3h`), set one time, or spread the run out at a fixed gap. You choose the author date, the committer date or both. Before anything changes you see what it disturbs: commits above get new hashes, a branch that is already pushed needs a force push, tags and other branches stay on the old commits, and signatures are lost.
### Bisect

Right-click a bad commit to start, naming a good revision. Mark each tested commit **Good** (`g`), **Bad** (`b`) or **Skip** (`k`); `R` resets.

Or let a command do the testing: enter it under **Test command** and press **Run tests**. Exit 0 means good, 1–124 bad, 125 skip, and anything else stops. It runs in the repository root on each checkout, so use only commands you trust.

### Custom Patch

`Ctrl+B` on a commit or historical file adds it to the basket. `B` reviews it; then export it, apply it to the working tree or send it to another worktree. History is not rewritten.

### Compare two revisions

Open **Compare refs** (or press `W`) and choose two branches, tags or commits.

The fields list the refs you used last, and find commits by title. **Working tree** compares your files as they are now, uncommitted changes included. Mark a file reviewed with the eye button: the mark stays until that file changes. **Picked** marks a commit whose change the other side already has. The filter button above the commits searches one side by message, author, path and date.

### File and line history

File context menus offer history and blame. In the editor, select lines, right-click and choose **History of these lines**.

**Function history** in the editor's context menu shows the commits that changed the function around the cursor, with no need to select its lines. In a line history, **Before move** marks a commit that changed the code before it was moved or copied here, and **Possibly related** one that blame names for only a line or two. Blame skips the commits listed in `.git-blame-ignore-revs`.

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

**New branch** lets you choose the branch to start from and then checks the new one out. Clear **Check out the new branch** to create it and stay where you are.

A merge can be default, fast-forward only, merge commit or squash. Before you confirm, the dialog says whether a fast-forward is possible and which files would conflict (Git 2.38 or newer).

Also in a branch's menu:

- **Move unpushed commits to new branch** (current branch) fixes "I committed on the wrong branch".
- **Rebase onto latest (with backup)** (current branch) updates it from its base and keeps a backup.
- **Backup** copies a branch under a new name without switching to it.

At the top of the list, **Select multiple branches** deletes several local or remote branches at once, **Sync stack** previews and updates stacked branches together, and **Delete stale branches** appears when an upstream is gone.

When the remote has commits you do not, the push window offers **Compare old and new versions**: what a force push would do to each commit on the remote.

### Remotes

On the **Remote** heading of the Branches page, one button adds a remote and `⋯` fetches, edits, opens or removes each one.

If a repository has no remote yet, the **Fetch** button turns red; click it to add one.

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

**New worktree** asks for a folder, a starting point and, if you like, a new branch. It can also:

- **Move** or **Copy** the uncommitted changes of the current worktree into the new one. If they do not apply there, they stay where they are.
- **Copy ignored files** such as `.env`, one pattern per line. Nothing already there is overwritten.
- **Run a command** such as `npm install` in a terminal in the new worktree.

The patterns and the command are remembered for the repository, and **Open in new worktree** on a branch uses them too. Temporary and detached checkouts, sparse folders, locking and the rest are under **Advanced options**.

**Merge into current** brings the worktree's committed work into the branch you have checked out here.

**Remove** can delete the branch with the worktree. It says first whether that would drop commits that are neither merged nor pushed.

A worktree's page shows its uncommitted changes, how far it is ahead or behind and its size on disk; **Compare** sets it against the current worktree, uncommitted changes included.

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

**Remember conflict resolutions…** in the `⋯` menu of Changes is Git's rerere: once on, the same conflict is resolved the way you did before, as in a repeated rebase. The file is left for you to check and mark resolved, or choose **Show the conflict again**.

## Undo and recovery

- **Undo / redo**: `z` / `Z` for the latest eligible Git operation. In a jj repository use **Undo** and **Redo** in the **Operation log**.
- **Reflog**: see earlier states; create a branch, check out or reset from them.
- **Safety Journal**: records steps you can undo. The default level, **Essential**, covers staging, discarded lines and files, hard resets and Continue, Skip or Abort. **Full** also takes a restore point before most other actions, which can be slow in a large repository. Change the level on its page or in Settings.

The **Safety Journal** page lists operations, checkpoints and saved files in one timeline, with a search and a filter. **Create checkpoint** saves all current work without changing it.

Choose an entry to see that moment before you restore anything: the branch, what was staged, and how each file differs from now. You can undo it all, take back only some files, or start a branch there. The files work as in a commit: drag the divider, search or filter the list, and keep several files open in tabs.

Undo refuses when the repository has changed since, so newer work is not overwritten.

The **command log** (`Ctrl+L`) records every Git command and its output. The **Activity Center** (`Cmd/Ctrl+Shift+A`) gathers commands, tasks and notices from all repositories.

## Pull requests

GitHub, GitLab, Bitbucket and Gitea / Forgejo, self-hosted servers included.

1. Open **Git setup** in the status bar, press **Add server** under **Git hosting** and enter the server, project and token. Tokens are kept in the system keychain. GitHub and GitLab can reuse your `gh` / `glab` login.
2. Open **Pull Request** in the sidebar to filter requests and read their discussions, diffs and checks. Click a check to read its CI log, or run the failed ones again.
3. `Shift+G` on a branch opens its request in the browser.

**Read and act.** On GitHub, GitLab, Gitea / Forgejo, Bitbucket and Gerrit you can comment, reply, approve, merge, close, reopen and mark a request ready. You can also choose reviewers, edit the title and description, and update the branch from its target.

**Review.** In **Changes**, press `+` beside a line, or drag over the line numbers for several, and write. **Add to review** keeps the comment until you choose **Finish review**, which sends them together with your verdict: comment, approve or request changes. **Suggest a change** puts the lines into the comment for you to rewrite; whoever may write to the branch commits it with **Apply suggestion** (on Bitbucket Cloud, on its web page). Your verdict can be taken back.

**Files.** Paste or drop images and files into any comment or description. GitHub takes images and videos, Gerrit and Bitbucket Cloud take none.

**New pull request.** The dialog shows what goes into the request, pushes the branch when needed, fills in the project's template, and offers a fork when you may not push. On Gerrit, push for review instead.

**The code.** **Use this request's code** checks it out, opens it in a new worktree or compares it with its target, forks included. From **Branches** and **Compare refs** you get to a branch's request, or start one.

The token needs write access: `repo` on GitHub, `api` on GitLab, `write:repository` and `write:issue` on Gitea / Forgejo, and write access to pull requests and the repository on Bitbucket. With a read-only token, or in an archived repository, the page says why it cannot write.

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
- Renaming or moving a file in the tree updates the imports that point to it, when a running language server supports it.
- **Auto-save** saves a changed file 3 seconds after you stop typing. Turn it off or change the delay in **Settings → Editor**.
- **Format on save** and **Organize imports on save** (**Settings → Editor**, off at first) tidy a file you save with `Cmd/Ctrl+S`. Auto-save leaves the text as you typed it.
- Choosing a completion also adds the import it needs, and **Quick Fix** (right-click) runs the language server's own commands, when the server offers them.
- Right-click a symbol for **Go to Implementation**, **Go to Type Definition**, **Find References** and **Show Call Hierarchy** (who calls it, and what it calls). `Ctrl+Shift+T` finds a symbol of any file by name. The keys can be changed in Settings.
- A project's `.editorconfig` is honored: indentation and tab width while you type, and line endings, trailing white space and the final newline when you save with `Cmd/Ctrl+S`.
- Language servers (**Settings → LSP**) include Java (needs Java 25), Kotlin (needs Java 17), Swift (comes with the Swift toolchain) and Dart (comes with the Dart SDK).
- Right-click code for **Format Document**; `Cmd/Ctrl+Alt+C` copies a line reference.

### Writing Markdown

Open a Markdown file's preview and choose **Edit in the Markdown preview** to write in it as in a document.

- **Link a file:** type `[[` and choose one of the repository's Markdown files. Clicking the link opens it. GitHub shows `[[links]]` as links in wikis only.
- **Name a person or a day:** type `@`. An author whose GitHub account is not known is written without the `@`.
- **Spelling:** off at first. Turn on **Check spelling** with the gear in the editor's toolbar, or **Settings → Editor → Check spelling in Markdown**, and misspelled words are marked with the system's dictionaries; right-click one for suggestions.
- **HTML, pictures and videos:** a README's HTML shows as on GitHub, and a video attached there loads as it comes into view. To load each one only when you press it, turn off **Settings → Editor → Load web videos in Markdown**.
- **Export as HTML**, in the preview's toolbar, saves the document with its unsaved edits as one file with its local pictures in it. Pictures from outside the repository or of a remote one are left out.
- **Lists:** an item moves, copies and deletes with what is nested under it. `Tab` and `Shift+Tab`, or dragging sideways, change its level.
- **Pictures and files:** drop or paste them, several at once, and choose to copy them beside the document or link them where they are.
- **Tables** can be sorted by a column, from the table's menu. Rest the pointer on a link to see its real address.
- The Markdown preview draws Mermaid diagrams, plays videos and sounds linked by a relative path, folds sections and lets you choose its font size and line height.

### Search the workspace

`Cmd/Ctrl+Shift+F` in the editor, with case, whole word, regular expression and folder filters. Search uses Flit, the built-in index engine, which indexes every local repository automatically. Exclude folders in **Settings → Editor**. SSH workspaces are indexed too: the index is kept on this computer and nothing is installed on the host.

## Terminal and SSH

### Terminal

`` Ctrl+` `` or the status bar button. Dock it bottom, left, right or top; use tabs and splits; `Cmd+F` / `Ctrl+Shift+F` searches inside. Shells keep running while it is hidden.

On the **Terminals** page, `Cmd+1`–`9` / `Ctrl+1`–`9` goes to a tab and `Ctrl+1`–`9` / `Alt+1`–`9` to a workspace (macOS / others). A sub-agent is listed below the agent that started it; click it to see its terminal over the page. The arrow beside **+** starts a coding agent in a new tab. Pin an agent, with the pin on its row or a right click, to keep it at the top. `Cmd`/`Ctrl`+click a terminal's ID in the text of a terminal to see that terminal.

On macOS, `Cmd+←` / `Cmd+→` goes to the start or end of the line, `Option+←` / `Option+→` moves by a word, `Cmd+⌫` erases to the start and `Option+⌫` a word. **Settings → Terminal → Option key** says whether Option is Alt for programs.

### SSH workspaces

Add a profile with **SSH or Docker** on Home: ssh-agent, private key or password. Git, files and terminals run on the remote host. A new host key must be confirmed.

You can also type an address on Home: `ssh://user@host/path`, `docker://container/path`, `podman://container/path`, or `wsl://Ubuntu/path` on Windows. The `lazygitgo` command takes the same ones. A host with no saved profile opens the profile form, filled in.

A private Git server that only the remote machine can reach works too. Open **Git setup**, switch to that machine, and under **Git hosting** choose **My saved configuration, from that machine**. Each repository keeps its own choice. Containers and WSL have the same page.

An SSH badge with the profile's name beside the repository name shows that you are working on a remote host.

Language servers run there too, over the same connection, in SSH workspaces and in containers. lazygitGo looks for them on the `PATH` of your shell on the host; where one is missing, **Download** installs it into `~/.local/share/lazygitGo` on the host. Go, npm, Python, Ruby and .NET servers need that tool on the host. The rest are downloaded by this computer and sent over.

### Repositories inside WSL

On Windows, open a folder through `\\wsl.localhost\...` like any local one. Git then runs inside that distribution, with its own identity, signing, SSH keys, credential helper and hooks. If it is slow, the app suggests opening it over SSH to WSL instead.

## Overview

### Repository overview

By default, the page a repository opens on. Its cards show the contributors, a year of commit activity, the languages, the working tree, the latest commits, branch health (merged, stale, far behind), how far a branch is from its upstream, and recent activity.

### Several repositories

**Workbench** on Home lists your repositories with their worktrees and branches; **Timeline** there shows their recent commits together. Neither fetches from remotes.

## Hooks

A hook is a check the app runs **before** it pushes, commits or deletes a branch, so a mistake is caught while it is still cheap to fix. Find them in **Settings → Hooks**.

Hooks check what is done in this app. Pushes and commits made with `git` on the command line are checked only once you install the Git hooks (see below). **Run hooks** turns every hook off at once without deleting them.

### When they run and what they do

| Stage | Reads |
| --- | --- |
| Before a push | The commits about to be pushed, their changes, the branch and the remote |
| Before a commit | The staged changes and the message you are committing |
| Before deleting a branch | The branch name and any commits no remote has |

When a hook finds something, its **severity** decides what happens:

- **Notify**: shows what was found and lets the action go on.
- **Ask first**: holds the action until you confirm it.
- **Block**: stops the action until the hook is turned off or the cause is gone.

A hook can be limited to some branches or remotes with globs such as `release/*`.

### Add a hook

Choose **Add hook**, then either pick a built-in check for the stage, or **Your own rules** to start from nothing. The built-in checks cover, among others: authors and co-authors of a push, commits under another email, protected branches (`main`, `master`, `release/*` by default), unfinished commits (`wip`, `fixup!`, `do not push`), commit message format, too many commits, a remote that has moved on, secrets and key files, conflict markers, debug leftovers, forbidden files, large files and large changes, a detached HEAD, and unpublished work on a branch about to be deleted.

Each preset has a few fields, such as the branch patterns or the largest allowed file. Under the form, a hook is only a list of **rules**, so a preset can be edited further.

### Write your own rules

A rule reads one part of the push or commit and tests each thing it reads with one matcher:

| Matcher | Use it to |
| --- | --- |
| Regex | Match a pattern anywhere in the text |
| Glob | Match paths or names; `*` crosses folders, `?` is one character |
| Words | Find words, ignoring case |
| Expression | Test facts such as `total > 20 && !newBranch` or `size > 5 * MB` |
| Command | Run your own shell command in the repository root |

What a rule reads: commit subjects, bodies or whole messages, author and committer emails, the branch and the remote branch, your Git email, added lines, changed file paths, or people. **Not** reports what does *not* match, so "every subject must match" is a regex with **Not**. A rule can also have its own message (`{count}` is how many matched) and its own severity.

Keys and tokens, and files that must not be committed, are looked for in **every commit** of a push, because the remote keeps a commit even when a later one undoes it. Your own rules can do the same by reading `history-lines` or `history-paths`. When the changes are too large to read in full, the hook says so and asks instead of passing.

A **Command** rule runs in the repository root. Exit code 0 passes; any other code, or running out of time, uses the hook's severity. It gets the facts as `LAZYGITGO_*` variables and as JSON on standard input (commits with their messages, changed files and added lines included), and it is stopped after 30 seconds unless you set a time (at most 600).

The **JSON** tab shows the whole hook as text, for editing or pasting. It is applied only when it is valid.

### Run them in Git too

Git has its own hooks, which run for every `git commit` and `git push`, whoever types it: you, a script or an agent. **Git hooks** on the Hooks page installs lazygitGo's hooks there, in this repository, so those commands are checked too. Nothing is written until you confirm, and the dialog lists what goes into Git and what stays behind.

- A push is checked by Git's `pre-push`, and a commit by `commit-msg`, which sees both the message and the staged changes.
- Each hook has its own **Install in Git** and **Remove from Git** buttons, and a label: **In Git**, **Some in Git**, **Can work in Git** (not installed yet) or **App only**. Git has no hook for deleting a branch, so those hooks only work inside lazygitGo. The panel only counts the hooks of lazygitGo that are in Git; other hook files are not reported.
- After writing the files, lazygitGo runs each one the way Git would. If a file does not reach the app, it is removed again and you are told.
- Commits and pushes made inside lazygitGo are judged by the app itself, so Git does not ask twice. Runs from the command line appear in the **Hooks** tab of the command log as *Git commit* and *Git push*.
- A hook that only asks needs someone at a terminal to answer; without one it stops the commit or push. Set `LAZYGITGO_HOOKS=allow-warnings` to let such hooks pass.
- Commits made during a rebase, a merge or a cherry-pick, and pushes of tags or deletions, are not checked. `--no-verify` skips the hooks, as it skips any Git hook, so protect important branches on the server too.
- lazygitGo never replaces a hook file someone else wrote, and it does not write where `core.hooksPath` points. If lazygitGo is moved or removed, the files do nothing until you install again. They are for local repositories only, not SSH workspaces.

### Test, share and write with AI

- **Test hooks** runs the enabled hooks on the branch that is checked out and shows what they would say.
- **Copy hooks** and **Import hooks** move hooks between computers as JSON. Imported hooks are checked first, then added.
- **Copy AI prompt** copies a prompt that teaches an AI every field, target and example. Add what you want checked, paste the AI's JSON into **Import hooks**.
- **Reset hooks** goes back to the built-in hooks and removes the ones you added.

What each hook did (passed, found, asked, blocked) is listed in the command log under **Hooks**.

## Settings

Press `Ctrl+,` or use the title bar button.

| Page | Contents |
| --- | --- |
| Appearance | Theme, accent, interface language, Home background |
| Typography | Fonts, sizes, spacing, radius |
| Behavior | Diff display, background fetch, shortcuts |
| Editor | Built-in or external editor, auto-save |
| LSP | Language servers |
| Workspace | Pages and their order, toolbar buttons, terminal position, start page |
| Cache | Search indexes and avatars |
| Commands | Custom commands |
| Git identities | Names and emails by folder or server |
| SSH profiles | SSH connections |
| Hooks | Checks before pushes, commits and branch deletions |
| Updates | Version and updates |

**Custom commands** expand `{{branch}}`, `{{commit}}`, `{{file}}`, `{{root}}` and more, and can have shortcuts.

If a very large repository is slow, run **Optimize repository performance** from the Command Palette.

**Repository health check**, on the Working tree card of **Overview** and in the Command Palette, reports the space the history takes, large files in it, commits that are on no remote, worktrees without a folder, branches whose remote branch is gone and old stashes. It changes nothing; each line leads to the page that deals with it.

### Make and test your own background effect

**Settings → Appearance → Background effect → Customize** opens the editor. Paste the code of an effect, or press **View AI prompt**, add what you want at its end, give it to any AI assistant and paste the whole answer back. The code is checked as soon as you stop typing.

Test it in the preview before you keep it:

1. **Both themes**: switch between **Light** and **Dark**. Colors that glow at night are often too pale by day.
2. **Time**: **+10 s** and **+1 min** skip ahead, to see what happens later. The number in the corner is the `Time` your code sees.
3. **Speed and amount**: try the lowest and the highest, as these can be set in the settings later.
4. **Sharpness**: the line under **It works** says how sharp it will be in your window. The preview is smaller, so a heavy effect looks sharper there than it will be.
5. **The whole window**: the button beside **Dark** shows the effect on the full screen; `Escape` goes back. Then press **Save and use** and look at Home. The pencil beside the effect takes you back to the code.

**Many things in one picture**: put all that never moves, such as the ground, houses and trees, into `func Still(pos vec2) vec4`. It is drawn once and kept, so it may be far more work. `Effect` then draws only what moves, over it. `Still` cannot use `Time`.

**Two kinds of code**: a shader works out the color of every pixel, for light, clouds and water. A drawing, which starts with `import "draw"`, paints shapes, figures and pictures in plain Go, for landscapes, buildings and people with a story. Above the prompt you choose the one to ask for.

**Start from a large one**: with an empty editor, press **Medieval country**. You get the app's own effect whole, in one file that draws exactly the same, to change as you like.

**Is it safe?** The code runs in a sandbox: it can only draw and calculate, not read files, use the network or start anything. Its time and memory are limited for every picture, and it is tried in a process of its own first. One that breaks a limit is turned off, and the app goes on.

| Message | What to do |
| --- | --- |
| A line is marked | Correct that line, or send **Copy a prompt to fix it** to the assistant |
| It looks soft | Move what stands still into `Still`, or send **Copy a prompt to make it sharper** |
| Compiling took too long | Press **Try again** if the computer was busy; otherwise use fewer loops and shorter lists |
| Flashing lights | Make changes of light slower. Quick flashing can trigger seizures |

## Common questions

**An action failed. Why?** Click the red line in the status bar, or open the command log with `Ctrl+L`.

**A shortcut does nothing?** Check that no text field has focus, press `?` to see the panel's keys, and check shortcuts are on in Settings.

**A page or button is gone?** Restore it in **Settings → Workspace**; status bar buttons also by right-click.

**The Pull Request page asks for setup?** Nothing is broken; configure a Git hosting account.

**The app crashed or shows an unexpected problem?** Choose **Settings → Updates → Export diagnostics**, or run it from the Command Palette. It saves one text file with the crash logs and version details. Nothing is sent; read it, then attach it to an issue.

**macOS says the app is damaged?** It is not notarized yet. Move it to Applications, then choose **Open Anyway** in **System Settings → Privacy & Security**.
