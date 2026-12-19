# Manual test checklist: History view

Covers History and the commit actions it shares with Graph. Ground rules, setup
and result recording are in [changes-view.md](changes-view.md) sections 1, 2
and 7; they apply here too.

## Setup

```sh
scripts/qa/make-app.sh "$QA"
scripts/qa/make-repo.sh "$QA/history" history
open -n --env HOME="$QA/home" "$QA/lazygitGo QA.app" --args "$QA/history"
```

The repository has: several commits on `main`, a merge commit, an empty commit,
a side branch and an unmerged branch, a lightweight and an annotated tag, a
local bare remote (so force push goes nowhere real), reflog entries from
checkouts and a reset, and one staged plus one unstaged change for the amend,
fixup and reset tests. For Jujutsu repositories see [jj.md](jj.md).

Snapshot before and after with `scripts/qa/snapshot.py`. Its `log` entries show
each commit's tree, author and subject, so a rewrite can be checked even though
hashes change.

**For every history rewrite, check all of these:**

- the trees and authors of commits that should not change are identical;
- commit order and messages are what was asked for, no commit lost or doubled;
- staged, unstaged and untracked work is exactly as before;
- no rebase is left in progress (`operation` in the snapshot is empty);
- other branches and tags have not moved;
- `z` brings back the earlier HEAD, index and files.

## 1. List and detail

- [ ] Commits match `git log`: order, subject, author, short hash, ref badges, merge commits
- [ ] Older commits load when scrolling to the end; no duplicates
- [ ] The empty commit keeps both panes, says "This commit changes no files", and moving past it does not jump
- [ ] A merge commit shows changes against the first parent
- [ ] Commit information: show and hide; author, time, description, co-authors, tags
- [ ] Commit details layout; resize and collapse the panes
- [ ] File list and diff of a commit: binary, rename, deletion, Chinese path
- [ ] A large commit: lines are counted as files are opened
- [ ] Switching commits quickly shows no loading flash and never another commit's diff
- [ ] Badges stay readable on the selected row

## 2. Search and filters

- [ ] Search messages or hashes
- [ ] Filter by author, branch or All branches, path, time range; combinations; Clear filters
- [ ] No match shows "No commits match the filter."
- [ ] Changed-lines search (text, file or folder, range or tag)
- [ ] Saved filters: save, update, delete, and still there after a restart
- [ ] Include internal recovery refs on and off

## 3. Copy and navigate

- [ ] Copy hash (`y`), short hash, subject, message, author, web URL, patch
- [ ] Show in Graph, Show in Branches
- [ ] Compare commit with HEAD (`H`), first parent with commit (`Shift+H`); the root commit
- [ ] Open on remote is disabled without a web URL

## 4. Messages and authors

- [ ] Edit commit message / Reword commit (`r`): tip, older commit, root, multi-line body
- [ ] Cancel changes nothing
- [ ] Change author, Reset author to me, Add co-author (one commit and a batch)
- [ ] A disabled action says why: other branch, operation in progress, detached HEAD

## 5. Rewriting commits

Each with a clean tree and again with staged plus unstaged work.

- [ ] Drop commit (`d`), including one that conflicts
- [ ] Squash (`s`) and Fixup (`f`) into the older commit
- [ ] Move commit toward HEAD (`Ctrl+K`) and toward older history (`Ctrl+J`)
- [ ] Amend with staged changes (`A`): tip and older commit; unstaged work stays out
- [ ] Create fixup commit (`F`), then Apply fixups through HEAD (`S`)
- [ ] Edit commit (`e`): pauses; then Continue, and separately Abort
- [ ] Mark as base commit, Open Rebase TODO: change actions, drop a step, Save TODO, Start rebase, cancel marked base
- [ ] A conflict during any of these: the state is clear, Abort restores everything
- [ ] Ranges that contain a merge commit: refused or handled, never silently flattened

## 6. Reset and checkout

- [ ] Undo latest commit, keeping changes staged and keeping them unstaged
- [ ] Soft, Mixed and Hard reset: the confirmation says what is lost; cancel changes nothing
- [ ] Hard reset with local changes, then undo: files and index come back
- [ ] Checkout detached (`Space`); refused with a clear message when local changes would be overwritten
- [ ] Checkout as a new branch; Create a branch here (`n`); Create worktree here

## 7. Cherry-pick, revert, tags, export

- [ ] Cherry-pick from another branch (menu, and `C` then `V`); conflict then Abort
- [ ] Revert (`t`), including a merge commit
- [ ] Create lightweight and annotated tag (`T`); invalid names are rejected
- [ ] Tag details and Merge tag
- [ ] Export as mailbox patch; the file applies with `git am`

## 8. Batch actions

- [ ] Toggle batch selection (`Ctrl+Space`); the selected count
- [ ] Cherry-pick, Revert, Reset author, Add co-author, Change author, Create tags
- [ ] Copy commit hashes, Copy as a list, Export as mailbox patches
- [ ] Order of multiple cherry-picks and reverts is correct
- [ ] A failure in the middle of a batch: report exactly what was and was not applied

## 9. Custom Patch

- [ ] Add all files (`Ctrl+B`), one file, a hunk, selected lines
- [ ] Builder (`Shift+B`): counts, preview, remove, Clear Builder
- [ ] Apply forward and reverse, to working tree, index or both; a patch that does not apply changes nothing
- [ ] Remove from original commit, Move to selected commit, New commit before or after, Move out into index
- [ ] Export .patch and Send to worktree

## 10. Bisect

- [ ] Start (`b`), mark good (`g`), bad (`b`), skip (`k`) until the first bad commit is named
- [ ] Run tests with a command; Stop tests
- [ ] Reset bisect (`R`) returns to the original checkout with local changes intact

## 11. File history and line history

- [ ] Find file histories; commits and diffs; load older
- [ ] Restore this historical file: only that file changes, and undo works
- [ ] Blame from a commit; Open in History
- [ ] Line history: by line numbers, another branch, a file that no longer exists

## 12. Safety and edge cases

- [ ] Undo (`z`) and redo (`Z`) after each rewrite; refused if the repository changed since
- [ ] Make a commit in a terminal while a confirmation is open, then confirm: the new commit is not lost
- [ ] `.git/index.lock` held by another process: clear error, nothing changes
- [ ] Force Push with Lease (only against the local test remote): refused if the remote moved
- [ ] With the Safety Journal off, confirmations promise no recovery
- [ ] Tags are not covered by undo (see [operation-recovery.md](../operation-recovery.md)); nothing claims they are

## Last results

An earlier round on 2026-12-12 reported History as passing without keeping a
per-item record, so treat every item here as unverified on the next run.
