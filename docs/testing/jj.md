# Manual test checklist: Jujutsu (jj) repositories

jj has no staging area and records the working copy as a commit, so the Git
checklists do not carry over. Ground rules, setup and result recording are in
[changes-view.md](changes-view.md) sections 1, 2 and 7. What the app is meant to
do is described in [the guide](../guide.md#jj-repositories).

## Setup

Needs `jj` on the PATH (last checked with 0.48).

```sh
scripts/qa/make-app.sh "$QA"
scripts/qa/make-repo.sh "$QA/jj" jj                  # colocated: .jj and .git
scripts/qa/make-repo.sh "$QA/jj-only" jj-only        # .jj only
scripts/qa/make-repo.sh "$QA/jj-conflict" jj-conflict # a merge with a conflict
open -n --env HOME="$QA/home" "$QA/lazygitGo QA.app" --args "$QA/jj"
```

`jj` and `jj-only` have: a pushed, immutable `main`; mutable changes above it
with the bookmark `work`; a sibling `side`; a local bare remote; and a
working-copy change with the same awkward files as the Git `changes` repository.

Snapshot with `scripts/qa/snapshot.py`; it adds `jj_changes` (change id, commit
id, parents, description, conflict), `jj_bookmarks` and `jj_workspaces`.

- The snapshot reads with `--ignore-working-copy`. The app snapshots the working
  copy on refresh, so `@` may get a new commit id after an outside edit. Its
  change id and the files must not change.
- In a colocated repository the Git entries (`head`, `index`, `status`) follow
  what jj exports and move whenever `@` does. Judge by the `jj_*` entries and
  `files`. `jj-only` has no Git entries.
- To see what the app really ran: `jj -R "$QA/jj" op log`.

**For every rewrite, check:** change ids and descriptions that should survive
do; no change is lost, doubled or newly conflicted; descendants sit where they
should; bookmarks point where intended; files on disk are as expected; and
Undo restores the earlier state.

## 1. Opening and mode

- [ ] The "Jujutsu-repo" badge shows, for both `jj` and `jj-only`
- [ ] Stash, Worktrees and Submodules are hidden; Pull Request and Issues show; Git branch and index writes are disabled
- [ ] Open with Git, then back: the choice is remembered; refused while a Git merge or rebase is in progress
- [ ] `jj-only` offers no Git switch
- [ ] Settings → Read jj repositories with jj, off: a colocated repository opens with Git
- [ ] "Set up jj here" on a plain Git repository keeps uncommitted and staged work intact
- [ ] jj missing or failing: a warning, browsing only, no writes
- [ ] jj diagnostics shows the version and settings
- [ ] A skipped large new file raises the jj warning

## 2. Working-copy change (Changes)

- [ ] Files and diffs match `jj diff`; no Staged section, stage buttons or `Space` staging
- [ ] Description box and body; Describe updates the current change
- [ ] Commit finishes it and starts a new one; an empty description behaves as stated
- [ ] Commit only this file: the other edits stay in the new change
- [ ] `Ctrl+Z` in the description undoes typing only
- [ ] A description draft survives refresh; if `@` changes underneath, "Use draft for current change" and "Reset" both work
- [ ] Discard one file, several files, all: confirm, cancel, undo
- [ ] Stop tracking (ignored file only); Track file from Editor
- [ ] Ignore, copy paths, blame, built-in editor, review marks work as in Git

## 3. Hunks and lines ("Select changes")

- [ ] Move into parent, Split off (with its own description), Discard: one hunk and chosen lines
- [ ] On CRLF, no final newline, the Chinese path, `odd [1].txt`, a new file
- [ ] Not offered for renamed or conflicted files
- [ ] Over SSH: the same three actions
- [ ] An earlier change's file, Part of this file: current hunk and selected lines
- [ ] An immutable parent cannot receive lines

Must hold: lines move between changes; no byte is lost or duplicated.

## 4. Commit menu (History and Graph)

- [ ] New change on top; Edit this change; Edit description
- [ ] Insert before; Insert after
- [ ] Create bookmark; Move bookmark here
- [ ] Immutable changes (at or below `main@origin`) have rewriting actions disabled
- [ ] Each confirmation lists what will be rewritten

## 5. Rewrite change

- [ ] Rebase change: alone, and "Move its descendants too"
- [ ] Squash into parent (disabled for a merge or an immutable parent)
- [ ] Split change by file
- [ ] Restore files from parent
- [ ] Abandon change: descendants are rebased, nothing else disappears
- [ ] Duplicate change
- [ ] Rebase before, after, and the whole branch
- [ ] Revert this change: edits in progress stay on top
- [ ] Move edits into another change: some files, then all
- [ ] Combine divergent versions
- [ ] Author and signature: author, date, sign, remove signature
- [ ] Run on this change: test, rewrite, formatters, find the change that broke it (stop it halfway too)
- [ ] Absorb into ancestors: each line goes to the change that last wrote it
- [ ] Simplify parents (merge only)
- [ ] Evolution log lists earlier versions
- [ ] Batch actions → Parallelize
- [ ] A rewrite that creates a conflict shows it, and Undo removes it

## 6. Conflicts (`jj-conflict`)

- [ ] The conflicted change and file are marked
- [ ] Resolve conflicts here: each choice, undo, apply; refused for three sides
- [ ] Keep the first side / Keep the second side: check which content lands
- [ ] Resolve with merge tool (`ui.merge-editor`), also when the tool fails or is unset
- [ ] Edit conflict markers, save: resolved only if the markers are gone
- [ ] Undo brings the conflict back

## 7. Operation log (replaces Reflog)

- [ ] Lists `jj op log`; selecting an operation shows its commits with their diff, its bookmarks and its tags in tabs; a clone's long lists scroll
- [ ] The commits open left of the files and diff; the two icons switch to top/bottom and back, also after a restart; a small window stacks them and hides the icons
- [ ] Search files filters by path, Enter opens the first match, and choosing another commit clears it
- [ ] Undo and Redo name the operation they act on, also after several undos; the confirmation names workspace and operation
- [ ] Revert this operation keeps later work
- [ ] Restore repository to here: shows what is affected first; current uncommitted edits are recoverable afterward
- [ ] Copy operation ID; no commit actions or batch selection

## 8. Bookmarks (replaces Branches)

- [ ] `@` badge and header bookmark; badges readable on the selected row
- [ ] Create, move, advance, rename, delete, forget: delete schedules a remote deletion, forget does not
- [ ] Track and untrack a remote bookmark; Fetch
- [ ] Push bookmark (local test remote only): the preview matches what is pushed; changing the repository after the preview requires a new one
- [ ] "This bookmark will drop commits" warning when the push is not a fast-forward
- [ ] Moving a bookmark backwards lists the commits it drops
- [ ] Push tracked bookmarks; Push all bookmarks (local test remote only)
- [ ] Add, rename, re-address and remove a remote
- [ ] Choose bookmark target on a conflicted bookmark

## 9. Workspaces and sparse paths

- [ ] Add workspace (also with the empty directory default), open it, forget it: files stay on disk
- [ ] Rename this workspace; delete another with its folder
- [ ] Go to the parent change; Go to the child change
- [ ] Rewrite this workspace's change from the other one: "Update stale working copy" appears and loses no edits
- [ ] Sparse paths: narrowing and widening loses nothing

## 10. Reading

- [ ] History follows `revsets.log`; Graph scopes: working-copy ancestry, one bookmark, all
- [ ] Filter by a revset, by a base, first parent and merges only
- [ ] Compare two changes with interdiff
- [ ] Compare refs with `@`, `@-`, bookmarks, `name@remote`, tags, change ids
- [ ] Search code changes; file history follows renames
- [ ] Line history; refused while conflicts exist
- [ ] Git tag actions still work

## 11. Outside changes and safety

- [ ] Run jj commands in a terminal: the app follows, without undoing them
- [ ] Run a jj command while a confirmation is open, then confirm: refused or applied to the right change, nothing lost
- [ ] Edit a file while a rewrite runs: the edit survives

## Last results

An earlier round on 2026-12-12 reported a basic jj flow as passing, without a
per-item record. Treat every item as unverified. `TestJJOnlyRealSSH` covers a
repository with only `.jj` over a real sshd: opening it, ignoring a file and
moving one hunk.
