# Runs in the remote worktree with python3 -I. All paths arrive on stdin.
import base64
import json
import os
import re
import stat
import subprocess
import sys


def numstat(args):
    if args:
        try:
            return base64.b64encode(subprocess.check_output(args, stdin=subprocess.DEVNULL)).decode("ascii")
        except (OSError, subprocess.CalledProcessError):
            pass
    return None


def lfs_pointer(data):
    # Match parseLFSPointer, including pointers with extension fields.
    if len(data) > 4096 or not data.startswith(b"version https://git-lfs.github.com/spec/v1\n"):
        return False
    lines = (data[:-1] if data.endswith(b"\n") else data).split(b"\n")
    if len(lines) < 3:
        return False
    has_oid = False
    for line in lines[1:]:
        key, sep, value = line.partition(b" ")
        if not sep:
            return False
        if key == b"oid":
            if not re.fullmatch(b"sha256:[0-9a-fA-F]{64}", value):
                return False
            has_oid = True
        if key == b"size":
            if not re.fullmatch(b"[+-]?[0-9]+", value) or not 0 <= int(value) < (1 << 63):
                return False
    return has_oid


def stamp(info):
    return "{}:{}:{}:{}:{}".format(info.st_dev, info.st_ino, info.st_size, info.st_mtime_ns, info.st_ctime_ns)


def untracked(item, limit):
    path = base64.b64decode(item["Path"])
    if os.path.isabs(path) or b".." in path.split(b"/") or b"\0" in path:
        return None
    try:
        # Stat follows regular-file links, matching the local and SFTP readers.
        info = os.stat(path)
        if not stat.S_ISREG(info.st_mode) or info.st_size > limit:
            return None
        cached = item["Cached"]
        if stamp(info) == cached["Stamp"]:
            return cached
        # Nonblocking open plus fstat also handles replacement by a FIFO.
        with os.fdopen(os.open(path, os.O_RDONLY | os.O_NONBLOCK), "rb") as source:
            info = os.fstat(source.fileno())
            if not stat.S_ISREG(info.st_mode) or info.st_size > limit:
                return None
            head = source.read(8000)
            lines = 0
            if b"\0" not in head and not lfs_pointer(head):
                total = 0
                chunk = head
                last = b""
                while chunk:
                    total += len(chunk)
                    if total > limit:
                        return None
                    lines += chunk.count(b"\n")
                    last = chunk[-1:]
                    chunk = source.read(64 * 1024)
                lines += last not in (b"", b"\n", b"\0")
            fingerprint = stamp(info)
            if stamp(os.fstat(source.fileno())) != fingerprint:
                return None
            return {"Stamp": fingerprint, "Lines": lines}
    except OSError:
        # Presentation data: a race, broken link, or unreadable path is harmless.
        return None


request = json.load(sys.stdin.buffer)
limit = int(sys.argv[1])
result = {key: numstat(request[key]) for key in ("Total", "Staged", "Unstaged")}
result["Untracked"] = [untracked(item, limit) for item in request["Untracked"] or []]
json.dump(result, sys.stdout)
