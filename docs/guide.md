# lazygitGo guide

[English overview](../README.md) · [简体中文概览](../README-CN.md)

[Terminal setup](#open-a-repository-from-the-terminal) · [Workflows](#common-workflows) ·
[Recovery and assisted review](#operation-recovery-history-and-assisted-review) ·
[Shortcuts](#keyboard) · [Development](#development)

## Open a repository from the terminal

After setup, run `lazygitGo .` or `lazygitGo "path/to/repository"`.
Relative paths use your current directory. Git must be on `PATH`. The command
returns immediately. If lazygitGo is already running, it focuses that window and
opens the path in a new tab, or selects its existing tab. A Git repository opens
the full workspace; a plain folder opens the Editor-only workspace without
running `git init`.

### macOS

Move `lazygitGo.app` to Applications and open it once. When `/usr/local/bin`
exists and you can write to it (for example after installing Homebrew on an
Intel Mac), the app links the `lazygitGo` command there on its own. Otherwise
open the command palette and run **Install the lazygitGo terminal command**;
macOS asks for an administrator password once. Then open a new terminal:

```sh
command -v lazygitGo
lazygitGo .
```

To install it by hand instead:

```sh
sudo mkdir -p /usr/local/bin
sudo ln -sf /Applications/lazygitGo.app/Contents/Resources/lazygitGo /usr/local/bin/lazygitGo
```

The v1.0.2 DMG has no bundled launcher. From a source checkout, use
`sudo install -m 755 resources/darwin/lazygitGo /usr/local/bin/lazygitGo` instead.
For installation without administrator access, use `~/.local/bin` if it is on your `PATH`.

The launcher returns immediately and opens the repository in the running app, or starts lazygitGo when it is not running.
It finds `lazygitGo.app` in
`/Applications` or `~/Applications`. For another location:

```sh
LAZYGITGO_APP="/path/to/lazygitGo.app" lazygitGo .
```

### Windows

The installer adds the app's folder to your user `PATH`. For new installs,
the default is `%LOCALAPPDATA%\Programs\lazygitGo`.
Open a new terminal after installing:

```powershell
lazygitGo .
lazygitGo "C:\Projects\Repository with spaces"
```

If the command is missing, check `Get-Command lazygitGo` in PowerShell or
`where lazygitGo` in Command Prompt. You can always launch by its full path:

```powershell
& "$env:LOCALAPPDATA\Programs\lazygitGo\lazygitGo.exe" .
```

For older installers or extracted archives, add the folder containing
`lazygitGo.exe` to PATH once; adjust `$dir` for a custom location:

```powershell
$dir = Join-Path $env:LOCALAPPDATA 'Programs\lazygitGo'
$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($userPath -split ';') -notcontains $dir) {
    $newPath = if ($userPath) { "$userPath;$dir" } else { $dir }
    [Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
}
if (($env:Path -split ';') -notcontains $dir) { $env:Path += ";$dir" }
Get-Command lazygitGo
```

### Linux

Packages provide `lazygitGo`; the standalone installer uses `~/.local/bin`.
If upgrading from v1.0.0 through the in-app updater, reinstall a newer package
once to install the launcher. System-managed packages should be updated with
their package installer.

## Common workflows

| Task | Steps |
| --- | --- |
| Clone and open a repository | On Home, choose **Clone** or press `C`. Enter an HTTPS, SSH, or scp-like URL, optionally choose a branch, and select a native destination parent. **Clone and open** shows Git's real progress and opens the completed repository. Escape cancels Git without deleting the destination. Credential-bearing URLs are rejected; authentication uses your configured Git credential helpers or SSH agent. For large repositories, **Clone mode** chooses **Blobless** (`--filter=blob:none`: full history, file contents on demand), **Treeless** (`--filter=tree:0`: commits only) or **Shallow** (`--depth`, with a commit count). **Fetch only the cloned branch** adds `--single-branch`, and **Sparse checkout folders** checks out only the listed folders in cone mode. If the sparse step fails, the clone still opens and a notice explains why. |
| Open a plain folder | At the top of Home, switch **Open mode** to **Editor**, then enter or browse to a folder. The workspace shows only **Editor**, with the file tree, content search and replace, editing and saving, structural file operations, and the local terminal. lazygitGo does not initialize Git or change your saved section visibility. **Recent folders** is independent of **Recent repositories**, including when the same path appears in both; Editor recents persist across restarts. If the selected folder already belongs to a Git repository, it opens the full Git workspace instead. |
| Open an SSH workspace | On Home, choose **Open SSH**, then select or edit a profile. Agent, private-key, and password authentication are supported; secrets use the OS keychain when available and otherwise remain session-only. Unknown host keys require confirmation and changed keys are rejected. Git, files, search, terminals, and transfers execute directly on the remote Linux host without a local mirror or server agent. |
| Stage selected lines | Click diff line numbers, then **Stage**. Shift-click selects a range; Escape clears the selection. **Select changes** (or `m` in the diff) shows the hunk actions and the line row together; the selected lines are listed by number, highlighted all at once, and can also be discarded (after confirmation) or copied as a patch. |
| Build a Custom Patch | In History or Graph, use `Ctrl+B` on a commit or historical file to add canonical whole-file patches. In its diff, press `v` to start selecting lines (their numbers can then be clicked too), pick changed lines and press `Space`, or press `A` for the current hunk. Press `B` to review the basket, preview the combined patch, then export it, apply it atomically to the working tree without staging, or send it to another worktree. This never rewrites history. Different commits cannot contribute changes to the same old/new path; additions, deletions, renames, binary files, and mode-only changes require whole-file selection. |
| Copy changes to another worktree | Open a changed file's menu and choose **Send file to worktree…**, or choose **Send to worktree…** in Custom Patch Builder. Change Courier freezes the selected patch, previews it against an existing destination worktree, and reports conflicts without writing. A clean delivery applies atomically as unstaged destination changes; the source and all commit history remain unchanged. To target an unchecked-out branch, create a worktree for it first. |
| Maintain linked worktrees | Open **Worktrees** to create, search, open, lock, unlock, move, or remove linked checkouts. Right-click a worktree to open it in the current window or a new tab, open it in your editor, open a worktree terminal or system terminal there, show it in the file manager, or copy its path. **Compare with current worktree** diffs the two HEADs; **Fetch worktree** and **Pull worktree…** update a checkout without switching to it. Locked and stale records are marked in both the list and details. **Repair metadata** fixes worktree links after repositories or checkouts move; **Prune stale records…** removes only administrative records whose directories are gone. **Force remove…** is separately confirmed and can delete a dirty or locked checkout, so review its path and changes first. Over SSH, a worktree opens on the same remote host, and the local-only actions (system terminal, file manager) are hidden. |
| Apply an external patch | In **Changes**, choose **Apply patch…** or press `Ctrl+I`, then select a `.patch` or `.diff` file. Review its files, diagnostics and text before applying. Clean patches apply atomically to the working tree and stay unstaged; conflicted patches cannot be applied. Cancel or Discard Patch changes neither the repository nor the source file. |
| Exchange mailbox patches | Export selected commits from their History context menu or the batch-actions menu into a local folder as `format-patch` files. Import a patch series with **Changes → Apply mailbox patch…**. The import runs like `git am --3way`: authors and messages are preserved, context drift gets a three-way fallback, and conflicts use the normal Continue/Abort controls. |
| Merge a branch | In Branches, right-click a branch and choose **Merge into current**, then pick how: **Default** (a fast-forward when possible, otherwise a merge commit, following your Git configuration), **Fast-forward only** (refused when the branches have diverged), **Merge commit** (`--no-ff`) or **Squash** (stages the changes without committing; commit them yourself, with nothing else staged beforehand). Before you confirm, the dialog says whether a fast-forward is possible and lists the files that would conflict, without touching the working tree (conflict prediction needs Git 2.38 or newer). |
| Catch a secret before committing | When the staged changes add what looks like a private key or an access token, a file such as `.env`, or a file of 10 MB or more, **Commit** lists the findings and asks first. **Commit anyway** continues. The check looks for recognisable formats only, so it does not replace a dedicated secret scanner. |
| Edit a file in its diff | In **Changes**, click the code on the new side of an unstaged diff and type (or press the pencil above it). While the cursor is there, every key goes to the text, so page shortcuts do not fire; `Escape` leaves editing. `Cmd/Ctrl+S` saves; until then the tab shows a dot, and closing it, pressing **Done** or quitting asks whether to save. Staging asks too, since Git stages only what is saved. If another program changed the file meanwhile, you choose between **Reload** and **Overwrite**. The staged side, deleted, binary and conflicted files are not edited here. |
| Copy a reference to lines | In the editor, select lines, right-click and choose **Copy line reference**, or press `Cmd/Ctrl+Alt+C`. It copies the path and line numbers, such as `src/app.go:12-20`, to paste to a coding agent or a colleague. In **Changes**, the shortcut and the file's menu do the same for the lines picked in the diff. |
| See how some lines came to be | In **Editor**, select lines (or put the cursor on one), right-click and choose **History of these lines**. It lists the commits that changed them, newest first, each with its change to those lines, and **Show in History** opens the commit. Save the file first. |
| Find the commits that changed a file | Open the filter in History, Graph or Branches and fill **Path** with a file, a folder or a glob such as `*.go`. A bare name matches at any depth. It combines with the other fields. To search the changed code itself, use **Search code changes** in the History filter. |
| Save a commit search | In **History**, **Graph** or **Branches**, fill out **Filter commits**, open **Saved filters**, enter a name and choose **Save filter**. Choosing a saved filter fills the form so you can adjust it before searching. **Update filter** replaces the named filter. The trash button asks for confirmation. The three pages share filters within a worktree. Branches always uses the selected branch, and only Graph uses the internal refs option. |
| Pause and edit an older commit | Select the commit in History or Graph, press `e`, and confirm **Edit commit**. The later commits are replayed up to that point, and the rebase pauses with the chosen commit checked out. Edit or amend it, then press **Continue**; **Abort** restores the original history. |
| Bisect a regression | In History or Graph, right-click a known-bad commit and start bisect, naming a known-good revision. Use **Good** / **Bad** / **Skip** for each tested revision from the banner or commit menu. Git reports the first bad commit. **Reset bisect** returns to your original checkout. |
| Automate a bisect | In a local Git bisect with the standard good/bad terms, choose **Automate bisect** in the banner. Enter a trusted shell command such as `go test ./...` and choose **Run tests**. It runs from the repository root on each candidate. Exit 0 marks good, 1–124 marks bad, 125 skips that commit, and other results stop the run. **View log** shows commands, revisions, verdicts and output. **Stop tests** keeps existing marks so you can continue by hand. Review any edits left by the command before resuming. Use **Reset bisect** when finished. |
| Resume work when reopening a repository | Enable **Settings → Behavior → Resume my workspace**. Closing a repository saves its current page, commit filters and selection locally. History, Graph and Branches restore the selected commit and file and the list position. Changes remembers its file, side and filters. The editor restores the active file and cursor. An explicit navigation request takes priority. To reopen the tabs themselves at launch, also enable **Reopen my repositories when the app starts**. |
| Move work to a new branch | In Branches, right-click the checked-out branch and choose **Move unpushed commits to new branch…**. lazygitGo creates the new branch with those commits, rewinds the original branch to the fork point from its upstream or the default branch, and checks out the new branch. Commit or stash tracked changes first. This requires an upstream or a recognizable default branch. |
| Review or open a pull request | Open **Pull Request** and select a request to read its details and checks. The current branch’s menu also has **Open pull request in browser** for its existing request. |
| Review a push before it goes | **Push** opens a review first: the commits to be sent, their files and diffs on the History page's panes, and warnings. From there you can pull then push, or force push with lease. The dialog maximizes and its commit list folds. With nothing to send it says so at once, without fetching, in a short dialog with the push icon. Turn off **Settings → Behavior → Review commits and files before pushing** to get the plain confirmation back. |
| Choose the Graph's order | The Graph's sort menu offers **Date order** (the default, fast on very large histories) and **Topological order** (every parent after its children, which Git needs to walk the whole history for). Changing the order lays the lanes out again; a further page or a re-read keeps where you had panned to. |
| See which branches hold a commit | In the Graph, the highlighted commit lists the branches that contain it: those it was made on first, then the default branch and the checked-out one. |
| Download changes as a patch file | In **Changes**, the **More** menu offers the staged, unstaged or all changes as a patch file, and a file's menu offers just that file. A comparison between two refs can be downloaded the same way. You choose where to save first; the output of Git is written straight to the file, so the work does not grow with the number of files. Binary files are carried, the patch keeps its `a/` and `b/` prefixes whatever `diff.noprefix` says, and Git's warnings are left out. |
| Work in an unsaved file | Double-click the empty part of the editor's tab bar, or press `Ctrl/Cmd+N`, to open **Untitled-N**. Saving asks where to put it, inside the workspace or outside it, and the tab becomes that file. Closing one that holds text asks first, and recovery brings it back. The status bar names the language of the file in front; click it to choose another (for an unsaved file without a suffix this also sets the highlighting). |
| Open a dropped file | Drop a file on any page to open it in **Editor**. Text, images or line counts too large to open are refused with a notice. A folder opened only for a dropped file is not indexed for search until you ask. |
| Preview Markdown in each column | Every editor column has its own **Preview** and **Edit** switches, so two columns on the same Markdown file can show one rendered and the other as source. A new column starts like the one it was split from, and **Settings** keeps the last choice for the next file. |
| Give code more room | **Settings → Behavior → Show tabs above diffs** turns the tabs above diffs off. Zen mode keeps its tabs, which carry the file's name and the close button. |
| Change the language | **Settings → Appearance** switches the whole interface, the in-app guides, the Markdown editor and the date labels between English, 简体中文, 繁體中文, 日本語, 한국어 (Korean), Español and Français. Search in Settings scrolls to the setting you pick. |
| Add custom commands | Use **Settings → Commands**. Each command runs in the repository root and can have an optional shortcut and workspace scopes. Placeholders such as `{{branch}}`, `{{commit}}`, `{{file}}`, `{{tag}}`, `{{stash}}`, `{{remote}}`, and `{{root}}` expand to shell-quoted values. Press `:` for a one-off command (locally, not for an SSH workspace); output is recorded in the command log. |
| Edit files in lazygitGo | Open **Editor**, select or quick-open a file, and edit its persistent tab. Use Ctrl/Cmd+S to save; a dot marks unsaved tabs. Closing asks whether to save or discard changes. Right-click the code editor and choose **Format Document**, or select one non-empty range and choose **Format Selection**. Configure an optional **Formatter command** for the file's language in **Settings → Editor**—for example, `gofmt` or `prettier --stdin-filepath {{file}}`. Install the formatter yourself; lazygitGo never downloads it implicitly. The command is parsed without a shell, receives the document or selection on stdin, and replaces that range with stdout. `{{file}}` expands to the current absolute path for parser and configuration discovery. Formatter settings remain available when the language server is disabled. An external command takes precedence; otherwise lazygitGo uses an enabled language server advertising document or range formatting. Formatting runs asynchronously with a 10-second timeout. Errors, unexpected empty output, and further edits leave the buffer unchanged; successful formatting is one undoable edit. External commands run only in local workspaces. |
| Search the workspace | Press `Ctrl+Shift+F` in **Editor**. Results appear after the first scan page, then continue loading in the background until all matching files and occurrences are included. Partial counts carry `+`; completed counts are exact. Use case, whole-word, regular-expression, folder, and include/exclude filters to narrow the search. Right-click a folder and choose **Search in folder** to scope the search to it. See [Code search backends, index and exclusions](#code-search-backends-index-and-exclusions). |
| Manage editor tabs | Right-click a file tab to close it, other tabs, tabs to the right, or all tabs, or to copy its absolute or repository-relative path. |
| Manage files and folders | Use **Editor → New File / New Folder**, or right-click an explorer row to create, rename, delete, view Git file history, or copy paths. Creation starts in the selected folder; deleting asks for confirmation. **Open in explorer** uses the host file manager locally and launches `Narwhal` with `DISPLAY=:0` on an SSH host. |
| Move, copy, and transfer files and folders | Drag an explorer file or folder onto another folder to move it. Drop native files or folders anywhere in the Explorer: local workspaces copy sources recursively without overwriting; SSH workspaces upload through SFTP. Both show aggregate byte/item progress and **Cancel**. Cancelling a local import stops between I/O chunks and removes only incomplete outputs owned by that import; closing the workspace also cancels its imports. Remote files and folders can be downloaded from their context menus, with progress, collision choices, cancellation, and retries. Open editor tabs and unsaved buffers follow renamed or moved files. |
| Use and position the terminal | Open the status-bar terminal icon. Its toolbar position menu docks the same live terminal at the **Bottom**, **Left**, **Right**, or **Top**, including beside the Editor. Choose the default for new docks in **Settings → Workspace**. Moving the dock preserves running shells, tabs, splits, search, and scrollback. Use **+** for an independent tab or the split buttons for panes within a tab. Use the pencil or right-click menu to rename; the menu also closes the selected tab. Closing a tab asks for confirmation only when that tab contains multiple shells. An individual terminal’s **X** asks whenever any other terminal exists; the last terminal closes directly. Maximize fills the content area and hides redundant per-shell title bars; restore returns to the previous dock width or height. |
| Use an external editor | Set **Settings → Editor**, then click its editor button. Neovim opens in a terminal. |
| Edit several commits | Select rows with checkboxes or `Ctrl+Space`, then use **Batch actions** or the right-click menu. Rewrites require consecutive commits on the current branch. |
| Resolve conflicts | Choose or edit hunks, stage each resolved file, then continue the interrupted operation. |
| Recover work | Use Reflog to inspect earlier states and create a branch, check out, or reset after confirmation. In **Saved work → Safety Journal**, review supported local commits, merges, checkouts, discards, resets, rebases, branch operations, stash changes and patch applications. Recoverable operations offer immediate notification Undo and remain listed durably. Undo compares immutable before/after restore points across raw files, index, operation metadata, local refs and configuration, and refuses when newer content or Git state does not match. Interrupted restoration keeps both recovery points without pretending its rollback completed. |
| Adjust the workspace | Drag dividers; use expand/shrink icons for full-window views. The folder button toggles directory grouping. |

All workspace sections are visible by default; choose which ones to show in **Settings → Workspace sections**. Fresh profiles can also choose whether repositories open on **Overview** under **Settings → Workspace → Repository start**; profiles saved before Overview existed are moved onto Overview once, and you can change the choice back.
The Header and Status bar buttons are also all visible by default and can be hidden independently under
**Settings → Workspace → Toolbar buttons**, including hiding every button in either group. The repository path
and its copy button always remain in the Status bar. Hiding a button only removes that entry point; it does not
stop terminal sessions, background refresh, or other activity.
Use **Settings → Updates** to check the installed version and available updates.
The Editor virtualizes large file trees, rebuilds them only when their contents or folding changes, and renders only the active editor tab.

Author avatars load in the background from GitHub, GitLab.com, or self-managed GitLab, using the configured remote host (or its custom web URL). Public lookups work without a hosting CLI; restricted lookups can reuse an existing local `gh` or `glab` login. Images are cached locally. Missing accounts, unavailable images, network failures, and authentication failures silently keep the colored author initial. lazygitGo never starts a login flow for an avatar lookup. In SSH workspaces, avatar requests still run on the desktop; a company GitLab server must be reachable from that machine.

## Workflow entry points

### Command Palette

Press **Ctrl/Cmd+Shift+P**, or use the **Command Palette** button, the first
button in the repository toolbar. The palette is available on Home, in Git
repositories and in Editor-only workspaces. Search indexes translated labels,
canonical English commands, command IDs, aliases and chords. Empty search shows
sections for pinned commands, current-context suggestions, recent commands and
navigation; commands you run often rise in the list. Unavailable actions remain
visible, dimmed, with the reason; when a reason has an obvious fix (for example
"No staged changes to commit"), **Tab** offers it. Use Up/Down, PageUp/PageDown
and Enter, or click a result. **Ctrl+B** pins the selected command. Pins,
recents, usage counts and shell history are stored with your settings.

Commands execute by stable ID and are re-resolved immediately before running,
after any tab switch or background refresh. Selecting a destructive action only
opens its existing confirmation, preview or form—it never confirms the Git
mutation itself. Hunk and conflict actions use the same canonical patch,
selection and availability rules as their toolbars. While the palette is open,
ordinary repository single-letter shortcuts stay out of its text field. Escape
closes it and MyGo restores the previous control or the section's primary pane.

#### Search modes

Start the query with a character to search something other than commands:

| Type | Searches | Enter | **Tab** actions |
| --- | --- | --- | --- |
| `>` | Commands only | Runs the command | — |
| `@` | Local and remote branches | Checks the branch out | List its commits, copy the name, merge into the current branch, rebase onto it, delete it |
| `#` | Commits, by message, hash, author, branch and path | Lists every action for the commit | Show in History, copy the hash |
| `/` | Changed files, and every file the Editor has indexed | Selects or opens the file | Stage or unstage, copy the path |
| `~` | Recent repositories | Opens the repository in a tab | — |
| `!` | A shell command line | Runs it in the repository root | — |

Pasting a commit hash (4–40 hexadecimal digits) in the default mode finds that
commit without a prefix. The search runs in Git across every branch, so it
reaches commits that are not in the loaded history list.

**Searching commits.** `#` takes the same fields as the History filter. Plain
words match the message or hash and are also tried as an author name, so `#alice`
finds Alice's commits. Name a field to be exact: `by:` or `author:` for the
author, `branch:` or `on:` for the branch and `path:` for a file or folder the
commit changes, for example `#fix by:alice branch:main path:src/app`. Quote a value that contains a space:
`by:"Jane Doe"`.

**Author suggestions.** In the `#` mode, type `by:` or `author:` and the palette
lists the repository's authors. Keep typing to narrow the list by substring,
for example `#by:ali`. Choosing an author completes the word, for example
`#by:"Alice Example" `, and goes on to show that author's commits. The list
holds up to 30 names.

**Branch suggestions.** `branch:` (or `on:`) works the same way with branches:
the palette lists local and remote branches, narrowed by what you type, and
choosing one completes the word, for example `#fix branch:origin/release/1.0 `.
A half-typed `by:` or `branch:` word never starts a Git search.

**Commit actions.** Choosing a commit row lists everything that can be done with
that commit, the same set as its context menu: copy the hash or subject, mark it
as the rebase base, edit, reword, amend, create or apply fixups, squash, fixup,
move, drop, check it out, undo the latest commit, soft/mixed/hard reset, export
a mailbox patch, create a tag or branch, bisect, cherry-pick, revert, add it to
Custom Patch, and compare it with HEAD or its parent. Type to filter the list;
**Escape** steps back to the commits before it closes the palette. Actions that
rewrite the checked-out branch (rebase, reset, drop, undo) are offered only for
commits in that branch's loaded history, as the context menu does for another
branch's commits. Each action opens its usual confirmation or form.

**Shell commands.** Type `!` and a command line, for example
`!git log --oneline -5`, and press Enter. The palette stays open and shows the
command's progress and output below the list; output streams in as it is
printed. **Cancel command** stops the whole process tree. Closing the palette
does not cancel the command: it keeps running and finishes in the command log,
and reopening the palette shows its state again. When it finishes, **Copy
output**, **Run again** and **Save as command** (adds it to your custom commands)
are available; output beyond 16 KB is cut off. Up and Down recall earlier lines.
`{{branch}}`, `{{commit}}`, `{{file}}`, `{{root}}`, `{{tag}}`, `{{stash}}` and
`{{remote}}` expand to the current selection, shell-quoted. Shell commands run
locally and are unavailable in SSH workspaces. The older `:` prompt is still
available.

Other palette commands include switching themes, toggling side-by-side diffs,
line wrapping and whitespace changes, switching to another open tab, applying or
popping a stash, fetching or browsing a remote, retrying or showing the latest
failed command, customizing commands and opening the Activity Center.

### Activity Center

Press **Ctrl/Cmd+Shift+A**, choose **Open Activity Center** in the palette, or
use **View all activity** on Overview. It lists commands, Safety Journal
records, Agent task activity, transfers and notices across every open
repository, newest first, with their state and time. Search by title,
repository or state; filter by **Needs attention** (warnings and errors), by
source, and—when several repositories are open—by repository. Up/Down and
Enter open a row, and Escape closes the center. A row opens its original viewer
by stable identity (the command log, Safety Journal record, Agent task or
transfer) and closes the center; an evicted record is reported instead of
matching similar text. Session items disappear when the session ends; Safety
Journal records are durable.

The **Contributors** view (or **Show contributors** in the palette) lists who
authored the active repository's commits, across every branch: name, email,
commit count with a bar against the top contributor, and the date of their last
commit, most commits first. People who commit under several names but one email
are one contributor, shown under their newest name. Search by name or email.
Choosing a contributor shows their 20 most recent commits; **Show in History**
narrows the History list to them, **Search in palette** opens the palette on
`#by:"name"`, and a commit opens its full action list in the palette. The list
is read from Git once per opening (at most the newest 200,000 commits) and is
unavailable for non-Git folders. A repository with hundreds of contributors
draws 50 at a time (**Show 50 more** adds the next page); search covers the whole
list, and the list can be ordered by most commits, most recent or name.

### Overview

**Overview** is a workspace section, not a replacement for Changes or History.
The repository name, branch and state live in the title bar above, so the page
starts straight with the content. **Continue where you left
off** lists what needs doing next, each row striped in its severity color with
one action. Four tiles summarize the working tree (changed files, staged,
modified, untracked and conflicts, with review progress), collaboration
(ahead/behind and upstream), the current
operation and Agent state. A **Contributors** card sits directly under the
header and answers who has been working lately for a period you pick: **Last
week** (the default), **Last month**, **Last 3 months**, **Last 6 months**,
**Last year** or **All time**, counted for every branch or for one branch you
choose in the searchable branch picker beside the periods (local and remote
branches; type to narrow a long list). The Activity Center's contributor list
follows the same branch, and each branch's read is kept for two minutes so
switching back is instant. It shows how many of the repository's
contributors committed in the period, the period's commit count with the change
against the period before it, a chart of commits over the period, and the five
most active contributors; in a large project it also says how many contributors
were active and what share of the commits the top five made. Choosing a
contributor, or **View all contributors**, opens the full list in the Activity
Center. Each contributor card shows its share of the period's commits to two
decimals and a small trend of the period, and the list view adds a trend bar
for everyone; every bar answers the pointer, however low. **All time** counts
the whole history, not only the newest commits: Git's output is counted as it
is written and the newest 200,000 commits are shown first. The history is read from Git once in the background when the Overview
is entered, with every contributor's commit times, and reused for two minutes;
switching the period recounts it instantly. Sessions that cannot read the
history leave the card out.

Three history views follow it. **Commit activity** is a heat map of the last
year, one square per day and one column per week (as many weeks as fit, at least
a quarter of a year), shaded by that day's commits, with the year's commit
count, active days, longest streak and busiest day; it is counted from the same
contributor read and follows the chosen branch. The card has its own searchable
branch picker (shared with the Contributors card), and a day on the grid, the
busiest-day tag or a point of the weekly line opens that day's or week's commits
in a list, read when you open it; choosing one shows it in History. The weekly
line zooms (pinch, or Ctrl/Cmd and the wheel) down to single days, slides
sideways, and follows the pointer with a dashed rule. **Code changes** shows the
lines added and deleted over the chosen period and branch as a mirrored bar
chart, with the net change and commit count; it reads Git's `--shortstat` for
the period in the background, leaves merge commits out (their changes are in the
commits they merged), caches each period and branch for two minutes, and for
**All time** counts only the newest 5,000 commits and says so. **Branch health**
compares every local and remote branch with the default branch (the remote's
HEAD, else main, master, trunk or develop) in a few Git calls, however many
branches there are, and groups the ones that may need care: **merged** (safe to
delete), **stale** (no commit for 90 days) and **far behind** (200 or more
commits behind). Each branch is in one group, the first that fits. Choosing a
group lists up to six branches with their age and distance; a click opens the
branch in Branches, a merged local branch has a delete button that asks first,
and "N more" opens the Branches section. Sessions that cannot read these leave
the cards out. The latest five activity items come last. Attention is ordered from actual failures and Git operations through
conflicts, unsaved buffers, Agent/transfer issues and ordinary sync or review
work. At most three primary items appear. Every action uses the shared Command
Catalog and is checked again before execution.

Repositories open on Overview by default (**Settings → Workspace → Repository
start → Open repositories on Overview**). Profiles saved before Overview existed
are moved onto it once, and the next save writes an explicit marker so a later
choice of another landing page is kept. Overview is the first sidebar section, above Editor, on
fresh profiles; a profile saved before Overview existed is given it once, shown
and first, and made its landing page. Overview remains hidden in
Editor-only folders and can be hidden or reordered like every other Git
section; your choice is kept afterwards. Its two-column layout
follows available content width, so sidebars and terminal docks produce a single
column when necessary. Entering Overview reuses the loaded Git details and requests Agent data as needed.
Its **Recent activity** links open the original command, Safety Journal, Agent,
transfer or workspace viewer by stable identity; an evicted record falls back
to that viewer with an explanation instead of selecting a similar text match.

### Command Log filters and incremental history

Open **Command Log** from the status bar, **Overview → Open Command log**, the
palette or `Ctrl+L`. It retains the separate **Background Git commands** and
**Your commands** tabs. Search covers command text and output. Independent
menus select Succeeded, Failed or Running status, recorded invocation sources,
and Last hour, Last 3 hours, Last 24 hours, Last 3 days, Last week or All time.
The initial range is Last 24 hours. Choosing a palette/keyboard/direct source
also selects the corresponding existing tab; choosing Background Git commands
returns to that tab. **Clear filters** removes text/status/source/range limits.

Rows are newest first. A successful command has a green circular-chevron icon
and **Succeeded** badge, with a compact local time; its full timestamp is in
the tooltip. Failed and running records use distinct status indicators. Use
the row menu to show/hide output, copy the command or copy its output. Failures
and filtered matches show output automatically. **Copy log** includes complete
timestamps and all matching output regardless of the current rendered page.

The existing session logger continues to own all command records: pagination
does not repeatedly execute Git, read a new history file or create an activity
database. At first only 20 matching records are displayed. Reaching the end of
the virtualized list reveals the next 20 in memory, until there are no more.
Changing a tab or filter starts a fresh page. Failure-to-log navigation still
finds the exact stable command ID and expands the page sufficiently to reveal
it; ordinary new entries do not unexpectedly reload pages or reset scrolling.

## Operation recovery, history, and assisted review

This section describes behavior in the current implementation. Availability of
an action depends on the live repository state, not merely on the menu or panel
being visible. For complete-workspace restore points, compare-and-swap checks,
interrupted Undo, and explicitly unsupported boundaries, see
[Operation and workspace recovery](operation-recovery.md).

### Real operation context and conflict controls

When a merge, rebase, pull-with-rebase, mailbox `am`, cherry-pick, or revert
stops, the operation card above **Changes** reads Git's own metadata. It shows
the effective operation type, known full refs and object IDs, and actual step
progress. It does not infer this context from the selected branch or history
rows. During an interactive rebase, **Back to Rebase TODO** returns to Git's
real current, pending, and completed steps.

The header and rebase action area offer **Continue**, **Skip**, and **Abort**
only when the current operation reports those transitions. In particular,
Skip is not universal. Resolve and stage every conflict before Continue; Skip
explicitly discards the stopped step; Abort asks Git to abandon the operation.
The action is bound to the reviewed operation fingerprint, which includes its
metadata and unmerged index stages. A fingerprint change or an unsupported
transition is refused rather than approximated against different state.

### Guided conflict mode

Choose **Settings → Behavior → Conflict and hunk buttons → Guided**. **Guided**
is the third persisted presentation alongside **Icons** and **Icons + labels**
(the stored value is `conflictActionStyle: guided`). It keeps the same conflict
controls and operation drivers, while adding labeled actions and two kinds of
live help:

- the operation area lists **Read conflict**, **Choose or edit Result**, **Mark
  resolved**, **Review staged**, and **Continue** with **Earlier**, **Current**,
  **Next**, or **Available** where applicable;
- the conflict pane explains the selected **Base**, **Current**, **Incoming**,
  or editable **Result** view, adapting the explanation to the pane width.

The checklist is derived from the current operation, actual conflict count,
selected file, Result markers, staged files, and available operation actions.
**Earlier** denotes position, not a durable completion attestation; an
unresolved file never receives a false resolved tick. Guided help does not
choose a side, stage a file, or run Continue for you. Hide or reopen the guide
with **Hide guide** / **Show guide** without changing the repository.

A normal pass is therefore: read the operation progress and current file/hunk,
compare the three read-only stages, edit **Result**, choose **Mark resolved**,
inspect the staged diff under **Review staged**, and then follow the Continue
preflight below. The underlying controls and operation panel are implemented in
[`internal/app/guided_conflict.go`](../internal/app/guided_conflict.go); the
three persisted styles are defined in
[`internal/app/action_controls.go`](../internal/app/action_controls.go).

Recovery guidance is record-driven. With a real selected-path record it offers
**Restore unresolved…** or **Retry…** through the ordinary confirmation path.
Without one it says **No recovery is available for the selected file** and does
not render either action for that file. It never invents a successful restore.

### Continue preflight and trusted checks

For a local workspace, configure **Settings → Behavior → Continue preflight**
before choosing **Continue**. Typical entries are:

| Setting | Example | Blank behavior | Failure policy |
| --- | --- | --- | --- |
| **Required check command** | `go test ./...` | Blocks Continue; Optional does not run | Must pass; failure or cancellation cannot be overridden |
| **Optional check command** | `golangci-lint run` | Shown as **skipped** | A completed **failed** result alone may receive an explicit override |

Required must pass before Optional runs. If Optional fails, inspect its output
and either **Retry checks** or deliberately choose **Override optional failure
and continue**. That override appears for an Optional **failed** state, not for
Optional cancellation. No override bypasses a missing/failed/cancelled Required
check, incomplete or stale source capture, a source-recheck error, checkpoint
failure, or the final operation comparison.

These commands have the same execution trust boundary as Custom Commands.
[`runTrustedShellCommand`](../internal/app/custom_commands.go) runs them through
`sh -c` or `cmd /C` in the repository root, with the desktop user's full
permissions, environment, filesystem access, and cancellation support. **They
are not sandboxed**, may access the network, and may create or modify files.
For an SSH workspace, the **Continue action itself is disabled** rather than
running a local command against a remote checkout. Output, including a string
such as `__IT_IS_SAFE__`, never changes an exit status or grants approval by
itself.

Preflight captures immutable `OperationState` and operation fingerprint data,
plus canonical SHA-256 hashes of index records and the content/type of tracked
paths and ordinary non-ignored untracked paths. Same-size or same-line-count
edits therefore still invalidate this comparison. After the commands it
recaptures those inputs and displays changed paths, output, cancellation, and
errors. Retry captures a fresh source; a stale retry uses the operation that
was just shown rather than repeatedly expecting the old fingerprint.

The comparison is not a sandbox or a complete record of process side effects:
standard ignored files, writes outside the checkout, and network effects are
not part of these changed-file hashes. When the captured operation is unchanged
but its tracked/index/non-ignored content changed, that detected change needs
a successful checkpoint before Continue becomes available. If nothing in the
captured source changed, checkpoint is **skipped**. Capture and recheck do not
stage, restore, or create an operation commit; a configured shell command may
invoke Git or mutate anything else its user permissions allow.

Finally, both ordinary approval and the Optional-failure override capture the
source once more, compare it with what was reviewed, and call the ordinary
operation driver's expected-fingerprint CAS. A fresh mismatch refuses Continue;
there is no second unchecked Git Continue path. The repository source capture
is in [`internal/repository/continue_review.go`](../internal/repository/continue_review.go),
and the UI gates are in
[`internal/app/continue_preflight.go`](../internal/app/continue_preflight.go).

The conflict pane groups controls by purpose:

- **Hunk**: navigate conflict regions and see the current region or whole-file
  conflict status.
- **View**: read immutable **Base** (stage 1), **Current** (stage 2), and
  **Incoming** (stage 3) versions beside the editable working-tree **Result**.
  **Review both sides** compares Current with Incoming. Conflict Assistant is
  also in this group.
- **Apply**: in Result, use Current, Base when present, Incoming, or Both for
  the selected region; edit text directly; undo a region choice; or restore the
  initial conflict. Whole-file add/delete conflicts offer meaningful side
  choices rather than nonexistent hunk actions. Choose **Mark resolved** to
  stage the reviewed file.

The groups wrap or become compact menus as the pane narrows. Disabled controls
report their actual reason, and switching to an immutable stage does not turn
a Result mutation into a write to that stage.

### Durable single-file conflict recovery

The first resolution mutation on a supported path creates a V2 record before
changing that path. It preserves the original working-tree bytes, executable
mode or deletion, and exact unmerged index stages 1/2/3; later choices and
staging update the record's after-state without replacing that baseline. Raw
payloads are content-addressed, so restoring index stages does not depend only
on those blobs still being reachable. Records and two-phase progress survive
an application restart. Symbolic links, gitlinks/submodules, and non-regular
file states are refused rather than recovered approximately.

Open **Recovery & checkpoints → Recovery**, select the file's **Conflict
recovery** entry, and explicitly choose **Restore unresolved…** (or **Retry…**
after interruption). Restore compares the current path with the recorded
before/after worktree and index states before each phase. It can resume a
verified file-only step without blindly writing it again. New work on the same
path causes a CAS conflict and is preserved; unrelated paths do not block
restore. This is separate from whole-worktree checkpoints and the older Safety
Journal.

V2 input is fail-closed. Malformed JSON, binary/NUL bytes in a manifest, or
trailing garbage, unsupported or unknown fields, invalid progress, unsafe
paths, and inconsistent digests do not become a ready restore. Restore also validates content-addressed
payload bytes—including binary content—before its file/index CAS. Corrupt or
truncated payloads are rejected without overwriting newer same-path work or
changing its index; **Retry…** remains an explicit later attempt, not an
automatic repair or a success claim. If optional recovery metadata cannot be
discovered, the rest of DetailsSnapshot remains available, no stale
restore/retry action is published from that discovery, and the diagnostic is
written to the command log. The exact corruption, concurrency, and fuzz scope
is listed under [verification evidence](verification.md#feature-specific-evidence-and-limits).

### Changes hunks and Custom Patch history

In an ordinary textual **Changes** diff, press **Select changes** (or `m` while
the diff is focused) to show the hunk actions, then move the caret into a hunk
and use **Stage hunk**, **Unstage hunk**, or **Discard hunk**. The tools sit in a
bordered group, apart from the previous/next file buttons; `[` and `]` move
between hunks and `s`/`d` stage or discard the current hunk with or without the
mode on. The toolbar derives a
canonical patch from that hunk—not rendered row positions—and previews the
exact patch against the source state before applying it. Staging affects the
index only; unstaging leaves the edit in the working tree; discarding asks for
confirmation, reverses only that hunk in the working tree, and leaves the index
untouched. Combined conflict diffs, binary and mode-only changes do not have
hunk actions; a staged deletion must be unstaged as a whole file. The inline
reason explains when a whole-file action or conflict resolution is required.

Custom Patch keeps direct patch application separate from history rewriting.
Direct **Preview Custom Patch** binds the patch bytes and selected target,
direction, and three-way option. **History actions…** instead supports:

- **Remove from original commit…**
- **Move out into index…**
- **Move to selected commit…**
- **New commit before original…** and **New commit after original…**

Every history edit requires selections from exactly one non-merge source
commit, a patch checked against that source, and the expected full HEAD SHA
and branch ref. Move destination must be another non-merge commit in current
HEAD history. The journal saves full hashes, patch digest, replay stage, and
stash/index progress before potentially stopping actions, so the ordinary
Operation UI can resume after conflicts or a restart. Direct Apply target,
reverse, and three-way options do not silently become history policy.

History editing does not support multiple source commits in one replay,
new-before on a root commit, or `commit.gpgsign=true`. The last case is refused
before the resumable driver creates a stash, object, or rebase; an interactive
signing/pinentry flow must not be mistaken for a recoverable non-interactive
replay.

### Visual Rebase TODO and marked-base workflows

In **History → Rebase TODO**, prepare a plan for an explicit target ref. lazygitGo
asks Git to generate the actual interactive todo, captures it, and aborts the
capture-only rebase before showing the draft. It does not execute the picks
while preparing the preview. With no marked base, this is an ordinary rebase
preview. Use a commit's **Mark as base commit for rebase** menu action to pin a
full commit SHA; the draft then corresponds to `git rebase --onto <target>
<full-base-SHA>`. Preparing another fresh plan is required after the target or
source changes.

**Edit & start** binds the edited draft to its original todo, source HEAD, and
target. Commit lines may be reordered or have their actions changed; use `drop`
for an unwanted commit rather than deleting or duplicating a line. Non-commit
directives such as `exec`, `update-ref`, `reset`, and `label` retain their exact
identity. For an active rebase, **Edit TODO** compares the complete remaining
todo and operation fingerprint, and Git's own sequence-editor handoff compares
the todo again before replacing it. Malformed plans remain visible while Abort
stays available. A conflict stop returns to the same real todo and operation
driver rather than creating a parallel synthetic operation.

### Stack Sync plans and publication

Choose **Branches → Local branches → Sync stack…**. Planning fetches first,
then freezes live local/remote OIDs, topology, upstreams, worktree
observations, and other open operations into a fresh per-branch plan. Choose
the rebase or merge divergence strategy and whether to enable **Publish changed
branches** before reviewing the exact local action and expected remote OID.

Apply validates the complete plan SourceID again. Independent non-checked-out
ref updates use an expected-old-OID `update-ref` transaction; a rejected CAS
rejects that whole transaction. Checked-out branches run real Git merges or
rebases. When `rebase.updateRefs` is enabled, Git's generated TODO owns the
refs it actually lists, rather than lazygitGo inventing a second set of updates.
A stale plan must be refreshed, not reused.

The batch transaction does not make every later merge, rebase, and push atomic.
Per-branch outcomes and local progress remain inspectable when a real Git
operation stops. Publication then attempts eligible branches independently
with `--force-with-lease=<ref>:<preview-remote-OID>`, including fast-forward
publication. One push failure does not roll back local updates or another
remote branch. There is no remote stack transaction, and no failed publication
is reported as success.

### Optional external assist helpers

Conflict Assistant and Change Splitter use the current Agent Profile's optional
**AssistCommand**. Opening either dialog does not run a helper. Configure a
trusted command such as the following shape, then explicitly request
suggestions:

```sh
advisor {requestFile} {responseFile} {artifactDir}
```

`{requestFile}` and `{responseFile}` must each occur exactly once;
`{artifactDir}` is optional and may occur once. lazygitGo writes a versioned JSON
request to a private per-run directory, runs the expanded command through the
platform shell in its artifact directory, validates the response's source and
identity hashes, and removes the temporary directory after the run. This
helper is an arbitrary user-configured program with the user's normal process
permissions and may itself use the network. The request also contains the
conflict text or canonical diff being reviewed. **Private files and response
validation define the protocol; they are not an OS sandbox.** Use only a helper
you trust with that source and with your account. There is no built-in model or
service-provider dependency.

The `agentassist` advisor has no repository or Git write capability:

- Conflict suggestions replace identified regions on a cloned Result. All
  original regions need validated suggestions before **Accept Result only** is
  available; exclusions remain visible and make the Result incomplete. Accept
  rechecks raw path bytes, unmerged stages, and operation fingerprint, then
  writes Result only with V2 recovery. It does not stage, continue, commit, or
  run a hook.
- Change Splitter accepts groups of original file/hunk/line identities, not an
  AI-authored patch. lazygitGo constructs and Git-previews each generated patch
  against a frozen source. **Apply group to index** is a separate explicit
  action using that same CAS preview; it stages one group, leaves the working
  tree unchanged, and never creates a commit automatically. Uncovered source
  identities require visible exclusions. Binary input stays local and is only
  an indivisible whole-file group.

Closing or replacing the owning dialog invalidates late responses. Changed
bytes, index state, operation state, source selection, or preview ownership
also prevent an old suggestion from being accepted or applied. For the
distinction between these previews and task CLI mutations, see
[Local agent automation](agent-automation.md#relation-to-in-app-assist-helpers).

### Example normal workflow

A typical interrupted-rebase workflow is:

1. Read the operation card's actual type and current step. With **Guided**
   enabled, use its live checklist, but still compare Base, Current, and
   Incoming before editing Result with the real conflict controls. Optionally
   request and inspect Conflict Assistant suggestions; accepting them still
   writes Result only.
2. Choose **Mark resolved**, inspect the staged result, and repeat for all
   conflicted files. If necessary, restore the original unresolved file and
   stages from durable Conflict recovery. If a newer same-path edit causes a
   CAS refusal, keep that work and review it instead of retrying blindly.
3. Return to **Rebase TODO** and review current/pending entries. Continue only
   after conflicts are resolved and staged. In the local preflight, review the
   Required/Optional output, changed captured paths, and checkpoint result;
   then choose **Continue operation**, or explicitly override only an Optional
   failure you intend to accept. Use Skip only when offered and you intentionally
   want to discard the stopped step; use Abort to abandon the operation.
4. For unrelated ordinary edits, use the Changes hunk toolbar to stage only
   what belongs in the next commit, then review and commit normally after the
   interrupted operation ends.
5. If a later Stack Sync or Custom Patch history edit is needed, create a new
   preview for that purpose and review its exact source and destination. Do
   not infer success from the preview: apply results, CAS refusals, conflicts,
   and independent push outcomes are reported separately.

[Verification scope and current limits →](verification.md#feature-specific-evidence-and-limits)

## Code search backends, index and exclusions

Editor content search (`Ctrl+Shift+F`) picks the fastest backend that can answer
completely, and always falls back to a slower one rather than returning
partial results:

| Backend | When it is used |
| --- | --- |
| **Zoekt index** | Local repositories on Windows, macOS and Linux, once the repository's index is ready. Zoekt keeps a local full-text index, so queries do not rescan every file. |
| **ripgrep** | `rg` is installed and no index is ready, or the repository is over the index size limit. |
| **Built-in Go scanner** | `rg` is unavailable. Always works, including on Windows and over SSH. |

SSH workspaces never use the index; their searches run on the remote host.

**Indexing is on by default** for each local repository and is built in the
background after you open it. Under **Settings → Editor → Use Zoekt code
search**, turn it off for the current repository to save disk space. Disabling
asks first because it also deletes that repository's index; Git history and
unsaved editor recovery are unaffected.

**Settings → Cache** shows how much disk the indexes and cached author avatars
use, and offers:

- **Index size limit**: the most source one repository may put into its index
  (default 10 GiB; choices from 1 to 50 GiB). The index on disk is several
  times larger than the source it covers. A repository over the limit uses
  ripgrep instead; choosing a limit again lets it try the index again.
- **Manage repositories**: clear the index of one recent repository, or an
  unlisted one, without forgetting the project.
- **Clear cache**: delete every index and cached avatar. They are recreated
  when needed.

**Search exclusions** (**Settings → Editor → Search exclusions**) list folder
names that both content search and the index skip. A name matches at any depth;
a path such as `docs/archive` matches one folder. Common generated and
dependency folders are listed by default. Add or remove entries, clear the list,
or **Restore defaults**. Changing the list takes effect for the open editor
without a restart, and the index is rebuilt to match.

**Skip dependencies and generated folders automatically** (on by default) also
leaves out folders recognized by name (such as `third_party` and `generated`),
folders marked `linguist-vendored` or `linguist-generated` in `.gitattributes`,
and whole upstream projects copied into the repository (a folder with its own
license and a configure or Kconfig step, for example a Linux kernel tree). The
folders skipped in the open repository are listed under the switch. Turn it off
to search them.

## jj repositories

The app works with [jj](https://github.com/jj-vcs/jj) repositories, both
those with only `.jj` and colocated ones that also have `.git`. Both can be
read and changed. Install jj locally or on the SSH host, then open the
repository. A repository with only `.jj` also needs local Git, which the app
reads its object store with; over SSH only colocated repositories open this
way. The **Jujutsu-repo** badge in the header shows when jj is active. Each refresh asks jj
to snapshot the working tree. Check **jj warning** if jj skipped a file, for
example a large new file. A commit can succeed while that file stays outside
the change.

### Work on a change

- **Changes** shows the working-copy commit (`@`). For a merge, the diff uses
  the automatic merge of its parents as the base. Conflicts are marked.
- Edit the description, including its body. **Describe** updates the current
  change. **Commit** finishes it and starts a new change. Right-click a
  conflict-free file and choose **Commit only this file** to leave the other
  edits in the next change. jj has no staging area.
- **Select changes** above a diff acts on one hunk or on chosen lines: move
  them into the parent, split them off as a new change with its own
  description, or discard them. This is not offered for renamed or conflicted
  files, or over SSH.
- If the working-copy version changes while you have a draft, review the
  new change before choosing **Use draft for current change** or **Reset**.
- **History** follows your `revsets.log` setting. **Graph** can show the
  working-copy ancestry, one bookmark's history, or all visible commits.
  Right-click a commit to start a change on top, edit a mutable change or its
  description, insert a change before or after it, or place a bookmark.
- **Rewrite change** in the same menu rebases, squashes into the parent,
  splits by file, restores files, abandons, duplicates, absorbs edits into
  the changes that last wrote those lines, or simplifies a merge's parents.
  Destructive choices list what they rewrite before you confirm.
  **Evolution log** lists a change's earlier versions.
- Select several commits and choose **Batch actions → Parallelize** to make
  them siblings instead of a chain.
- A conflicted file's menu opens its markers in the editor, keeps one side,
  or runs the merge tool set in `ui.merge-editor`.
- **Operation log** replaces **Reflog**. Select a row to inspect a past
  operation. **Undo** and **Redo** apply to the current operation history.
  Check the workspace and operation in the confirmation, including any
  snapshots made by refreshes. Right-click an operation to revert only what
  it did, or to restore the whole repository to that point. Both show what
  they affect first.

### Share a bookmark

**Bookmarks** replaces **Branches**. The `@` badge identifies a bookmark on
the working copy. The header may also show a bookmark on a parent. Remote
rows show tracking and pending deletion. Hover over a conflict badge to
inspect its targets. Right-click a conflicted local bookmark and choose
**Choose bookmark target** to keep one of the competing commits. Review the
commit ID before confirming. This changes the local bookmark only.

1. Use **Fetch** to update remote bookmarks with `jj git fetch`. Right-click
   a remote bookmark to track or untrack it.
2. Create a local bookmark or move an existing one to the commit to publish.
   Right-click the bookmark, choose **Push bookmark**, then select the remote.
3. Check the destination, commit and `jj git push --dry-run` output before
   confirming. If the repository operation or destination changes, preview
   the push again. This action publishes a single local bookmark.

**Delete bookmark** can schedule the deletion of a tracked remote bookmark
on a later push. **Forget bookmark** removes it locally without scheduling a
remote deletion. Use the jj CLI to publish deletions.

### Inspect history and switch modes

**Compare refs** accepts `@`, `@-` for a single parent, bookmarks,
`name@remote`, tags and change IDs. Comparisons involving conflicts use jj's
diff. **Search code changes** and file history read jj commits. File history
follows renames. **Line History** starts at the working-copy version and
can also follow a bookmark. Resolve conflicts before using Line History.

Git tag actions remain available. Git branch and index writes are disabled.
**Stash**, **Worktrees**, **Submodules** and **Pull Request** are hidden.
If jj cannot read the repository on open, a warning appears and Git
repository actions are limited to browsing. Fix the configuration or jj
installation and reopen the repository to retry.

### Workspaces and setup

The **Jujutsu-repo** badge in the header opens a menu:

- **Add workspace**, open another one in a new tab, or forget one. A forgotten
  workspace keeps its files on disk.
- **Update stale working copy** appears after another workspace rewrites this
  one's change.
- **Sparse paths** edits what the working copy keeps.
- **jj diagnostics** shows the jj version and the settings this app relies on.

A changed file's menu has **Stop tracking**; jj allows it only for a file an
ignore rule matches. In **Editor**, an ignored file's menu has **Track file**.
To add jj to a Git repository, run **Set up jj here**
from the command palette. The clone form can set jj up in the new repository.

### Open a colocated repository with Git or jj

A colocated repository opens with jj. Choose **Open with Git** in the **Jujutsu-repo**
badge menu to use the Git interface instead; the header then shows a **Git-repo**
badge whose menu switches back. The choice is remembered for that repository.
jj leaves HEAD detached, so check out a branch before committing with Git, and
resolve jj conflicts in jj, because Git cannot read them. You cannot switch
back while a Git merge or rebase is in progress.

A repository with only `.jj` is always used with jj. Turning off
**Settings → Read jj repositories with jj** opens colocated repositories with
Git and does not affect it.

## Large repositories and refresh

### Memory on a long history

History and the Graph read further pages from only the commits after the ones
already shown, so scrolling a million-commit history never starts again from the
top. Leaving History or the Graph stops a read that is still running, keeps the
newest 1,000 rows and gives the rest of the memory back within a few seconds; coming
back shows the list at once. A commit record is also kept small. On the Linux
kernel repository (about 1.5 million commits) the app holds about 38 MB after
opening it and about 334 MB with more than 800,000 commits scrolled into view;
see [Performance](../README.md#performance) for the measurements and what they
count. The Git processes the app starts are not part of these numbers.

### Repository performance settings

Run **Optimize repository performance** from the Command Palette. When a
repository with at least 20,000 tracked files opens without the recommended
settings, a notice offers the same dialog once per window. The tracked-file
count comes from the index header, so the check stays instant in very large
repositories.

| Setting | What it changes |
| --- | --- |
| File system monitor | `core.fsmonitor=true`. Git's built-in daemon reports changed files, so status no longer checks every file. Available on macOS and Windows with Git 2.37 or later; not on Linux or in SSH workspaces. |
| Untracked cache | `core.untrackedCache=true`. Status skips folders that had no new files. |
| Commit-graph | `fetch.writeCommitGraph=true` and `git commit-graph write --reachable --changed-paths`. History, Graph, file history and blame read commits and changed paths faster. |
| Background maintenance | `git maintenance start`: scheduled prefetch, commit-graph, loose-object and pack maintenance through the system scheduler. Never preselected, and not available in SSH workspaces. |

Each setting is plain repository configuration that Git and other clients
also honor. Turning one off writes `false` locally, which also overrides a
global value; turning off maintenance runs `git maintenance unregister`. The
repository watcher ignores the monitor's cookie folder
(`.git/fsmonitor--daemon`), so status queries do not trigger more refreshes.

### Refresh

No separate mode or setting is required. Open **History**, **Graph**, and
**Changes** normally. The shared numstat reader advances through each
NUL-delimited record instead of splitting the entire output into temporary
record and path slices. It preserves commit boundaries and rename path fields;
binary `-` entries remain zero textual line additions/deletions. See the helpers in
[`internal/repository/commit_stats.go`](../internal/repository/commit_stats.go)
and their use for status/commit files in
[`internal/repository/session.go`](../internal/repository/session.go).

Selecting a different commit cancels obsolete `CommitFiles` and
`CommitFileDiff` reads; selecting a different Changes file cancels the obsolete
worktree diff. Monotonic request generations also protect both file-list and
diff publication: if selection goes A → B → A, a late result from the first A
cannot replace the current A view even when a repository reader ignores
cancellation. Canceled or stale
callbacks do not request a repaint. These paths are in
[`internal/app/actions.go`](../internal/app/actions.go) and
[`internal/app/view_history.go`](../internal/app/view_history.go).

A quiet Changes refresh still performs its repository/Git read. For the same
request key and generation, an existing textual state, and the same full patch
and kind, lazygitGo reuses that `DiffState` and requests no repaint instead of parsing and
laying out identical bytes again. Initial loads, changed patches, binary/media,
and patchless paths keep their existing behavior. This is a narrow unchanged-
patch fast path, not a claim that Git reads disappear or that `CoreSnapshot`
is uniformly faster. The fixed fixture, stage boundaries, competing benchmark
runs, host details, and negative results are in
[Large-repository performance evidence](performance.md#scope-and-outcome).

## Keyboard

`?` shows context help; `F1` opens the complete, searchable shortcut reference.
Commands follow the focused panel. Uppercase letters mean **Shift + letter**.

| Context | Keys |
| --- | --- |
| Controls / panels | `Tab` / `Shift+Tab`; `F6` / `Shift+F6`; `Enter` activates; `Escape` returns |
| Lists / search | Arrows or `j` / `k`; `/` searches; `F3` / `Shift+F3` moves between matches; `Shift+F10` opens the row menu |
| Repository tabs | `Cmd/Ctrl+T` new, `Cmd/Ctrl+W` close; `Ctrl+Tab` / `Ctrl+Shift+Tab` switch |
| Home | `C` opens remote clone; `Escape` closes the form or cancels cloning |
| Global Git actions | `p` pull, `P` push, `z` / `Z` undo / redo, `F5` refresh |
| Changes | `Space` stage/unstage, `a` stage all, `c` compose, `A` amend, `s` stash, `d` discard, `b` blame, `Ctrl+I` import patch, `M` import mailbox patch |
| Commit form | `Enter` submits the summary; `Ctrl+Enter` commits; `Escape` closes |
| Editor | `Ctrl+P` quick open; `Ctrl+Shift+F` searches workspace content; `Ctrl+W` closes the editor tab |
| History / Graph | `e` pauses a rebase to edit a commit; `r` reword, `s` squash, `f` fixup, `d` drop, `t` revert; `Ctrl+J` / `Ctrl+K` reorder; `Ctrl+B` adds the selected commit/file to Custom Patch; `B` reviews it |
| Bisect | `b` start / mark bad; `g` good; `k` skip; `R` reset |
| Cherry-pick | `C` copies selected commits; `V` confirms applying them |
| Branches | `Space` checkout, `n` create, `M` merge, `r` rebase, `u` unset upstream, `d` delete; `Shift+G` open the current branch’s pull request in the browser |
| Stash / tags | Stash: `Space` apply, `g` pop, `d` drop. Tags: `n` create, `P` push, `Shift+A` push all, `d` delete |
| Diff review | `m` turns on Select changes in a Changes diff; `[` / `]` changes hunk; `v` starts line selection (in History, line numbers are clickable only while selecting, and `Escape` leaves); `Shift+Up/Down` extends it; `Space` stages/unstages in Changes or adds selected lines to a historical Custom Patch; `A` adds the current historical hunk |
| Changes diff | `Enter` from the file list focuses the diff. `s` stages or unstages the current hunk and moves to the next remaining one if present. `Tab` switches between the file's staged and unstaged diffs when both rows are visible. `c` opens the commit form from either diff. |
| Diff display | `W` compares refs; `Alt+W` toggles whitespace; `Alt+U` cycles context |
| Conflicts | `F7` / `Shift+F7` moves; `Alt+1`–`Alt+4` selects current/ancestor/incoming/both; `Alt+Z` undoes a choice |
| Terminal | ``Ctrl+` `` or `Ctrl+~` shows or hides the dock from any workspace or form without changing sections; its position, tabs, splits, search and scrollback stay alive while hidden |
| Tools | `Ctrl/Cmd+Shift+P` Command Palette; `Ctrl/Cmd+Shift+A` Activity Center; `Ctrl+L` command log with user/background sections and highlighted search; `:` one-off command, `Ctrl+,` Settings |

**Background fetching:** **Settings → Behavior** controls how often every remote is
fetched and whether stale remote-tracking branches are pruned. The Branches
header offers bulk deletion of local branches whose upstream is gone. Pushing
also offers dependent branches stacked below the current branch, oldest first.

## Development

Requires Go **1.27.3** and Git. Dependencies are downloaded from `go.mod`.
macOS builds require macOS 12 or newer; Linux packages use GTK 3 and AppIndicator.

```sh
git clone https://github.com/FleetingEcho/lazygitGo.git
cd lazygitGo
go tool mygo dev
```

To build Windows installers and updates, run
`bash scripts/build-windows.sh windows/amd64,windows/arm64`. The wrapper
includes the launcher used by older installations during an in-place update.
For locally built Debian packages, run
`bash scripts/prepare-debian-upgrade.sh build build/linux-*/lazygitgo_*.deb`
to add the package replacement metadata. Release CI applies it before publication.

Before submitting changes:

```sh
gofmt -l .
go vet ./...
go tool mygo vet .
CGO_ENABLED=0 go test ./...
```

Use `go test -race ./...` when changing shared state. See
[Verification](verification.md) for the CI matrix, required OpenSSH mode, smoke
scope, and the limits of local checks. Wrap new UI strings in `tr(...)` and add
translations to every catalog in `internal/app/i18n*.go`.

## Publishing signed updates

```sh
go tool mygo build -platform darwin/arm64,darwin/amd64,darwin/universal,linux/amd64,linux/arm64
bash scripts/build-windows.sh windows/amd64,windows/arm64
```

macOS signing and DMGs need macOS; Windows installers need NSIS (`makensis`).
Build outputs are grouped by platform under `build/`.

1. Bump `package.json`'s version and run `scripts/sync-version.sh`, then commit both. `package.json` is the single source of truth: `scripts/version.sh` prints it, CI exports it as `APP_VERSION`, and `scripts/sync-version.sh` copies it into `mygo.json` before building.
2. Push the matching version tag to trigger the release workflow.
3. Check installers, signed archives, deltas, and all platform `update-*.json` manifests before publishing the draft.

The workflow needs the `MYGO_UPDATER_PRIVATE_KEY` repository secret. Keep the
same signing key so existing installations accept new updates. In-app updates
require write access to the installation folder.
