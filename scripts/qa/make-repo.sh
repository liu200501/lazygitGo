#!/bin/sh
# Builds a throwaway repository for testing the Changes view by hand.
# Usage: scripts/qa/make-repo.sh NEW_DIR [changes|merge|rebase|history|branches|stash|jj|jj-only|jj-conflict]
# NEW_DIR must not exist yet: nothing is ever overwritten.
set -e
[ -n "$1" ] || { echo "usage: $0 NEW_DIR [changes|merge|rebase|history|branches|stash|jj|jj-only|jj-conflict]" >&2; exit 2; }
mode=${2:-changes}
mkdir -p "$(dirname "$1")"
mkdir "$1"
cd "$1"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
base_files() {
python3 - <<'PY'
import os
open('lines.txt', 'w').write(''.join(f'line {i}\n' for i in range(1, 61)))
open('keep.txt', 'w').write('keep\n')
open('gone.txt', 'w').write('will be deleted\n')
open('old-name.txt', 'w').write(''.join(f'rename me {i}\n' for i in range(10)))
open('crlf.txt', 'wb').write(b'a\r\nb\r\nc\r\n')
open('noeol.txt', 'wb').write(b'first\nlast without newline')
open('bin.dat', 'wb').write(bytes(range(256)) * 4)
open('run.sh', 'w').write('#!/bin/sh\necho hi\n')
open('.gitignore', 'w').write('ignored.env\nbuild/\n')
os.makedirs('dir/sub', exist_ok=True)
open('dir/sub/中文 文件.txt', 'w').write('一\n二\n三\n')
PY
}

# The uncommitted edits every ordinary repository starts with.
edits() {
python3 - <<'PY'
import os
L = [f'line {i}\n' for i in range(1, 61)]
L[1] = 'line 2 CHANGED top\n'
L.insert(3, 'inserted near top\n')
L[30] = 'line 30 CHANGED middle\n'
L[55] = 'line 55 CHANGED bottom\n'
del L[58]
open('lines.txt', 'w').write(''.join(L))
open('crlf.txt', 'wb').write(b'a\r\nB changed\r\nc\r\nd\r\n')
open('noeol.txt', 'wb').write(b'first\nlast changed, still no newline')
open('bin.dat', 'wb').write(bytes(reversed(range(256))) * 4)
open('dir/sub/中文 文件.txt', 'w').write('一\n二 改\n三\n四\n')
open('untracked.txt', 'w').write('brand new\nsecond line\n')
open('dir/untracked nested.txt', 'w').write('nested new\n')
open('odd [1].txt', 'w').write('a name that is also a pathspec pattern\n')
open('odd 1.txt', 'w').write('the file that pattern would match\n')
open('ignored.env', 'w').write('SECRET=local\n')
os.makedirs('build', exist_ok=True)
open('build/out.o', 'w').write('artifact\n')
os.chmod('run.sh', 0o755)
os.remove('gone.txt')
os.symlink('keep.txt', 'link')
PY
mv old-name.txt new-name.txt
}

# jj keeps its own history, so these are built with jj alone.
case $mode in
jj | jj-only | jj-conflict)
	export JJ_CONFIG=/dev/null JJ_USER="QA Tester" JJ_EMAIL=qa@example.invalid
	layout=--colocate
	[ "$mode" = jj-only ] && layout=--no-colocate
	jj git init --quiet "$layout" .
	base_files
	jj commit --quiet -m 'base files'
	for n in 2 3 4 5; do printf 'note %s\n' "$n" >"note$n.txt"; jj commit --quiet -m "add note$n"; done
	jj bookmark create --quiet main -r @-
	# A remote on disk: what it holds is immutable, and pushing goes nowhere real.
	git init -q --bare "$PWD.remote.git"
	jj git remote add origin "$PWD.remote.git"
	jj bookmark track --quiet main --remote=origin
	jj git push --quiet --remote origin --bookmark main
	if [ "$mode" = jj-conflict ]; then
		jj new --quiet main -m 'left side'
		printf 'left\n' >keep.txt
		jj bookmark create --quiet left -r @
		jj new --quiet main -m 'right side'
		printf 'right\n' >keep.txt
		jj bookmark create --quiet right -r @
		jj new --quiet left right -m 'merge with a conflict'
	else
		for n in 6 7 8; do printf 'note %s\n' "$n" >"note$n.txt"; jj commit --quiet -m "mutable note$n"; done
		jj bookmark create --quiet work -r @-
		jj new --quiet main -m 'a sibling change'
		printf 'side\n' >side.txt
		jj bookmark create --quiet side -r @
		jj new --quiet work
		edits
	fi
	jj log --no-pager -r 'all()'
	jj status --no-pager
	exit 0
	;;
