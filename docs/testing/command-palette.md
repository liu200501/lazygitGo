# Manual test checklist: Command Palette

Opening, searching, every mode, row actions, pins, history and the shell mode.
Ground rules, setup and result recording are in
[changes-view.md](changes-view.md) sections 1, 2 and 7.

## Setup

```sh
scripts/qa/make-app.sh "$QA"
scripts/qa/make-repo.sh "$QA/palette" changes
scripts/qa/make-repo.sh "$QA/palette-branches" branches
scripts/qa/make-repo.sh "$QA/palette-jj" jj
open -n --env HOME="$QA/home" "$QA/lazygitGo QA.app" --args "$QA/palette"
```

**For every command that changes the repository:** snapshot before and after,
and check that only the object named on the row changed. A destructive command
must show its confirmation, and Cancel must leave no difference.

## 1. Open and close

- [ ] `Cmd+Shift+P` and the toolbar button open it on every page and over an inline form
- [ ] It does not open on the Home picker tab
- [ ] With a dialog open (confirmation, Settings, shortcuts, command log) a toast names what to close first
- [ ] `Cmd+P` opens it with `/` filled in
- [ ] While it is open, repository letter shortcuts do nothing behind it
- [ ] Escape and a press outside close it; focus returns to where it was

## 2. Search and keys

- [ ] Empty query shows Pinned, Suggested, Recent and Navigation; "Search prefixes" folds
- [ ] Exact, prefix, word, keyword, shortcut, fuzzy and multi-word queries find the command
- [ ] Commands that cannot run are listed below those that can, with the reason
- [ ] `Up`/`Down` wrap; `PageUp`/`PageDown` jump 8; `Tab` cycles the row's actions; `Enter` runs
- [ ] A disabled row with a fix (commit with nothing staged: Stage all changes) offers it on `Tab`
- [ ] `Ctrl+B` pins and unpins; pins survive a restart and show in other tabs
- [ ] No results shows the "No commands match your search" hint
- [ ] A rebound shortcut shows its new chord on the row
- [ ] Narrow window: rows, footer and long paths stay inside the dialog

## 3. Commands (`>`)

Run one of each group and check the result, not only that the palette closed.

- [ ] Sections: every "Open …" command, hidden for sections turned off in Settings
- [ ] Tabs: new, rename, color, close, close others, to the right, all, switch
- [ ] Repository: fetch, pull, push, refresh, performance, hosting settings, continue
- [ ] Changes: commit, apply patch, apply mailbox patch, the three stash commands, discard all, discard unstaged
- [ ] History: code, line and file history search, export patch, rebase plan, checkout as branch, bisect
- [ ] Branches: force push with lease, backup, delete stale, move commits, sync stack, open pull request
- [ ] Settings toggles, themes, terminal, command log, safety journal, custom commands
- [ ] Pull, push, discard and delete only open their confirmation

## 4. Other modes

- [ ] `@` local branch: `Enter` confirms then checks out; the current branch is disabled
- [ ] `@` `Tab` actions: list commits, copy name, merge, rebase, delete; each names the chosen branch
- [ ] `@` remote branch: `Enter` confirms a detached checkout
- [ ] `#` search by message, hash, `#author:`, `#branch:`, `#changed:`; a pasted hash needs no prefix
- [ ] `#` commit actions: show in History, check out, cherry-pick, revert, branch here, copy
- [ ] `/` opens in the Editor; "Changed files only" lists changes, with stage/unstage and copy path
- [ ] `/` stage or unstage acts on the named file, including with a search box filter, a collapsed folder, selected diff lines and a partly staged file
- [ ] `^` opens file history; `~` opens a recent repository; `%` lists loaded pull requests and their filters
- [ ] Stash apply and pop: the confirmation names the stash that was picked

## 5. Shell mode (`!`)

Use only harmless commands.

- [ ] Bare `!` lists examples with the current value of each placeholder
- [ ] A Git line offers "Run it here" first; other lines offer "Run in terminal" first
- [ ] Running shows output; Cancel stops child processes; a second run is refused meanwhile
- [ ] Failed and cancelled states, Copy output, Run again, Run in terminal, Save as command, Dismiss
- [ ] Closing the palette does not stop a running command
- [ ] `Up`/`Down` recall earlier lines
- [ ] SSH workspace: shell and custom commands are disabled with a reason

## 6. Recent history

- [ ] Searches, commands and shell lines are recorded per repository
- [ ] Clicking an entry reruns it; an entry from a closed repository asks to open it
- [ ] Filter, multi-select delete, clear (with its confirm step), pause, size limit
- [ ] Clearing one repository keeps the others
- [ ] After adding or dropping a stash, rerunning an old "Pop stash" or "Apply stash" entry names the right one before confirming

## 7. jj repositories

- [ ] Pull, push, commit, continue, stash, discard, patch, rebase plan and backup commands are absent
- [ ] No mode or `Tab` action moves Git's HEAD, creates a Git branch or writes the index
- [ ] `#` commit actions offer no checkout, cherry-pick or revert

## Last results

2026-12-12, macOS, isolated QA app, safety journal on. Snapshots of the
`changes`, `branches` and `jj` repositories matched their baselines afterwards.

Passed:

- Open from the toolbar, search, disabled reasons, Up/Down, Tab, Enter
- Discard all, pull and branch delete only opened a confirmation; Cancel changed nothing
- Stash staged refused a partly edited staged file and changed nothing
- `/` stage with the named file hidden by the Changes search: only that file was staged; Undo restored it
- `@`, `#` with commit actions, `^`, `~`
- `!`: run, live output, Cancel stops child processes
- Recent, rerunning a delete entry (confirmation first), pin kept after a restart
- jj: no stash, checkout or cherry-pick rows; `@` only opens the Graph

Found and fixed:

| Issue | Fix |
| --- | --- |
| `@` listed remote branches first, so `Enter` on an empty search meant a detached checkout | Local branches lead |
| Cancelling a shell command reported "Command failed" | No failure notice after Cancel |
| Recent counted every repository's entries while listing one | Counts the listed repository |
| A Recent entry such as "Delete this branch" did not name its target | The entry names the branch, file or commit |

Noticed, not changed: `%` without Git hosting set up says "No commands match
your search", with a separate setup notice.

Not run: `Cmd+Shift+P` and `Cmd+P` themselves, opening over dialogs and forms,
PageUp/PageDown, narrow window, stash apply and pop, Save as command, history
filter, multi-select, clear and pause, SSH workspaces, and most single commands
in section 3.

Earlier issues from code reading are fixed and covered by
`internal/app/command_palette_safety_test.go`: jj offered branch checkout and
index writes; `/` stage could act on another file; stash commands were
identified by position (pins saved before the fix must be pinned again).
