"""Runs each contender in tmux, takes its screens, and lays them side by side as blind pictures.

  shoot.py BIN VENV NODE OUT
"""

import html
import json
import os
import random
import re
import subprocess
import sys
import time

BIN, VENV, NODE, OUT = sys.argv[1:5]
HERE = os.path.dirname(os.path.abspath(__file__))
CONTENT = os.path.join(HERE, "content.json")
CHROME = os.environ.get("CHROME", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome")

# The terminal's own colours, the same for all, as published: Tomorrow Night and GitHub Light (Tomorrow's own light one has a white that
# is the background, in which huh writes an answer). (background, text, the 16)
SETS = {
    "dark": ("#1d1f21", "#c5c8c6", "#1d1f21 #cc6666 #b5bd68 #f0c674 #81a2be #b294bb #8abeb7 #c5c8c6 #969896 #cc6666 #b5bd68 #f0c674 #81a2be #b294bb #8abeb7 #ffffff".split()),
    "light": ("#ffffff", "#24292f", "#24292f #cf222e #116329 #4d2d00 #0969da #8250df #1b7c83 #6e7781 #57606a #a40e26 #1a7f37 #633c01 #218bff #a475f9 #3192aa #8c959f".split()),
}
CW, CH = 7.5, 16.5  # a cell, in CSS pixels: JetBrains Mono at 12.5 pixels, 33 by 15 real ones at a scale of 2


def programs(light):
    page = " --light" if light else ""
    return {
        "place": {"iskra": f"{BIN}/iskra", "clack": f"{NODE} {HERE}/clack/new.mjs", "huh": f"{BIN}/huh"},
        "full": {"iskra": f"{BIN}/iskra procs {CONTENT}", "textual": f"{VENV}/bin/python {HERE}/textual/procs.py {CONTENT}{page}"},
    }


class Terminal:
    def __init__(self, cols, rows, colours, command, shown):
        self.socket = f"iskra-beauty-{os.getpid()}-{random.randrange(10**9)}"
        self.dir = os.path.join(OUT, "work", self.socket)
        os.makedirs(self.dir)
        name = shown.split()[0]
        with open(os.path.join(self.dir, name), "w") as f:  # what the prompt line shows is the same for all
            f.write(f"#!/bin/sh\nexec {command}\n")
        os.chmod(f.name, 0o755)
        env = f"env -u TMUX -u TMUX_PANE -u NO_COLOR TERM=xterm-256color COLORTERM=truecolor LANG=en_US.UTF-8 PATH={self.dir}:/usr/bin:/bin PS1='$ ' sh"
        # the colours are set before a window exists: a program asks for them as it starts
        self.tmux("new-session", "-d", "-s", "x", "-x", str(cols), "-y", str(rows), "sleep 1000")
        self.tmux("set", "-g", "window-style", f"bg={colours[0]},fg={colours[1]}")
        self.tmux("set", "-g", "status", "off")
        self.tmux("set", "-g", "escape-time", "0")
        self.tmux("respawn-pane", "-k", "-t", "x", env)
        time.sleep(0.4)
        self.keys("-l", shown)
        self.keys("Enter")

    def tmux(self, *a):
        return subprocess.run(["tmux", "-L", self.socket, "-f", "/dev/null", *a], capture_output=True, text=True, check=True).stdout

    def keys(self, *a):
        self.tmux("send-keys", "-t", "x", *a)
        time.sleep(0.35)

    def text(self):
        return self.tmux("capture-pane", "-p", "-t", "x")

    def wait(self, pattern, seconds=15):
        end = time.time() + seconds
        while not re.search(pattern, self.text()):
            if time.time() > end:
                raise SystemExit(f"no {pattern!r} in:\n{self.text()}")
            time.sleep(0.03)

    def shot(self):
        return self.tmux("capture-pane", "-p", "-e", "-N", "-t", "x").split("\n")


def place(command, colours, who):
    t = Terminal(72, 32, colours, command, "zest new")
    try:
        t.wait("Project name")
        time.sleep(0.5)
        t.keys("-l", "my-app")
        t.keys("Enter")
        t.keys("Down")
        t.keys("Enter")
        t.keys("Down")
        t.keys("Down")
        time.sleep(0.3)
        shots = {"open": t.shot()}
        t.keys("Enter")
        t.keys("Enter")
        t.wait(r"2[4-6](/| of )40")
        shots["work"] = t.shot()
        t.wait(r"(?s)Created my-app.*\n\$ *\n")
        shots["done"] = t.shot()
    finally:
        t.tmux("kill-server")
    return shots


def full(command, colours, who):
    t = Terminal(110, 36, colours, command, "procs")
    try:
        t.wait("(?s)History.*started")
        time.sleep(1)
        for _ in range(3):
            t.keys("Down")
        time.sleep(0.5)
        shots = {"table": t.shot()}
        t.keys("x")
        time.sleep(0.8)
        shots["dialog"] = t.shot()
    finally:
        t.tmux("kill-server")
    return shots


def mix(a, b, part):
    a, b = ([int(c[i : i + 2], 16) for i in (1, 3, 5)] for c in (a, b))
    return "#%02x%02x%02x" % tuple(round(x * part + y * (1 - part)) for x, y in zip(a, b))


def xterm(n, table):
    if n < 16:
        return table[n]
    if n < 232:
        n -= 16
        return "#%02x%02x%02x" % tuple(0 if v == 0 else 55 + 40 * v for v in (n // 36, n // 6 % 6, n % 6))
    return "#%02x%02x%02x" % ((8 + 10 * (n - 232),) * 3)


# Terminals draw these themselves, to the cell's edges, whatever the font says.
BLOCKS = {"█": (0, 0, 1, 1), "▀": (0, 0, 1, 0.5), "▔": (0, 0, 1, 1 / 8), "▐": (0.5, 0, 0.5, 1), "▕": (7 / 8, 0, 1 / 8, 1)}
BLOCKS |= {c: (0, 1 - (i + 1) / 8, 1, (i + 1) / 8) for i, c in enumerate("▁▂▃▄▅▆▇")}
BLOCKS |= {c: (0, 0, (7 - i) / 8, 1) for i, c in enumerate("▉▊▋▌▍▎▏")}


def draw(lines, colours, cols, rows):
    """Every cell at its place on the grid, so that no glyph from another font moves the next one."""
    ground, text, table = colours
    back, front = [], []
    state = {}
    for y, line in enumerate(lines[:rows]):
        x = 0
        for m in re.finditer(r"\x1b\[([0-9;:]*)m|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[()].|([^\x1b])", line):
            if m[2]:
                fg, bg = state.get("fg", text), state.get("bg", ground)
                if state.get("reverse"):
                    fg, bg = bg, fg
                if state.get("dim"):
                    fg = mix(fg, bg, 0.6)
                if bg != ground:
                    if back and back[-1][1] == y and back[-1][3] == bg and back[-1][0] + back[-1][2] == x:
                        back[-1][2] += 1
                    else:
                        back.append([x, y, 1, bg])
                c = m[2]
                if c in BLOCKS:
                    a, b, w, h = BLOCKS[c]
                    front.append(f'<rect x="{(x + a) * CW}" y="{(y + b) * CH}" width="{w * CW}" height="{h * CH}" fill="{fg}"/>')
                elif c != " ":
                    more = ' font-weight="700"' if state.get("bold") else ""
                    more += ' font-style="italic"' if state.get("italic") else ""
                    front.append(f'<text x="{x * CW}" y="{y * CH + 12.75}" fill="{fg}"{more}>{html.escape(c)}</text>')
                if c != " " and state.get("strike"):
                    front.append(f'<rect x="{x * CW}" y="{(y + 0.55) * CH}" width="{CW}" height="1" fill="{fg}"/>')
                if state.get("under"):
                    front.append(f'<rect x="{x * CW}" y="{(y + 0.92) * CH}" width="{CW}" height="1" fill="{fg}"/>')
                x += 1
                continue
            if m[1] is None:
                continue
            codes = [int(c or 0) for c in re.split("[;:]", m[1])]
            i = 0
            while i < len(codes):
                c = codes[i]
                if c == 0:
                    state = {}
                elif c in (38, 48):
                    key = "fg" if c == 38 else "bg"
                    if codes[i + 1] == 2:
                        state[key] = "#%02x%02x%02x" % tuple(codes[i + 2 : i + 5])
                        i += 4
                    else:
                        state[key] = xterm(codes[i + 2], table)
                        i += 2
                elif c in (39, 49):
                    state.pop("fg" if c == 39 else "bg", None)
                elif 30 <= c <= 37 or 90 <= c <= 97:
                    state["fg"] = table[c - 30 if c < 90 else c - 82]
                elif 40 <= c <= 47 or 100 <= c <= 107:
                    state["bg"] = table[c - 40 if c < 100 else c - 92]
                elif c == 22:
                    state.pop("bold", None)
                    state.pop("dim", None)
                else:
                    on = {1: "bold", 2: "dim", 3: "italic", 4: "under", 7: "reverse", 9: "strike"}
                    off = {23: "italic", 24: "under", 27: "reverse", 29: "strike"}
                    if c in on:
                        state[on[c]] = True
                    elif c in off:
                        state.pop(off[c], None)
                    else:
                        raise SystemExit(f"a style that is not drawn: {c}")
                i += 1
    rects = "".join(f'<rect x="{x * CW}" y="{y * CH}" width="{w * CW}" height="{CH}" fill="{c}"/>' for x, y, w, c in back)
    return f'<svg width="{cols * CW}" height="{rows * CH}" shape-rendering="crispEdges">{rects}{"".join(front)}</svg>'


STYLE = """@font-face{font-family:JB;src:local("JetBrainsMono Nerd Font"),local("JetBrainsMonoNF-Regular")}
*{margin:0}body{padding:24px;display:flex;gap:24px;width:max-content}
h1{font:600 22px sans-serif;margin:0 0 10px 2px}.w{padding:16px;border-radius:8px}
svg{display:block;font:12.5px "JetBrainsMono Nerd Font","JetBrainsMono NF",Menlo,monospace;font-variant-ligatures:none}"""


def picture(name, shots, order, colours, cols, rows, light):
    # rows that are empty in all of them are left out, the same for all
    plain = lambda l: re.sub(r"\x1b\[[0-9;:]*m", "", l).strip()
    used = max(i + 1 for s in shots.values() for i, l in enumerate(s[:rows]) if plain(l))
    rows = min(used + 1, rows)
    room, word = ("#d9dbde", "#333333") if light else ("#050506", "#aaaaaa")
    page = f'<meta charset="utf-8"><style>{STYLE}body{{background:{room}}}h1{{color:{word}}}.w{{background:{colours[0]}}}</style>'
    for letter, who in zip("ABC", order):
        page += f'<div><h1>{letter}</h1><div class="w">{draw(shots[who], colours, cols, rows)}</div></div>'
    path = os.path.join(OUT, "work", name + ".html")
    with open(path, "w") as f:
        f.write(page)
    width = int(48 + 24 * (len(order) - 1) + len(order) * (cols * CW + 32))
    height = int(48 + 38 + 32 + rows * CH)
    subprocess.run([CHROME, "--headless", "--disable-gpu", "--hide-scrollbars", f"--user-data-dir={OUT}/work/chrome", "--force-device-scale-factor=2",
                    f"--window-size={width},{height}", f"--screenshot={OUT}/{name}.png", "file://" + path], check=True, capture_output=True)


def main():
    kept = os.path.join(OUT, "work", "order.json")  # the letters stay, once drawn by lot
    order = json.load(open(kept)) if os.path.exists(kept) else {}
    os.makedirs(os.path.join(OUT, "work"), exist_ok=True)
    lot = random.SystemRandom()
    for mode, colours in SETS.items():
        for kind, run, cols, rows in (("place", place, 72, 32), ("full", full, 110, 36)):
            shots = {who: run(command, colours, who) for who, command in programs(mode == "light")[kind].items()}
            for scene in next(iter(shots.values())):
                who = order.setdefault(f"{kind}-{scene}", lot.sample(sorted(shots), len(shots)))
                picture(f"{kind}-{scene}-{mode}", {w: s[scene] for w, s in shots.items()}, who, colours, cols, rows, mode == "light")
                print(f"{kind}-{scene}-{mode}.png", file=sys.stderr)
    with open(kept, "w") as f:
        json.dump(order, f)
    with open(os.path.join(OUT, "key.md"), "w") as f:
        f.write("# The key: not for the judge before the scores are in\n\n| scene | A | B | C |\n|---|---|---|---|\n")
        for scene, who in order.items():
            f.write(f"| {scene} | " + " | ".join(who + [""] * (3 - len(who))) + " |\n")
    with open(os.path.join(OUT, "score.md"), "w") as f:
        f.write("# Scores\n\n1 (poor) to 5 (excellent), each letter on its own. The letters change from scene to scene; a scene's dark and light\n"
                "pictures have the same letters. Look at both, then give one score.\n\n- Hierarchy: the eye goes first to what matters most.\n- Calm: nothing shouts that need not.\n"
                "- Alignment: things stand where they line up.\n- Clarity: what is asked, chosen and done is plain.\n- Finish: it looks cared for.\n")
        names = {"place-open": "In place, a question open", "place-work": "In place, at work", "place-done": "In place, all done",
                 "full-table": "Full screen, a table with details and a log", "full-dialog": "Full screen, a dialog open"}
        for scene, who in order.items():
            f.write(f"\n## {names[scene]}\n\n`{scene}-dark.png`, `{scene}-light.png`\n\n| | hierarchy | calm | alignment | clarity | finish |\n|---|---|---|---|---|---|\n")
            f.writelines(f"| {letter} | | | | | |\n" for letter, _ in zip("ABC", who))


main()
