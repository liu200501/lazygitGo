# Manual test checklist: Changes view

For whoever picks this up next, person or agent: every test point the Changes
view should cover, how to set up, and how to decide pass or fail. UI labels are
written as they appear in the app. Update this file when you add or change a
feature of the Changes view. See also [history-view.md](history-view.md) and
[reflog-view.md](reflog-view.md), [branches-view.md](branches-view.md) and, for
Jujutsu repositories, [jj.md](jj.md).

## 1. Ground rules

The one that matters most: **no operation may lose, lose part of, or corrupt the
user's changes.** Looks come second.

- Use throwaway repositories only. Never click around in a real project.
- One function at a time: snapshot before, act, snapshot after, screenshot.
- Judge by the comparison of disk, index, HEAD, stashes and refs. What the UI
  says is supporting evidence only.
- A click that changed nothing in the snapshot, or a result you cannot see in a
  screenshot, is "unverified", never a pass.
- Test a destructive action in three steps: read the confirmation text, cancel
  (the snapshot shows no difference), confirm (only the target differs).
- Where recovery is promised, add a fourth step: after undo, the state matches
  the snapshot taken before the action, entry for entry.

## 2. Setup (macOS)

Run from the project root. `$QA` is any temporary directory.

```sh
make dev                                    # once: builds the dev bundle under .mygo/dev; then quit it
scripts/qa/make-app.sh "$QA"                # builds a separate lazygitGo QA.app (rerun after code changes)
scripts/qa/make-repo.sh "$QA/changes"       # ordinary changes
scripts/qa/make-repo.sh "$QA/merge" merge   # merge conflicts, including modify/delete
scripts/qa/make-repo.sh "$QA/rebase" rebase # rebase conflict with an autostash
scripts/qa/make-repo.sh "$QA/jj" jj         # colocated jj repository; see jj.md
open -n --env HOME="$QA/home" "$QA/lazygitGo QA.app" --args "$QA/changes"
```

- The QA app has its own bundle id (`dev.lazygitgo.qa`) and `HOME`, so the
  installed app and its settings are not touched.
- The Safety Journal is Essential by default in the app; `make-app.sh` writes
  initial settings with it on Full. Test Full and Off (see section 6).
- Quit the app when done. The scripts never overwrite a repository: start over
  in a new directory.

Snapshot and compare:

```sh
scripts/qa/snapshot.py "$QA/changes" save "$QA/before.json"
scripts/qa/snapshot.py "$QA/changes" diff "$QA/before.json"   # only "--end" means no difference
```

`make-repo.sh changes` creates: a file with several hunks, a partly staged file,
a rename, a deletion, untracked files (also in a subdirectory), ignored files, a
binary file, CRLF line endings, a missing final newline, an executable bit
change, a symlink, a path with Chinese characters and a space, and a file name
that is also a pathspec pattern (`odd [1].txt` next to `odd 1.txt`).

**Run every write operation on a few of these special files.** In particular,
acting on `odd [1].txt` must not take `odd 1.txt` with it.

When driving the app with computer use: background `app_*` tools cannot open
dropdown or right-click menus, so ask for full control and release it after.
In the background, Return may be refused in a text field; click the button
instead.

## 3. Test points

Each entry reads: action, then what must hold.

### 3.1 List and display

- [ ] Merge / Staged / Changes sections and counts match `git status`; a partly staged file appears in both
- [ ] A rename shows its origin; deleted, untracked, binary, symlink and mode changes are all visible
- [ ] Collapse and expand a directory; Collapse all / Expand all sections
- [ ] Search files; status filters; Ignore untracked files; Unreviewed; Clear filters
- [ ] Filtering down to nothing says so, and clearing restores the list
- [ ] Outside changes (editing a file or `git add` in a terminal) refresh the view
- [ ] Switching files quickly: no loading flash, no misplaced diff, a narrow pane stays unified
- [ ] Badges stay readable on the selected row; a clean tree says "Working tree clean"

### 3.2 Stage and unstage

- [ ] One file: row button, right-click menu, `⋯` in the detail header, `Space`
- [ ] A whole directory
- [ ] Stage all / Unstage all (buttons, `a`); with a filter on, only matching files move
- [ ] Repeat with a rename, a deletion, a mode change, a symlink and the Chinese path
- [ ] Stage and unstage in quick succession: the result matches the last action

Must hold: only the index changes; files on disk are untouched.

### 3.3 Hunks and lines

- [ ] Stage hunk / Unstage hunk / Discard hunk, on the first, a middle and the last hunk
- [ ] Select changes: pick lines by number, then Stage / Unstage / Discard selected lines
- [ ] Copy selected lines; Copy the selected lines as a patch (passes `git apply --check`)
- [ ] Save only the selected lines in a stash
- [ ] Run the above on CRLF, no final newline, a partly staged file, the Chinese path and an untracked file
- [ ] Where an action does not apply (binary, rename), it is disabled or says why; it never damages anything silently

Must hold: every byte outside the target lines is unchanged, line endings and final newline included.

### 3.4 Discard and clean

- [ ] Discard one file (`d`); for a partly staged file the confirmation says both parts go
- [ ] Batch Discard; directory Discard
- [ ] Discard unstaged changes: staged and untracked files stay
- [ ] Remove untracked files: ignored files stay
- [ ] Remove untracked and ignored files: `ignored.env` and `build/` go, and undo brings them back
- [ ] Discard a deletion, a rename, an untracked file and a symlink (only the link goes, not its target)

Must hold: cancel leaves no difference; confirm touches only the target; undo matches the earlier snapshot; the confirmation promises only what actually happens.

### 3.5 Commit

