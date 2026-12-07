// replay.mjs SCENE [--fps 60] [--from S] [--to S]
// Feeds footage/raw/SCENE.raw through @xterm/headless at its recorded timestamps
// and samples the screen at fps. Writes public/footage/SCENE.json:
//   { cols, rows, fps, fg, bg, frames: [{ t, rows: [[ [text, fg, bg, flags], ... ], ...] }] }
// Consecutive identical screens are stored once (t = first time shown).
// flags: 1 bold, 2 italic, 4 dim, 8 underline, 16 inverse.
import fs from 'node:fs';
import path from 'node:path';
import xterm from '@xterm/headless';
const { Terminal } = xterm;

const W = path.resolve(path.dirname(new URL(import.meta.url).pathname), '..');
const C = process.env.OMALEARN_VIDEO_CACHE || path.join(process.env.HOME, '.cache/omalearn-video');
const args = process.argv.slice(2);
const scene = args[0];
const opt = (k, d) => { const i = args.indexOf(k); return i >= 0 ? Number(args[i + 1]) : d; };
const fps = opt('--fps', 60);

const meta = Object.fromEntries(fs.readFileSync(`${W}/footage/raw/${scene}.meta`, 'utf8').trim().split('\n').map(l => l.split('=')));
const cols = Number(meta.cols), rows = Number(meta.rows);

// theme default colours (the app leaves cells on the terminal default)
const themeArg = (args.indexOf('--theme') >= 0 ? args[args.indexOf('--theme') + 1] : meta.theme).replace(/^~(?=\/)/, process.env.HOME);
const outName = args.indexOf('--out') >= 0 ? args[args.indexOf('--out') + 1] : scene;
const toml = fs.readFileSync(themeArg, 'utf8');
const get = k => (toml.match(new RegExp(`^\\s*${k}\\s*=\\s*"(#[0-9a-fA-F]{6})"`, 'm')) || [])[1];
const fg = (get('foreground') || '#c0caf5').toLowerCase();
const bg = (get('background') || '#1a1b26').toLowerCase();
const ansi = [];
for (let i = 0; i < 16; i++) ansi.push((get(`color${i}`) || null));

// timing: "O <delay> <bytes>" (advanced) or "<delay> <bytes>" (classic)
const raw = fs.readFileSync(`${W}/footage/raw/${scene}.raw`);
const tim = fs.readFileSync(`${W}/footage/raw/${scene}.tim`, 'utf8').trim().split('\n');
const chunks = [];
// `script --log-out` wraps the stream in a "Script started on ..." line and a
// "Script done on ..." line that the timing file does not count: skip the first.
const hdr = raw.subarray(0, 14).toString() === 'Script started' ? raw.indexOf(10) + 1 : 0;
let off = hdr, t = 0;
for (const line of tim) {
  const p = line.trim().split(/\s+/);
  let type = 'O', delay, n;
  if (p.length === 3) [type, delay, n] = [p[0], Number(p[1]), Number(p[2])];
  else [delay, n] = [Number(p[0]), Number(p[1])];
  t += delay;
  if (type !== 'O') continue;
  chunks.push({ t, data: raw.subarray(off, off + n) });
  off += n;
}
const end = t;
const rest = raw.subarray(off).toString();
if (hdr && !/^(\r?\n?Script done on [^\n]*\n?)?$/.test(rest)) throw new Error(`${scene}: ${raw.length - off} bytes after the last timed chunk are not script's footer`);

const term = new Terminal({ cols, rows, allowProposedApi: true, scrollback: 0 });
const write = d => new Promise(r => term.write(d, r));

const hex = n => '#' + n.toString(16).padStart(6, '0');
const pal256 = i => {
  if (i < 16) return ansi[i] || null;
  if (i < 232) { const c = i - 16, v = x => [0, 95, 135, 175, 215, 255][x]; return hex((v(Math.floor(c / 36)) << 16) | (v(Math.floor(c / 6) % 6) << 8) | v(c % 6)); }
  const g = 8 + (i - 232) * 10; return hex((g << 16) | (g << 8) | g);
};
function color(cell, which) {
  const isRGB = which === 'fg' ? cell.isFgRGB() : cell.isBgRGB();
  const isPal = which === 'fg' ? cell.isFgPalette() : cell.isBgPalette();
  const v = which === 'fg' ? cell.getFgColor() : cell.getBgColor();
  if (isRGB) return hex(v);
  if (isPal) return pal256(v);
  return null; // default
}

function snapshot() {
  const buf = term.buffer.active;
  const out = [];
  const cell = buf.getNullCell();
  for (let y = 0; y < rows; y++) {
    const line = buf.getLine(buf.viewportY + y);
    const runs = [];
    let cur = null;
    for (let x = 0; x < cols; x++) {
      line.getCell(x, cell);
      const w = cell.getWidth();
      if (w === 0) continue; // trailing half of a wide char
      let ch = cell.getChars() || ' ';
      const f = color(cell, 'fg'), b = color(cell, 'bg');
      const flags = (cell.isBold() ? 1 : 0) | (cell.isItalic() ? 2 : 0) | (cell.isDim() ? 4 : 0) | (cell.isUnderline() ? 8 : 0) | (cell.isInverse() ? 16 : 0);
      if (w === 2) ch = ch + '\u0000'; // marks a wide cell (2 columns)
      if (cur && cur[1] === f && cur[2] === b && cur[3] === flags) cur[0] += ch;
      else { cur = [ch, f, b, flags]; runs.push(cur); }
    }
    out.push(runs);
  }
  return out;
}

const frames = [];
let last = '';
let ci = 0;
const from = opt('--from', 0), to = opt('--to', end + 0.5);
for (let f = 0; ; f++) {
  const at = f / fps;
  if (at > to) break;
  while (ci < chunks.length && chunks[ci].t <= at) { await write(chunks[ci].data); ci++; }
  if (at < from) continue;
  const snap = snapshot();
  const key = JSON.stringify(snap);
  if (key !== last) { frames.push({ t: +(at - from).toFixed(4), rows: snap }); last = key; }
}
const outDir = `${C}/public/footage`;
fs.mkdirSync(outDir, { recursive: true });
const outFile = path.join(outDir, `${outName}.json`);
fs.writeFileSync(outFile, JSON.stringify({ cols, rows, fps, fg, bg, duration: +(Math.min(to, end) - from).toFixed(3), frames }));
console.log(`${scene}: ${chunks.length} chunks, ${end.toFixed(2)} s, ${frames.length} distinct frames -> ${outFile} (${(fs.statSync(outFile).size / 1e6).toFixed(1)} MB)`);
