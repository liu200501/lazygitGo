# Manual test checklist: Branches view

Every action of the Branches view: local and remote branches, remotes, the
branch page, both right-click menus and multi-select. Ground rules, setup and
result recording are in [changes-view.md](changes-view.md) sections 1, 2 and 7.
jj bookmarks are covered in [jj.md](jj.md). Tags, Stash, Worktrees and
Submodules are separate pages and are not covered here.

## Setup

```sh
scripts/qa/make-app.sh "$QA"
scripts/qa/make-repo.sh "$QA/branches" branches
open -n --env HOME="$QA/home" "$QA/lazygitGo QA.app" --args "$QA/branches"
```

The repository has `main` checked out with staged, unstaged and untracked work,
and:

| Branch | State |
| --- | --- |
| `feature/unmerged`, `feature/merged` | no upstream; not merged and merged |
| `feature/ahead`, `feature/behind`, `feature/diverged` | against `origin` |
| `gone/merged`, `gone/unmerged` | upstream deleted |
| `conflicting` | conflicts with `main` |
| `in-worktree` | checked out in `$QA/branches.worktree` |
| `stack/one`, `stack/two` | stacked, for Sync stack |
| `origin/remote/one`, `origin/remote/two`, `backup/backup-only` | remote only |

Both remotes, `origin` and `backup`, are bare repositories on disk. Never push
or delete against a real remote.

A right-click menu needs full control under computer use (see changes-view.md).

**For every action:** snapshot before and after; only the intended refs change;
the staged, unstaged and untracked work survives unchanged; the other worktree
is untouched. For anything on a remote, also check the bare repository:

```sh
git -C "$QA/branches.origin.git" for-each-ref
```

For every destructive action: read the confirmation, cancel (no difference),
confirm, then try Undo (`z`) and record what comes back. Remote effects are not
undoable.

## 1. List, search, filter and sort

- [ ] Local and Remote groups and their counts match `git branch -a`; folding each group
- [ ] Current branch, ahead/behind, upstream gone and no upstream are shown correctly
- [ ] Search by name, upstream and commit
- [ ] Filter: All / Local / Remote branches, remote, author, last commit time, state (unpushed, behind, upstream gone, no upstream); combinations; Clear filters
- [ ] Sort: Default order, Name (A–Z), Last commit (newest first)
- [ ] Selection survives refresh, search, filter and sort; a deleted branch hands the page to another
- [ ] Refresh after a branch is added or deleted in a terminal
- [ ] Arrow keys move through both groups; resize and collapse the panes

## 2. Local branch right-click menu

On a branch that is **not** current:

- [ ] Open in graph
- [ ] Checkout: local work carried or refused, never lost; refused for `in-worktree`
- [ ] Force checkout: confirmation says what is lost; cancel; confirm
- [ ] Merge into current (section 7)
- [ ] Rebase current onto this (section 8)
- [ ] Rename: valid, taken, invalid and folder-clashing names; upstream kept
- [ ] Check out new branch from here
- [ ] Open in new worktree (absent for a detached HEAD)
- [ ] Create new branch from here (does not switch)
- [ ] Backup: default name, taken name; with local changes a stash copy is made and the working tree is untouched
- [ ] Copy branch name
- [ ] Select for batch actions (section 6)
- [ ] Delete branch: a merged one goes; an unmerged one asks a second time
- [ ] Force delete branch

With an upstream:

- [ ] Pull latest: behind, up to date, diverged; on a branch that is not checked out
- [ ] Fast-forward: behind succeeds; diverged is refused with nothing changed
- [ ] Unset upstream

With a remote counterpart:

- [ ] Delete remote branch
- [ ] Delete local and remote branch
- [ ] Force delete local and remote branch
- [ ] When the remote part fails (bare repository moved away), say what happened to each half

On the **current** branch:

- [ ] Push; Push with tags
- [ ] Open pull request in browser (disabled without a remote)
- [ ] Force push with lease: refused if the remote moved
- [ ] Move unpushed commits to new branch: commits move, local work stays
- [ ] Rebase onto latest (with backup): the backup exists, edits must be committed or stashed first
- [ ] Pull latest, Fast-forward, Unset upstream, Rename, Backup
- [ ] Checkout, Force checkout, Merge, Rebase and Delete are absent

## 3. Remote branch right-click menu

- [ ] Open in graph
- [ ] Checkout
- [ ] Fetch and checkout (move the remote first, from another clone)
- [ ] Fetch to local: creates or updates the local branch without switching
- [ ] Merge into current
- [ ] Rebase onto this
- [ ] Set as upstream (of the current branch)
- [ ] Fetch remote
- [ ] Copy branch name (`remote/branch`)
- [ ] Select for batch actions
- [ ] Delete remote branch
- [ ] When a local branch tracks it: Delete local branch, Force delete local branch, Delete local and remote branch, Force delete local and remote branch

Check each on `origin` and on `backup`: the action must reach the right remote.

