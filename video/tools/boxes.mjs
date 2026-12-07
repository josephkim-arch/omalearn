// boxes.mjs CLIP T ['regex'...]: cell rectangles on screen at T seconds, for camera crops.
// Prints the ink bounds (all non-blank cells), every drawn box (heavy ┏┓ and light ╭╮,
// with the text on its top border) and where each regex matches, as "x y w h" in cells
// (x = left column, y = top row, both from 0). A View {x, y, w} for the Terminal is
// these numbers plus whatever margin the shot wants.
import fs from 'node:fs';
const [clip, tArg, ...pats] = process.argv.slice(2);
const C = process.env.OMALEARN_VIDEO_CACHE || process.env.HOME + '/.cache/omalearn-video';
const d = JSON.parse(fs.readFileSync(`${C}/public/footage/${clip}.json`));
const t = Number(tArg);
let f = d.frames[0]; for (const x of d.frames) { if (x.t <= t) f = x; else break; }
// one array entry per column: a wide character is followed by its \0 marker
const rows = f.rows.map((r) => [...r.map((x) => x[0]).join('')].map((c) => (c === '\u0000' ? ' ' : c)));
console.log(`${clip} @ ${f.t.toFixed(3)} (asked ${t})`);
let x0 = 1e9, x1 = -1, y0 = 1e9, y1 = -1;
rows.forEach((r, y) => r.forEach((c, x) => { if (c !== ' ') { x0 = Math.min(x0, x); x1 = Math.max(x1, x); y0 = Math.min(y0, y); y1 = Math.max(y1, y); } }));
if (x1 >= 0) console.log(`ink   ${x0} ${y0} ${x1 - x0 + 1} ${y1 - y0 + 1}`);
const TL = '┏╭', TR = '┓╮', BL = '┗╰';
rows.forEach((r, y) => r.forEach((c, x) => {
  const k = TL.indexOf(c);
  if (k < 0) return;
  let xe = -1;
  for (let i = x + 1; i < r.length; i++) { if (r[i] === TR[k]) { xe = i; break; } if (TL.includes(r[i]) || r[i] === '│' || r[i] === '┃') break; }
  if (xe < 0) return;
  let ye = -1;
  for (let j = y + 1; j < rows.length; j++) { if (rows[j][x] === BL[k]) { ye = j; break; } if (!'│┃├┣'.includes(rows[j][x])) break; }
  if (ye < 0) return;
  const title = r.slice(x + 1, xe).join('').replace(/[━─]+/g, ' ').trim().replace(/\s+/g, ' ');
  console.log(`${k ? 'light' : 'heavy'} ${x} ${y} ${xe - x + 1} ${ye - y + 1}  ${title}`);
}));
for (const p of pats) {
  const rx = new RegExp(p, 'u');
  let n = 0;
  rows.forEach((r, y) => {
    const s = r.join('');
    const m = rx.exec(s);
    if (m && n++ < 12) console.log(`match ${[...s.slice(0, m.index)].length} ${y} ${[...m[0]].length} 1  /${p}/ ${m[0].trim().slice(0, 50)}`);
  });
  if (!n) console.log(`match -  /${p}/ not on screen`);
}
