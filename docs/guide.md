# lazygitGo guide

[English overview](../README.md) · [简体中文概览](../README-CN.md) · [繁體中文概覽](../README-TW.md)

[Set up Git](#set-up-git) · [Terminal setup](#open-a-repository-from-the-terminal) · [Workflows](#common-workflows) ·
[Recovery and history](#operation-recovery-history-and-assisted-review) ·
[Shortcuts](#keyboard) · [Development](#development)

## Set up Git

When something is missing, Home shows a card with three steps. Afterwards the
Git version and your email stand at the bottom right of Home; click them, or run **Git
setup** from the Command Palette, to open the same settings again.

- **Git.** The app looks in `PATH` and in the usual places. If there is none,
  **Install Git** runs `winget` on Windows or opens Apple's command line tools on
  macOS, after showing the command; on Linux it gives you the command to run.
  **Download Git** opens git-scm.com. After installing, come back to the window
  or press **Check again**; no restart is needed. You can also type or choose the
  program or its folder. If that path stops working, the app falls back to the
  Git it finds and says so.
- **Identity.** The name and email go to your global Git configuration, with a
  copy of the file kept first. The Identity tab also looks at your recent
  repositories and suggests a rule where several set the same author, and tells
  which identity a repository uses and why.
- **Git hosting.** Connect your own GitLab, Gitea, Forgejo, GitHub Enterprise,
  Bitbucket or Gerrit server at the top of this tab, with its address and an
  access token, kept in the system's keychain. A repository chooses the saved
  configuration it uses in the list below. Signing in to GitHub uses the
  [GitHub CLI](https://cli.github.com), which keeps the token. **Let Git pull and
  push with this sign-in** adds it to your Git configuration as a credential
  helper. Issue trackers are at the end. The paths of `gh`, `glab`, `git-lfs` and
  `jj` are in the **Git** tab, each on its own row.
- **SSH keys.** Make an ed25519 key, copy its public half, open the server's key
  page and try the connection. A server seen for the first time is added to
  `known_hosts` only after you accept its fingerprint. A key whose name ssh does
  not try by itself can be given to an identity. An existing file is never
  replaced. **Refresh** reads the `.ssh` folder again, and the folder button
  opens it in the file manager. **Add existing key** puts a key from any other
  folder in the list; only its path is kept, and removing it from the list
  leaves the file alone. Keys named in `~/.ssh/config` or by an identity are
  listed by themselves.

### Git on a server, in a container or in WSL

A workspace on another machine uses the Git, author and credentials of that
machine. While one is open, **Git setup** (from the command palette, or **Default
there…** in the repository's Git identity) has a switch at the top between **This
computer** and that machine.

- **Git** shows its version, or the command that installs it with the machine's
  own package manager. The app does not run it: copy it, or put it in a terminal
  there and press Enter. Come back and press **Check again**.
- **Identity** sets the default name and email of the account there, and can take
  them from this computer. It shows what changes before it writes. Rules by
  folder or server stay on this computer. A container forgets what is installed or
  set in it when it is recreated.
- **Git hosting** chooses how this repository's pull requests, issues and checks
  are read. Each repository keeps its own choice, so a repository here can use
  one private server and one on an SSH host another.
  - **That machine's own sign-in** runs `gh` or `glab` there, with the account it
    is signed in to. GitHub and GitLab only. This is what an SSH workspace does
    for them until you choose.
  - **My saved configuration, from that machine** uses the server and token saved
    on this computer and connects from that machine's network. It is for a private
    server only that machine can reach, and works for all services. The token
    stays in this computer's keychain and nothing is installed there. Over HTTPS
    that machine passes on sealed traffic only; over HTTP it could read the
    token, and the tab says so.
  - **My saved configuration, from this computer** connects from here. Containers,
    WSL and the services without a tool of their own do this until you choose.

  **Check the access** asks the server who is signed in. An SSH server with
  `AllowTcpForwarding no` cannot be used for the second way. `gh` and `glab`
  cannot be sent to `localhost` of another machine; give the server's name. In WSL the
  second way copies the helper that containers use into `/tmp` and runs it while
  the repository is open.
- **Push** tries a push from there without sending anything, and says what is
  missing: a key, a sign-in, access, the server's fingerprint or the network.
  Keys and sign-ins of this computer are never copied there.

## Repositories inside WSL

On Windows, a repository opened through `\\wsl.localhost\...` (or `\\wsl$\...`)
runs Git inside that distribution, so its identity, configuration, signing, SSH
keys, credential helper and hooks are WSL's own. Saving a file keeps its Linux
permissions. The Git hooks installed from the Hooks page start the Windows app
from WSL, which needs WSL interop (on by default), as does editing earlier
commits.

A drive letter that stands for a WSL folder, as `pushd \\wsl.localhost\...` in
Command Prompt or `net use` makes, opens the same way. A folder under `/mnt/c`
opens as the Windows folder it is. Names Windows does not allow, such as ones
containing `:` or `?`, show in Git but cannot be opened in the editor.

Language servers and formatters are the distribution's own when its login
shell's `PATH` has them, else the Windows ones. Windows cannot watch a folder on
the share, so the app checks it from inside WSL every two seconds. Pushing and
pulling use the credential helper or SSH agent set up inside WSL.

Starting `wsl.exe` takes about 100 ms, so the app keeps up to four `bash` shells
running in the distribution for the Git commands that only read and for the
files a search reads. They end after five idle minutes or when the app closes.
Commands that change the repository, and everything when a shell cannot run,
start `wsl.exe` as usual.

## Repositories in containers

**SSH or Docker** → **Docker / Podman** on Home lists the running containers of Docker and Podman. Choose one, then a folder in it. Git, the Editor, search, file transfer and the terminal work as they do in an SSH workspace.

The list can be searched by name or image. The eye button beside a container hides it, which helps on a machine running many; **hidden** at the top lists the hidden ones, where the same button brings one back. A hidden container stays hidden after it restarts. Right-click a container to open it, copy its name or image, or hide it. Choosing folders, those that hold a repository are marked **Git**, and the filter narrows the folder by name; SSH workspaces show the same.

- The app copies a small helper into the container and talks to it through `docker exec -i` or `podman exec -i`. Nothing is installed in the image, no port is opened, and the helper stops with the connection.
- The container needs Linux on amd64 or arm64, `/bin/sh`, Git, and one folder where programs can be written and run (`/tmp`, the home folder, `/var/tmp` or `/dev/shm`).
- A remote host set up as a Docker context or a Podman connection can be chosen next to the search field. A container opened from another machine remembers its context.
- `DOCKER_HOST` set only in a shell profile is not seen by an app started from the desktop; use a context instead.
- When Docker or Podman is installed somewhere the app does not look, set its path under **Settings → Workspace → Containers**.
- Pull requests and Issues run `gh` and `glab` on your machine, naming the project from the container's remotes. **Git setup → Git hosting** can have them connect from the container, for a server only its network reaches, or use the `gh` or `glab` inside it.
- Push and fetch use the credentials inside the container.
- A repository mounted into the container from a Mac or Windows folder is slower to read there; open the folder itself instead.

## Editing files of a remote workspace

Files of SSH workspaces and containers are edited as local ones are. Unsaved
text is kept on this computer and comes back after a crash, auto-save and
**Local history** work, and the `.editorconfig` files of the workspace are read
from the host. **Format on save** and **Organize imports on save** work too; the
formatters and language servers run on the host.

## Language servers of a remote workspace

In SSH workspaces and containers the language servers run on the remote host,
where the files, toolchains and dependencies are. Everything the Editor does
with them works as it does locally: completion, hover, definitions, references,
rename across files, call hierarchy, quick fixes, formatting, organizing imports
on save and **Load all files** in Problems. A definition outside the workspace,
such as one in a standard library, is read from the host and opens read-only.

- **Finding them** — The first file opened asks the host once, through your
  shell there, so what `.bashrc` or `.zshrc` puts on the `PATH` counts. Settings
  that point to a copy downloaded to this computer are not used there. A
  workspace's `.venv` serves Python as it does locally.
- **Downloading them** — **Download** in the Editor's language server list or in
  **Settings → LSP** installs to `~/.local/share/lazygitGo/language-servers` on
  the host. gopls needs Go there, the npm ones Node.js and npm, ty and Ruff
  Python with `venv`, Ruby LSP RubyGems, and the C# server the .NET SDK. Others
  are downloaded and unpacked on this computer and uploaded, so the host needs no
  internet access for those. A new copy replaces the old one only after it ran.
- **Limits** — Six servers run at once for one workspace, since OpenSSH allows ten
  sessions on a connection by default and Git and the terminals need some. The
  servers end with the connection.
- **Formatters** — A formatter set in **Settings → LSP** runs on the host when it
  is installed there; otherwise the language server formats.

## Open a repository from the terminal

After setup, run `lazygitgo .` or `lazygitgo "path/to/repository"`.
Relative paths use your current directory. Git must be on `PATH`. The command
returns immediately. If lazygitGo is already running, it focuses that window and
opens the path in a new tab, or selects its existing tab. A Git repository opens
the full workspace; a plain folder opens the Editor-only workspace without
running `git init`.

**Command line** at the foot of the Home page, also in the command palette, lists
everything the command can do, with lines to copy.

### macOS

Move `lazygitGo.app` to Applications and open it once. When `/usr/local/bin`
exists and you can write to it (for example after installing Homebrew on an
Intel Mac), the app links the `lazygitgo` command there on its own. Otherwise
open the command palette and run **Install the lazygitGo terminal command**;
macOS asks for an administrator password once. Then open a new terminal:

```sh
command -v lazygitgo
lazygitgo .
```

To install it by hand instead:

```sh
sudo mkdir -p /usr/local/bin
sudo ln -sf /Applications/lazygitGo.app/Contents/Resources/lazygitgo /usr/local/bin/lazygitgo
```

The v1.0.2 DMG has no bundled launcher. From a source checkout, use
`sudo install -m 755 resources/darwin/lazygitgo /usr/local/bin/lazygitgo` instead.
For installation without administrator access, use `~/.local/bin` if it is on your `PATH`.

The launcher returns immediately and opens the repository in the running app, or starts lazygitGo when it is not running.
It finds `lazygitGo.app` in
`/Applications` or `~/Applications`. For another location:

```sh
LAZYGITGO_APP="/path/to/lazygitGo.app" lazygitgo .
```

### Windows

The installer adds the app's folder to your user `PATH`. For new installs,
the default is `%LOCALAPPDATA%\Programs\lazygitGo`.
Open a new terminal after installing:

```powershell
lazygitgo .
lazygitgo "C:\Projects\Repository with spaces"
```

If the command is missing, check `Get-Command lazygitgo` in PowerShell or
`where lazygitgo` in Command Prompt. You can always launch by its full path:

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
Get-Command lazygitgo
```

### Linux

Packages provide `lazygitgo`; the standalone installer uses `~/.local/bin`.
If upgrading from v1.0.0 through the in-app updater, reinstall a newer package
once to install the launcher. System-managed packages should be updated with
their package installer.

### Stop the background terminals

Terminals go on in a background process when lazygitGo quits (see **Keep
terminals running** under [Common workflows](#common-workflows)). Two commands reach it, also when no
window is open:

```sh
lazygitgo status server          # what runs in the background; --json for scripts
lazygitgo server stop            # end every background terminal and the process
```

`server stop` does not ask: whatever runs in those terminals is ended, unsaved
work included. It exits with 0 once they are gone, and 1 when nothing was running
or something did not end. An open window shows its terminals as ended, or closes
them, and its **Terminals** page opens a new one. Tabs, splits and folders are kept, and come back
with new shells. On Windows, PowerShell does not wait for the
command; add `| Out-Host` to have it wait.

## Let scripts and agents use the terminals

These commands list, read and type into the terminals that lazygitGo keeps
running in the background, also while no window is open. One coding agent can so
give another a task, wait for it and read the answer:

```bash
lazygitgo agent prompt codex "Review the last commit" --wait --timeout 600000
lazygitgo agent read codex --lines 60
```

| Command | What it does |
| --- | --- |
| `agent list`, `agent get <target>` | The agents, and what each is doing: `idle`, `working`, `blocked` (it needs you), `done` or `unknown` |
| `agent prompt <target> <text>` | Sends a prompt. `--wait` returns once the agent has finished or needs you |
| `agent wait <target>` | Waits for that without sending anything; `--until blocked` waits for one state |
| `agent read <target>` | Prints the last 80 lines of its terminal |
| `agent send-keys <target> <key>...` | Presses keys, such as `enter`, `esc`, `up`, `ctrl+c` or `y`, to answer a question |
| `agent rename <target> <name>` | Names an agent, to use as its target |
| `pane list`, `pane get <pane_id>`, `pane current` | The terminals, with or without an agent |
| `pane run <pane_id> <command>...` | Types a command and Enter |
| `pane send-text`, `pane send-keys` | Types text without Enter, or presses keys |
| `pane read <pane_id>` | Prints the last 80 lines |
| `pane wait-output <pane_id> --match <text>` | Waits for a line with the text, or with `--regex` a match. What is already there counts, the command you typed included |
| `agent start <name> --kind <agent> --pane <pane_id>` | Starts an agent in a terminal at its prompt, names it, and returns once it is ready. Run by an agent, it makes the new one a sub-agent of that agent, listed below it. Words after `--` go to the agent |
| `agent focus <target>` | Shows an agent's terminal |
| `pane split`, `pane close`, `pane focus`, `pane zoom`, `pane resize`, `pane swap`, `pane move` | Arranges the splits. `lazygitgo pane --help` has the options |
| `tab list`, `tab create`, `tab rename`, `tab focus`, `tab close` | The same for tabs, and with `workspace` in place of `tab` for workspaces |
| `integration status`, `integration install <agent>`, `integration uninstall <agent>` | The hooks by which [other agents](#conversations-of-other-agents) say which conversation runs. `integration install guide` teaches the agents on this computer these commands |
| `notification show <title>` | Shows a system notification through the open window: `make; lazygitgo notification show "Build finished" --sound done` |

Agents in WSL terminals are found too. A script inside WSL calls
`lazygitgo.exe`. Terminals of SSH hosts and containers are not in these lists.

What arranges tabs, splits and workspaces needs the open window, and fails with
`no_foreground_client` without one. It leaves what the window shows as it is,
unless you add `--focus`.

A target is an agent's name, its `pane_id`, or its kind, such as `claude` or
`codex`, while only one of that kind runs. `$LAZYGITGO_PANE_ID` has the `pane_id`
inside a terminal. `--timeout` is in milliseconds; without it a wait has no end.
`--lines`, `--source visible` and `--ansi` choose what is read. Add `--help` to a
command for the rest.

The commands, their JSON answers and their exit codes follow those of
[herdr](https://github.com/herdrdev/herdr): 0 for done, 1 for a failure, with its
code on the error output, and 2 for a command that is not said right. A prompt is
refused with `agent_blocked` while the agent asks something. Terminals over SSH,
and any while **Keep terminals running in the background** is off, are not
reached; terminals that an older version started can be listed, and need a new
one for the rest.

### Conversations of other agents

lazygitGo finds out by itself which conversation runs in a terminal for Claude
Code, Codex, OpenCode, Pi and Grok, to go on with it after a restart. Others have
to say so: OpenCode (to tell two in one folder apart), Pi, Oh My Pi, Kilo Code,
Hermes, GitHub Copilot, Cursor, Devin, Droid, Kimi, Qwen Code, Qoder, Mastra Code,
Antigravity and Letta Code. **Settings → Terminal → Conversations of other
agents** adds a small hook or plugin to the settings of an agent you choose, and
takes it out again. Nothing is added without that. It writes the conversation's ID
to a file on this computer, and does nothing outside lazygitGo.

## Open a repository from a link

A `lazygitgo://` link opens the app from a web page, a chat or a document. The
installed app registers the scheme with the system. To make a link, choose
**Copy lazygitGo link** in the menu of a commit, a branch or a pull request, or
write one:

| Link | Opens |
| --- | --- |
| `lazygitgo://open?repo=https://github.com/owner/name` | The repository, wherever it is on this computer |
| the same with `&branch=`, `&commit=`, `&pr=` or `&issue=` | That branch, commit, request or issue in it; one of them for each link |
| `lazygitgo://open?path=/path/to/folder` | A folder on this computer |
| `lazygitgo://clone?url=https://github.com/owner/name` | The clone form, filled in |

Values are URL-encoded, so a branch named `fix/a&b` is `fix%2Fa%26b`. The address
of a repository is HTTPS or SSH, without a password or token in it.

A link only navigates: it never clones, checks out or connects to anything. When
the repository is not on this computer, the clone form opens with the address in
it; open the link again once it is cloned. When there are several clones, the app
asks which to open. It also asks before it opens a folder it has not opened
before. Repositories on an SSH host or in a container are not found by a link.

## Common workflows

| Task | Steps |
| --- | --- |
| Clone and open a repository | On Home, press the download button in the path field or `C`, or paste the repository's address into the field, which opens the form with it filled in. Enter an HTTPS, SSH, or scp-like URL, optionally choose a branch, and select a native destination parent. **Clone and open** shows Git's real progress and opens the completed repository. **Choose from your account…** lists the repositories of a GitHub, GitLab or Gitea / Forgejo account to pick from: those in **Git setup**, or the ones `gh` and `glab` are signed in to. Escape cancels Git without deleting the destination. Credential-bearing URLs are rejected; authentication uses your configured Git credential helpers or SSH agent. For large repositories, **Clone mode** chooses **Blobless** (`--filter=blob:none`: full history, file contents on demand), **Treeless** (`--filter=tree:0`: commits only) or **Shallow** (`--depth`, with a commit count). **Fetch only the cloned branch** adds `--single-branch`, and **Sparse checkout folders** checks out only the listed folders in cone mode. If the sparse step fails, the clone still opens and a notice explains why. |
| Put a local repository online | In **Add remote**, choose **Create online…**, or run **Create a repository online** from the command palette. Pick the account, owner, name and visibility (private unless you change it). lazygitGo creates it on GitHub, GitLab or Gitea / Forgejo, adds it as a remote and, when it is the first one, pushes the current branch through your push hooks. |
| Choose how Home lists repositories | The `…` menu beside the filter switches between the comfortable and the compact view, which groups them by the time they were last opened, sorts by last opened or by name, reverses the order, and shows check boxes for moving or removing several. A row's buttons show under the pointer, or once the arrow keys choose it. |
| Keep a repository out of sight | On Home, open the `…` menu of its row and choose **Move to More**, or check several and move them together. They go under **More**, a folded row at the end of the list. While it is folded, the count, the filter, the command palette, the tray and the lists of repositories to add leave them out. More folds again when you open a repository from it. **Move back to the list** undoes it. This hides names from view; it does not protect the folders. |
| Open a plain folder | Open it on Home as you would a repository. The workspace shows only **Editor**, with the file tree, content search and replace, editing and saving, structural file operations, and the local terminal. A notice offers **Initialize Git**; nothing is created unless you accept, and **Never show again** hides the offer for good. Plain folders are listed with the others under **Recent repositories**. If the folder already belongs to a Git repository, it opens the full Git workspace instead. |
| Open an SSH workspace | On Home, choose **SSH or Docker** → **SSH**, then select or edit a profile. Or type an address on Home or after `lazygitgo`: `ssh://user@host/path`, `docker://container/path`, `podman://container/path`, or `wsl://Ubuntu/path` on Windows; a host with no saved profile opens the form, filled in. Agent, private-key, and password authentication are supported; secrets use the OS keychain when available and otherwise remain session-only. Unknown host keys require confirmation and changed keys are rejected. Git, files, search, terminals, and transfers execute directly on the remote Linux host without a local mirror or server agent. |
| Use the right name and email | In **Settings → Git identities**, give a folder or a server (optionally with an owner, such as `gitlab.com/team`) its own name, email and signing key. lazygitGo shows the exact lines first, keeps a copy of each file, and writes ordinary `includeIf` rules to your global Git configuration, with one small file for each identity in `~/.config/git/identities`; identities you wrote yourself are listed too. Server rules need Git 2.36 or newer. Click your name at the bottom of the sidebar to see where the author comes from or to choose one for this repository alone. When the email does not fit the repository's server, a notice above the commit message offers the right identity or **Keep**; it never blocks the commit. An identity can also name an SSH key, for a second account on one server. Commits already made are not changed. |
| Stage selected lines | Click diff line numbers, then **Stage**. Shift-click selects a range; Escape clears the selection. **Select changes** (or `m` in the diff) shows the hunk actions and the line row together; the selected lines are listed by number, highlighted all at once, and can also be discarded (after confirmation) or copied as a patch. |
| Build a Custom Patch | In History or Graph, use `Ctrl+B` on a commit or historical file to add canonical whole-file patches. In its diff, press `v` to start selecting lines (their numbers can then be clicked too), pick changed lines and press `Space`, or press `A` for the current hunk. Press `B` to review the basket, preview the combined patch, then export it, apply it atomically to the working tree without staging, or send it to another worktree. This never rewrites history. Different commits cannot contribute changes to the same old/new path; additions, deletions, renames, binary files, and mode-only changes require whole-file selection. |
| Copy changes to another worktree | Open a changed file's menu and choose **Send file to worktree**, or choose **Send to worktree** in Custom Patch Builder. Change Courier freezes the selected patch, previews it against an existing destination worktree, and reports conflicts without writing. A clean delivery applies atomically as unstaged destination changes; the source and all commit history remain unchanged. To target an unchecked-out branch, create a worktree for it first. |
| Maintain linked worktrees | Open **Worktrees** to create, search, open, lock, unlock, move, or remove linked checkouts. Right-click a worktree to open it in the current window or a new tab, open it in your editor, open a worktree terminal or system terminal there, show it in the file manager, or copy its path. The chosen worktree lists its commits as **Branches** does: choose one for its files and diff, or **Uncommitted changes** above them for the work in its folder. **Compare with current worktree** diffs the two HEADs; **Fetch worktree** and **Pull worktree** update a checkout without switching to it. Locked and stale records are marked in both the list and details. **Repair worktree metadata** fixes worktree links after repositories or checkouts move; **Prune stale worktree records** removes only administrative records whose directories are gone. **Force remove worktree** is separately confirmed and can delete a dirty or locked checkout, so review its path and changes first. Over SSH, a worktree opens on the same remote host, and the local-only actions (system terminal, file manager) are hidden. |
| Apply an external patch | In **Changes**, choose **Apply patch** or press `Ctrl+I`, then select a `.patch` or `.diff` file. Review its files, diagnostics and text before applying. Clean patches apply atomically to the working tree and stay unstaged; conflicted patches cannot be applied. Cancel or Discard Patch changes neither the repository nor the source file. |
| Exchange mailbox patches | Export selected commits from their History context menu or the batch-actions menu into a local folder as `format-patch` files. Import a patch series with **Changes → Apply mailbox patch**. The import runs like `git am --3way`: authors and messages are preserved, context drift gets a three-way fallback, and conflicts use the normal Continue/Abort controls. |
| Merge a branch | In Branches, right-click a branch and choose **Merge into current**, then pick how: **Default** (a fast-forward when possible, otherwise a merge commit, following your Git configuration), **Fast-forward only** (refused when the branches have diverged), **Merge commit** (`--no-ff`) or **Squash** (stages the changes without committing; commit them yourself, with nothing else staged beforehand). Before you confirm, the dialog says whether a fast-forward is possible and lists the files that would conflict, without touching the working tree (conflict prediction needs Git 2.38 or newer). |
| Catch a secret before committing | When the staged changes add what looks like a private key or an access token, a file such as `.env`, or a file of 10 MB or more, **Commit** lists the findings and asks first. **Commit anyway** continues. The check looks for recognisable formats only, so it does not replace a dedicated secret scanner. |
| Edit a file in its diff | In **Changes**, click the code on the new side of an unstaged diff and type (or press the pencil above it). While the cursor is there, every key goes to the text, so page shortcuts do not fire; `Escape` leaves editing. `Cmd/Ctrl+S` saves; until then the tab shows a dot, and closing it, pressing **Done** or quitting asks whether to save. Staging asks too, since Git stages only what is saved. If another program changed the file meanwhile, you choose between **Reload** and **Overwrite**. The staged side, deleted, binary and conflicted files are not edited here. |
| Copy a reference to lines | In the editor, select lines, right-click and choose **Copy line reference**, or press `Cmd/Ctrl+Alt+C`. It copies the path and line numbers, such as `src/app.go:12-20`, to paste to a coding agent or a colleague. In **Changes**, the shortcut and the file's menu do the same for the lines picked in the diff. |
| See how some lines came to be | In **Editor**, select lines (or put the cursor on one), right-click and choose **History of these lines**. It lists the commits that changed them, newest first, each with its change to those lines, and **Show in History** opens the commit. Save the file first. |
| Fold fixes into earlier commits | Stage the fixes, then choose **Absorb staged changes** in **Changes → More actions → Commit** or the Command Palette. A preview shows which commit of the branch each change goes into: the newest one that touched those lines or the lines beside them. A change can go into a newer commit instead, or stay staged. New, deleted, renamed and binary files stay staged, and pushed commits are offered only when you ask. Files on disk are not changed; **Undo** takes it back. Commit hooks are not run. |
| Split changes into several commits | Choose **Split into several commits** in **Changes → More actions → Commit** or the Command Palette. It divides what is staged, or every change when nothing is. Files are grouped by kind, name, folder and what was committed together before; move files between the commits, join or reorder them, leave some out and edit the messages, then make them all. A file goes into one commit as a whole. Commit hooks run for each commit; if one refuses, the commits before it stay and the other files remain staged. **Undo** takes the commits back. |
| Read a long diff by function | Press **Fold diffs by function** above a diff, or run it from the Command Palette. Each changed function or type becomes one line with its name and line counts; click it to see its changes. Functions are found by how the code looks, for Go, JavaScript, TypeScript, Python, Rust, Java, C#, C, C++, Kotlin, Swift, PHP, Ruby, Scala, Dart, Lua, Zig and shell. Changes outside a function stay visible, and a diff that has only part of the file is not folded. |
| Check a force push before making it | When the remote has commits the branch does not, the push dialog offers **Compare old and new versions**: each commit is listed as changed, new, unchanged or removed from the remote, with its author, and a changed one shows how its change differs. |
| Resolve a repeated conflict once | Turn on **Remember conflict resolutions** in **Changes → More actions** or the Command Palette. This is Git's rerere. A conflict resolved before comes back already resolved and marked so; check it and mark it resolved, or choose **Show the conflict again**. |
| Follow one function | Right-click inside a function in the editor and choose **Function history**. The language server says where the function is; without one, put the cursor on its name. |
| Look past reformatting in blame | List the commits to skip in `.git-blame-ignore-revs` at the repository's root; blame reads it by itself. Line history does not skip them. |
| Find when code changed | **Search code changes** ignores whitespace by default: code is found however it is spaced or wrapped, blanks coming or going between words and marks, while two words stay two. Case still counts. Several lines of code can be pasted at once, and the expand button in the box opens a larger editor. Turn **Ignore whitespace** off to match exactly, spaces, tabs and line breaks included. A path follows the file or folder back through renames, and files in UTF-16, GBK, Big5, Shift-JIS, EUC or Windows-1252 are searched like UTF-8 ones. A regular expression reads UTF-8 only. **Changed lines** finds commits that added or removed a line holding the text; **Occurrence count** finds those that changed how often it appears, and takes several lines. A merge is listed only for what it changed beyond merging. |
| Find the commits that changed a file | Open the filter in History, Graph or Branches and fill **Path** with a file, a folder or a glob such as `*.go`. A bare name matches at any depth. It combines with the other fields. To search the changed code itself, use **Search code changes** in the History filter. |
| Save a commit search | In **History**, **Graph** or **Branches**, fill out **Filter commits**, open **Saved filters**, enter a name and choose **Save filter**. Choosing a saved filter fills the form so you can adjust it before searching. **Update filter** replaces the named filter. The trash button asks for confirmation. The three pages share filters within a worktree. Branches always uses the selected branch, and only Graph uses the internal refs option. |
| Pause and edit an older commit | Select the commit in History or Graph, press `e`, and confirm **Edit commit**. The later commits are replayed up to that point, and the rebase pauses with the chosen commit checked out. Edit or amend it, then press **Continue**; **Abort** restores the original history. |
| Bisect a regression | In History or Graph, right-click a known-bad commit and start bisect, naming a known-good revision. Use **Good** / **Bad** / **Skip** for each tested revision from the banner or commit menu. Git reports the first bad commit. **Reset bisect** returns to your original checkout. |
| Automate a bisect | In a local Git bisect with the standard good/bad terms, choose **Automate bisect** in the banner. Enter a trusted shell command such as `go test ./...` and choose **Run tests**. It runs from the repository root on each candidate. Exit 0 marks good, 1–124 marks bad, 125 skips that commit, and other results stop the run. **View log** shows commands, revisions, verdicts and output. **Stop tests** keeps existing marks so you can continue by hand. Review any edits left by the command before resuming. Use **Reset bisect** when finished. |
| Resume work when reopening a repository | **Settings → Behavior → Resume my workspace** is on by default: the repositories that were open come back when the app starts. Closing a repository saves its current page, commit filters and selection locally. History, Graph and Branches restore the selected commit and file and the list position. Changes remembers its file, side and filters. The editor restores the active file and cursor. An explicit navigation request takes priority. |
| Create a branch without switching to it | In Branches, press `n` or choose **New branch**, pick the branch to start from and clear **Check out the new branch**. The branch’s menu has the same under **Create → Create new branch from here** |
| Move work to a new branch | In Branches, right-click the checked-out branch and choose **Move unpushed commits to new branch**. lazygitGo creates the new branch with those commits, rewinds the original branch to the fork point from its upstream or the default branch, and checks out the new branch. Commit or stash tracked changes first. This requires an upstream or a recognizable default branch. |
| Review or open a pull request | Open **Pull Request** and select a request to read its details and checks. The current branch’s menu also has **Open pull request in browser** for its existing request. **New pull request** opens one from the app on GitHub, GitLab, Gitea / Forgejo and Bitbucket: it pushes the branch when needed, fills in the project’s template and offers a fork when you may not push. **Use this request’s code** checks a request out, opens it in a new worktree or compares it with its target. On Gerrit, **Push for review** shows the new commits, warns about any without a `Change-Id`, and pushes them to `refs/for/<branch>`. |
| Merge once checks pass | Where the target branch requires checks that have not finished, a request offers **Auto-merge…**: the server merges it when they pass, and **Cancel auto-merge** stops it. GitHub also needs auto-merge allowed in the repository’s settings. |
| See whether a commit is signed | Commit details show a badge for a GPG or SSH signature: verified, unknown signer, expired, revoked or bad. Hover it for the signer and key. For SSH signatures Git needs `gpg.ssh.allowedSignersFile`. Unsigned commits have no badge. |
| Read CI logs and re-run checks | Select a request in **Pull Request** and open **Checks**. Click a check to read its log in the app: it opens at the first error, the arrows step through the others, and you can search and copy it. Of a very long log only the end is shown. **Re-run failed** runs only the checks that failed again, **Re-run all** every one, and the button on a row just that one; each asks first, as it uses CI minutes. Re-running needs write access, reading logs does not. Each button shows only where the host can do it: GitHub Actions and GitLab CI do everything; Gitea and Forgejo what their version offers; Bitbucket Cloud has logs per step and re-runs a whole pipeline, with a token that may read and write pipelines. Other CI services, Bitbucket Data Center and Gerrit open the check in the browser. |
| Work with issues | Open **Issues**; the page can be hidden in **Settings → Workspace**. Filter by Open, Closed or All, search, and select an issue to read its description and comments. With a token that may write you can comment, delete your own comments, close, reopen and create issues. **Labels**, **Assignees** and **Milestone** beside an issue change it, and the new-issue dialog has them too; this needs write access to the project's issues, and GitLab's free plan takes one assignee for each issue. On GitLab and Gitea / Forgejo a change of assignees can replace one that somebody else makes at the same moment. GitHub, GitLab and Gitea / Forgejo only; Bitbucket and Gerrit have no issue tracker. Pictures in descriptions and comments are shown, private attachments included on GitHub, GitLab and Gitea / Forgejo; showing one fetches it from the server that holds it. Every comment box of the Issues and Pull Request pages has a **Rich text** and a **Markdown** tab for the same draft. Paste or drop pictures into either on GitHub, GitLab and Gitea / Forgejo; they are uploaded when you post. A server may take a moment to list a change it has just accepted. |
| Review a push before it goes | **Push** opens a review first: the commits to be sent, their files and diffs on the History page's panes, and warnings. From there you can pull then push, or force push with lease. The dialog maximizes and its commit list folds. With nothing to send it says so at once, without fetching, in a short dialog with the push icon. Turn off **Settings → Behavior → Review commits and files before pushing** to get the plain confirmation back. |
| See what a pull brings before it runs | A pull starts at once. Turn on **Settings → Behavior → Confirm before pulling** to list the remote's commits first and choose between merge and rebase. The list asks the remote before the pull does, which adds a wait in a large repository. When uncommitted changes stop a pull, the app names the files and offers to stash them, pull and put them back. |
| Choose the Graph's order | The Graph's sort menu offers **Date order** (the default, fast on very large histories) and **Topological order** (every parent after its children, which Git needs to walk the whole history for). Changing the order lays the lanes out again; a further page or a re-read keeps where you had panned to. |
| Put commit details below the list | Turn on **Details below the list** at the top of the commit list in the Graph, History, Branches or Worktrees (in the **⋯** menu of a narrow list); all four follow it. The commits then take the full width, and the details below them are in tabs: **Commit** has the message and the author, **Changes** the files and their diff, and **Files at this commit** every file the repository had at that commit, changed by it or not, so an old version can be read without switching to it. Type in its search to find a file by a few letters of its path, as in Quick open. Beside the list, **Files at this commit** is next to **Changes**, under the message. To leave that tab out and show only the diff, turn off **Show every file of a commit** in Settings. Drag the line between the two to share out the height; the same button puts the details back beside the list. |
| Make an author stand out | Right-click one of their commits, open **Highlight author** and choose a color. The author's name then has that color behind it in the Graph, History, Branches and file history, in every repository, until you choose **No highlight**. Several authors can have a color at once. |
| See which branches hold a commit | In the Graph, the highlighted commit lists the branches that contain it: those it was made on first, then the default branch and the checked-out one. |
| Download changes as a patch file | In **Changes**, the **More** menu offers the staged, unstaged or all changes as a patch file, and a file's menu offers just that file. A comparison between two refs can be downloaded the same way. You choose where to save first; the output of Git is written straight to the file, so the work does not grow with the number of files. Binary files are carried, the patch keeps its `a/` and `b/` prefixes whatever `diff.noprefix` says, and Git's warnings are left out. |
| Work in an unsaved file | Double-click the empty part of the editor's tab bar, or press `Ctrl/Cmd+N`, to open **Untitled-N**. Saving asks where to put it, inside the workspace or outside it, and the tab becomes that file. Closing one that holds text asks first, and recovery brings it back. The status bar names the language of the file in front; click it to choose another (for an unsaved file without a suffix this also sets the highlighting). |
| Open a dropped file | Drop a file on any page to open it in **Editor**. Text, images or line counts too large to open are refused with a notice. A folder opened only for a dropped file is not indexed for search until you ask. |
| Preview Markdown in each column | Every editor column has its own **Preview** and **Edit** switches, so two columns on the same Markdown file can show one rendered and the other as source. A new column starts like the one it was split from, and **Settings** keeps the last choice for the next file. |
| Give code more room | **Settings → Behavior → Show tabs above diffs** turns the tabs above diffs off. Zen mode keeps its tabs, which carry the file's name and the close button. |
| Hide the line counts of commits | **Settings → Behavior → Show line changes beside commits** turns off the green and red squares at the end of each commit. Git then no longer counts the lines of the commits on screen; the list itself shows as fast as before, as the counts always came after it. The counts of a commit you open stay. |
| Tag commits your own way | Commit types such as `feat:` and `fix:` show as colored tags in History, Graph and the other commit lists. **Settings → Behavior → Custom commit tags → Manage commit tags** opens a dialog with two lists. **Your own tags** starts empty: enter what the titles start with, such as `MR!`, write the text of the tag and choose its color. **Recognized types** has merge, feat, fix and the others: change what the titles start with, the text or the color of any of them, and restore the original with one button. The switch at the end of a row turns that tag off, and its titles then show as they were written; the other buttons show while the pointer is on the row. To have `MR!` shown as a merge, for example, add it to the starts of merge. Separate several starts with commas; each belongs to one tag. Case is ignored, a word matches as a whole (`MR` does not match `MRI`), and the longest start that fits is used. The words a type has from the beginning count with their mark, as in `feat:`; what you add counts wherever a title starts with it. The start is taken off the title beside the tag; hover to read the whole title. A color is made a little lighter or darker where a theme needs it to be read. The commits themselves do not change. |
| Change the language | **Settings → Appearance** switches the whole interface, the in-app guides, [BlockNote Editor](#blocknote-editor) and the date labels between English, 简体中文, 繁體中文, 日本語, 한국어 (Korean), Español and Français. Search in Settings scrolls to the setting you pick. |
| Add custom commands | Use **Settings → Commands**. Each command runs in the repository root and can have an optional shortcut and workspace scopes. Placeholders such as `{{branch}}`, `{{commit}}`, `{{file}}`, `{{tag}}`, `{{stash}}`, `{{remote}}`, and `{{root}}` expand to shell-quoted values. Press `:` for a one-off command (locally, not for an SSH workspace); output is recorded in the command log. |
| Edit files in lazygitGo | Open **Editor**, select or quick-open a file, and edit its persistent tab. Use Ctrl/Cmd+S to save; a dot marks unsaved tabs. Closing asks whether to save or discard changes. Right-click the code editor and choose **Format Document**, or select one non-empty range and choose **Format Selection**. Choose what formats which files in **Settings → Editor → Formatters** ([details](#your-own-formatters)); without a rule, the language server formats. Formatting runs asynchronously with a 10-second timeout. Errors, unexpected empty output, and further edits leave the buffer unchanged; successful formatting is one undoable edit. **Settings → Editor → Format on save** formats a file each time you save it with the shortcut, and **Organize imports on save** has its language server sort the imports, removing unused ones where the server does that. Both are off at first. The file is saved before it is tidied, so a slow or failing formatter never holds a save back; auto-save does neither. Choosing a completion also adds the import it needs, and **Quick Fix** runs the server's own commands, when the server offers them. The right-click menu goes to implementations and type definitions and shows the call hierarchy; `Ctrl+Shift+T` finds a symbol of any file by name. |
| Search the workspace | Press `Ctrl+Shift+F` in **Editor**. Results appear after the first scan page, then continue loading in the background until all matching files and occurrences are included. Partial counts carry `+`; completed counts are exact. Use case, whole-word, regular-expression, folder, and include/exclude filters to narrow the search. Right-click a folder and choose **Search in folder** to scope the search to it. See [Code search, index and exclusions](#code-search-index-and-exclusions). |
| Manage editor tabs | Right-click a file tab to close it, other tabs, tabs to the right, or all tabs, or to copy its absolute or repository-relative path. `Ctrl/Cmd+Shift+W` reopens the tab closed last, at the line it was on. |
| Manage files and folders | Use **Editor → New File / New Folder**, or right-click an explorer row to create, rename, delete, view Git file history, or copy paths. Creation starts in the selected folder; deleting asks for confirmation. **Open in explorer** uses the host file manager locally and launches `Narwhal` with `DISPLAY=:0` on an SSH host. |
| Move, copy, and transfer files and folders | Drag an explorer file or folder onto another folder to move it. Drop native files or folders anywhere in the Explorer: local workspaces copy sources recursively without overwriting; SSH workspaces upload through SFTP. Both show aggregate byte/item progress and **Cancel**. Cancelling a local import stops between I/O chunks and removes only incomplete outputs owned by that import; closing the workspace also cancels its imports. Remote files and folders can be downloaded from their context menus, with progress, collision choices, cancellation, and retries. Open editor tabs and unsaved buffers follow renamed or moved files. |
| Use and position the terminal | Open the status-bar terminal icon. Its toolbar position menu docks the same live terminal at the **Bottom**, **Left**, **Right**, or **Top**, including beside the Editor. Choose the default for new docks in **Settings → Terminal**, which has every option of the terminals. Moving the dock preserves running shells, tabs, splits, search, and scrollback. Use **+** after the last tab for an independent tab. Each pane has a header: with the pointer on it, its buttons search it, split it to the right or below, give it the whole tab, or close it. A pane with the whole tab says **Zoomed** and how many panes the tab has; click that to bring them back. Drag a pane by its header or the dots in the middle: drop it on an edge of another pane to put it there, on the middle to change places, on a tab to move it into that tab, or on **+** to give it a tab of its own. Drag tabs to reorder them. Double-click a name, or use the right-click menu, to rename. Closing a tab asks for confirmation only when that tab contains multiple shells. An individual terminal’s **X** asks whenever any other terminal exists; the last terminal closes directly. Maximize in the toolbar fills the content area; restore returns to the previous dock width or height. |
| Choose the shell of new terminals | **Settings → Terminal → Default shell** takes one of the shells found, or a path or command you type, such as `fish`, `C:\msys64\usr\bin\zsh.exe` or `wsl.exe -d Ubuntu fish`. The button beside it starts it once to see whether it works. Empty uses the system's shell; so does one that is missing, fails or ends at once, and a message says why. Terminals over SSH and in WSL folders keep the shell of that system. |
| Keep terminals running | **Settings → Terminal → Keep terminals running in the background** is on at first. Shells go on when you close their repository's tab and when lazygitGo quits, updates or crashes; open the repository again to return to them, with their tabs, splits, names and scrollback. Closing a terminal still ends it, and **End all background terminals** below the switch ends every one after asking, also those of repositories that are not open; the **Terminals** page then closes and leads Home. They do not outlive a restart of the computer or signing out. On an SSH host or in a container this needs Python 3 there; nothing is installed. Such a shell also goes on when the connection is lost: lazygitGo connects again by itself and shows what was written meanwhile. Closing the terminal ends it there. **End all background terminals** reaches only those of this computer. |
| Go back to earlier terminals | lazygitGo keeps up to 48 copies of how your tabs and splits were. **Settings → Terminal → Earlier terminals** lists them and brings one back beside what is open. |
| See the text from before a restart | **Settings → Terminal → Restore the text of terminals** is off at first. When on, what each terminal on this computer shows is saved in files here, and comes above the new shell after a restart. Passwords and keys on screen are saved too. |
| Use the terminal like tmux | Choose `Ctrl+B`, `Ctrl+A` or `Ctrl+Space` in **Settings → Terminal → Prefix key**. Press it, then one more key: `c` opens a tab, `v` and `-` split, `h` `j` `k` `l` move, `z` maximizes, `x` closes, `r` resizes, `[` is copy mode, and `?` lists all. Pressed twice, the shell gets it. It is off at first. **Customize** beside it changes, switches off or restores the keys that follow; those that move between splits and tabs, and `?`, stay as they are. |
| Copy with the keyboard | `Ctrl+Shift+Space` starts copy mode in the terminal, whose keys are those of vi: `h` `j` `k` `l`, `w` `b` `e`, `0` `$`, `g` `G` and `Ctrl+U` / `Ctrl+D` move, `v` and `V` select, `/` and `?` search, `n` and `N` repeat it, `y` or `Enter` copies and leaves, `q` leaves. |
| Get terminals back after a restart | **Settings → Terminal → Restore terminals that have ended** is on at first. When you open a repository again, its local terminal tabs, splits, names and folders come back with new shells, also after the computer restarted. With **Start coding agents again**, also on at first, the agent that ran in a terminal is started again. Claude Code, Codex, OpenCode, Pi and Grok go on with the same conversation, and more once you let them say which it is ([details](#conversations-of-other-agents)); where lazygitGo cannot tell which one it was, Claude Code and Codex show their own list to choose from, and the others start a new one. Any other program is started again only if it tells the terminal how (OSC 7577). |
| Act on a terminal with the mouse | Right-click inside it, or on its header, to rename, split, maximize, move or close it; a split starts in the folder this terminal is in; inside, the menu also copies, pastes, selects all and clears. A program that uses the mouse itself gets the click: hold `Shift` for the menu then. |
| Start fewer terminals with the app | The terminals of all workspaces start when lazygitGo opens. Turn off **Settings → Terminal → Start every workspace with the app** to start only the workspace you have open, and each other one when you choose it. Terminals kept running in the background go on either way. |
| Make the terminal you are in stand out | **Settings → Terminal → Fade the splits you are not in**, off at first, makes the other splits of the tab paler. |
| Look at a sub-agent | An agent that another one started with `lazygitgo agent start` is below it in the **Agents** list. Click it to see and use its terminal over the page, without leaving your tab; **Go to its terminal** takes you there. The arrow on the agent above folds its sub-agents, and then shows how many there are, in the color of the one that needs you most. When a sub-agent finishes there is no notification, only when it needs you. |
| Start a coding agent | The arrow beside the **+** of the terminal tabs lists the agents that are installed, and starts one in a new tab. Programs you named under **Settings → Terminal → Other coding agents** are there too. On an SSH host or in a container, the list shows the most common agents, whether or not they are installed there. The command palette of the terminals has the same. |
| Keep an agent at the top | Point at it in the **Agents** list and click the pin, or right-click it and choose **Pin to the top**. It stays there, in both groupings, until that agent ends. |
| See the terminal an ID stands for | Agents write the IDs of terminals, such as `59e6b99916ba1e73`. `Cmd`+click (macOS) or `Ctrl`+click one in a terminal: on the **Terminals** page that terminal opens over the page, elsewhere you go to it. |
| Edit a line with the macOS keys | `Cmd+←` / `Cmd+→` goes to the start or the end of the line, `Option+←` / `Option+→` moves by a word, `Cmd+⌫` erases to the start and `Option+⌫` a word. |
| Use Option as Alt (macOS) | **Settings → Terminal → Option key**. **Automatic** makes Option the Alt key of programs, as Claude Code's shortcuts need, with the US and ABC keyboard layouts, and leaves it to type special characters with others. It is for terminals opened from then on. |
| Copy and paste in the terminal with the mouse | **Settings → Terminal → Copy on select** copies what you select, and **Copy or paste with a right click** makes a right click copy the selection, or paste when nothing is selected, instead of opening the menu. The first is on from the start, the second off; with the second off, a right click opens the menu. A notification in the app says that something was copied, here and elsewhere; **Notify when something is copied** turns it off. |
| See what your agents are doing | A mark shows whether a coding agent is working, needs you, or is done, on its terminal, on the repository's tab and on the **Terminals** page, which also says for how long. Its **Agents** list has a group for each workspace, or for each state, those that need you first: the button above it chooses; click a heading to fold the group. A turning mark is **Working**, a yellow one **Needs you**, a small green dot is an agent at its prompt, and a larger one is **Done**, which stays until you look at the terminal. The tab and the header of a terminal show the same of any command that runs for three seconds or longer: a ring while it runs, green when it has ended. The sounds are only for agents: one plays when an agent asks you something, and another when one finishes while you are not looking at its terminal. What an agent is, and what it is doing, is told by the rules of [herdr](https://github.com/herdrdev/herdr), from its program, its title, the progress it reports and its screen; they know Claude Code, Codex, Gemini CLI, OpenCode, Pi, Cursor, GitHub Copilot, Amp, Qwen Code and more. Agents in WSL, in containers and on SSH hosts are found too, where the other system is a Linux; nothing has to be installed there. That also goes for WSL started by hand in a shell of Windows, but not for `ssh` or `docker exec` typed into a local terminal: open the host or container from Home instead. A command that only looks after an agent, such as `pi update` or `claude login`, is not listed. One that you suspend with `Ctrl+Z` stays listed as it was. Listed too is any program that reports its state to the terminal (OSC 7501), even if lazygitGo does not know it. Of other agents, and where the state cannot be told, only **Running** is shown. Add agents that lazygitGo does not know in **Settings → Terminal → Other coding agents**, by the name of their program. |
| Be told when a terminal needs you | While you are not looking at the terminal, a system notification tells when an agent needs you or is done, and when a program asks to notify you. A command that took over 10 seconds is told of when it ends while you are in another app. A click on the notification goes to the terminal. Choose which ones you want in **Settings → Terminal**. A sound also tells when an agent needs you or is done; **Settings → Terminal → Sounds** turns it off, lets you hear both, and has a bell, a frog, a water drop or a short WAV, MP3 or OGG file of your own for each. |
| Give an agent an image | Paste it into the terminal with the paste key, or drag the file there from outside. Claude Code, Codex, OpenCode and Pi take the path that is pasted for the image. A copied picture, as of a screenshot, is first kept as a file in your cache folder for a week. In a terminal of an SSH host or a container, the files are sent there first, up to 100 MB at once and no folders, into `~/.cache/lazygitGo/sent-files`, where they go after a week. An agent that reads the clipboard through the terminal gets a pasted picture directly. |
| See the background through the terminal | **Settings → Terminal → Terminal transparency** is at 100% at first; drag it down for less. The background effect shows through the terminals. So does the Home image, on the **Terminals** page by itself and in open repositories when **Show in open repositories** is on. Programs that paint a background of their own still do. |
| Jump to any terminal or agent | Press `Ctrl+Shift+K`, or type `$` in the Command Palette. It lists the terminals of every repository, agents that need you first. |
| Set the text of terminals | **Settings → Terminal → Terminal text** has a font, size, weight and line spacing of their own, apart from the interface and code. JetBrains Mono comes with the app and is the default. Icons that a font lacks are drawn from a [Nerd Font](https://www.nerdfonts.com) that comes with the app too, so none has to be installed. |
| Change the colors of terminals | Each theme brings its own. To set them yourself, open the theme list, choose **Customize theme** and go to **Terminal colors**: text, background, cursor, selection and the 16 ANSI colors. Colors marked **Auto** follow the theme until you set them. They are also in the theme's JSON, under `terminal`. |
| Find a terminal command | Press `Ctrl/Cmd+Shift+P` on the **Terminals** page, or choose **Terminal commands** in the Command Palette elsewhere. It lists what can be done with the terminal in front, with the keys: tabs, panes (split, move to, swap, maximize, rename, close), copy, paste and search, workspaces, agents, text size and updates, and then every terminal and agent to go to. Type `theme` to choose a theme. |
| Review changes beside the terminal | On the **Terminals** page, press **Files & Changes** (**Files** in a folder without a repository) at the right of the terminal tabs, or `Ctrl+Shift+G`. A card opens beside the terminals with the tabs **Changes**, **Editor**, **Graph** (with its switch to **Commits**), **Branches**, **Worktrees**, **Stash**, **Tags**, **Reflog**, **Compare refs**, **Pull Request** and **Issues** (unless the repository tracks its issues elsewhere), each loaded when you turn to it, of the folder the terminal is in, and follows it as you `cd`. Choose which tabs are there, and drag them into your order, at **Settings → Terminal → Tabs of the folder panel**. Where the panel is too narrow for all of them, the last ones move behind the **⋯** button, one by one. A hidden tab still shows while something leads to it, such as a file clicked in a terminal. The repository around that folder does not have to be open: it is read behind the card, without a tab. A folder without a repository shows its files alone. The bar under the panel has the folder's path, errors, the documentation and the command log, and in **Editor** the problems and language servers of the open files and the language of a temporary one. It also shows the CPU and memory lazygitGo uses: click it for details and live updates, right-click it to hide it, and right-click that bar or open **Settings → Terminal** to show it again. The home folder and whole drives list each folder as you open it. Such folders, and others with a great many files (over 25,000 without a repository, over 200,000 in one), are not indexed on their own: click the index button in the Editor and confirm to index one, until you close it. PowerShell, cmd, zsh and fish say which folder they are in; for other shells, and shells started before this version, the card stays with the folder they started in. In an open repository, the tabs are the ones of the repository's own tab: what you choose, stage or write in one place is in the other. Going between Changes and Editor stays on the same file, and a file clicked in a terminal opens in the card. Drag the divider to resize the card; a diff goes side by side once there is room for it, if you chose that layout. `Ctrl+Shift+M` or the enlarge button gives the card the room of the terminals, which run on; `Escape` gives it back, and then returns to the terminal. The collapse button at the right of the terminal tabs folds only the terminals to a narrow strip, whose button brings them back. The pin keeps the card on one repository while you use the terminals of another. The tab button, or a middle click on a changed file, opens the same in the repository's own tab, where **Back to the terminal** leads back. The two shortcuts can be changed at **Settings → Terminal → Terminal shortcuts**. |
| Manage every terminal | Open **Terminals** at the bottom of Home, or run **Open Terminals** in the Command Palette. The first entry on that page, **Workspace** until you rename it, is always there: its terminals belong to no repository and start in your home folder, so you can use it without opening one. The **+** button above the list makes a workspace of its own in the folder on show; right-click an entry to rename it, give it a color, go to its repository, make or open a worktree of it, or close it. Drag an entry onto another to put it there, or use **Move up** and **Move down** in its menu; the order is kept. Each entry remembers whether its panel with the files and changes was open, until the app quits. A pinned panel stays for all of them, and so does any panel while **Settings → Terminal → Keep the folder panel open between workspaces** is on. Drag the line between the two lists to give one more room, or collapse them to a strip of colors with the button above the list. The page also lists the open repositories that have terminals, then those that are not open but have terminals running in the background; a repository leaves the list with its last terminal; choose one to use its terminals. They are the same terminals as in the repository's own tab, not copies. Coding agents that run in them (Claude Code, Codex, Gemini CLI, OpenCode, Pi, Aider and others) are listed below the repositories; choose one to go to its terminal. Agents inside SSH, WSL or a container cannot be seen. |
| Use an external editor | Set **Settings → Editor**, then click its editor button. Neovim opens in a terminal. |
| Edit several commits | Select rows with checkboxes or `Ctrl+Space`, then use **Batch actions** or the right-click menu. Rewrites require consecutive commits on the current branch. With exactly two selected, **Compare the two commits** shows what changed from the older to the newer. |
| Cherry-pick or revert with options | Right-click a commit and choose **Cherry-pick onto current branch** or **Revert commit**. **Do not commit** leaves the changes staged for you to edit. **Record the original commit** adds the source hash to a cherry-picked commit's message (`-x`). For a merge commit, pick the parent whose changes it is compared with. |
| Tidy up the latest commits | Right-click the oldest commit to change and choose **Rewrite history → Interactive rebase from here**. The rebase plan opens with that commit and every later one; nothing runs until you start it. |
| Push only some commits | Right-click a commit of the checked-out branch and choose **Push up to this commit**. The dialog lists what is pushed and how many later commits stay local. It never forces the push. |
| Act on a branch or tag from a commit | Right-click a commit and open **Branches and tags** to check out, merge, rebase onto or delete what points at it. A local branch there can also be checked out straight from the top of the menu. |
| Work with a branch you are not on | In Branches, right-click it: **Push** sends it without checking it out, **Sync → Set upstream…** picks the remote branch it follows, **Compare → Compare with upstream** shows how the two differ, and **Create → Create a tag here** tags its latest commit. **Open on remote** opens its page on the host. |
| Move the current branch to another one | In Branches, right-click the target and choose a soft, mixed or hard reset under **Reset**. On the checked-out branch, the same menu resets it to its upstream. |
| Handle several branches | Select branches in Branches, then use the right-click menu to push, pin, delete or copy the names of all of them. |
| Resolve conflicts | Choose or edit hunks, stage each resolved file, then continue the interrupted operation. |
| Recover work | Use Reflog to inspect earlier states and create a branch, check out, or reset after confirmation. The **Safety Journal** page, also behind **Activity & recovery** in the status bar, lists recorded operations, named checkpoints, discarded files and conflict recovery in one timeline that can be searched and filtered. Choose one to see the branch, staging area and files of that moment beside their changes from now, then undo it all, take back only the open file or several you select, or start a branch there. By default the journal records staging, discarded lines, hard resets and Continue, Skip or Abort; **Full** adds a recovery point before most other actions and can be slow in a large repository. Undo refuses when newer content or Git state does not match, so later work is not overwritten. See [Operation and workspace recovery](operation-recovery.md). |
| Adjust the workspace | Drag dividers; use expand/shrink icons for full-window views. The folder button toggles directory grouping. Pane sizes, folds, the terminal's share, directory grouping and list sorting are shared by every tab and remembered across restarts. |

All workspace sections are visible by default; choose which ones to show in **Settings → Workspace sections**. **Settings → Workspace → Repository start** chooses the section a repository opens on.
The Header and Status bar buttons are also all visible by default and can be hidden independently under
**Settings → Workspace → Toolbar buttons**, including hiding every button in either group. The repository path
and its copy button always remain in the Status bar. Hiding a button only removes that entry point; it does not
stop terminal sessions, background refresh, or other activity.
Use **Settings → About** to check the installed version and available updates.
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
| `^` | Every file the Editor has indexed | Opens the file's history | Open it in the Editor, copy the path |
| `%` | The requests loaded on the Pull Request page, by number, title, author, branch or label | Opens the request; the first row searches the host instead | — |
| `$` | The terminals of every repository, and the agents in them | Goes to the terminal | — |
| `~` | Recent repositories | Opens the repository in a tab | — |
| `,` | Settings, by name | Opens the page at that setting | — |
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

Press **Ctrl/Cmd+Shift+A**, or choose **Open Activity Center** in the palette. It lists commands, Safety Journal
records, transfers and notices across every open
repository, newest first, with their state and time. Search by title,
repository or state; filter by **Needs attention** (warnings and errors), by
source, and—when several repositories are open—by repository. Up/Down and
Enter open a row, and Escape closes the center. A row opens its original viewer
by stable identity (the command log, Safety Journal record or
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

### Workbench

Open **Workbench** from Home. Use the group menu at the top left to
choose **All repositories** or a saved group. Existing multi-repository
Overviews appear here as groups with their names, colors and time ranges.

- **Repositories** shows local status, worktrees and branches. In **All
  repositories**, add a folder or scan for repositories. Right-click a
  repository or a checked selection to create a group, add it to another
  group or choose **View timeline** for just those folders.
- **Timeline** combines the group's commits by date. Search across the
  current scope, narrow by author or choose a time range. Expand a commit
  and choose **View diff** to read the patch in Workbench. **Reveal in
  Workbench** selects its repository in the table. Use **Clear selection**
  to return from a temporary selection to the full group.

Use **Manage groups** to edit or delete groups. Removing a repository
inside a named group changes only that group. Removing it from **All
repositories** also removes that folder from its groups after confirmation.
These actions leave files on disk intact. Neither view fetches from remotes
unless you ask.

To update several repositories at once, turn on the checkboxes, check the
repositories and choose **Fetch** or **Pull**. Both are also in the
right-click menu, under **Repository** for a single one.

- **Fetch** reads every remote. Branches and files stay as they are.
- **Pull** fetches the upstream of the branch checked out in the main
  worktree and moves the branch forward to it. It never merges or rebases.
  Repositories are skipped, with the reason, when they have uncommitted
  changes, new commits on both sides, no upstream or no branch checked out.
  Linked worktrees are left alone.

Four repositories run at a time. No password window opens for them: a
repository whose sign-in is not saved already fails, and you can fetch it
once in its own tab. **Stop** ends what has not finished, except files that
are being updated. **Retry failed** runs only the repositories that failed.
Closing the results leaves the run going; a notification brings them back.

### Overview

**Overview** is the first section of the sidebar and, by default, the page a
repository opens on; **Settings → Workspace → Repository start** chooses another.
Like the other sections it can be hidden or reordered. Editor-only folders do not
have it. The cards stand in two columns, or one when the page is narrow.

- **Contributors** shows who has been working for a period you pick, from **Last
  week** (the default) to **All time**, on every branch or on one you choose:
  how many people committed, the commit count with the change against the period
  before, a chart, and the most active people as cards or as a list. Choosing
  someone, or **All**, opens the full list in the Activity Center.
- **Commit activity** is a heat map of the last year, one square per day, with the
  longest streak and the busiest day; it can be shown as a line over the weeks
  instead. The line zooms (pinch, or Ctrl/Cmd and the wheel) and slides sideways.
  A day, or a point of the line, opens its commits, and choosing one shows it in
  History. It counts the branch chosen for Contributors.
- **Languages** shows what the repository is written in. A click on the chart, on a
  language or on the magnifier opens a dialog that counts lines, size or files by
  language, folder and file. It can be searched, narrowed to some languages, and
  shown without tests or with tests alone; choosing a file opens it in the Editor.
  It counts the last commit, not the changes since.
- **Working tree** counts staged, modified, untracked and conflicted files, as bars
  or as a pie chart.
- **Commit history** lists the latest commits of a branch; **View all** opens History.
- **Branch health** compares every branch with the default branch and groups those
  that may need care: **Merged** (safe to delete), **Stale** (no commit for 90
  days) and **Far behind** (200 or more commits behind). A click opens the branch
  in Branches; a merged local branch has a delete button that asks first.
- **Collaboration** shows how far a branch is ahead of and behind its upstream, with
  **Pull** and **Push**.
- **Recent activity** opens the command, Safety Journal record, transfer or section
  behind each item. **Open Command log** shows every command.

The history is read from Git once in the background and reused for two minutes, so
switching the period is instant. Of a very long history the newest 200,000 commits
are read first.

### What is running

An action that takes more than a moment shows in three places: the icon of the
button turns, the header names it beside the branch, such as **Pushing the
branch**, with the time once it has taken a few seconds, and a line runs along
the header's lower edge. Rest the pointer on the name for the commands running now, or press it to open the Command Log. With
animations reduced in the system's settings, the line stands still.

An action that takes over 10 seconds and ends while you are in another app is also
told in a [system notification](#system-notifications). The Dock or taskbar icon
shows progress meanwhile. A clone and an LFS transfer have a percentage; other
pushes and pulls only show that they run. The computer does not go to sleep during
a clone, fetch, pull, push, file transfer or bisect test run, though the display may
turn off; **Settings → Behavior → Keep the computer awake during long work** turns
this off.

### System notifications

They are on by default, in **Settings → Behavior → System notifications**, where
each kind has a switch of its own:

- **When a long action finishes** — it took over 10 seconds and ended or failed while
  you were in another app.
- **When my review is requested** — on a pull request.
- **When the checks of my requests finish** — they passed or failed.

A click opens the repository or the request. For the last two, the app reads your
GitHub, GitLab, Gitea and Forgejo accounts about every 5 minutes, also while the
window is closed to the tray; without an account it reads nothing. The system asks
for permission at the first notification. **Send a test notification** shows whether
they arrive, and says so when the system does not allow them.

On Linux, docks such as Ubuntu's count an app's notifications on its icon. lazygitGo
takes its own back a second after you come to its window, and after 10 seconds those
that arrive while you are in it, so that the number goes too.

A copy of each stays in **Command log → Notifications** until you quit, marked **System
notification**, whichever repository you are in. **Clear notifications** there empties
the list and also takes back those the system still shows.

### Global shortcut and opening at login

**Settings → Behavior → Global shortcut** records keys that show or hide the window
from any program. None are set at first. The keys need Ctrl, Alt or the Command or
Windows key, and cannot be ones lazygitGo already uses. On Linux the desktop has to
allow global shortcuts, and may choose other keys, which Settings then shows.

**Open lazygitGo when I log in**, on the same page, starts the app hidden in the
tray. Without a tray the window opens behind the one you are using. A development
build cannot open at login.

### After the computer slept

Automatic refresh and fetch stop during sleep and return a few seconds after it.
Then each SSH and container connection is asked for an answer, and one that is gone
is replaced in place, with your files, drafts and selection kept. When that needs a
password or a question about the host, or the host cannot be reached, the page says
**Disconnected** and offers **Reconnect**. A page where something still runs is left
alone until it ends. A terminal opened before stays on its old connection.

### Take your settings to another computer

**Settings → Storage & cache → Export settings…** saves themes, shortcuts, snippets,
hooks, commands, hosting servers, SSH profiles and preferences to one JSON file.
Passwords, tokens and passphrases stay in the system keychain. What belongs to one
computer stays there too: paths, places of programs, settings of single repositories
and history. An entry that looks as if it holds a secret is left
out and named, but this goes by patterns, so read the file before you share it.

**Import settings…** first lists what the file would change, by section, for you to
tick. Hooks, commands, formatters, language servers, external editors and background
effects run code, so they start without a tick and show their commands in full. A
section that takes a safeguard away starts without one too. Add the token of an
imported server after the import. The settings from before are kept in the
`settings-backups` folder of the app's data directory, and **Undo the import** puts
them back until the app closes.

### The sky and the weather

**Settings → Appearance → Background effect → Sky and weather** shows the sky as it is
at this hour: before dawn, dawn, sunrise, morning, noon, afternoon, sunset, the blue
hour and night, with one passing into the next. The moon is always a slim crescent, but it
rises and sets with the real one, so on some nights it is not to be seen, and the blue
hour has none. A shooting star comes now and then.

- **Time of day** follows the real time, or stays at the hour you choose.
- **Sunrise and sunset of** is the city whose sun it follows. Until you choose one, it
  is a city that keeps the same time as your computer. The app works out the sun
  itself: your place is never sent anywhere, and no server is asked.
- **Weather** changes by itself, or stays clear, foggy, overcast, raining or snowing. It is
  not the real weather of your city, but it snows only where and when it is usually cold
  enough. An overcast sky is gray, lighter toward the sun: no clouds are drawn. Rain and
  snow fall the way you set them for the effects Rain and Snow, but the snow does not
  pile up.
- **With a picture of your own as the background**, the hour and the weather change the
  light on the picture instead: gold at sunset, blue after it, dull and wet in the rain.
  **Light on your picture** sets how much. A picture taken by day in even light works
  best, as the light that is in a picture stays there.

In a dark theme the sky is dimmed, so that text on it stays easy to read. The sky is drawn
only as often as what moves in it needs: a few times a second by day, more often under the
stars, and most often while it rains or snows.

For the effect Rain, **Rain amount** goes up to a downpour: above 5× the drops grow longer
and faster, and a curtain of rain with gusts and spray falls behind them. For the effect
Snow, **Snow amount** goes up to a blizzard the same way: above 3× the wind drives the
snow, and its gusts blow the top off what lies on the ground.

### Your own background effects

**Settings → Appearance → Background effect** has a **Customize** button for an
effect of your own. Paste its code into the editor, or write it there. To have an AI
assistant write one, copy the prompt under **View AI prompt**, add what you want at
its end, and paste the whole answer back. The effect runs in the preview as soon as
it works; otherwise the line that is wrong is marked, and there is a second prompt
to send back. **Examples** has four effects to look at, to learn from and to change;
choose another at any time, and it asks first if you changed the code. **Save and use** adds it to the list, where the pencil edits or deletes it.

Most effects are a small shader: it only draws, and cannot read files or use the
network. lazygitGo first compiles it in a process of its own, and refuses loops
that would hold up the graphics card. One that fails later is left out with a
message, and one that was on screen when the app closed unexpectedly stays off
until you press **Try again**. The files are in the `background-effects`
folder of the app's data directory.

It also looks for quick flashing, which can trigger seizures. An effect that
flashes more than three times a second does not play until you choose **Play it
anyway**, and one that would only flash when sped up plays at 1.00× at most. The
check looks at samples, so it can miss an effect that flashes rarely.

To test an effect, look at it in **Light** and in **Dark**, skip ahead with **+10 s**
and **+1 min**, and try the slowest and fastest speed and the least and most of it.
The preview is smaller than the window, so the line under **It works** says how sharp
the effect will be there: the more steps it takes for each pixel, the lower the
resolution it is drawn at. **Try again** repeats a check that ran out of time.

All that never moves can go into a second function, `func Still(pos vec2) vec4`. It is
drawn once and kept, so a map with hundreds of houses and trees stays sharp, and
`Effect` draws only what moves, over it. `Still` cannot use `Time`.

An effect can also be a drawing: one Go file that starts with `import "draw"` and has
`func Effect(c *draw.Canvas)`. It draws shapes, figures and pictures that are painted
once, with structs, closures and all, so a whole scene with its stories fits. Three
of the **Examples** are such files: **Sky lanterns**, **Space** and **Medieval country**.
They are the very code that the app runs for its own effects of these names.

The app does not compile a drawing of yours but runs it step by step in a sandbox: it can
only draw and calculate, a picture may take a million steps and 16 MB, it may hold about
32 MB, and the window waits for it 12 ms at most.

The picture you choose under **Home background** shows on Home only. Turn on **Home
image in tabs** to have it behind open repositories too, where it is fainter on the
panels to keep text readable. **Background opacity** sets how strong it is in both.
**Panel opacity** sets how solid the panels are over a background effect, in open
repositories and on Home, where it counts for the picture too: at 100% they hide it.
Up to three pictures are kept: the **+** tile adds one, and a click on a picture shows it;
**None** turns the background off and keeps them.
Point at a picture for the buttons that replace or remove it.

With an effect or a picture behind Home, the landscape button at the top right leaves
only that on screen. Press it again, or Escape, to bring Home back.

### Command Log filters and incremental history

Open **Command Log** from the status bar, **Open Command log** on Overview, the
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

Availability of an action depends on the live repository state, not merely on the menu or panel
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
inspect the staged diff under **Review staged**, and then choose **Continue**. The underlying controls and operation panel are implemented in
[`internal/app/guided_conflict.go`](../internal/app/guided_conflict.go); the
three persisted styles are defined in
[`internal/app/action_controls.go`](../internal/app/action_controls.go).

Recovery guidance is record-driven. With a real selected-path record it offers
**Restore unresolved** or **Retry** through the ordinary confirmation path.
Without one it says **No recovery is available for the selected file** and shows
neither action.

### Continue and the conflict pane

**Continue** asks first. For a merge, the dialog also holds the commit message, from
Git's own text; a blank one keeps Git's. Continue stays off while files are
unresolved, and is refused if the operation changed since the dialog opened.

The conflict pane groups controls by purpose:

- **Hunk**: navigate conflict regions and see the current region or whole-file
  conflict status.
- **View**: read immutable **Base** (stage 1), **Current** (stage 2), and
  **Incoming** (stage 3) versions beside the editable working-tree **Result**.
  **Review both sides** compares Current with Incoming.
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

Open the **Safety Journal** page, choose the file's **Conflict recovery** entry, and explicitly choose **Restore unresolved** (or **Retry**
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
changing its index; **Retry** remains an explicit later attempt, not an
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
direction, and three-way option. **History actions** instead supports:

- **Remove from original commit**
- **Move out into index**
- **Move to selected commit**
- **New commit before original** and **New commit after original**

Every history edit requires selections from exactly one non-merge source
commit, a patch checked against that source, and the expected full HEAD SHA
and branch ref. Move destination must be another non-merge commit in current
HEAD history. The journal saves full hashes, patch digest, replay stage, and
stash/index progress before potentially stopping actions, so the ordinary
Operation UI can resume after conflicts or a restart. Direct Apply target,
reverse, and three-way options do not silently become history policy.

With `commit.gpgsign=true`, every commit the edit writes again is signed. When
signing fails, for example because you cancelled the passphrase, the edit stops
there. **Continue** signs that commit again, also after a restart, and **Abort**
returns to where you began. If you changed or staged files in between, Continue
leaves them alone and says so.

History editing does not support multiple source commits in one replay or
new-before on a root commit.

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

Choose **Branches → Local branches → Sync stack**. Planning fetches first,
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

### Example normal workflow

A typical interrupted-rebase workflow is:

1. Read the operation card's actual type and current step. With **Guided**
   enabled, use its live checklist, but still compare Base, Current, and
   Incoming before editing Result with the real conflict controls.
2. Choose **Mark resolved**, inspect the staged result, and repeat for all
   conflicted files. If necessary, restore the original unresolved file and
   stages from durable Conflict recovery. If a newer same-path edit causes a
   CAS refusal, keep that work and review it instead of retrying blindly.
3. Return to **Rebase TODO** and review current/pending entries. Continue only
   after conflicts are resolved and staged. Use Skip only when offered and you intentionally
   want to discard the stopped step; use Abort to abandon the operation.
4. For unrelated ordinary edits, use the Changes hunk toolbar to stage only
   what belongs in the next commit, then review and commit normally after the
   interrupted operation ends.
5. If a later Stack Sync or Custom Patch history edit is needed, create a new
   preview for that purpose and review its exact source and destination. Do
   not infer success from the preview: apply results, CAS refusals, conflicts,
   and independent push outcomes are reported separately.

When a commit cannot be signed, the rebase stops there. Fix the signing and
choose **Continue**. In an SSH workspace this needs Git 2.40 or newer on the
server, works only while the files are as Git left them, and is refused for a
commit that is being reworded.

[Verification scope and current limits →](verification.md#feature-specific-evidence-and-limits)

## Git LFS

Run **Manage Git LFS** from the Command Palette. It needs
[git-lfs](https://git-lfs.com/) where the repository is; when the app does not find
it, set its path there or in **Settings → Workspace → Git LFS**.

- **Overview** — Whether LFS is set up in this repository, its server, and the
  actions that move or delete files. **Set up** installs the filters and hooks.
  Transfers show their progress and can be canceled; what already arrived is kept.
- **Tracked patterns** — Add one, such as `*.psd`, or take one off. This edits
  `.gitattributes`, which you then commit. **Lockable** keeps matching files
  read-only until you lock them. Files already in the history stay as they are:
  the app does not run `git lfs migrate`.
- **Files** — The LFS files of this checkout, their size and whether they are here.
- **Locks** — Who holds which file. Lock a file before you edit something that
  cannot be merged, here or under **Git LFS** in its menu in Changes. **Force
  unlock…** breaks somebody else's lock, if the server lets you.

**Prune LFS files…** first shows which old versions would be deleted from this
computer. If they change before you confirm, nothing is deleted.

Changes warns when somebody else holds the lock of a file you changed. It goes by
the last time the server was asked, so refresh **Locks** to be sure. The server has
to offer file locking. LFS cannot be managed in a jj repository.

## Reviewing edits in the Editor

- **Navigation** — Use Alt+Left and Alt+Right or Ctrl+- and Ctrl+Shift+- to retrace file, search, symbol and definition jumps. The editor remembers up to 200 positions. Right-click and choose **Go to last edit** to revisit the last recorded edit.
- **Search scope** — Open workspace search and choose open, changed, staged, unstaged or unreviewed files. These scopes read the current files on disk. **Files changed from main to HEAD** compares the two named revisions to choose paths. Replace All in a restricted scope only considers files returned by that search.
- **Diff search** — Choose added lines, removed lines or both. Results show the original line number for removals and the new number for additions. An S identifies staged results. Click a result to inspect its patch, including deleted text. Diff search is read-only.
- **Copy for AI** — Right-click to copy a selection with its location, the file, or its changes against the index. Current function appears when the language server supplies matching symbols. Under **Selected files**, check open tabs and choose **Copy selected files**. These actions only write to the clipboard.
- **Compare with** — Compare the selection or file with the clipboard, or compare the file with another open text tab or the Git index. Close the comparison to return to editing.
- **File changes** — Navigate or revert changes against the index. For a saved, tracked local Git file, choose **Review and stage hunk**, inspect the highlighted change, then choose **Stage selected hunk**. Renames and conflicts use the Changes page.

### BlockNote Editor

In the Markdown editing preview, drag across table cells to select a range. Open Settings to try Focus mode or Typewriter mode. Double-click an image to enlarge it. Press Cmd/Ctrl+Shift+O to jump to a heading.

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

### Local history

Right-click a workspace file and choose **Local history → Create checkpoint**. To capture previous versions on editor saves and detected external refreshes of clean open files, enable **Record workspace history this session**. Automatic recording starts off. **Show history** opens a comparison. Browse with **Older** and **Newer**, then **Restore to editor** to make one undoable edit. Normal auto-save settings still apply.

Snapshots contain plain text in the application's user data directory under `editor-history`. The editor skips files over 1 MiB and common sensitive names such as `.env` and private keys. Name filtering cannot detect every secret. On history reads and writes, it prunes snapshots older than 30 days and retains at most 30 versions per file and 64 MiB per workspace. History is tied to the workspace and relative file path. That of a remote workspace is kept on this computer, apart for each host.

### Completion, snippets and rulers

A file can have several language servers: their completions are shown as one
list, and each question goes to a server that can answer it. The description of
a completion is asked for when it is chosen in the list. Between the brackets of
a call, the signature shows with the current parameter marked.

Where no language server completes, the Editor suggests words of the open files
after two letters. In text and Markdown files it waits for the completion
shortcut. **Settings → Editor → Complete words without a language server** turns
it off.

**Settings → Editor → Code snippets** holds snippets of your own. Type the prefix
and press `Tab`, or choose it in the completion list. In its text, `$1` and `$2`
are the places `Tab` goes through, `${1:name}` one with a default, and `$0` where
the cursor ends. **Snippet file types**, such as `.go, .ts, Dockerfile`, limits it
to those files.

**Column rulers** draws lines at the columns you list, such as `80, 120`.

### Language server versions

A language server is downloaded in its latest version at that time, and stays so
until you update it. To use another one, open its gear in **Settings → LSP →
Language Server Catalog**, choose a **Version**, and press **Install this
version**. The list is asked for from where the server is downloaded, and the
version installed now is shown below it. The choice is kept: **Update** then
installs that version again, until you go back to **Latest**. Vue is downloaded
in 2.2.12 unless you choose otherwise, the last that knows the types of scripts
without a TypeScript server beside it. Java's server is a rolling build with no
versions to choose from.

A Rust workspace may hold others, at any depth: opening a file of one that is
independent has rust-analyzer read it too. Files of the same workspace do not
start it over.

### Symbols and tags

Where the caret rests on a name, the places the same symbol is used are lit, those
that write it in another color. Files whose language server cannot tell light the
same word instead. Typing in the name of an HTML or JSX tag changes its other end
too, with a language server that can; **Settings → Editor → Change a tag's start
and end together** turns it off.

### Problems

Rest the pointer on underlined code to read its problem: how severe it is, the
rule it breaks, and links to the places the server names. TypeScript's messages
show their types as code, laid out over lines, with each reason under what it
explains, in JavaScript, Vue, Svelte and Astro files too. The first button opens
the page about the rule in the browser, where there is one: for TypeScript,
typescript.tv, which gets the error's number alone. The other copies the message.

### Compare with the saved file

**Compare with Saved File**, in the menu of a tab with unsaved text, in **Compare
with** and in the command palette, shows the text beside the file as it is on disk
now. The questions about closing an unsaved file, and about a file another program
changed, have a **Compare** button for it.

### Your own formatters

**Settings → Editor → Formatters** chooses what formats which files. **Start from**
fills in a known tool: Prettier, Biome, Ruff, Black, gofmt, goimports, rustfmt,
clang-format, shfmt, StyLua or Taplo. Any program works that reads a file from its
standard input and writes the result to its standard output; `{{file}}` in the
command is the file's path. It is not run by a shell, so pipes and `&&` are not
available. lazygitGo does not install formatters.

- The first rule that matches the file is used; the arrow moves a rule up. After
  the rules come the formatter command set in **Settings → LSP**, then the language
  server.
- **Format with** can also be the language server, or nothing at all, for files that
  must stay as they are.
- **Prefer the project's own copy** looks in `node_modules/.bin`, `.venv`, `venv` and
  `vendor/bin` of the file's folder and those above it, then on the `PATH`. This runs
  a program that came with the project, so turn it off for projects you do not trust.
- **When saving** overrides **Format on save** for these files. The file is saved
  first; a formatter that fails leaves it as it is, and says so once.
- **Only in projects with** limits a rule to projects with a file such as
  `.prettierrc` or `ruff.toml`.

**Format Document With**, in the editor's context menu, lists every way the file can
be formatted. In an SSH workspace the program runs on the host.

### Editor shortcuts

**Settings → Editor → Keyboard shortcuts** changes the keys of the Editor's
commands, with up to two shortcuts each. Click one and press the keys. After a
key that begins a shortcut of two, such as `Ctrl+K`, press the second. `Escape`
cancels and `Backspace` clears.

## Code search, index and exclusions

Editor content search (`Ctrl+Shift+F`) reads a **Flit index** of the
repository. The index records which files can contain a match, so a query
looks only at those files and returns exact lines and columns. It works for
local repositories on Windows, macOS and Linux, and for SSH workspaces.

**Search needs the index.** Until the index is ready (it is missing, still being
built, stopped, or the repository is over the size limit), searching shows a
message instead of results. Queries too short or too general to narrow the
candidates, such as `TODO`, still work: they check every indexed file, which
takes longer.

**SSH workspaces** keep their index on this computer. The files are downloaded
once, compressed, when the index is first built; each search then asks the host
which files changed, fetches the files the index picks and matches them here.
Nothing is installed on the host.

**Indexing is automatic.** Every local repository is indexed in the background
after you open it, and the index follows your edits as you save. There is no
switch to turn it off: search always uses Flit. Click the index button in the
repository header to see its state, stop or restart indexing, or **Reindex**
(delete the index and build it again). Git history and unsaved editor recovery
are unaffected by any of this.

**What is searched.** Local workspace searches use the main index for text
files up to 8 MiB. Larger logs, JSON and other text use a separate block
index within the remaining repository budget. Click the index button to
see which files are included or skipped. Large-file matches open in a
read-only preview and Replace All skips them. Unsaved tabs, including
`Untitled` tabs, are searched in memory. See [How Flit works](flit.md)
for query limits, Git-ignored logs and incremental updates.

**Settings → Cache** shows how much disk the indexes and cached author avatars
use, and offers:

- **Large file search** controls the per-file limit for block indexing.
  Choose 2 GiB (default), 1 GiB or Off.
- **Index size limit**: the most source one repository may put into its index
  (default 10 GiB; choices from 1 to 50 GiB). If ordinary files alone exceed the limit, the repository
  cannot be searched until you raise the limit, or click the index button and
  choose to index that repository anyway (this lasts until the app restarts).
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
reads its object store with; over SSH that Git is the host's. The **Jujutsu-repo** badge in the header shows when jj is active. Each refresh asks jj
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
  files. **Part of this file** in the menu of an earlier change's file does the
  same for the current hunk or the lines selected there.
- Discard one file, the checked ones, a folder or everything; **Undo** in the
  operation log brings the edits back. A file that is new in this change can be
  added to `.gitignore`, or to `.git/info/exclude` in a colocated repository,
  and jj then stops tracking it.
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
  **Revert this change** adds a change that undoes one, below the working copy.
  **Move edits into another change** moves chosen files to any mutable change.
  A rebase can put a change right before or after another one, or take the whole
  branch. **Combine divergent versions** runs `jj converge`.
- **Author and signature** edits the author and date, or signs changes with the
  key in your jj settings. It also works on several selected commits.
- **Run on this change** tests or rewrites a change with a command, runs the
  tools under `fix.tools`, or finds the change that broke something with
  `jj bisect run`. A test's edits are thrown away. Each change gets a
  folder of its own, but `git` in the command still sees the main checkout. A
  search takes a tag, a bookmark or a commit as the last good change, runs in
  the working copy and puts it back afterwards. Run only commands you trust.
- With two commits selected, **Compare what the two changes do** shows
  `jj interdiff`.
- Select several commits and choose **Batch actions → Parallelize** to make
  them siblings instead of a chain.
- A conflicted file's menu has **Resolve conflicts here**, which settles a
  two-sided conflict one part at a time and writes the file when you apply. It
  also opens the markers in the editor, keeps one side,
  or runs the merge tool set in `ui.merge-editor`.
- **Operation log** replaces **Reflog**. Select a row to inspect a past
  operation: its commits with their diff, its bookmarks and its tags each have
  a tab. The two icons beside the tabs put the commits left of their files and
  diff, or above them; the search box finds a file by its path.
  **Undo** and **Redo**, under the list, act on the latest operations and
  not on the selected row; each names the operation it would undo or redo.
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

To publish a change that has no bookmark, right-click it and choose **Push this
change**; jj makes a bookmark for it.

**Push tracked bookmarks** and **Push all bookmarks** in the badge menu publish
several at once, after the same dry run. Moving a bookmark backwards or sideways
first lists the commits it will no longer hold. **Manage remotes** adds, changes
and removes remotes with `jj git remote`.

**Delete bookmark** marks a tracked remote bookmark for deletion. To finish,
right-click its remote row and choose **Delete on remote**; a dry run first
lists the commits no other bookmark there holds. **Forget bookmark** removes
it locally and leaves the remote alone.

### Inspect history and switch modes

The commit filter takes any revset under **Advanced: jj revset**.

**Compare refs** accepts `@`, `@-` for a single parent, bookmarks,
`name@remote`, tags and change IDs. Comparisons involving conflicts use jj's
diff. **Search code changes** and file history read jj commits. File history
follows renames. **Line History** starts at the working-copy version and
can also follow a bookmark. Resolve conflicts before using Line History.

Git tag actions remain available. Git branch and index writes are disabled.
**Stash**, **Worktrees** and **Submodules** are hidden. **Pull Request** and
**Issues** work, except for what would change local Git state: updating a
branch, checking a request out and pushing for review.
If jj cannot read the repository on open, a warning appears and Git
repository actions are limited to browsing. Fix the configuration or jj
installation and reopen the repository to retry.

### Workspaces and setup

The **Jujutsu-repo** badge in the header opens a menu:

- **Add workspace**, open another one in a new tab, or forget one. A forgotten
  workspace keeps its files on disk.
- **Rename workspace** renames this one. **Delete workspace and its folder**
  forgets another one and deletes its directory for good, ignored files included.
- **Go to the parent change** and **Go to the child change** run `jj prev` and
  `jj next`.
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
kernel repository (about 1.5 million commits) the app holds about 100 MB after
opening it and about 140 MB with more than 800,000 commits scrolled through;
see [the measurements](performance.md#macos-and-windows-december-2026) and what they
count. The Git processes the app starts are not part of these numbers.

The commits of a branch in **Branches**, those of a worktree in **Worktrees** and
the **Reflog** are cut to their newest 1,000 rows in the same way as you leave the
page or turn to another repository's tab. Scroll to the end to read further again.

### Memory of language servers

A repository's language servers run while its tab is on screen, and for 10 minutes
after you turn to another one. Then they are stopped, which may give back hundreds
of megabytes each. They start again when you come back to its **Editor**, and may
need a while to read a large project. Open files and unsaved changes stay as they are.

### Memory of a search in the Editor

Turning to another page or repository clears the results of a search in the
Editor, which may be thousands of matches, and stops one still running. What you
typed stays in the field: press `Enter` there to search again.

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

### Repository health check

Press **Repository health check** on the Working tree card of **Overview**, or run it
from the Command Palette. It only reads, and closing it stops the search:

- the space the objects take, and whether Git should pack them again
- commits of local branches that no remote has, or that there is no remote
- worktrees whose folder is gone
- branches whose remote branch was deleted
- stashes older than 90 days
- missing performance settings in a repository of 20,000 files or more
- the 20 largest file versions over 5 MB in the history, and whether the
  current commit still has them

Each finding leads to the page or dialog that deals with it. What the remotes
have is as of the last fetch. A partial clone lists only the files it has.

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
Commands follow the focused panel. While the keyboard focus is on a button, the letters that change the chosen item wait: press `Escape` to go back to the list first. `Ctrl+,`, `F1`, `F6`, `Ctrl+L` and `Ctrl+;` also work while a diff is edited or its lines are selected. The terminal keeps its keys, except `Ctrl+,` and `Ctrl+;`. Uppercase letters mean **Shift + letter**.

| Context | Keys |
| --- | --- |
| Controls / panels | `Tab` / `Shift+Tab`; `F6` / `Shift+F6`; `Enter` activates; `Escape` returns |
| Jump | `;` shows a letter on every button and panel, and the letter moves the focus there without pressing anything. `;1` sidebar, `;2` list, `;3` details, `;4` content, `;5` toolbar and `;6` terminal are the same on every page. `Ctrl+;` also works while typing |
| Questions | `Enter` accepts a question that loses nothing. One that can lose work starts on Cancel and takes `Y`, or `Tab` to its red button. A held key never answers |
| Lists / search | Arrows or `j` / `k`; `/` searches; `F3` / `Shift+F3` moves between matches; `Shift+F10` opens the row menu |
| Repository tabs | `Cmd/Ctrl+T` new, `Cmd/Ctrl+W` close; `Ctrl+Tab` / `Ctrl+Shift+Tab` switch |
| Home | `C` opens remote clone; `Escape` closes the form or cancels cloning |
| Global Git actions | `p` pull, `P` push, `z` / `Z` undo / redo, `F5` refresh |
| Changes | `Space` stage/unstage, `a` stage all, `c` compose, `A` amend, `s` stash, `d` discard, `b` blame, `Ctrl+I` import patch, `M` import mailbox patch |
| Commit form | `Enter` submits the summary; `Ctrl+Enter` commits; `Escape` closes |
| Editor | `Ctrl+P` quick open; `Ctrl+Shift+F` searches workspace content; `Ctrl+W` closes the editor tab |
| History / Graph | `e` pauses a rebase to edit a commit; `r` reword, `s` squash, `f` fixup, `d` drop, `t` revert; `Ctrl+J` / `Ctrl+K` reorder; `Ctrl+B` adds the selected commit/file to Custom Patch; `B` reviews it |
| Bisect | `b` start / mark bad; `g` good; `K` skip; `R` reset |
| Cherry-pick | `C` copies selected commits; `V` confirms applying them |
| Branches | `Space` checkout, `n` create, `M` merge, `r` rebase, `u` unset upstream, `d` delete; `Shift+G` open the current branch’s pull request in the browser |
| Stash / tags | Stash: `Space` apply, `g` pop, `d` drop. Tags: `n` create, `P` push, `Shift+A` push all, `d` delete |
| Diff review | `m` turns on Select changes in a Changes diff; `[` / `]` changes hunk; `v` starts line selection (in History, line numbers are clickable only while selecting, and `Escape` leaves); `Shift+Up/Down` extends it; `Space` stages/unstages in Changes or adds selected lines to a historical Custom Patch; `A` adds the current historical hunk |
| Changes diff | `Enter` from the file list focuses the diff. `s` stages or unstages the current hunk and moves to the next remaining one if present. `t` switches between the file's staged and unstaged diffs when both rows are visible. `c` opens the commit form from either diff. |
| Diff display | `W` compares refs; `Alt+W` toggles whitespace; `Alt+U` cycles context |
| Conflicts | `F7` / `Shift+F7` moves; `Alt+1`–`Alt+4` selects current/ancestor/incoming/both; `Alt+Z` undoes a choice |
| Terminal | ``Ctrl+` `` or `Ctrl+~` shows or hides the dock from any workspace or form without changing sections; its position, tabs, splits, search and scrollback stay alive while hidden. `Ctrl+Shift+K` goes to any terminal or agent. The keys are those of herdr, and **Customize** at **Settings → Terminal → Terminal shortcuts** changes them. While the keyboard is in a terminal, `Ctrl+Shift+T` opens another tab, `Ctrl+Shift+W` closes the tab, `F2` renames it, `Alt+]` / `Alt+[` changes tabs, `Ctrl+1` to `Ctrl+9` (`Cmd+1` to `Cmd+9` on macOS) goes to a tab by its place, `Alt+1` to `Alt+9` (`Ctrl+1` to `Ctrl+9` on macOS) to a workspace on the **Terminals** page, `Ctrl+Shift+O` / `Ctrl+Shift+E` splits right / below, `Ctrl+Shift+X` closes the split, `Alt+Down` / `Alt+Up` goes to the next / previous agent, `Ctrl+Shift+F` searches (`Cmd+F` on macOS; `Enter` / `Shift+Enter` for the next / previous match), and `Ctrl+Shift+C` / `Ctrl+Shift+V` / `Ctrl+Shift+A` copies, pastes and selects all. The keys shells use, such as `Ctrl+W`, `Ctrl+P`, `Ctrl+T`, `Ctrl+R` and `Ctrl+L`, go to the shell, while `Alt+PageDown` / `Alt+PageUp` on the Terminal page still changes sections. In a tab with splits, `Alt+H` / `J` / `K` / `L` moves between them, with `Shift` it swaps them, `Ctrl+Shift+Z` maximizes one, and `Ctrl+Alt+Shift+Arrow` moves the divider. On the Terminals page, `Ctrl+Shift+N` makes a workspace, `Shift+F2` renames it, and `Ctrl+Shift+PageDown` / `Ctrl+Shift+PageUp` changes workspaces |
| Tools | `Ctrl/Cmd+Shift+P` Command Palette; `Ctrl/Cmd+Shift+A` Activity Center; `Ctrl+L` command log with user/background sections and highlighted search; `:` one-off command, `Ctrl+,` Settings |

**Background fetching:** **Settings → Behavior** controls how often every remote is
fetched and whether stale remote-tracking branches are pruned. The Branches
header offers bulk deletion of local branches whose upstream is gone. Pushing
also offers dependent branches stacked below the current branch, oldest first.

## Development

The helper for containers is embedded in the app. `make` and `make.cmd` build it first; with `go tool mygo` directly, run `go run ./scripts/containerhelper` once, and again after changing it. A build without it does everything but open containers.

Requires Go **1.27.5** and Git. Dependencies are downloaded from `go.mod`.
macOS builds run on macOS 13 or newer; Linux packages need GTK 4.14 or newer and AppIndicator.

```sh
git clone https://github.com/FleetingEcho/lazygitGo.git
cd lazygitGo
go tool mygo dev
```

### Development shortcuts

On Windows, double-click [make.cmd](../make.cmd) for live reload or run `.\make.cmd` in PowerShell or Command Prompt. The script switches to the repository root and runs the [Go command helper](../scripts/winmake/main.go). It requires Go and Git. On macOS and Linux use `make`. Both accept multiple targets and stop at the first failure.

| Windows | macOS / Linux | Action |
| --- | --- | --- |
| `.\make.cmd helper` | `make helper` | Build the helper the app copies into containers. |
| `.\make.cmd dev` | `make dev` | Start live reload. This is the default when no target is given. |
| `.\make.cmd build` | `make build` | Build into `build/`. |
| `.\make.cmd test` | `make test` | Test packages with staged, unstaged or untracked Go changes. |
| `.\make.cmd full-test` | `make full-test` | Run the full Go test suite. |
| `.\make.cmd search-test REPO=…` | `make search-test REPO=…` | Check code change search against Git on a Linux kernel checkout. Takes hours; `full-test` skips it. |
| `.\make.cmd fmt` | `make fmt` | Format Go sources in `cmd` and `internal`. |
| `.\make.cmd vet` | `make vet` | Run MyGo vet. |
| `.\make.cmd check` | `make check` | Check formatting, then run vet. |
| `.\make.cmd clean` | `make clean` | Remove build output, `.mygo` and generated Windows resources, then clear Go test results. |
| `.\make.cmd clean-cache` | `make clean-cache` | Run clean and clear the **Go build cache shared by all projects**. |
| `.\make.cmd size` | `make size` | Show sizes for `build/`, `.mygo/` and the Go build cache. Windows sums file lengths in MiB. |
| `.\make.cmd help` | `make help` | List the shortcuts. |

Use `.\make.cmd test PKG=./internal/app RUN=Theme` to test specific names in one package. Quote a filter containing shell characters, for example `.\make.cmd test PKG=./internal/app "RUN=Theme|Flit"`. Before a pull request, run `.\make.cmd check test` or `make check test`, and for a larger change `full-test` too.

### Building packages

Use `go tool mygo build -platform windows/amd64` for a Windows AMD64 installer or `windows/arm64` for ARM64.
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
translations to every catalog in `internal/app/i18n/`, inside a function given to
`register`: catalogs are built only when their language is first used.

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
