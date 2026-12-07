// cuts.mjs [--md A|B] [--cues A|B]: check notes/cuts.json (both cuts' shot lists and cue
// sheets) against the footage, or print a cut as the markdown table / Python CUES dict
// of notes/PLAN.md. The check, per shot:
//   - shots tile the cut with no gap or overlap, and stay inside their clip
//   - a hit with "re": the text is on screen at that film frame and inside the camera;
//     with "fresh" it is not there one film frame earlier (the event lands on the frame)
//   - a resting camera cuts no drawn row or column in half ("loose": not checked, the
//     picture is particles edge to edge; "rest": "start": only before the confetti)
//   - every hit's cue is in the cue sheet at that time; a hit shows on frame round(t*60),
//     so its time must be a frame time or the half frame of a 16th note (x.125, x.375)
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const W = path.dirname(path.dirname(fileURLToPath(import.meta.url)));
const C = process.env.OMALEARN_VIDEO_CACHE || process.env.HOME + '/.cache/omalearn-video';
const D = JSON.parse(fs.readFileSync(`${W}/notes/cuts.json`, 'utf8'));
const RATIO = 31 / 16, FPS = D.fps;
const clips = {};
const clip = (n) => (clips[n] ??= JSON.parse(fs.readFileSync(`${C}/public/footage/${n}.json`, 'utf8')));
// same lookup as src/lib/footage.ts frameAt: the last frame at or before t
const frameAt = (d, t) => { let f = d.frames[0]; for (const x of d.frames) { if (x.t <= t + 1e-9) f = x; else break; } return f; };
const cols = (f) => f.rows.map((r) => [...r.map((x) => x[0]).join('')].map((c) => (c === '\u0000' ? ' ' : c)));
const find = (rows, re) => { const rx = new RegExp(re, 'u'); for (let y = 0; y < rows.length; y++) { const s = rows[y].join(''); const m = rx.exec(s); if (m) return { x: [...s.slice(0, m.index)].length, y, w: [...m[0]].length }; } return null; };
const inOut = (p) => (p < 0.5 ? 4 * p * p * p : 1 - Math.pow(-2 * p + 2, 3) / 2);
const winOf = (cut, s) => (Array.isArray(s.win) ? s.win : D.windows[cut.window]);
const fit = (win) => { const w = 34 / ((win[1] / win[0]) / RATIO); return [(120 - w) / 2, 0, w]; };
const viewAt = (cut, s, film) => {
  const win = winOf(cut, s), a = s.view ?? fit(win), b = s.view2 ?? (s.view2 === null ? fit(win) : null);
  if (!b) return a;
  const [m0, m1] = s.move ?? [s.from, s.to];
  const p = inOut(Math.min(1, Math.max(0, (film - m0) / (m1 - m0))));
  return a.map((v, i) => v + (b[i] - v) * p);
};
const rowsOf = (cut, s, v) => { const win = winOf(cut, s); return v[2] * (win[1] / win[0]) / RATIO; };
const clipT = (s, film) => s.t0 + (film - s.from) * (s.rate ?? 1);
const f3 = (n) => (Math.round(n * 1000) / 1000).toString();
const fv = (v) => (v ? `{x:${f3(v[0])}, y:${f3(v[1])}, w:${f3(v[2])}}` : 'fit');