- [ ] Commit box; `Ctrl+Enter`; `c` opens the full form (summary and description, type chips, character counter)
- [ ] Unstaged content stays out of the commit; an empty message cannot be committed
- [ ] Commit (amend last), from `A` and from the menu; the form says "Amend the latest commit"
- [ ] **Open the amend form, cancel, then commit normally: it must create a new commit, not amend**
- [ ] Commit without hooks
- [ ] Failing pre-commit hook: the message is kept, the staging is unchanged, the error appears once
- [ ] While a merge or rebase is in progress, the commit restriction is explained

### 3.6 Stash (started from Changes)

- [ ] `s` opens the form; empty message; Include untracked on and off
- [ ] Stash unstaged changes: staged changes stay
- [ ] Stash staged changes: refused for a partly staged file, changing nothing; succeeds otherwise
- [ ] Stash and keep staged changes
- [ ] Stash selected file (Git takes other staged changes along; record what happens)
- [ ] Batch Stash
- [ ] After each, pop or apply and compare with the state before; line counts are right

### 3.7 Batch actions

- [ ] Show or hide file selection checkboxes; the selected count
- [ ] Batch Stage / Unstage / Stash / Discard
- [ ] Add to .gitignore / Add to .git/info/exclude
- [ ] With a filter on, batch actions never include hidden files

### 3.8 Ignore, copy and view

- [ ] Add to .gitignore (`i`) and to .git/info/exclude (`I`), including names with `[ ]`, spaces and Chinese characters
- [ ] Copy relative path (`y`), absolute path (`Y`) and line reference
- [ ] Blame (`b`); Close blame; the note for a new, uncommitted file
- [ ] Find file histories; File details
- [ ] Open in built-in editor (`e`); Edit in diff: Save, a warning when switching or discarding with unsaved text, CRLF and final newline preserved
- [ ] Send file to worktree (create a second worktree first)

### 3.9 Review marks

- [ ] Mark reviewed / unreviewed (`r`); next unreviewed (`R`); the `n/m reviewed` count
- [ ] A mark behaves sensibly after the file's content changes
- [ ] `Alt+J` / `Alt+K` move between files

### 3.10 Patches

- [ ] Apply patch (`Ctrl+I`): preview (file count, +/-), a clean apply, a patch that does not apply changes nothing, binary, Discard Patch
- [ ] Apply mailbox patch (`M`): success creates commits; on conflict it can be aborted and restores the state

### 3.11 Conflicts and operations in progress (merge and rebase repositories)

- [ ] Conflicted files appear in the Merge section; modify/delete conflicts can be handled
- [ ] Keep HEAD / Take Incoming / Mark resolved (stage as is)
- [ ] Conflict resolver: choose per region, Resolve all; the result pane is correct
- [ ] Undo the last conflict resolution; Restore unresolved
- [ ] Guided conflict resolution: move between hunks, Hide guide / Show guide
- [ ] Continue / Skip / Abort; after abort the state matches the one before the conflict
- [ ] Rebase repository: "Uncommitted changes are set aside…" is shown, and after continue or abort both note3 (staged) and note4 (unstaged) come back

### 3.12 Undo and redo

- [ ] `z` undoes, `Z` redoes; menu item "Undo the latest eligible Git operation"
- [ ] Undo once after each of stage, unstage, discard, commit, amend, stash and ignore
- [ ] Change the file outside the app after an operation: undo and redo must refuse rather than overwrite the new content

### 3.13 jj repository

Covered separately in [jj.md](jj.md), for Changes and every other view.

## 4. Shortcuts

Press each with the list focused. Typed into a text field, the same letters must
only type, never trigger an action.

`Space` `c` `Ctrl+Enter` `Ctrl+I` `M` `A` `a` `s` `f` `i` `I` `d` `b` `e` `y` `Y` `r` `R` `Alt+J` `Alt+K` `z` `Z`

The authoritative list is the `"Changes"` entries in
`internal/app/keyboard_commands.go`.

## 5. Failures and edge cases

- [ ] Another process holds `.git/index.lock`: the error is clear and nothing changes
- [ ] Edit the target file in a terminal while its confirmation is open, then confirm: the new content must not be lost
- [ ] Click repeatedly, switch tabs or switch repositories while an operation runs
- [ ] Hundreds of changed files; a very large diff
- [ ] A narrow window and a large font: no overlapping or clipped buttons

## 6. With the Safety Journal off

Repeat section 3.4 and stash drop: each confirmation must say nothing can be
recovered, and must not promise "kept for 7 days".

## 7. Recording results

Mark each item pass, fail or unverified, section by section. For a failure,
attach the snapshot difference verbatim and a screenshot. Finish by stating the
Safety Journal's final setting.

### Last results (2026-12-12; for reference, a regression run still covers everything)

- Passed: a normal commit after a cancelled amend; single, batch and full
  discard with undo; discard unstaged; removing untracked and ignored files with
  undo; four kinds of stash (staged, keep staged, unstaged, single file) with
  undo; file history; patch import; a failing hook; commit without hooks;
  conflicts and rebase; basic jj flow.
- Not clicked in the UI: mailbox patch, batch stage, batch ignore. Section 5 was
  largely untested.
- Known issues, not fixed: ~~a single-file stash also takes other staged
  changes~~ (fixed; verified in code 2026-12-17 — selected-file stash now
  pushes on an index copy without the other staged files); conflict hunk
  buttons overlap "Hunk 1/1"; ~~the plural "1 commits"~~ (fixed in v1.45.0);
  ~~`z` does nothing in jj~~ (fixed 2026-12-17: `z`/`Z` offer jj's own
  undo/redo of the latest operation; needs a running-app round to confirm).
