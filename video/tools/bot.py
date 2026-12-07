#!/usr/bin/env python3
"""bot.py SESSION GAME SECONDS: play a real omalearn arcade game in a tmux pane by reading the screen.
GAME: sprint | blitz | pipeline | rogue."""
import glob, os, random, re, subprocess, sys, time

sess, game, secs = sys.argv[1], sys.argv[2], float(sys.argv[3])
delay = float(sys.argv[4]) if len(sys.argv) > 4 else 0
APP = os.path.abspath(os.path.join(os.path.dirname(__file__), '..', '..'))  # the omalearn checkout
random.seed(7)


def screen():
    return subprocess.run(['tmux', 'capture-pane', '-p', '-t', sess], capture_output=True, text=True).stdout.split('\n')


def keys(*k):
    subprocess.run(['tmux', 'send-keys', '-t', sess, *k])


def lit(s):
    subprocess.run(['tmux', 'send-keys', '-t', sess, '-l', '--', s])


def typ(s, cps=13.0):
    for ch in s:
        if ch == ' ':
            keys('Space')
        else:
            lit(ch)
        time.sleep(max(0.025, random.gauss(1 / cps, 0.25 / cps)))


end = time.time() + secs


def sprint():
    last = None
    while time.time() < end:
        tgt = None
        for l in screen():
            m = re.match(r'^\s*❯ (.+?)\s*$', l)
            if m:
                tgt = m.group(1)
                break
        if tgt and tgt != last:
            time.sleep(0.18)
            typ(tgt, cps=10.5)  # a fast human: the screen reads about 100 wpm
            last = tgt
        time.sleep(0.05)


def cheat_cmds():
    import tomllib
    cmds = []
    for f in glob.glob(f'{APP}/lessons/*/[0-9]*.toml'):
        for c in tomllib.load(open(f, 'rb')).get('cmd', []):
            cmds.append((c['name'], c.get('desc', '')))
    return cmds


def blitz():
    cmds = cheat_cmds()
    last = None
    while time.time() < end:
        s = screen()
        box, opts, inbox = [], {}, False
        for l in s:
            if 'which command?' in l:
                inbox = True
                continue
            if inbox:
                if '╰' in l:
                    inbox = False
                else:
                    m = re.match(r'^\s*│ (.*?)\s*│\s*$', l)
                    if m:
                        box.append(m.group(1))
            m = re.match(r'^\s+(\d)  (\S.*?)\s*$', l)
            if m and len(m.group(1)) == 1:
                opts[int(m.group(1))] = m.group(2)
        q = ' '.join(box)
        if q and len(opts) == 4 and q != last:
            # the card wraps at spaces and after hyphens: compare without whitespace
            pat = re.escape(re.sub(r'\s+', '', q))
            pat = re.sub(r'(▒)+', '.{1,60}?', pat)
            rx = re.compile('^' + pat, re.S)
            names = {n for n, d in cmds if rx.match(re.sub(r'\s+', '', d))}
            pick = next((k for k, v in sorted(opts.items()) if v in names), None)
            if pick is None:
                pick = next((k for k, v in sorted(opts.items()) if any(v.split()[0] == n.split()[0] for n in names)), None)
            if pick is None:
                print(f'blitz bot: no match for {q!r} in {opts} (names {names})', file=sys.stderr)
                pick = 1
            time.sleep(0.55 + random.random() * 0.3)
            keys(str(pick))
            last = q
            time.sleep(0.3)
        time.sleep(0.05)


def puzzles():
    src = open(f'{APP}/internal/arcade/puzzles.go').read()
    out = {}
    for m in re.finditer(r'goal:\s*"(.*?)",(.*?)\n\t},', src, re.S):
        goal, body = m.group(1), m.group(2)
        st = re.search(r'stages: \[\]stage\{(.*?)\n\t\t\},', body, re.S)
        if not st:
            continue
        stages = []
        for line in st.group(1).strip().split('\n'):
            line = line.strip()
            a = re.match(r'\{"((?:[^"\\]|\\.)*)"', line) or re.match(r'\{`([^`]*)`', line)
            h = re.match(r'(\w+)\("([^"]*)"\)', line)
            if a:
                stages.append(a.group(1).replace('\\"', '"').replace('\\\\', '\\'))
            elif h:
                stages.append((h.group(1), h.group(2)))
        out[goal] = stages
    return out


def pipeline():
    pz = puzzles()
    while time.time() < end:
        s = screen()
        goal = ''
        for i, l in enumerate(s):
            m = re.match(r'^\s*GOAL\s+(.*?)\s*$', l)
            if m:
                goal = m.group(1)
                j = i + 1
                while j < len(s) and re.match(r'^\s{14,}\S', s[j]) and '│' not in s[j]:
                    goal += ' ' + s[j].strip()
                    j += 1
        tiles, cur = [], 0
        for l in s:
            m = re.match(r'^\s+(▸|\d)    (\S.*?)\s*$', l)
            if m:
                if m.group(1) == '▸':
                    cur = len(tiles)
                tiles.append(m.group(2))
        if 'solved' in ' '.join(s).lower() and 'enter' in s[-2].lower() and not tiles:
            keys('Enter')
            time.sleep(0.6)
            continue
        st = next((v for k, v in pz.items() if k.startswith(goal[:40])), None) if goal else None
        if not st or not tiles:
            time.sleep(0.1)
            continue
        want = []
        for x in st:
            if isinstance(x, tuple):
                fn, arg = x
                want.append(next((t for t in tiles if t.startswith(fn) and arg in t), None))
            else:
                want.append(x)
        if None in want or sorted(want) != sorted(tiles):
            time.sleep(0.1)
            continue
        if want == tiles:
            time.sleep(0.4)
            keys('Enter')
            time.sleep(1.6)
            keys('Enter')
            time.sleep(0.8)
            continue
        for i in range(len(want)):
            if tiles[i] == want[i]:
                continue
            j = tiles.index(want[i])
            while cur != j:
                keys('Down' if j > cur else 'Up')
                cur += 1 if j > cur else -1
                time.sleep(0.11)
            time.sleep(0.15)
            keys(str(i + 1))
            tiles[i], tiles[j] = tiles[j], tiles[i]
            cur = i
            time.sleep(0.35)
            break
        time.sleep(0.05)


def rogue():
    time.sleep(1.5 + delay)
    keys('P')
    while time.time() < end:
        s = screen()
        rows = []
        for l in s:
            m = re.match(r'^\s*(▸)?\s+(\d+)\s+(\d+)\s+(\S+)\s+([\d.]+)\s+([\d.]+)\s+(\w)\s+(\S.*?)\s*$', l)
            if m:
                rows.append(dict(sel=bool(m.group(1)), pid=m.group(2), user=m.group(4), cpu=float(m.group(5)), st=m.group(7), cmd=m.group(8)))
        if rows:
            cur = next((i for i, r in enumerate(rows) if r['sel']), 0)
            tgt = next((i for i, r in enumerate(rows) if r['cpu'] > 12 and r['st'] == 'R' and r['user'] == 'learner'
                        and not re.search(r'Hyprland|systemd|make|cargo|ffmpeg|rsync|build|compile|backup|render|encode', r['cmd'])), None)
            if tgt is not None:
                while cur != tgt:
                    keys('Down' if tgt > cur else 'Up')
                    cur += 1 if tgt > cur else -1
                    time.sleep(0.09)
                time.sleep(0.2)
                keys('t')
                time.sleep(0.9)
                continue
        time.sleep(0.1)


{'sprint': sprint, 'blitz': blitz, 'pipeline': pipeline, 'rogue': rogue}[game]()
