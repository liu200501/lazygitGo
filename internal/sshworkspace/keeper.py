# Keeps one shell of lazygitGo running on this host while nobody is connected.
#   attach ID FOLDER   connect to the shell, or start it in the folder
#   kill ID...         end shells
# The shell belongs to a process of its own, which listens on a socket in a folder
# only this user can enter, and holds the last of what the shell wrote.
import errno, fcntl, os, pty, re, select, signal, socket, stat, struct, sys, termios, time, traceback, tty

LIMIT = 1 << 20
# How long a connection may take nothing while the shell waits for it, and how
# often the keeper looks after its socket.
STUCK = 15
LOOK = 30
HELLO = b"\x00lazygitgo %s\x00"
ASKS = re.compile(
    rb"\x1b\](?P<osc>\d*);?(?P<said>[^\x07\x1b]*)(?:\x07|\x1b\\)"
    rb"|\x1b\[[>=?]?[0-9;]*c|\x1b\[\??[0-9;]*n|\x1b\[\?u|\x1b\[>[0-9;]*q|\x1b\[\??[0-9;]*\$p|\x1b\[[0-9;]*[tx]"
    rb"|\x1b[P_][^\x1b]*\x1b\\|\x07"
)
MODES = re.compile(rb"\x1b\[\?([0-9;]+)([hl])|\x1bc")


def folder():
    path = "/tmp/lazygitgo-%d" % os.getuid()
    try:
        os.mkdir(path, 0o700)
    except FileExistsError:
        pass
    info = os.lstat(path)
    if not stat.S_ISDIR(info.st_mode) or info.st_uid != os.getuid() or info.st_mode & 0o077:
        sys.exit("lazygitGo: %s is not private" % path)
    return path


def place(name):
    if not re.match(r"^[0-9A-Za-z]{8,64}$", name):
        sys.exit("lazygitGo: not a terminal: %r" % name)
    return os.path.join(folder(), name)


def connect(path):
    s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    try:
        s.connect(path)
        return s
    except OSError as err:
        s.close()
        if err.errno not in (errno.ENOENT, errno.ECONNREFUSED):
            raise
        return None


def frame(kind, data=b""):
    return kind + struct.pack(">I", len(data)) + data


class Frames:
    def __init__(self):
        self.data = b""

    def take(self, data):
        self.data += data
        while len(self.data) >= 5:
            size = struct.unpack(">I", self.data[1:5])[0]
            if len(self.data) < 5 + size:
                return
            kind, body = self.data[:1], self.data[5 : 5 + size]
            self.data = self.data[5 + size :]
            yield kind, body


def quiet(match):
    """Leaves out of old output what asks the terminal, rings, or copies."""
    osc = match.group("osc")
    if osc is None or osc in (b"9", b"52", b"99", b"777") or match.group("said").endswith(b"?"):
        return b""
    return match.group(0)


