## Start here

### What is different from Git

| In Git | In jj |
| --- | --- |
| Files are staged, then committed. | There is no staging area. The working copy already is a change, marked **@**. |
| Branches move on their own. | **Bookmarks** do not move when you commit; you move them. |
| Reflog | **Operation log**: every operation can be undone. |
| Commit hash | A **change ID** that stays the same when a change is rewritten. |

The **Jujutsu-repo** badge in the title bar shows that jj reads the repository. Install jj first.

### A typical session

1. Edit files. They appear under **Changes**; jj has already recorded them in **@**.
2. Write what you are doing and press **Describe** (`jj describe`).
3. When the work is finished, press **Commit** (`jj commit`). A new empty change starts on top.
4. In **History**, right-click the change you just finished (below **@**) and choose **Move bookmark here**, then your bookmark. For a new one, choose **Create bookmark**.
5. On **Bookmarks**, right-click it, choose **Push bookmark** and the remote.

Changed your mind at any step? Open **Operation log** and press **Undo**.

## Work on a change

### Describe and commit

**Changes** shows the working-copy change. The description may have a body.

- **Describe** updates the description and you stay on the same change.
- **Commit** finishes the change and starts a new one.
- To finish only one file, right-click it and choose **Commit only this file**. The other edits move on to the next change.

If the working copy changes while you have a draft, choose **Use draft for current change** or **Reset**.

### Move, split or discard part of a change

Open a file's diff and press **Select changes**, then pick one hunk or some lines:

- **Move** puts them into the change below (`jj squash`).
- **Split** makes a change of their own, with its own description (`jj split`).
- **Discard** removes them. Undo in the operation log brings them back.

This is not offered for renamed or conflicted files.

### Start or edit another change

Right-click a commit in **History** or **Graph**:

- **New change on top** (`jj new`)
- **Edit this change** makes it the working copy (`jj edit`)
- **Edit description**
- **Insert before** or **Insert after** adds a change in the middle of a chain

## Rewrite history

### Rewrite change

Right-click a commit and open **Rewrite change**. Each choice shows what it will touch before you confirm.

| Action | What it does |
| --- | --- |
| **Rebase change** | Moves it onto another change; **Move its descendants too** takes what is above it. **Second parent** makes it a merge. |
| **Squash into parent** | Merges it into the change below. |
| **Split change** | Splits it in two, by file. |
| **Restore files from parent** | Takes chosen files back to the parent's version. |
| **Abandon change** | Drops it. Its descendants move to its parent. |
| **Duplicate change** | Copies it. |
| **Absorb into ancestors** | Moves each edit into the change that last wrote those lines. |
| **Simplify parents** | Removes redundant parents of a merge. |

**Evolution log** lists the earlier versions of a change. Immutable changes cannot be rewritten.

### More tools

- On **Changes**, discard one file, the checked ones or all of them, or add a new file to `.gitignore`.
- **Revert this change** adds a change that undoes one. **Move edits into another change** moves whole files to any change (`jj squash --from --into`).
- **Rebase** can put a change before or after another, or take the whole branch.
- **Part of this file**, on a file of an earlier change, moves, splits off or discards one hunk or the lines you select.
- **Author and signature** changes the author, the date and the signature. **Combine divergent versions** runs `jj converge`.
- **Run on this change** tests or rewrites changes with a command, runs `jj fix`, or finds the change that broke something (`jj bisect run`). Run only commands you trust.
- With two commits selected, **Compare what the two changes do** shows `jj interdiff`.
- The badge menu has **Push tracked bookmarks**, **Push all bookmarks**, **Go to the parent change**, **Go to the child change**, **Rename workspace** and **Delete workspace and its folder**. The last deletes files for good.
- **Resolve conflicts here** settles a two-sided conflict one part at a time.
- The commit filter takes a revset under **Advanced: jj revset**.

### Parallelize

Select several commits and choose **Batch actions → Parallelize** to make them siblings instead of a chain.

To merge changes, select them the same way and choose **Batch actions → New merge change** (`jj new A B`).

### Undo and go back

**Operation log** takes the place of Reflog. Select a row to see the commits, bookmarks and tags that operation changed. The two icons beside the tabs place the commits left of the diff or above it, and **Search files** finds a file by its path.

- **Undo** and **Redo**, under the list, step through the latest operations. Each names the one it acts on.
- Right-click an operation and choose **Revert this operation** to take back only what it did.
- **Restore repository to here** returns everything to that moment.

## Bookmarks and sharing

### Get what others did

Press **Fetch** (`jj git fetch`). On a remote bookmark, right-click and choose **Track bookmark** or **Untrack bookmark**.

### Move and push a bookmark

- On a commit: **Create bookmark** or **Move bookmark here**.
- On a bookmark: **Advance bookmark to @** or **Move bookmark to @**. Right after **Commit**, **@** is empty and has no description, and jj will not push it: use **Move bookmark here** on the finished change instead.
- To publish: right-click the bookmark, **Push bookmark**, choose the remote. The dialog shows the dry run first; check the commits being added or dropped.
- Without a bookmark: right-click the finished change and choose **Push this change**. jj makes a bookmark named after it (`jj git push --change`).

A bookmark in conflict has **Choose bookmark target**.

### Delete or forget

- **Delete bookmark** removes it here. The tracked remote bookmark is then marked **Pending deletion**: right-click it and choose **Delete on remote** to delete it there too.
- **Forget bookmark** removes it locally only.
- **Rename bookmark** changes its name.

## Conflicts

### Resolve a conflicted change

jj records conflicts in a change instead of stopping, so you can keep working and fix them later. Conflicted files are marked on **Changes**. Right-click one to edit its conflict markers, keep one side, or run the merge tool set in `ui.merge-editor`.

### Divergent changes

A change marked **Divergent** has more than one visible version, usually because it was rewritten in two places at once. Compare them, keep one, and choose **Rewrite change → Abandon change** on the others.

## Workspaces and files

### Workspaces

The **Jujutsu-repo** badge opens a menu: **Add workspace**, **Open in new tab**, **Forget workspace** (its files stay on disk). If another workspace rewrote your change, choose **Update stale working copy**.

### Files

- **Sparse paths** in the badge menu chooses what the working copy keeps.
- **Stop tracking** on a changed file works for files an ignore rule matches.
- **Track file** on an ignored file in **Editor** starts tracking it.
- A **jj warning** means jj skipped a file, such as a very large new one. A commit can succeed without it.

## Git and jj together

### Switch between them

In a repository with both `.jj` and `.git`, choose **Open with Git** in the badge menu; the badge becomes **Git-repo**, which switches back. jj leaves HEAD detached, so check out a branch before committing with Git, and resolve jj conflicts in jj. A repository with only `.jj` always uses jj.

### Set up jj in a Git repository

Run **Set up jj here** from the Command Palette, or tick **Set up jj beside Git** in the clone form.

### What is different here

**Stash**, **Worktrees** and **Submodules** are hidden, and Git branch and index writes are turned off. Tag actions still work. **jj diagnostics** in the badge menu shows the version and the settings the app relies on.

**Issues** and **Pull Request** work as in Git: comment, approve, merge and close on the server. What changes local Git branches, such as **Update branch**, needs the Git view. **New pull request** opens the form of GitHub or GitLab in the browser, for a bookmark that is already pushed.
