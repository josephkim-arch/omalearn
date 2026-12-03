// events.mjs CLIP 'regex' ['regex'...]: times (s) at which each pattern appears on screen (absent -> present), and disappears.
import fs from 'node:fs';
const [clip, ...pats] = process.argv.slice(2);
const d = JSON.parse(fs.readFileSync(`${process.env.OMALEARN_VIDEO_CACHE || process.env.HOME + '/.cache/omalearn-video'}/public/footage/${clip}.json`));
const rx = pats.map((p) => new RegExp(p));
const on = rx.map(() => false);
for (const f of d.frames) {
  const txt = f.rows.map((r) => r.map((x) => x[0].replaceAll('\u0000', '')).join('')).join('\n');
  rx.forEach((r, i) => {
    const now = r.test(txt);
    if (now !== on[i]) { console.log(`${f.t.toFixed(3).padStart(8)}  ${now ? '+' : '-'} ${pats[i]}`); on[i] = now; }
  });
}
