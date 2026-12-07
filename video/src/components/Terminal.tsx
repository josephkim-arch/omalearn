import React, { useLayoutEffect, useRef } from 'react';
import { useFontsReady } from '../lib/fonts';
import { Footage, Frame, frameAt } from '../lib/footage';

// Canvas renderer for captured terminal frames. Block elements, braille and
// box drawing are drawn as geometry so they tile without seams at any size;
// everything else comes from JetBrainsMono Nerd Font.


export const FONT = 'JBM';

// [up, right, down, left]: 0 none, 1 light, 2 heavy, 3 double
const BOX: Record<string, [number, number, number, number]> = {
  '─': [0, 1, 0, 1], '│': [1, 0, 1, 0], '┌': [0, 1, 1, 0], '┐': [0, 0, 1, 1], '└': [1, 1, 0, 0], '┘': [1, 0, 0, 1],
  '├': [1, 1, 1, 0], '┤': [1, 0, 1, 1], '┬': [0, 1, 1, 1], '┴': [1, 1, 0, 1], '┼': [1, 1, 1, 1],
  '╴': [0, 0, 0, 1], '╵': [1, 0, 0, 0], '╶': [0, 1, 0, 0], '╷': [0, 0, 1, 0],
  '━': [0, 2, 0, 2], '┃': [2, 0, 2, 0], '┏': [0, 2, 2, 0], '┓': [0, 0, 2, 2], '┗': [2, 2, 0, 0], '┛': [2, 0, 0, 2],
  '┣': [2, 2, 2, 0], '┫': [2, 0, 2, 2], '┳': [0, 2, 2, 2], '┻': [2, 2, 0, 2], '╋': [2, 2, 2, 2],
  '═': [0, 3, 0, 3], '║': [3, 0, 3, 0], '╔': [0, 3, 3, 0], '╗': [0, 0, 3, 3], '╚': [3, 3, 0, 0], '╝': [3, 0, 0, 3],
  '╠': [3, 3, 3, 0], '╣': [3, 0, 3, 3], '╦': [0, 3, 3, 3], '╩': [3, 3, 0, 3], '╬': [3, 3, 3, 3],
};
// dashed: [horizontal?, heavy?, dashes]
const DASH: Record<string, [boolean, boolean, number]> = {
  '┄': [true, false, 3], '┅': [true, true, 3], '┆': [false, false, 3], '┇': [false, true, 3],
  '┈': [true, false, 4], '┉': [true, true, 4], '┊': [false, false, 4], '┋': [false, true, 4],
  '╌': [true, false, 2], '╍': [true, true, 2], '╎': [false, false, 2], '╏': [false, true, 2],
};

function withAlpha(hex: string, a: number): string {
  const n = parseInt(hex.slice(1), 16);
  return `rgba(${(n >> 16) & 255},${(n >> 8) & 255},${n & 255},${a})`;
}

