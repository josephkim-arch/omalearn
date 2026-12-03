#!/usr/bin/env python3
"""wordmark.py LOGO.txt OUTDIR: draw the app's OMALEARN block logo (fx.BigText)
as crisp SVG shapes, no fonts, in a dark-mode and a light-mode colourway.
Full blocks become rects; the box-drawing "shadow" becomes double lines."""
import sys

CW, CH = 12.0, 24.0          # cell px (terminal cells are ~1:2)
D, SW = CW * 0.17, CW * 0.11  # double-line half gap, stroke width
PAD = 6.0
# arms from the cell centre: (outer path, inner path) per glyph, in cell units
def box(ch, x, y):
    cx, cy, w, h, d = x + CW / 2, y + CH / 2, CW, CH, D
    X0, X1, Y0, Y1 = x, x + w, y, y + h
    p = {
        '═': [[(X0, cy - d), (X1, cy - d)], [(X0, cy + d), (X1, cy + d)]],
        '║': [[(cx - d, Y0), (cx - d, Y1)], [(cx + d, Y0), (cx + d, Y1)]],
        '╔': [[(X1, cy - d), (cx - d, cy - d), (cx - d, Y1)], [(X1, cy + d), (cx + d, cy + d), (cx + d, Y1)]],
        '╗': [[(X0, cy - d), (cx + d, cy - d), (cx + d, Y1)], [(X0, cy + d), (cx - d, cy + d), (cx - d, Y1)]],
        '╚': [[(cx - d, Y0), (cx - d, cy + d), (X1, cy + d)], [(cx + d, Y0), (cx + d, cy - d), (X1, cy - d)]],
        '╝': [[(cx + d, Y0), (cx + d, cy + d), (X0, cy + d)], [(cx - d, Y0), (cx - d, cy - d), (X0, cy - d)]],
    }.get(ch)
    if not p:
        return ''
    return ''.join('M' + ' L'.join(f'{a:.2f},{b:.2f}' for a, b in seg) for seg in p)

def svg(lines, c0, c1, shade):
    cols = max(len(l) for l in lines)
    W, H = cols * CW + 2 * PAD, len(lines) * CH + 2 * PAD
    rects, paths = [], []
    for r, line in enumerate(lines):
        y = PAD + r * CH
        c = 0
        while c < len(line):
            if line[c] == '█':
                e = c
                while e < len(line) and line[e] == '█':
                    e += 1
                rects.append(f'<rect x="{PAD + c * CW:.2f}" y="{y:.2f}" width="{(e - c) * CW + 0.3:.2f}" height="{CH + 0.3:.2f}"/>')
                c = e
                continue
            paths.append(box(line[c], PAD + c * CW, y))
            c += 1
    return f'''<svg xmlns="http://www.w3.org/2000/svg" width="{W:.0f}" height="{H:.0f}" viewBox="0 0 {W:.2f} {H:.2f}" role="img" aria-label="omalearn">
  <defs>
    <linearGradient id="g" gradientUnits="userSpaceOnUse" x1="{PAD}" y1="{PAD}" x2="{W - PAD:.2f}" y2="{H * 1.6:.2f}">
      <stop offset="0" stop-color="{c0}"/><stop offset="1" stop-color="{c1}"/>
    </linearGradient>
  </defs>
  <g fill="url(#g)">{''.join(rects)}</g>
  <path d="{''.join(paths)}" fill="none" stroke="url(#g)" stroke-opacity="{shade}" stroke-width="{SW:.2f}" stroke-linecap="square"/>
</svg>
'''

lines = [l.rstrip('\n') for l in open(sys.argv[1], encoding='utf-8') if l.strip()]
out = sys.argv[2]
open(f'{out}/wordmark-dark.svg', 'w').write(svg(lines, '#7aa2f7', '#bb9af7', 0.75))   # tokyo-night accent → magenta
open(f'{out}/wordmark-light.svg', 'w').write(svg(lines, '#2e7de9', '#9854f1', 0.8))   # tokyo-night day