class Keeper:
    def __init__(self, listener, path, master, child):
        self.listener, self.path, self.master, self.child = listener, path, master, child
        self.kept, self.modes = bytearray(), {}
        self.client, self.frames, self.out = None, None, bytearray()
        self.typed = bytearray()
        self.moved = self.looked = time.monotonic()

    def note(self, what):
        """Writes a fault down. The shell goes on whatever happens here."""
        try:
            log = os.path.join(os.path.dirname(self.path), "keeper.log")
            if os.path.exists(log) and os.path.getsize(log) > LIMIT // 4:
                os.replace(log, log + ".old")
            fd = os.open(log, os.O_WRONLY | os.O_CREAT | os.O_APPEND, 0o600)
            try:
                os.write(fd, ("%s %s: %s\n" % (time.strftime("%F %T"), os.path.basename(self.path), what)).encode("utf-8", "replace"))
            finally:
                os.close(fd)
        except Exception:
            pass

    def look(self):
        """Makes the socket again when its file is gone: nobody would find the shell."""
        self.looked = time.monotonic()
        if os.path.exists(self.path):
            return
        name = "%s.%d" % (self.path, os.getpid())
        try:
            folder()
            if os.path.exists(name):
                os.unlink(name)
            listener = listen(name)
            os.rename(name, self.path)
        except (Exception, SystemExit) as err:
            self.note(err)
            return
        self.listener.close()
        self.listener = listener

    def keep(self, data):
        self.kept += data
        if len(self.kept) <= LIMIT * 5 // 4:
            return
        cut = self.kept.find(b"\n", len(self.kept) - LIMIT)
        cut = cut + 1 if cut >= 0 else len(self.kept) - LIMIT
        for match in MODES.finditer(bytes(self.kept[:cut])):
            if match.group(1) is None:
                self.modes.clear()
                continue
            for mode in match.group(1).split(b";"):
                self.modes[mode] = match.group(2)
        del self.kept[:cut]

    def drop(self):
        if self.client:
            self.client.close()
        self.client, self.out = None, bytearray()

    def greet(self, client):
        self.drop()
        client.setblocking(False)
        self.client, self.frames = client, Frames()
        self.moved = time.monotonic()
        before = b"".join(b"\x1b[?" + mode + on for mode, on in self.modes.items() if mode)
        self.out += frame(b"o", before + ASKS.sub(quiet, bytes(self.kept)))
        self.out += frame(b"p")

    def told(self, kind, body):
        if kind == b"i":
            self.typed += body
        elif kind == b"r" and len(body) == 4:
            cols, rows = struct.unpack(">HH", body)
            # A size of its own first has a full-screen program draw anew.
            for size in ((max(rows - 1, 1), cols), (rows, cols)):
                fcntl.ioctl(self.master, termios.TIOCSWINSZ, struct.pack("HHHH", size[0], size[1], 0, 0))
        elif kind == b"k":
            self.end()

    def end(self):
        for sig in (signal.SIGHUP, signal.SIGKILL):
            for target in (self.front(), self.child):
                try:
                    os.killpg(target, sig)
                except OSError:
                    pass
            for _ in range(20):
                if self.gone() is not None:
                    self.leave()
                time.sleep(0.05)
        self.leave()

    def front(self):
        try:
            return os.tcgetpgrp(self.master)
        except OSError:
            return self.child

    def gone(self):
        try:
            pid, status = os.waitpid(self.child, os.WNOHANG)
        except OSError:
            return 0
        if pid == 0:
            return None
        return os.WEXITSTATUS(status) if os.WIFEXITED(status) else 128 + os.WTERMSIG(status)

    def leave(self):
        try:
            os.unlink(self.path)
        except OSError:
            pass
        os._exit(0)

    def shell_ended(self):
        code = None
        for _ in range(40):
            code = self.gone()
            if code is not None:
                break
            time.sleep(0.05)
        if self.client:
            self.client.setblocking(True)
            self.client.settimeout(5)
            try:
                self.client.sendall(bytes(self.out) + frame(b"x", struct.pack(">I", code or 0)))
            except OSError:
                pass
        self.leave()

    def run(self):
        faults = 0
        while True:
            try:
                self.step()
                faults = 0
            except Exception:
                # The shell matters more than whoever is connected.
                faults += 1
                if faults < 4:
                    self.note(traceback.format_exc())
                try:
                    self.drop()
                except Exception:
                    self.client, self.out = None, bytearray()
                if faults > 20 and self.gone() is not None:
                    self.leave()
                time.sleep(min(0.05 * faults, 2))

    def step(self):
        if time.monotonic() - self.looked > LOOK:
            self.look()
        reads, writes = [self.listener, self.master], []
        if self.client:
            reads.append(self.client)
            if self.out:
                writes.append(self.client)
            if len(self.out) > 4 * LIMIT:
                if time.monotonic() - self.moved > STUCK:
                    self.drop()  # it takes nothing any more
                    return
                reads.remove(self.master)  # it cannot take more for now
        if self.typed:
            writes.append(self.master)
        ready, free, _ = select.select(reads, writes, [], STUCK)
        if self.master in free:
            try:
                del self.typed[: os.write(self.master, bytes(self.typed[:1024]))]
            except BlockingIOError:
                pass
            except OSError:
                self.typed = bytearray()
        if self.client in free and self.client:
            try:
                del self.out[: self.client.send(bytes(self.out[:65536]))]
                self.moved = time.monotonic()
            except BlockingIOError:
                pass
            except OSError:
                self.drop()
        if self.client in ready and self.client:
            try:
                data = self.client.recv(65536)
            except BlockingIOError:
                data = None
            except OSError:
                data = b""
            if data == b"":
                self.drop()
            elif data:
                for kind, body in self.frames.take(data):
                    self.told(kind, body)
        if self.master in ready:
            try:
                data = os.read(self.master, 65536)
            except BlockingIOError:
                data = None
            except OSError:
                data = b""
            if data == b"":
                self.shell_ended()
            elif data:
                self.keep(data)
                if self.client:
                    if not self.out:
                        self.moved = time.monotonic()
                    self.out += frame(b"o", data)
        if self.listener in ready:
            self.greet(self.listener.accept()[0])


