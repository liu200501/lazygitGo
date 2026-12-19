# Manual test checklist: Reflog view

The Reflog is where people go to get lost work back, so what it lists must be
right and its actions must act on exactly the chosen entry. Ground rules, setup
and result recording are in [changes-view.md](changes-view.md) sections 1, 2
and 7.

## Setup

```sh
scripts/qa/make-app.sh "$QA"
scripts/qa/make-repo.sh "$QA/history" history
open -n --env HOME="$QA/home" "$QA/lazygitGo QA.app" --args "$QA/history"
```

The `history` repository has checkouts, commits, a merge and a reset in its
reflog; the reset leaves one commit reachable only from there. The jj operation log is covered in [jj.md](jj.md).

## 1. List

- [ ] Entries match `git reflog`: order, `HEAD@{n}`, operation, hash
- [ ] The newest entry appears after an action in the app and after one in a terminal
- [ ] Refresh (button and `F5`) keeps the same entry selected although new ones are added above it
- [ ] Older entries load at the end of the list; the end says this is the whole reflog
- [ ] A repository with no commits shows "No reflog entries"
- [ ] Several entries for the same commit stay separate rows
- [ ] Collapse and resize the list pane

## 2. Detail

- [ ] The files and diff shown belong to the selected entry's commit
- [ ] The commit dropped by the reset can still be opened
- [ ] Switching quickly: no flash, no other entry's diff

## 3. Filter

- [ ] By operation, words in the entry, author, hash, time range; combinations
- [ ] Apply filter, Clear; a filter that matches nothing says so
- [ ] Loading older entries with a filter on

## 4. Actions

Snapshot before and after. Each must act on the chosen entry's commit.

- [ ] Copy commit hash
- [ ] Show in History, Show in Graph (also for a commit no branch reaches)
- [ ] Checkout commit (detached): local changes are kept or the checkout is refused
- [ ] Create a branch here: the way to recover the dropped commit; verify its content
- [ ] Create a tag here
- [ ] Cherry-pick onto current branch; Revert commit; conflict then Abort
- [ ] Soft, Mixed, Hard reset here: confirmation text, cancel, confirm, undo

## 5. Batch actions

- [ ] Toggle batch selection; select entries including two of the same commit
- [ ] Each batch action applies each commit once, in the right order

## 6. Recovery round trips

These are the point of the view; run all of them.

- [ ] Hard reset two commits back, then restore the old tip from the reflog
- [ ] Delete a branch, then recreate it from the reflog
- [ ] Amend, then recover the commit as it was before
- [ ] Rebase or drop, then return to the pre-rewrite tip

After each, the recovered tree is identical to the one before the loss.

## Last results

No recorded round. Treat every item as unverified.