esac

git init -q -b main
git config user.name "QA Tester"
git config user.email qa@example.invalid
git config core.autocrlf false
base_files
git add -A
git commit -qm 'base files'
for n in 2 3 4 5; do printf 'note %s\n' "$n" >"note$n.txt"; git add -A; git commit -qm "add note$n"; done
git branch side HEAD~2

if [ "$mode" = history ]; then
	printf 'feature\n' >feature.txt
	git switch -q -c feature
	git add feature.txt
	git commit -qm 'add feature'
	git switch -q main
	printf 'note 6\n' >note6.txt
	git add note6.txt
	git commit -qm 'add note6'
	git merge -q --no-ff -m 'merge feature' feature
	git commit -q --allow-empty -m 'an empty commit'
	git tag v0.1
	git tag -a v0.2 -m 'annotated tag' HEAD~1
	git switch -q -c unmerged
	printf 'unmerged\n' >unmerged.txt
	git add unmerged.txt
	git commit -qm 'only on unmerged'
	git switch -q main
	for n in 7 8; do printf 'note %s\n' "$n" >"note$n.txt"; git add "note$n.txt"; git commit -qm "add note$n"; done
	# A remote on disk, so a push from the test app goes nowhere real.
	git init -q --bare "$PWD.remote.git"
	git remote add origin "$PWD.remote.git"
	git push -q -u origin main
	# A commit that only the reflog still reaches.
	printf 'lost\n' >lost.txt
	git add lost.txt
	git commit -qm 'dropped by a reset'
	git reset -q --hard HEAD~1
	printf 'note 7 staged\n' >note7.txt
	git add note7.txt
	printf 'note 8 unstaged\n' >note8.txt
	git status --short
	exit 0
fi

if [ "$mode" = branches ]; then
	# commit FILE CONTENT MESSAGE
	commit() { printf '%s\n' "$2" >"$1"; git add "$1"; git commit -qm "$3"; }
	# Two remotes on disk, so pushes and remote deletes go nowhere real.
	git init -q --bare "$PWD.origin.git"
	git init -q --bare "$PWD.backup.git"
	git remote add origin "$PWD.origin.git"
	git remote add backup "$PWD.backup.git"
	git push -q -u origin main
	git push -q backup main
	# branch NAME: a new branch with one commit of its own, then back to main.
	branch() { git switch -q -c "$1" main; commit "$(printf '%s' "$1" | tr / -).txt" "$1" "work on $1"; git switch -q main; }
	branch feature/unmerged
	branch feature/merged
	git merge -q --no-ff -m 'merge feature/merged' feature/merged
	branch feature/ahead
	git push -q -u origin feature/ahead
	git switch -q feature/ahead; commit ahead2.txt more 'not pushed yet'; git switch -q main
	branch feature/behind
	git switch -q feature/behind; commit behind2.txt more 'only on the remote'; git push -q -u origin feature/behind; git reset -q --hard HEAD~1; git switch -q main
	branch feature/diverged
	git switch -q feature/diverged; commit d2.txt theirs 'remote side'; git push -q -u origin feature/diverged; git reset -q --hard HEAD~1; commit d3.txt ours 'local side'; git switch -q main
	# Upstream gone: one merged, one that would lose work.
	git branch gone/merged main
	git push -q -u origin gone/merged
	git push -q origin --delete gone/merged
	branch gone/unmerged
	git push -q -u origin gone/unmerged
	git push -q origin --delete gone/unmerged
	# Only on a remote.
	for r in remote/one remote/two; do branch "$r"; git push -q origin "$r"; git branch -q -D "$r"; done
	branch backup-only; git push -q backup backup-only; git branch -q -D backup-only
	branch conflicting
	git switch -q conflicting; commit keep.txt theirs 'change keep.txt'; git switch -q main
	# Checked out in another worktree.
	branch in-worktree
	git worktree add -q "$PWD.worktree" in-worktree
	# A stack: each branch sits on the one before it.
	git switch -q -c stack/one main; commit s1.txt one 'stack one'; git push -q -u origin stack/one
	git switch -q -c stack/two; commit s2.txt two 'stack two'; git push -q -u origin stack/two
	git switch -q main
	commit keep.txt ours 'main moves on'
	git push -q origin main
	git tag v1.0
	# Local work that a checkout, merge or rebase must not lose.
	printf 'note 3 staged\n' >note3.txt
	git add note3.txt
	printf 'note 4 unstaged\n' >note4.txt
	printf 'untracked\n' >untracked.txt
	git branch -avv
	git status --short
	exit 0