def listen(name):
    listener = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    listener.bind(name)
    os.chmod(name, 0o600)
    listener.listen(4)
    return listener


def start(path, root, mark):
    """Starts the shell and its keeper, and returns once it listens."""
    name = "%s.%d" % (path, os.getpid())
    ready, tell = os.pipe()
    first = os.fork()
    if first:
        os.close(tell)
        os.waitpid(first, 0)
        said = os.read(ready, 1024)
        os.close(ready)
        if said != b"ok":
            sys.exit("lazygitGo: " + said.decode("utf-8", "replace"))
        return
    os.close(ready)
    os.setsid()
    if os.fork():
        os._exit(0)
    try:
        for sig in (signal.SIGHUP, signal.SIGINT, signal.SIGPIPE):
            signal.signal(sig, signal.SIG_IGN)
        listener = listen(name)
        child, master = pty.fork()
        if child == 0:
            for sig in (signal.SIGHUP, signal.SIGINT, signal.SIGPIPE):
                signal.signal(sig, signal.SIG_DFL)
            os.closerange(3, 256)
            try:
                os.chdir(root)
            except OSError as err:
                sys.stderr.write("%s\r\n" % err)
            os.environ.update(mark)
            shell = os.environ.get("SHELL") or "/bin/sh"
            os.execvp(shell, [shell, "-l"])
        os.set_blocking(master, False)
        void = os.open(os.devnull, os.O_RDWR)
        for fd in (0, 1, 2):
            os.dup2(void, fd)
        os.chdir("/")
        os.rename(name, path)
    except BaseException as err:
        os.write(tell, (str(err) or "failed").encode())
        os._exit(1)
    os.write(tell, b"ok")
    os.close(tell)
    keeper = Keeper(listener, path, master, child)
    try:
        keeper.run()
    except BaseException:
        keeper.note(traceback.format_exc())
    finally:
        os._exit(1)


def attach(name, root, mark):
    path = place(name)
    there = connect(path)
    old = there is not None
    if not old:
        start(path, root, mark)
        there = connect(path)
        if there is None:
            sys.exit("lazygitGo: the shell did not start")
    before = termios.tcgetattr(0)
    wake, woken = os.pipe()
    os.set_blocking(woken, False)
    signal.signal(signal.SIGWINCH, lambda *_: None)
    signal.set_wakeup_fd(woken)

    def size():
        rows, cols = struct.unpack("HHHH", fcntl.ioctl(0, termios.TIOCGWINSZ, b"\0" * 8))[:2]
        there.sendall(frame(b"r", struct.pack(">HH", max(cols, 1), max(rows, 1))))

    def say(data):
        while data:
            data = data[os.write(1, data) :]

    code = 255
    try:
        tty.setraw(0)
        say(HELLO % (b"old" if old else b"new"))
        size()
        frames, typing = Frames(), True
        while True:
            ready = select.select([there, wake] + ([0] if typing else []), [], [])[0]
            if wake in ready:
                os.read(wake, 1024)
                size()
            if 0 in ready:
                data = os.read(0, 65536)
                if not data:
                    return 0
                there.sendall(frame(b"i", data))
            if there in ready:
                data = there.recv(65536)
                if not data:
                    return code
                for kind, body in frames.take(data):
                    if kind == b"o":
                        say(body)
                    elif kind == b"p" and old:
                        say(HELLO % b"now")
                    elif kind == b"x":
                        return struct.unpack(">I", body)[0]
    except OSError:
        return code
    finally:
        try:
            termios.tcsetattr(0, termios.TCSANOW, before)
        except (OSError, termios.error):
            pass


def main():
    if sys.argv[1] == "attach":
        sys.exit(attach(sys.argv[2], sys.argv[3], {sys.argv[4]: sys.argv[2]}))
    for name in sys.argv[2:]:
        there = connect(place(name))
        if there:
            there.sendall(frame(b"k"))
            there.settimeout(5)
            try:
                while there.recv(65536):
                    pass
            except OSError:
                pass


main()