function drawGlyph(ctx: CanvasRenderingContext2D, ch: string, x: number, y: number, w: number, h: number, fg: string, bg: string, bold: boolean): boolean {
  const cp = ch.codePointAt(0)!;
  ctx.fillStyle = fg;
  // ── block elements U+2580–U+259F
  if (cp >= 0x2580 && cp <= 0x259f) {
    const r = (fx: number, fy: number, fw: number, fh: number) => {
      const x0 = Math.round(x + fx * w), y0 = Math.round(y + fy * h);
      const x1 = Math.round(x + (fx + fw) * w), y1 = Math.round(y + (fy + fh) * h);
      ctx.fillRect(x0, y0, x1 - x0, y1 - y0);
    };
    if (cp === 0x2580) r(0, 0, 1, 0.5);
    else if (cp >= 0x2581 && cp <= 0x2588) { const n = cp - 0x2580; r(0, 1 - n / 8, 1, n / 8); }
    else if (cp >= 0x2589 && cp <= 0x258f) { const n = 0x2590 - cp; r(0, 0, n / 8, 1); }
    else if (cp === 0x2590) r(0.5, 0, 0.5, 1);
    else if (cp >= 0x2591 && cp <= 0x2593) { ctx.fillStyle = withAlpha(fg, (cp - 0x2590) * 0.25); r(0, 0, 1, 1); }
    else if (cp === 0x2594) r(0, 0, 1, 1 / 8);
    else if (cp === 0x2595) r(7 / 8, 0, 1 / 8, 1);
    else {
      // quadrants ▖▗▘▙▚▛▜▝▞▟: bits TL TR BL BR
      const q: Record<number, number> = { 0x2596: 0b0010, 0x2597: 0b0001, 0x2598: 0b1000, 0x2599: 0b1011, 0x259a: 0b1001, 0x259b: 0b1110, 0x259c: 0b1101, 0x259d: 0b0100, 0x259e: 0b0110, 0x259f: 0b0111 };
      const b = q[cp] ?? 0;
      if (b & 8) r(0, 0, 0.5, 0.5);
      if (b & 4) r(0.5, 0, 0.5, 0.5);
      if (b & 2) r(0, 0.5, 0.5, 0.5);
      if (b & 1) r(0.5, 0.5, 0.5, 0.5);
    }
    return true;
  }
  // ── braille U+2800–U+28FF
  if (cp >= 0x2800 && cp <= 0x28ff) {
    const bits = cp - 0x2800;
    const pos = [[0, 0], [0, 1], [0, 2], [1, 0], [1, 1], [1, 2], [0, 3], [1, 3]];
    const rad = Math.max(0.8, Math.min(w / 2, h / 4) * 0.32);
    for (let i = 0; i < 8; i++) {
      if (!(bits & (1 << i))) continue;
      const cx = x + (pos[i][0] + 0.5) * (w / 2);
      const cy = y + (pos[i][1] + 0.5) * (h / 4);
      ctx.beginPath();
      ctx.arc(cx, cy, rad, 0, Math.PI * 2);
      ctx.fill();
    }
    return true;
  }
  const light = Math.max(1, Math.round(w * 0.085));
  const heavy = Math.max(2, Math.round(w * 0.17));
  const cx = Math.round(x + w / 2), cy = Math.round(y + h / 2);
  // ── straight box drawing
  const box = BOX[ch];
  if (box) {
    const [u, rgt, d, l] = box;
    const th = (k: number) => (k === 2 ? heavy : light);
    const gap = Math.max(2, Math.round(w * 0.16));
    const hseg = (x0: number, x1: number, yc: number, t: number) => ctx.fillRect(Math.min(x0, x1), yc - Math.floor(t / 2), Math.abs(x1 - x0), t);
    const vseg = (y0: number, y1: number, xc: number, t: number) => ctx.fillRect(xc - Math.floor(t / 2), Math.min(y0, y1), t, Math.abs(y1 - y0));
    const X0 = Math.round(x), X1 = Math.round(x + w), Y0 = Math.round(y), Y1 = Math.round(y + h);
    const isDouble = u === 3 || rgt === 3 || d === 3 || l === 3;
    if (!isDouble) {
      const tv = Math.max(th(u), th(d)), thz = Math.max(th(l), th(rgt));
      if (l) hseg(X0, cx + Math.ceil(tv / 2), cy, th(l));
      if (rgt) hseg(cx - Math.floor(tv / 2), X1, cy, th(rgt));
      if (u) vseg(Y0, cy + Math.ceil(thz / 2), cx, th(u));
      if (d) vseg(cy - Math.floor(thz / 2), Y1, cx, th(d));
      return true;
    }
    const g = gap / 2;
    // double lines: two strokes at ±g; corners join outer-to-outer and inner-to-inner
    const hasH = l === 3 || rgt === 3, hasV = u === 3 || d === 3;
    if (hasH && !hasV) { hseg(l ? X0 : cx, rgt ? X1 : cx, Math.round(cy - g), light); hseg(l ? X0 : cx, rgt ? X1 : cx, Math.round(cy + g), light); return true; }
    if (hasV && !hasH) { vseg(u ? Y0 : cy, d ? Y1 : cy, Math.round(cx - g), light); vseg(u ? Y0 : cy, d ? Y1 : cy, Math.round(cx + g), light); return true; }
    // corners / tees / cross
    const yTop = Math.round(cy - g), yBot = Math.round(cy + g), xL = Math.round(cx - g), xR = Math.round(cx + g);
    if (rgt && d && !l && !u) { hseg(xL, X1, yTop, light); vseg(yTop, Y1, xL, light); hseg(xR, X1, yBot, light); vseg(yBot, Y1, xR, light); }
    else if (l && d && !rgt && !u) { hseg(X0, xR + 1, yTop, light); vseg(yTop, Y1, xR, light); hseg(X0, xL + 1, yBot, light); vseg(yBot, Y1, xL, light); }
    else if (rgt && u && !l && !d) { hseg(xL, X1, yBot, light); vseg(Y0, yBot + 1, xL, light); hseg(xR, X1, yTop, light); vseg(Y0, yTop + 1, xR, light); }
    else if (l && u && !rgt && !d) { hseg(X0, xR + 1, yBot, light); vseg(Y0, yBot + 1, xR, light); hseg(X0, xL + 1, yTop, light); vseg(Y0, yTop + 1, xL, light); }
    else {
      if (l) { hseg(X0, xL + 1, yTop, light); hseg(X0, xL + 1, yBot, light); }
      if (rgt) { hseg(xR, X1, yTop, light); hseg(xR, X1, yBot, light); }
      if (u) { vseg(Y0, yTop + 1, xL, light); vseg(Y0, yTop + 1, xR, light); }
      if (d) { vseg(yBot, Y1, xL, light); vseg(yBot, Y1, xR, light); }
      if (!u) hseg(xL, xR + 1, yTop, light);
      if (!d) hseg(xL, xR + 1, yBot, light);
      if (!l) vseg(yTop, yBot + 1, xL, light);
      if (!rgt) vseg(yTop, yBot + 1, xR, light);
    }
    return true;
  }
  // ── dashed
  const dash = DASH[ch];
  if (dash) {
    const [horiz, hv, n] = dash;
    const t = hv ? heavy : light;
    const len = horiz ? w : h;
    const seg = len / n;
    for (let i = 0; i < n; i++) {
      const a = Math.round(i * seg + seg * 0.15), b = Math.round((i + 1) * seg - seg * 0.15);
      if (horiz) ctx.fillRect(Math.round(x) + a, cy - Math.floor(t / 2), b - a, t);
      else ctx.fillRect(cx - Math.floor(t / 2), Math.round(y) + a, t, b - a);
    }
    return true;
  }
  // ── rounded corners and diagonals
  if ('╭╮╯╰╱╲╳'.includes(ch)) {
    ctx.strokeStyle = fg;
    ctx.lineWidth = light;
    ctx.lineCap = 'butt';
    ctx.beginPath();
    const r = Math.min(w, h) / 2;
    const X0 = x, X1 = x + w, Y0 = y, Y1 = y + h;
    const px = cx - (light % 2 ? 0.5 : 0) + (light % 2 ? 0.5 : 0);
    if (ch === '╭') { ctx.moveTo(X1, cy); ctx.arcTo(px, cy, px, Y1, r); ctx.lineTo(px, Y1); }
    if (ch === '╮') { ctx.moveTo(X0, cy); ctx.arcTo(px, cy, px, Y1, r); ctx.lineTo(px, Y1); }
    if (ch === '╯') { ctx.moveTo(X0, cy); ctx.arcTo(px, cy, px, Y0, r); ctx.lineTo(px, Y0); }
    if (ch === '╰') { ctx.moveTo(X1, cy); ctx.arcTo(px, cy, px, Y0, r); ctx.lineTo(px, Y0); }
    if (ch === '╱' || ch === '╳') { ctx.moveTo(X0, Y1); ctx.lineTo(X1, Y0); }
    if (ch === '╲' || ch === '╳') { ctx.moveTo(X0, Y0); ctx.lineTo(X1, Y1); }
    ctx.stroke();
    return true;
  }
  void bg;
  void bold;
  return false;
}

