#!/usr/bin/env python3
"""Records everything a user could lose in a repository, and compares it.

Files on disk (ignored ones too), the index, HEAD and its history, stashes,
branches, tags and any operation in progress; for jj also changes, bookmarks
and workspaces.

    snapshot.py REPO save FILE    write the current state to FILE
    snapshot.py REPO diff FILE    print what changed since FILE
"""
import hashlib
import json
import os
import subprocess
import sys


def state(repo):
    env = dict(os.environ, GIT_CONFIG_GLOBAL="/dev/null", GIT_OPTIONAL_LOCKS="0")

    def git(*args):
        # Without its own .git, Git would read a repository further up.
        if not os.path.exists(os.path.join(repo, ".git")):
            return ""
        return subprocess.run(
            ["git", "-C", repo, "-c", "core.quotepath=false", *args],
            capture_output=True, text=True, env=env).stdout

    files = {}
    for root, dirs, names in os.walk(repo):
        dirs[:] = [d for d in dirs if d not in (".git", ".jj")]
        for name in names + [d for d in dirs if os.path.islink(os.path.join(root, d))]:
            path = os.path.join(root, name)
            rel = os.path.relpath(path, repo)
            if os.path.islink(path):
                files[rel] = "link:" + os.readlink(path)
                continue
            with open(path, "rb") as f:
                digest = hashlib.sha1(f.read()).hexdigest()[:10]
            files[rel] = digest + (" x" if os.access(path, os.X_OK) else "")
    index = {}
    for line in git("ls-files", "-s").splitlines():
        meta, path = line.split("\t", 1)
        mode, blob, stage = meta.split()
        index[path if stage == "0" else f"{path} (stage {stage})"] = f"{mode} {blob[:10]}"
    gitdir = git("rev-parse", "--absolute-git-dir").strip()
    markers = ("rebase-merge", "rebase-apply", "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "BISECT_LOG")
    jj = {}
    if os.path.isdir(os.path.join(repo, ".jj")):
        def jj_lines(*args):
            # --ignore-working-copy: looking must not snapshot the working copy.
            done = subprocess.run(
                ["jj", "-R", repo, "--ignore-working-copy", "--no-pager", "--color=never", *args],
                capture_output=True, text=True, env=env)
            if done.returncode:
                sys.exit("jj " + " ".join(args) + ": " + done.stderr)
            return done.stdout.splitlines()

        jj = {
            "jj_changes": jj_lines(
                "log", "-r", "all()", "--no-graph", "-T",
                'change_id.short() ++ " " ++ commit_id.short() ++ " parents " '
                '++ parents.map(|p| p.change_id().short()).join(",") ++ " | " '
                '++ description.first_line() ++ if(conflict, " [conflict]") ++ "\\n"'),
            "jj_bookmarks": jj_lines("bookmark", "list", "--all-remotes"),
            "jj_workspaces": jj_lines("workspace", "list", "-T", 'name ++ "\\n"'),
        }
    return {
        **jj,
        "operation": [m for m in markers if os.path.exists(os.path.join(gitdir, m))],
        "log": git("log", "-n", "200", "--format=tree %t | %an <%ae> | %s | %h").splitlines(),
        "head": git("log", "-1", "--format=%h %s").strip(),
        "branch": git("rev-parse", "--abbrev-ref", "HEAD").strip(),
        "files": files,
        "index": index,
        "status": git("status", "--porcelain=v1", "-uall").splitlines(),
        "stashes": git("stash", "list", "--format=%h %gs").splitlines(),
        "refs": git("for-each-ref", "refs/heads", "refs/tags",
                    "--format=%(refname:short) %(objectname:short)").splitlines(),
    }


def diff(old, new):
    for key, value in new.items():
        before = old[key]
        if value == before:
            continue
        if isinstance(value, dict):
            for path in sorted(set(value) | set(before)):
                if value.get(path) != before.get(path):
                    print(key, path, before.get(path), "->", value.get(path))
        elif isinstance(value, list):
            for line in before:
                if line not in value:
                    print(key, "-", line)
            for line in value:
                if line not in before:
                    print(key, "+", line)
        else:
            print(key, before, "->", value)
    print("--end")


if __name__ == "__main__":
    if len(sys.argv) != 4 or sys.argv[2] not in ("save", "diff"):
        sys.exit(__doc__)
    repo, verb, name = sys.argv[1:]
    if verb == "save":
        with open(name, "w") as f:
            json.dump(state(repo), f)
        print("saved", name)
    else:
        with open(name) as f:
            diff(json.load(f), state(repo))
