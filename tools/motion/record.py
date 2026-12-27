"""Records programs on a pseudo-terminal, their bytes with their times, and makes one local page that plays them.

  record.py OLD NEW OUT.html      OLD and NEW: folders with the programs (zestnew, procs, scenes) without and with motion
"""

import fcntl
import json
import os
import pty
import re
import select
import signal
import struct
import sys
import termios
import time

HERE = os.path.dirname(os.path.abspath(__file__))
DOWN, UP, TAB, ENTER, ESC, END, HOME = "\x1b[B", "\x1b[A", "\t", "\r", "\x1b", "\x1b[F", "\x1b[H"


def held(key, n, every=0.035):
    return [(every, key)] * n


# (title, what to look at, program and arguments, columns, rows, [(seconds to wait, keys)])
SCENES = [
    ("zest new", "The light runs down the rail to the next question; the mark leaves a glow; work shimmers and its bars ease.",
     ["zestnew", "--secs", "5"], 72, 30,
     [(0.9, "m"), (0.12, "y"), (0.12, "-"), (0.12, "a"), (0.12, "p"), (0.12, "p"), (0.5, ENTER), (0.7, DOWN), (0.5, DOWN), (0.4, UP), (0.5, ENTER),
      (0.8, DOWN)] + held(DOWN, 7, 0.06) + [(0.5, ENTER), (0.8, DOWN), (0.35, DOWN), (0.35, " "), (0.6, DOWN), (0.3, " "), (0.6, ENTER), (0.9, "\x1b[C"), (0.5, "\x1b[D"), (0.6, ENTER), (6.5, "")]),
    ("A process browser", "It comes in from the top; the mark is a comet when the key is held; a dialog, and all else steps back.",
     ["procs", "--demo"], 110, 34,
     [(1.2, DOWN), (0.35, DOWN), (0.35, DOWN), (0.5, DOWN)] + held(DOWN, 12) + [(0.7, HOME), (0.8, TAB), (0.7, TAB), (0.7, TAB), (0.7, DOWN), (0.6, "x"), (1.0, TAB), (0.6, TAB), (0.8, "n"), (0.9, "?"), (1.0, ESC), (0.8, "q"), (0.3, "")]),
    ("Tabs and messages", "The light goes over a tab from the side of the last one; messages slide in and out.",
     ["scenes"], 90, 22,
     [(1.0, "2"), (0.8, "3"), (0.8, "1"), (0.8, "s"), (1.0, "f"), (1.2, "2"), (5.0, "q"), (0.2, "")]),
]

ANSWERS = [
    (b"\x1b[?2026$p", b"\x1b[?2026;2$y"),
    (b"\x1b]11;?\x1b\\", None),
    (b"\x1b[c", b"\x1b[?62;22c"),
]


def record(folder, scene, light, env=()):
    _, _, argv, cols, rows, keys = scene
    e = {"PATH": "/usr/bin:/bin", "HOME": "/", "TERM": "xterm-256color", "COLORTERM": "truecolor", "LANG": "en_US.UTF-8", "ZESTNEW_PASSWORD": "demo", **dict(env)}
    pid, fd = pty.fork()
    if pid == 0:
        time.sleep(0.05)
        os.execve(os.path.join(folder, argv[0]), argv, e)
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
    out, start, i = [], None, 0
    ground = b"\x1b]11;rgb:ffff/ffff/ffff\x1b\\" if light else b"\x1b]11;rgb:1616/1818/1d1d\x1b\\"
    due = None
    try:
        while True:
            now = time.time()
            if due is not None and now >= due:
                if i >= len(keys):
                    break
                k = keys[i][1]
                if k:
                    os.write(fd, k.encode())
                    out.append([round((now - start) * 1000, 1), None, k])
                i += 1
                due = now + keys[i][0] if i < len(keys) else now + 0.3
            r, _, _ = select.select([fd], [], [], 0.002 if due is None else max(min(due - time.time(), 0.05), 0))
            if not r:
                continue
            try:
                b = os.read(fd, 65536)
            except OSError:
                break
            if not b:
                break
            for q, a in ANSWERS:
                if q in b:
                    os.write(fd, a or ground)
            if start is None:
                start = time.time()
                due = start + keys[0][0]
            out.append([round((time.time() - start) * 1000, 1), b.decode("utf-8", "surrogateescape")])
    finally:
        try:
            os.kill(pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
        os.waitpid(pid, 0)
        os.close(fd)
    # a character cut by a read is put together again
    data, fixed = b"", []
    for x in out:
        if x[1] is None:
            fixed.append(x)
            continue
        data += x[1].encode("utf-8", "surrogateescape")
        n = len(data)
        while n and n > len(data) - 4:
            try:
                fixed.append([x[0], data[:n].decode()])
                break
            except UnicodeDecodeError:
                n -= 1
        data = data[n:]
    return fixed


def main():
    old, new, page = sys.argv[1:4]
    scenes = []
    for s in SCENES:
        for light in (False, True):
            one = {"title": s[0], "what": s[1], "cols": s[3], "rows": s[4], "light": light}
            for name, folder in (("now", old), ("new", new)):
                one[name] = record(folder, s, light)
                n = sum(len(x[1].encode()) for x in one[name] if x[1])
                print(f"{s[0]:20} {'light' if light else 'dark ':5} {name}: {n:7} bytes in {one[name][-1][0]/1000:.1f} s", file=sys.stderr)
            scenes.append(one)
    with open(os.path.join(HERE, "player.html")) as f:
        t = f.read()
    with open(page, "w") as f:
        f.write(t.replace("/*SCENES*/[]", json.dumps(scenes).replace("</", "<\\/")))


main()