export const RATIO = 31 / 16; // cell height / width (JetBrains Mono at 1.0 line spacing ≈ terminal cell)

export type View = { x: number; y: number; w: number }; // camera window in cells; height follows the canvas aspect

export type DrawOpts = {
  view?: View;
  bg?: string | null; // default-bg override; null = transparent default bg
};

// Draws fr into a canvas of size W x H through a camera window (cells). Cells
// map to device pixels with rounded edges so neighbouring backgrounds never seam.
export function drawFrame(ctx: CanvasRenderingContext2D, fr: Frame, footage: Footage, W: number, H: number, opts: DrawOpts = {}) {
  const view = opts.view ?? fitView(footage, W, H);
  const cw = W / view.w;
  const ch = cw * RATIO;
  const X = (c: number) => Math.round((c - view.x) * cw);
  const Y = (r: number) => Math.round((r - view.y) * ch);
  ctx.clearRect(0, 0, W, H);
  const defBg = opts.bg === undefined ? footage.bg : opts.bg;
  if (defBg) {
    ctx.fillStyle = defBg;
    ctx.fillRect(0, 0, W, H);
  }
  const fontPx = cw / 0.6;
  ctx.textBaseline = 'middle';
  ctx.textAlign = 'left';
  const r0 = Math.max(0, Math.floor(view.y)), r1 = Math.min(fr.rows.length, Math.ceil(view.y + H / ch) + 1);
  const c0 = Math.floor(view.x) - 1, c1 = Math.ceil(view.x + view.w) + 1;
  for (let pass = 0; pass < 2; pass++) {
    for (let y = r0; y < r1; y++) {
      let col = 0;
      const yy = Y(y), yy1 = Y(y + 1);
      for (const [text, f, b, flags] of fr.rows[y]) {
        const inv = flags & 16;
        let fg = inv ? b ?? footage.bg : f ?? footage.fg;
        const bgc = inv ? f ?? footage.fg : b;
        if (flags & 4) fg = withAlpha(fg, 0.55);
        if (pass === 1) ctx.font = `${flags & 2 ? 'italic ' : ''}${flags & 1 ? 'bold ' : ''}${fontPx}px ${FONT}`;
        for (const c of text) {
          if (c === '\u0000') { col++; continue; }
          if (col >= c0 && col <= c1) {
            const x0 = X(col), x1 = X(col + 1);
            if (pass === 0) {
              if (bgc && bgc !== defBg) {
                ctx.fillStyle = bgc;
                ctx.fillRect(x0, yy, x1 - x0, yy1 - yy);
              }
            } else if (c !== ' ') {
              const x = (col - view.x) * cw, y0 = (y - view.y) * ch;
              if (!drawGlyph(ctx, c, x, y0, cw, ch, fg, bgc ?? footage.bg, !!(flags & 1))) {
                ctx.fillStyle = fg;
                ctx.fillText(c, x, y0 + ch / 2 + fontPx * 0.02);
              }
              if (flags & 8) {
                const t = Math.max(1, Math.round(ch * 0.06));
                ctx.fillStyle = fg;
                ctx.fillRect(x0, yy1 - t - 1, x1 - x0, t);
              }
            }
          }
          col++;
        }
      }
    }
  }
}