## 4. Remotes (`⋯` Manage remotes, Add remote)

- [ ] Add remote: valid, duplicate name, empty fields, unreachable URL
- [ ] Fetch remote
- [ ] Edit remote: rename and change URL; tracking branches follow
- [ ] Open in browser, Copy web URL: disabled for a path on disk; work after Edit web URL
- [ ] Edit web URL: kept after a restart and after renaming the remote
- [ ] Copy URL
- [ ] Remove remote: local branches and commits stay, its tracking refs go

## 5. Branch page (the right-hand side)

- [ ] Summary: compare counts against the base, "About this branch", conflict preview
- [ ] Header buttons for a local branch: Checkout, Rename (with Cancel rename), Pull latest, Merge into current, Rebase onto this, Delete
- [ ] Header buttons for a remote branch: Checkout, Merge into current, Rebase onto this
- [ ] Commit list: load older, search and filter, Clear filters, refresh, collapse
- [ ] Commit right-click on the current branch offers history rewrites; on another branch it must not
- [ ] Commit batch selection
- [ ] A commit's files and diff; quick switching shows no other branch's content

## 6. Multi-select

- [ ] "Select multiple branches" shows checkboxes; hiding them clears the selection
- [ ] Toggle by checkbox, by clicking the row, and by "Select for batch actions"
- [ ] Count is right with a mix of local and remote branches
- [ ] Selection with a search or filter on, and after it is cleared: what is acted on is what the confirmation lists
- [ ] Long selections: the confirmation shows the first names and "…and N more"
- [ ] Clear selection
- [ ] Batch actions → Delete branches: merged ones go; unmerged ones are listed for a second, forced confirmation
- [ ] Force delete branches: the current branch is skipped and said to be
- [ ] Delete remote branches: across both remotes; local branches stay
- [ ] Menu entries are disabled when nothing of that kind is selected
- [ ] Partial failure (one branch held by `in-worktree`, one missing remote branch): the report says exactly which succeeded

## 7. Merge dialog

- [ ] Conflict preview: clean, fast-forward, conflicting (`conflicting`), already merged
- [ ] Default; Fast-forward only (refused when diverged); Merge commit; Squash (refused with staged work)
- [ ] A conflicting merge: resolve and Continue, and separately Abort restores everything
- [ ] Cancel changes nothing

## 8. Rebase dialog

- [ ] Rebase current onto a local and onto a remote branch
- [ ] With staged and unstaged work: both come back, after success, Continue and Abort
- [ ] With a marked base commit the dialog says which commits are replayed
- [ ] A conflicting rebase: Continue, Skip, Abort

## 9. Cleanup and stacks

- [ ] "Delete N stale branches" (and the palette's "Delete stale branches"): only upstream-gone ones; `gone/unmerged` is skipped, not lost
- [ ] Sync stack: preview lists every branch and its operation; Skip local update
- [ ] Apply plan, then "Publish changed branches" with force-with-lease
- [ ] Move a remote between preview and publish: that push is refused, others report separately
- [ ] Close without applying changes nothing

## 10. Shortcuts

Local branch selected: `Space` checkout, `y` copy name, `n` new branch,
`Shift+M` merge, `f` fast-forward, `Shift+F` force checkout, `Shift+R` rename,
`r` rebase, `d` delete, `u` unset upstream, `Shift+G` pull request.

Remote branch selected: `Space` checkout, `Shift+Space` detached, `u` set
upstream, `Shift+M` merge, `r` rebase, `d` delete remote branch.

- [ ] Each acts on the **selected row**: check the name in the confirmation, on a remote branch that is not the first one
- [ ] Typed into a text field, none of them fires

## 11. Safety

- [ ] Delete or move a branch in a terminal while its confirmation is open, then confirm: refused, or acts on exactly what was shown
- [ ] `.git/index.lock` held: clear error, nothing changes
- [ ] Undo after checkout, create, rename, delete, merge and rebase
- [ ] With the Safety Journal off, no confirmation promises recovery

## Known issues

Found by reading the code on 2026-12-12; fix and then remove from this list.

- ~~The remote header's Checkout button says "Check this branch out as a
  local branch" but checks out a detached HEAD, and `Space` does the same.~~
  Fixed 2026-12-17: the header button, `Space` and the row menu's "Checkout
  as local branch" all open the local-branch form; `Shift+Space` and the
  menu's "Checkout detached" are the detached checkout. Needs a running-app
  round to confirm.
- ~~The `Remotes` shortcuts (`n` `f` `e` `o` `c` `Shift+O` `d`) and the "Add
  fork remote" menu entry are unreachable.~~ Fixed 2026-12-17: the Remotes
  keys are registered alongside the Remote branches keys and act on the
  chosen branch's remote (remove remote moved to `Shift+D`, since `d` deletes
  the branch), and "Add fork remote" is on the remote branch row menu as well
  as in Manage remotes. Needs a running-app round to confirm.

## Last results

No recorded round. Treat every item as unverified.
