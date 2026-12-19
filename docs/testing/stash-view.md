# Manual test checklist: Stash view

A stash is work that exists nowhere else, so every action here must act on
exactly the stash that was chosen and never lose its content. Ground rules,
setup and result recording are in [changes-view.md](changes-view.md) sections 1,
2 and 7. Creating stashes starts from Changes and is listed there too.

## Setup

```sh
scripts/qa/make-app.sh "$QA"
scripts/qa/make-repo.sh "$QA/stash" stash
scripts/qa/make-repo.sh "$QA/changes" changes
open -n --env HOME="$QA/home" "$QA/lazygitGo QA.app" --args "$QA/stash"
```

The `stash` repository is clean and holds five stashes: three changed files
(`stash@{0}`), untracked files only, a partly staged file, a rename with a
deletion, binary and non-ASCII name, and one by another author on branch `side`.

## 1. List

- [ ] Rows match `git stash list`: order, number, message, author, age
- [ ] Refresh (button and `F5`); a stash made in a terminal appears
- [ ] Search by message, hash and `stash@{n}`; no match says so
- [ ] Filter by message, branch, author and time; combinations; Clear
- [ ] A repository with no stashes says "No stashes"
- [ ] Collapse and expand the list pane

## 2. Detail

- [ ] Title, hash, author and message belong to the selected stash
- [ ] File list matches `git stash show -u`: untracked, rename, deletion, binary, non-ASCII
- [ ] Diff matches the selected file; switching quickly shows no other file
- [ ] File tree / flat list, diff layout, wrap, whole file

## 3. Whole-stash actions

Snapshot before and after. Each must act on the chosen stash only.

- [ ] Apply (row button, header, menu, `Space`): content returns, stash stays
- [ ] Apply a partly staged stash: what was staged comes back staged
- [ ] Apply over a conflicting local change: refused, nothing changes
- [ ] Pop (header, menu, `g`): content returns, that stash is removed
- [ ] Drop (row button, header, menu, `d`): confirmation names it; Cancel changes nothing
- [ ] Drop, then recover from Recovery & checkpoints
- [ ] Rename (header, menu, `r`): name changes, content does not
- [ ] Download patch: `git apply --check` accepts it
- [ ] A stash created in a terminal while a confirmation or form is open: the
      action still reaches the stash that was named, or is refused

## 4. File actions

- [ ] Apply this file: only that file changes, nothing is staged, stash stays
- [ ] Apply an untracked file, a deletion and a rename
- [ ] Apply a file over a local change to it: the confirmation warns
- [ ] Discard this file: it leaves the stash, the others stay, the tree is untouched
- [ ] Copy path and the other file menu entries

## 5. Batch

- [ ] Enter selection, check rows by box and by row, count is right, Clear
- [ ] A row hidden by search is not acted on
- [ ] Apply stashes: oldest first, all kept; stops at the first refusal
- [ ] Drop stashes: exactly the checked ones; Cancel changes nothing
- [ ] Copy stash names

## 6. Creating stashes (from Changes)

Snapshot before and after; `git stash show -p -u` must hold what left the tree.

- [ ] Stash all, with and without "Include untracked"; empty and custom name
- [ ] Stash staged; stash unstaged; stash keeping staged
- [ ] Stash one file; stash selected lines
- [ ] Nothing to stash says so

## Last results

2026-12-12, macOS, isolated QA app, safety journal on. Results checked with Git.

Passed: list and details against `git stash show`; search by message and
`stash@{n}`, no match; branch filter and Clear; apply a partly staged stash
(staged content came back staged); apply over a local change refused, nothing
changed; Pop; Drop and Cancel; rename by `r`; apply one file; discard one file;
batch drop; recover a dropped stash from the Safety Journal; stash with only
untracked files.

Found and fixed:

| Issue | Fix |
| --- | --- |
| A stash made or dropped outside the app while a confirmation or form was open shifted the numbers: Drop removed a different stash than the one named. The same path served pop, apply, rename, batch and file actions | Every action and read finds the stash by its commit; a stash that is gone is refused |
| "Stash changes" with only untracked files and "Include untracked" off reported success and saved nothing | Reports that there was nothing to stash |
| Starting a bisect in that state and failing popped the newest existing stash | Pops only a stash it made |
| `r` opened the rename form without the chosen stash's name | The form holds the name and renames that stash |
| The saved-file menu named `Space` and `d`, which did nothing | Both act on the chosen file |

The window draws nothing while other windows cover it, so results can appear
only at the next click when driven in the background.

Also passed: filter by author and by last 7 days in the app; the rest against a
real repository in `internal/app/stash_flows_test.go`: filter by message and
Clear; collapse the list; download patch (the save dialog is stubbed); copy
names and batch apply; apply an untracked or a renamed file by itself (a rename
comes back unstaged); stash staged, unstaged, keeping staged, all with and
without untracked, one tracked or untracked file, and selected lines.

One more issue found there and fixed:

| Issue | Fix |
| --- | --- |
| Stashing one file also saved every change staged in other files; applying it brought them back | The stash holds the chosen file only; the other staged changes are untouched |

Not run: the native save dialog of Download patch.
