// frametext.mjs CLIP T: print the screen text of CLIP at T seconds (for picking crops)
import fs from 'node:fs';
const [clip, t] = [process.argv[2], Number(process.argv[3])];
const C = process.env.OMALEARN_VIDEO_CACHE || process.env.HOME + '/.cache/omalearn-video';
const d = JSON.parse(fs.readFileSync(`${C}/public/footage/${clip}.json`));
let f = d.frames[0]; for (const x of d.frames) { if (x.t <= t) f = x; else break; }
f.rows.forEach((r, i) => console.log(String(i).padStart(2), r.map(x => x[0].replaceAll('\u0000', ' ')).join('')));
