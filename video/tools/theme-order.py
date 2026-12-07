"""theme-order.py DIR [--verify FOOTAGE_DIR]

Lists the Omarchy themes in DIR as "<background luminance> <dark|light> <name>",
darkest first. With --verify, checks that FOOTAGE_DIR/<name>.json (one replayed
Home frame per theme) really is in that theme: its default colours are the
theme's, and the cells the app colours itself use the theme's accent.
"""
import glob, json, os, re, sys


def lum(h):
    f = lambda c: c / 12.92 if c <= 0.04045 else ((c + 0.055) / 1.055) ** 2.4
    r, g, b = (f(int(h[i:i + 2], 16) / 255) for i in (1, 3, 5))
    return 0.2126 * r + 0.7152 * g + 0.0722 * b


def themes(d):
    out = []
    for p in glob.glob(f'{d}/*/colors.toml'):
        t = open(p).read()
        get = lambda k: (re.search(rf'^\s*{k}\s*=\s*"(#[0-9a-fA-F]{{6}})"', t, re.M) or [0, ''])[1].lower()
        out.append(dict(name=os.path.basename(os.path.dirname(p)), lum=lum(get('background')),
                        bg=get('background'), fg=get('foreground'), accent=get('accent')))
    return sorted(out, key=lambda x: (x['lum'], x['name']))


ts = themes(sys.argv[1])
if '--verify' not in sys.argv:
    for t in ts:
        print(f"{t['lum']:.4f} {'light' if t['lum'] > 0.4 else 'dark'} {t['name']}")
    sys.exit(0)
foot, bad = sys.argv[sys.argv.index('--verify') + 1], 0
for t in ts:
    try:
        d = json.load(open(f"{foot}/{t['name']}.json"))
    except OSError:
        print(f"MISSING {t['name']}"); bad += 1; continue
    cells = {}
    for row in d['frames'][0]['rows']:
        for text, fg, bg, flags in row:
            n = len(text.replace(' ', ''))
            if fg and n:
                cells[fg] = cells.get(fg, 0) + n
    text = '\n'.join(''.join(x[0] for x in r) for r in d['frames'][0]['rows'])
    ok = d['bg'] == t['bg'] and d['fg'] == t['fg'] and cells.get(t['accent'], 0) >= 20 and 'Main Menu' in text
    print(f"{'ok ' if ok else 'BAD'} {t['name']:18s} bg {d['bg']} accent {t['accent']} on {cells.get(t['accent'], 0)} cells")
    bad += not ok
sys.exit(1 if bad else 0)