export function fitView(f: Footage, W: number, H: number): View {
  const cw = Math.min(W / f.cols, H / (f.rows * RATIO));
  const w = W / cw;
  return { x: -(w - f.cols) / 2, y: -(H / (cw * RATIO) - f.rows) / 2, w };
}

type Props = {
  footage: Footage;
  t?: number; // seconds into the clip
  frame?: Frame; // explicit frame (overrides t)
  width: number; // canvas px
  height: number;
  view?: View;
  bg?: string | null;
  glow?: number; // 0..1 bloom strength, done inside the canvas
  ss?: number; // backing-store supersampling: 2 keeps text sharp under a tilt or a scale
  style?: React.CSSProperties;
};

let scratch: HTMLCanvasElement | null = null;

export const Terminal: React.FC<Props> = ({ footage, t = 0, frame, width, height, view, bg, glow = 0, ss = 1, style }) => {
  const ref = useRef<HTMLCanvasElement>(null);
  const ready = useFontsReady();
  const fr = frame ?? frameAt(footage, t);
  const vx = view?.x, vy = view?.y, vw = view?.w;
  const W = Math.round(width * ss), H = Math.round(height * ss);
  useLayoutEffect(() => {
    const c = ref.current;
    if (!c || !ready) return;
    const ctx = c.getContext('2d');
    if (!ctx) return;
    const v = vw === undefined ? undefined : { x: vx!, y: vy!, w: vw };
    drawFrame(ctx, fr, footage, W, H, { view: v, bg });
    if (glow > 0) {
      scratch = scratch ?? document.createElement('canvas');
      scratch.width = Math.ceil(width / 4);
      scratch.height = Math.ceil(height / 4);
      const s = scratch.getContext('2d')!;
      s.clearRect(0, 0, scratch.width, scratch.height);
      s.filter = 'blur(3px)';
      s.drawImage(c, 0, 0, scratch.width, scratch.height);
      s.filter = 'none';
      ctx.save();
      ctx.globalCompositeOperation = 'lighter';
      ctx.globalAlpha = glow;
      ctx.imageSmoothingQuality = 'high';
      ctx.drawImage(scratch, 0, 0, W, H);
      ctx.restore();
    }
  }, [fr, footage, width, height, W, H, vx, vy, vw, bg, glow, ready]);
  return <canvas ref={ref} width={W} height={H} style={{ display: 'block', width, height, ...style }} />;
};