function check(name) {
  const cut = D[name]; let bad = 0, prev = 0;
  const err = (id, msg) => { bad++; console.log(`  ${id}: ${msg}`); };
  for (const s of cut.shots) {
    if (Math.abs(s.from - prev) > 1e-9) err(s.id, `starts at ${s.from}, previous shot ended at ${prev}`);
    prev = s.to;
    for (const h of s.hits ?? []) {
      const c = cut.cues[h.cue];
      if (c === undefined || ![].concat(c).some((t) => Math.abs(t - h.at) < 1e-9)) err(s.id, `hit ${h.cue} @ ${h.at} is not in the cue sheet`);
      const fr = (h.at * FPS) % 1;
      if (Math.min(fr, 1 - fr) > 0.03 && Math.abs(fr - 0.5) > 0.03) err(s.id, `hit ${h.cue} @ ${h.at} is not on a frame`);
    }
    if (!s.clip) continue;
    const d = clip(s.clip), last = d.frames[d.frames.length - 1].t;
    const end = clipT(s, s.to - 1 / FPS);
    if (end > last + 0.5) err(s.id, `runs to clip ${f3(end)} but ${s.clip} ends at ${f3(last)}`);
    for (const h of s.hits ?? []) {
      if (!h.re) continue;
      const at = Math.round(h.at * FPS) / FPS; // the frame that shows it
      const v = viewAt(cut, s, at), rows = rowsOf(cut, s, v);
      const m = find(cols(frameAt(d, clipT(s, at))), h.re);
      if (!m) { err(s.id, `/${h.re}/ not on screen at ${h.at} (clip ${f3(clipT(s, h.at))})`); continue; }
      if (m.x < v[0] || m.x + m.w > v[0] + v[2] || m.y < v[1] || m.y + 1 > v[1] + rows) err(s.id, `/${h.re}/ at (${m.x},${m.y},${m.w}) is outside the camera ${fv(v)} (${f3(rows)} rows) at ${h.at}`);
      if (h.fresh && find(cols(frameAt(d, clipT(s, at - 1 / FPS))), h.re)) err(s.id, `/${h.re}/ is already on screen one frame before ${h.at}`);
    }
    if (s.loose) continue;
    // resting cameras: start (no move yet) and end (move done)
    for (const film of s.rest === 'start' ? [s.from] : [s.from, s.to - 1 / FPS]) {
      const v = viewAt(cut, s, film), rows = rowsOf(cut, s, v), g = cols(frameAt(d, clipT(s, film)));
      const ink = (x, y) => y >= 0 && y < g.length && x >= 0 && x < g[y].length && g[y][x] !== ' ';
      const x0 = Math.floor(v[0]), x1 = Math.ceil(v[0] + v[2]) - 1, y0 = Math.floor(v[1]), y1 = Math.ceil(v[1] + rows) - 1;
      const part = (lo, hi) => { const vis = Math.min(hi, 1) - Math.max(lo, 0); return vis > 0.12 && vis < 0.88; };
      const top = 1 - (v[1] - y0), bot = v[1] + rows - y1;
      if (part(0, top) && top < 1) for (let x = x0; x <= x1; x++) if (ink(x, y0)) { err(s.id, `camera ${fv(v)} cuts row ${y0} (${Math.round(top * 100)} % visible) at ${f3(film)}`); break; }
      if (part(0, bot) && bot < 1) for (let x = x0; x <= x1; x++) if (ink(x, y1)) { err(s.id, `camera ${fv(v)} cuts row ${y1} (${Math.round(bot * 100)} % visible) at ${f3(film)}`); break; }
      const lft = 1 - (v[0] - x0), rgt = v[0] + v[2] - x1;
      if (part(0, lft) && lft < 1) for (let y = Math.max(0, y0); y <= y1; y++) if (ink(x0, y)) { err(s.id, `camera ${fv(v)} cuts column ${x0} at ${f3(film)}`); break; }
      if (part(0, rgt) && rgt < 1) for (let y = Math.max(0, y0); y <= y1; y++) if (ink(x1, y)) { err(s.id, `camera ${fv(v)} cuts column ${x1} at ${f3(film)}`); break; }
    }
  }
  if (Math.abs(prev - cut.seconds) > 1e-9) err(name, `shots end at ${prev}, the cut is ${cut.seconds} s`);
  for (const [k, c] of Object.entries(cut.cues)) for (const t of [].concat(c)) {
    if (t > cut.seconds) err(name, `cue ${k} @ ${t} is past the end`);
  }
  for (const k of cut.cards) if (k.from >= k.to) err(name, `card "${k.head}" ends before it starts`);
  console.log(`${name} ${cut.id}: ${cut.shots.length} shots, ${Object.keys(cut.cues).length} cues, ${bad} problem(s)`);
  return bad;
}

function md(name) {
  const cut = D[name];
  console.log('| # | film s | frames | clip | t0 | rate | view → view2 (move) | what, **hits** |');
  console.log('|---|---|---|---|---|---|---|---|');
  for (const s of cut.shots) {
    const fr = `${Math.round(s.from * FPS)}–${Math.round(s.to * FPS)}`;
    const win = Array.isArray(s.win) ? ` in ${s.win[0]}x${s.win[1]}` : s.win ? ` (${s.win})` : '';
    const view = s.clip ? fv(s.view) + (s.view2 !== undefined ? ` → ${fv(s.view2)}${s.move ? ` (${s.move[0]}–${s.move[1]})` : ''}` : '') + win : '—';
    const hits = (s.hits ?? []).map((h) => `**${f3(h.at)}** ${h.cue}`).join(', ');
    const th = s.themes ? ' ' + s.themes.map(([t, n]) => `${f3(t)} ${n}`).join(', ') : '';
    console.log(`| ${s.id} | ${f3(s.from)}–${f3(s.to)} | ${fr} | ${s.clip ? '`' + s.clip + '`' : s.mg} | ${s.clip ? f3(s.t0) : '—'} | ${s.clip ? f3(s.rate ?? 1) : '—'} | ${view} | ${s.what.replaceAll('|', '\\|')}.${th}${hits ? ' ' + hits : ''} |`);
  }
  console.log('\n| film s | headline | subline / placement |\n|---|---|---|');
  for (const k of cut.cards) console.log(`| ${f3(k.from)}–${f3(k.to)} | ${k.head}${k.keep_head ? ' (stays)' : ''} | ${k.sub ?? ''}${k.where ? (k.sub ? '; ' : '') + k.where : ''} |`);
}

function cues(name) {
  const cut = D[name];
  console.log(`${name === 'A' ? 'CUES_GITHUB' : 'CUES_X'} = {  # ${cut.id}, ${cut.seconds}.0 s`);
  for (const [k, c] of Object.entries(cut.cues)) console.log(`    ${JSON.stringify(k)}: ${Array.isArray(c) ? '[' + c.join(', ') + ']' : c},`);
  console.log('}');
}

const [flag, which] = process.argv.slice(2);
if (flag === '--md') md(which);
else if (flag === '--cues') cues(which);
else process.exit(check('A') + check('B') ? 1 : 0);