fi

if [ "$mode" = stash ]; then
	# Saved work of every shape, oldest first; the working tree ends up clean.
	# stash@{4}: taken on another branch, by another author.
	git switch -q side
	printf 'keep on side\n' >keep.txt
	git -c user.name='Other Person' -c user.email=other@example.invalid stash push -qm 'from the side branch'
	git switch -q main
	# stash@{3}: a rename, a deletion, a binary file and a non-ASCII name.
	python3 - <<'PY'
open('bin.dat', 'wb').write(bytes(reversed(range(256))) * 4)
open('dir/sub/中文 文件.txt', 'w').write('一\n二 改\n三\n')
PY
	git mv old-name.txt new-name.txt
	git rm -q gone.txt
	git add -A
	git stash push -qm 'rename delete binary'
	# stash@{2}: staged and unstaged content of one file, and a staged new file.
	printf 'note 5\nstaged line\n' >note5.txt
	printf 'added\n' >added.txt
	git add note5.txt added.txt
	printf 'note 5\nstaged line\nunstaged line\n' >note5.txt
	git stash push -qm 'partly staged'
	# stash@{1}: only untracked files.
	mkdir -p extra
	printf 'untracked one\n' >untracked.txt
	printf 'untracked two\n' >'extra/odd [1].txt'
	git stash push -qu -m 'untracked only'
	# stash@{0}: two hunks of one file and two other files.
	sed -e 's/^line 2$/line 2 stashed/' -e 's/^line 50$/line 50 stashed/' lines.txt >lines.tmp && mv lines.tmp lines.txt
	printf 'keep stashed\n' >keep.txt
	printf 'note 2 stashed\n' >note2.txt
	git stash push -qm 'three files'
	git stash list
	git status --short
	exit 0
fi

if [ "$mode" = merge ] || [ "$mode" = rebase ]; then
	git switch -q -c other
	printf 'theirs\n' >keep.txt
	printf 'theirs note\n' >note2.txt
	git commit -qam 'other side'
	git switch -q main
	printf 'ours\n' >keep.txt
	git rm -q note2.txt
	git add keep.txt
	git commit -qm 'main side'
	if [ "$mode" = merge ]; then
		git merge other >/dev/null 2>&1 || true
	else
		# A staged and an unstaged change that the rebase has to set aside.
		printf 'note 3 staged\n' >note3.txt
		git add note3.txt
		printf 'note 4 unstaged\n' >note4.txt
		git rebase --autostash other >/dev/null 2>&1 || true
	fi
	git status --short
	exit 0
fi

edits
# Show the rename to Git as one, and stage part of a file.
git rm -q --cached old-name.txt
git add new-name.txt
# Partly staged: the index and the file differ, in both directions.
printf 'note 5\nstaged line\n' >note5.txt
git add note5.txt
printf 'note 5\nstaged line\nunstaged line\n' >note5.txt
git status --short
