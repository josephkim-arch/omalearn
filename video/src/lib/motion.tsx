import React, { useContext, useEffect, useRef } from 'react';
import { AbsoluteFill, Easing, random, useCurrentFrame } from 'remotion';
import { Terminal, View } from '../components/Terminal';
import { Footage, useFootage } from './footage';
import { ALL_THEMES, asView, BEAT, CardData, clipT, cue, cueList, CUTS, Cut, F, FPS, Shot, shotBy, viewAt, winOf } from './cuts';

// Shared motion design of both cuts. Everything is a pure function of the
// frame: no Sequences, so film time = frame / 60 = cue time (PLAN §3).

export const INK = '#eef1fb';
export const DIM = 'rgba(233,237,248,0.64)';
export const SANS = 'Inter, sans-serif';
export const MONO = 'JBM, monospace';
// tokyo-night, the footage theme
export const C = {
  accent: '#7aa2f7', magenta: '#bb9af7', green: '#9ece6a', red: '#f7768e', yellow: '#e0af68',
  cyan: '#7dcfff', teal: '#73daca', orange: '#ff9e64', ice: '#cfdcff', white: '#ffffff',
};

export const clamp01 = (x: number) => Math.min(1, Math.max(0, x));
export const ease = Easing.bezier(0.22, 1, 0.36, 1); // fast out, long settle
export const inOut = Easing.bezier(0.65, 0, 0.35, 1);
export const ramp = (s: number, a: number, b: number, e: (x: number) => number = (x) => x) => e(clamp01((s - a) / (b - a)));
// decaying pulse after a hit (1 at the hit, ~0 after `len` s)
export const pulse = (s: number, at: number, len = 0.6) => (s < at - 1e-6 ? 0 : Math.exp(-((s - at) / len) * 4));

type RGB = [number, number, number];
export const rgb = (hex: string): RGB => { const n = parseInt(hex.slice(1), 16); return [(n >> 16) & 255, (n >> 8) & 255, n & 255]; };
export const mix = (a: RGB, b: RGB, p: number): RGB => [a[0] + (b[0] - a[0]) * p, a[1] + (b[1] - a[1]) * p, a[2] + (b[2] - a[2]) * p];
export const css = (c: RGB, a = 1) => `rgba(${Math.round(c[0])},${Math.round(c[1])},${Math.round(c[2])},${a.toFixed(3)})`;

export const useClock = () => { const f = useCurrentFrame(); return { f, s: f / FPS }; };

// ── cue-driven light: what a cue does to the window rim and the room ──

type Fx = { color: string; amt: number; len?: number; sweep?: boolean; slam?: boolean };
const FX: Record<string, Fx> = {
  keys: { color: C.accent, amt: 0.3, len: 0.14 },
  enter: { color: C.accent, amt: 0.8 },
  hook: { color: C.accent, amt: 0.7, len: 0.45 },
  logo_lock: { color: C.ice, amt: 1, len: 1.4, slam: true },
  meet_dhh: { color: C.magenta, amt: 0.7, len: 1 },
  track_ticks: { color: C.accent, amt: 0.35, len: 0.22 },
  drop: { color: C.accent, amt: 0.7 },
  tab: { color: C.cyan, amt: 0.55 },
  sparkles: { color: C.green, amt: 1, len: 1.1, sweep: true },
  diag: { color: C.cyan, amt: 0.65 },
  hint: { color: C.yellow, amt: 0.65 },
  why: { color: C.red, amt: 0.7 },
  rsearch: { color: C.accent, amt: 0.6 },
  type_warp: { color: C.accent, amt: 0.4 },
  lesson_complete: { color: C.green, amt: 1, len: 1.4 },
  fireworks: { color: C.yellow, amt: 0.7, len: 1 },
  near_miss: { color: C.cyan, amt: 0.65 },
  box_up: { color: C.green, amt: 0.95, sweep: true },
  search: { color: C.accent, amt: 0.55 },
  search_moves: { color: C.accent, amt: 0.3, len: 0.3 },
  play: { color: C.cyan, amt: 0.75 },
  game_switches: { color: C.cyan, amt: 0.75 },
  game_hits: { color: C.orange, amt: 0.7, len: 0.5 },
  sl: { color: C.orange, amt: 0.75 },
  matrix: { color: C.green, amt: 0.65 },
  egg_pops: { color: C.magenta, amt: 0.7, len: 0.5 },
  wall_hit: { color: C.white, amt: 0.6 },
  final_hit: { color: C.ice, amt: 1, len: 1.6, slam: true },
  cta: { color: C.accent, amt: 0.5 },
};

export type Mood = { a: string; b: string; k: number };
// the room's light per section: two drifting glows and their strength
export const MOODS: Record<'idle' | 'hook' | 'boot' | 'dhh' | 'learn' | 'win' | 'keep' | 'arcade' | 'eggs' | 'neutral' | 'finale', Mood> = {
  idle: { a: C.accent, b: C.magenta, k: 0.9 },
  hook: { a: C.accent, b: C.magenta, k: 1.5 },
  boot: { a: C.accent, b: C.magenta, k: 1 },
  dhh: { a: C.magenta, b: C.accent, k: 1.15 },
  learn: { a: C.accent, b: C.teal, k: 1 },
  win: { a: C.green, b: C.teal, k: 1.5 },
  keep: { a: C.teal, b: C.accent, k: 0.85 },
  arcade: { a: C.cyan, b: C.orange, k: 1.2 },
  eggs: { a: C.orange, b: C.magenta, k: 1.15 },
  neutral: { a: '#8a93b8', b: '#8a93b8', k: 0.2 }, // themes: nothing competes with their colours
  finale: { a: C.accent, b: C.magenta, k: 1.5 },
};
export const VERSION = 'v2.0.0';
type Take = { from: number; to: number; idx: number };
export type CutInfo = {
  cut: Cut;
  win: { w: number; h: number; y: number };
  cue: (name: string) => number;
  cues: (name: string) => number[];
  events: { at: number; fx: Fx }[];
  moods: { at: number; mood: Mood }[];
  groove: [number, number][]; // where the room breathes with the beat
  dim: (s: number) => number; // extra room-light factor (the prompt is darker)
  takes: Map<string, Take>;
  jumps: Set<string>;
};

const viewEq = (a: number[], b: number[]) => a.every((v, i) => Math.abs(v - b[i]) < 1e-6);
export const isPlain = (s: Shot) => !!s.clip && !s.mg;

export function makeCut(cut: Cut, opts: { moods: [string | number, Mood][]; groove: [string, string][]; dim?: (s: number) => number }): CutInfo {
  const [w, h, y] = CUTS.windows[cut.window];
  const events = Object.keys(cut.cues).filter((k) => FX[k]).flatMap((k) => cueList(cut, k).map((at) => ({ at: F(at) / FPS, fx: FX[k] })));
  // a take: shots that run on in one clip with one camera; the window's motion carries across them
  const takes = new Map<string, Take>(), jumps = new Set<string>();
  let prev: Shot | null = null, cur: Take | null = null, idx = 0;
  for (const s of cut.shots) {
    if (!isPlain(s)) { prev = null; cur = null; continue; }
    const on = prev && cur && prev.clip === s.clip && viewEq(viewAt(cut, prev, prev.to), viewAt(cut, s, s.from)) && viewEq(winOf(cut, prev), winOf(cut, s));
    if (on && cur && prev) {
      cur.to = s.to;
      if (Math.abs(clipT(prev, prev.to) - (s.t0 ?? 0)) > 0.02) jumps.add(s.id);
    } else cur = { from: s.from, to: s.to, idx: idx++ };
    takes.set(s.id, cur!);
    prev = s;
  }
  const at = (t: string | number) => (typeof t === 'number' ? t : cue(cut, t));
  return {
    cut, win: { w, h, y }, events, takes, jumps,
    cue: (n) => cue(cut, n), cues: (n) => cueList(cut, n),
    moods: opts.moods.map(([t, mood]) => ({ at: at(t), mood })),
    groove: opts.groove.map(([a, b]) => [at(a), at(b)]),
    dim: opts.dim ?? (() => 1),
  };
}

export const CutCtx = React.createContext<CutInfo | null>(null);
export const useCut = (): CutInfo => { const c = useContext(CutCtx); if (!c) throw new Error('no cut'); return c; };

// the strongest light a cue is throwing right now
const hitAt = (info: CutInfo, s: number) => {
  let amt = 0, color = rgb(C.accent);
  for (const e of info.events) {
    if (e.at > s + 1e-6 || s - e.at > 3) continue;
    const v = e.fx.amt * pulse(s, e.at, e.fx.len ?? 0.7);
    if (v > amt) { amt = v; color = rgb(e.fx.color); }
  }
  return { amt, color };
};
const lastFx = (info: CutInfo, s: number, pick: (fx: Fx) => boolean | undefined): number | null => {
  let t: number | null = null;
  for (const e of info.events) if (pick(e.fx) && e.at <= s + 1e-6 && (t === null || e.at > t)) t = e.at;
  return t;
};
// 1 = lights on; 0 = true black (the silence before the finale, and after the end fade)
const lumAt = (info: CutInfo, f: number) => {
  const s = f / FPS, c = info.cut.cues;
  if (c.silence !== undefined && f >= F(info.cue('silence')) && f < F(info.cue('final_hit'))) return 0;
  if (f >= F(info.cue('end'))) return 0;
  let v = info.dim(s);
  if (c.collapse !== undefined && s >= info.cue('collapse') && s < info.cue('final_hit')) v *= 1 - ramp(s, info.cue('collapse'), info.cue('silence'));
  if (s >= info.cue('fade')) v *= 1 - ramp(s, info.cue('fade'), info.cue('end'));
  return v;
};

// ── world: a dark room whose light follows the section and the hits ──

export const World: React.FC<{ children?: React.ReactNode }> = ({ children }) => {
  const { f, s } = useClock();
  const info = useCut();
  const lum = lumAt(info, f);
  if (lum <= 0) return <AbsoluteFill style={{ background: '#000' }} />;
  let i = 0;
  while (i + 1 < info.moods.length && s >= info.moods[i + 1].at) i++;
  const m1 = info.moods[i].mood, m0 = i > 0 ? info.moods[i - 1].mood : m1;
  const p = ramp(s, info.moods[i].at, info.moods[i].at + 0.45, ease);
  const a = mix(rgb(m0.a), rgb(m1.a), p), b = mix(rgb(m0.b), rgb(m1.b), p);
  const beat = info.groove.some(([g0, g1]) => s >= g0 && s < g1) ? Math.exp(-((s % BEAT) / BEAT) * 5) : 0;
  const k = (m0.k + (m1.k - m0.k) * p) * lum * (1 + 0.14 * beat);
  const hit = hitAt(info, s);
  const gx = 50 + Math.sin(s * 0.21) * 18, gy = 40 + Math.cos(s * 0.17) * 12;
  const cy = ((540 + info.win.y) / 1080) * 100;
  return (
    <AbsoluteFill style={{ background: css(mix([0, 0, 0], [4, 5, 11], lum)) }}>
      <AbsoluteFill
        style={{
          background: `radial-gradient(58% 54% at ${gx}% ${gy}%, ${css(a, 0.2 * k)}, transparent 70%),
                       radial-gradient(46% 42% at ${100 - gx}% ${100 - gy}%, ${css(b, 0.15 * k)}, transparent 70%),
                       radial-gradient(62% 58% at 50% ${cy}%, ${css(hit.color, 0.2 * hit.amt * lum)}, transparent 72%)`,
        }}
      />
      <AbsoluteFill style={{ background: 'radial-gradient(120% 95% at 50% 50%, transparent 55%, rgba(0,0,0,0.7) 100%)', opacity: lum }} />
      <Grain opacity={0.022 * lum} />
      {children}
    </AbsoluteFill>
  );
};

// Film grain on the room only (never over terminal text): fresh noise every
// frame, added to the picture (screen), so it also dithers the dark gradients
// (a few 8-bit levels of noise: no banding).
const Grain: React.FC<{ opacity: number }> = ({ opacity }) => {
  const frame = useCurrentFrame();
  const ref = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    const c = ref.current;
    if (!c) return;
    const ctx = c.getContext('2d')!;
    const img = ctx.createImageData(c.width, c.height);
    let seed = (frame * 2654435761) >>> 0;
    const d = img.data;
    for (let i = 0; i < d.length; i += 4) {
      seed = (seed * 1664525 + 1013904223) >>> 0;
      const v = seed >>> 24;
      d[i] = d[i + 1] = d[i + 2] = v;
      d[i + 3] = 255;
    }
    ctx.putImageData(img, 0, 0);
  }, [frame]);
  return <canvas ref={ref} width={960} height={540} style={{ position: 'absolute', inset: 0, width: '100%', height: '100%', opacity, mixBlendMode: 'screen', pointerEvents: 'none' }} />;
};

// white flash on the slams only (logo lock and final hit: PLAN's flash budget)
export const Flashes: React.FC = () => {
  const { s } = useClock();
  const info = useCut();
  const o = Math.max(0, ...info.events.filter((e) => e.fx.slam).map((e) => pulse(s, e.at, 0.4))) * 0.62;
  return o > 0.004 ? <AbsoluteFill style={{ background: '#fff', opacity: o, mixBlendMode: 'screen', pointerEvents: 'none' }} /> : null;
};

// ── type ──

const gradText = (from = C.accent, to = C.magenta): React.CSSProperties => ({
  backgroundImage: `linear-gradient(90deg, ${from}, ${to})`, WebkitBackgroundClip: 'text', backgroundClip: 'text', color: 'transparent',
});

// A line of kinetic type: words rise out of a blur, staggered; fades at `out`.
export const Words: React.FC<{
  text: string; at: number; out?: number; size?: number; weight?: number; color?: string; grad?: boolean;
  stagger?: number; rise?: number; fade?: number; font?: string; style?: React.CSSProperties;
}> = ({ text, at, out = 1e9, size = 78, weight = 640, color = INK, grad, stagger = 0.055, rise = 0.42, fade = 0.26, font = SANS, style }) => {
  const { s } = useClock();
  if (s < at - 1e-6 || s > out + fade) return null;
  const o = 1 - ramp(s, out, out + fade);
  const words = text.split(' ');
  return (
    <div style={{ fontFamily: font, fontSize: size, fontWeight: weight, letterSpacing: font === SANS ? '-0.025em' : '0', lineHeight: 1.08, color, whiteSpace: 'pre', opacity: o, ...style }}>
      {words.map((w, i) => {
        const p = ramp(s, at + i * stagger, at + i * stagger + rise, ease);
        return (
          <span key={i} style={{ display: 'inline-block', marginRight: i < words.length - 1 ? (font === SANS ? '0.26em' : '0.6em') : 0, opacity: p, transform: `translateY(${(1 - p) * 0.4}em)`, filter: p < 0.999 ? `blur(${(1 - p) * 9}px)` : undefined, ...(grad ? gradText() : {}) }}>
            {w === '' ? ' ' : w}
          </span>
        );
      })}
    </div>
  );
};

// The headline cards of cuts.json in the band above the window. Cards with
// `where` are placed by their own scene; `keep_head` keeps the headline up
// while the subline changes.
export const Cards: React.FC<{ top: number; size: number; subSize?: number; weight?: number; quick?: boolean; grad?: (c: CardData) => boolean }> = ({ top, size, subSize, weight = 650, quick, grad }) => {
  const info = useCut();
  type G = { head: string; from: number; to: number; grad: boolean; subs: { text: string; from: number; to: number }[] };
  const groups: G[] = [];
  for (const c of info.cut.cards) {
    if (c.where) continue;
    const g = c.keep_head ? groups[groups.length - 1] : undefined;
    if (g) g.to = c.to;
    else groups.push({ head: c.head, from: c.from, to: c.to, grad: grad?.(c) ?? false, subs: [] });
    if (c.sub) groups[groups.length - 1].subs.push({ text: c.sub, from: c.from, to: c.to });
  }
  const t = quick ? { stagger: 0.028, rise: 0.24, fade: 0.1 } : { stagger: 0.055, rise: 0.42, fade: 0.24 };
  return (
    <>
      {groups.map((g) => (
        <div key={g.from} style={{ position: 'absolute', left: 0, right: 0, top, display: 'flex', flexDirection: 'column', alignItems: 'center' }}>
          <Words text={g.head} at={g.from} out={g.to} size={size} weight={weight} grad={g.grad} {...t} />
          {subSize ? g.subs.map((b) => (
            <Words key={b.from} text={b.text} at={b.from + (b.from === g.from ? 0.16 : 0)} out={b.to} size={subSize} weight={450} color={DIM} stagger={0.028} rise={0.34} fade={0.2}
              style={{ position: 'absolute', top: size * 1.08 + 12 }} />
          )) : null}
        </div>
      ))}
    </>
  );
};

// Type that is fully there on its frame (no fade): it lands a little large and
// settles. `ghost` is its opacity before the hit.
export const Punch: React.FC<{ at: number; ghost?: number; origin?: string; style?: React.CSSProperties; children: React.ReactNode }> = ({ at, ghost = 0, origin = 'center', style, children }) => {
  const { f, s } = useClock();
  const on = f >= F(at);
  if (!on && ghost <= 0) return null;
  const p = on ? ramp(s, F(at) / FPS, F(at) / FPS + 0.26, ease) : 1;
  return <div style={{ opacity: on ? 1 : ghost, transform: `scale(${1.07 - 0.07 * p})`, transformOrigin: origin, whiteSpace: 'pre', ...style }}>{children}</div>;
};
export const gradInk = (from = C.accent, to = C.magenta): React.CSSProperties => gradText(from, to);

// a label on a dim plate (mono), for corners of the window
export const Chip: React.FC<{ text: string; size?: number; color?: string; style?: React.CSSProperties }> = ({ text, size = 30, color = C.accent, style }) => (
  <div style={{
    fontFamily: MONO, fontSize: size, fontWeight: 700, color, lineHeight: 1, whiteSpace: 'pre', padding: `${size * 0.42}px ${size * 0.62}px`, borderRadius: size * 0.36,
    background: 'rgba(9,11,22,0.9)', boxShadow: `0 0 0 1.5px ${css(rgb(color), 0.6)}, 0 10px 30px rgba(0,0,0,0.5)`, ...style,
  }}>{text}</div>
);

// ── the floating terminal window ──

// a theme's accent: the commonest coloured ink of the clip's first frame
const accents = new WeakMap<Footage, string>();
export const accentOf = (f: Footage): string => {
  let a = accents.get(f);
  if (!a) {
    const n: Record<string, number> = {};
    for (const row of f.frames[0].rows) for (const [text, fg] of row) if (fg && fg !== f.fg) n[fg] = (n[fg] ?? 0) + text.replace(/[ \u0000]/g, '').length;
    a = Object.entries(n).sort((x, y) => y[1] - x[1])[0]?.[0] ?? f.fg;
    accents.set(f, a);
  }
  return a;
};

export type WinProps = {
  clip: string; t: number; view?: View; w: number; h: number;
  x?: number; y?: number; rx?: number; ry?: number; rz?: number; scale?: number; radius?: number;
  opacity?: number; blur?: number; bloom?: number; bg?: string | null; chrome?: boolean;
  rim?: string | 'theme'; glow?: string; // css colours; 'theme' = the clip's own accent
  sweep?: { p: number; color: string } | null; // a light running along the bottom edge
  clip2?: string; // css clip-path on the window
  children?: React.ReactNode; // overlays that ride on the window
};

export const Win: React.FC<WinProps> = ({ clip, t, view, w, h, x = 0, y = 0, rx = 0, ry = 0, rz = 0, scale = 1, radius = 18, opacity = 1, blur = 0, bloom = 0, bg, chrome = true, rim, glow, sweep, clip2, children }) => {
  const f = useFootage(clip);
  if (!f) return null;
  const W = Math.round(w / 2) * 2, H = Math.round(h / 2) * 2;
  const acc = rgb(accentOf(f));
  const edge = rim === 'theme' ? css(acc, 0.7) : rim ?? css(rgb(C.accent), 0.55);
  const halo = glow === undefined && rim === 'theme' ? css(acc, 0.2) : glow ?? css(rgb(C.accent), 0.1);
  return (
    <AbsoluteFill style={{ perspective: 2200, perspectiveOrigin: '50% 45%' }}>
      <div style={{
        position: 'absolute', left: 960 - W / 2, top: 540 - H / 2, width: W, height: H, opacity, clipPath: clip2,
        transform: `translate3d(${x}px, ${y}px, 0) rotateX(${rx}deg) rotateY(${ry}deg) rotateZ(${rz}deg) scale(${scale})`,
        filter: blur > 0.05 ? `blur(${blur}px)` : undefined,
      }}>
        <div style={{
          position: 'absolute', inset: 0, borderRadius: radius, overflow: 'hidden', background: bg === null ? 'transparent' : bg ?? f.bg,
          boxShadow: chrome ? `0 0 0 1.5px ${edge}, 0 50px 140px rgba(0,0,0,0.65), 0 0 90px ${halo}` : 'none',
        }}>
          <Terminal footage={f} t={Math.max(0, t)} width={W} height={H} view={view} glow={bloom} bg={bg} ss={2} />
          {sweep && sweep.p > 0 && sweep.p < 1 ? (
            <div style={{
              position: 'absolute', bottom: 0, height: 4, width: '36%', left: `${-36 + 136 * sweep.p}%`, opacity: Math.sin(Math.PI * sweep.p),
              background: `linear-gradient(90deg, transparent, ${sweep.color}, transparent)`, boxShadow: `0 0 18px ${sweep.color}`,
            }} />
          ) : null}
        </div>
        {children}
      </div>
    </AbsoluteFill>
  );
};

// the window's drift within a take: lands tilted, settles almost flat, pushes in slowly
export const takeMotion = (take: Take, s: number) => {
  const l = s - take.from, dir = take.idx % 2 ? 1 : -1;
  const set = ramp(l, 0, 1.3, ease);
  return { rx: 1.7 - 1.2 * set, ry: dir * (2.4 - 1.9 * set), push: 0.014 * clamp01(l / (take.to - take.from)) };
};
// rim and halo from the cue light
export const cueLight = (info: CutInfo, s: number) => {
  const hit = hitAt(info, s);
  const sw = lastFx(info, s, (fx) => fx.sweep);
  const slamT = lastFx(info, s, (fx) => fx.slam);
  const shake = slamT === null ? 0 : pulse(s, slamT, 0.35) * 7;
  return {
    hit,
    rim: css(mix(rgb(C.accent), hit.color, clamp01(hit.amt * 1.2)), 0.5 + 0.45 * hit.amt),
    glow: css(mix(rgb(C.accent), hit.color, clamp01(hit.amt * 1.4)), 0.1 + 0.34 * hit.amt),
    sweep: sw !== null && s - sw < 0.5 ? { p: (s - sw) / 0.5, color: C.green } : null,
    slam: slamT === null ? 0 : pulse(s, slamT, 0.22),
    dx: Math.round(Math.cos(s * 77) * shake), dy: Math.round(Math.sin(s * 91) * shake),
  };
};

// Every plain clip shot of the cut, straight from cuts.json: clip time, camera
// and window come from the shot; the cue sheet lights it.
export const Shots: React.FC<{ skip?: (s: Shot) => boolean; overlay?: (s: Shot, local: number) => React.ReactNode }> = ({ skip, overlay }) => {
  const { f, s } = useClock();
  const info = useCut();
  const shot = info.cut.shots.find((sh) => f >= F(sh.from) && f < F(sh.to));
  if (!shot || !isPlain(shot) || skip?.(shot)) return null;
  const take = info.takes.get(shot.id)!;
  const m = takeMotion(take, s), L = cueLight(info, s);
  const inP = ramp(s - take.from, 0, 0.12, ease);
  const kick = info.jumps.has(shot.id) ? pulse(s, shot.from, 0.12) * 0.01 : 0;
  return (
    <Win
      key={shot.clip} clip={shot.clip!} t={clipT(shot, s)} view={asView(viewAt(info.cut, shot, s))} w={info.win.w} h={info.win.h}
      x={L.dx} y={info.win.y + L.dy} rx={m.rx} ry={m.ry} scale={1 + 0.022 * (1 - inP) + m.push + kick + 0.08 * L.slam}
      blur={(1 - inP) * 2.2} bloom={L.slam * 0.55} rim={L.rim} glow={L.glow} sweep={L.sweep}
    >
      {overlay?.(shot, s - shot.from)}
    </Win>
  );
};

// ── themes: the cascade and the wall ──

// the same Home in one theme after another, hard cuts on the listed times
export const Cascade: React.FC = () => {
  const { f, s } = useClock();
  const info = useCut();
  const shot = shotBy(info.cut, (x) => x.mg === 'cascade');
  const tail = 0.2; // the last window leaves while the wall's first tiles land
  if (f < F(shot.from) || s >= shot.to + tail || !shot.themes) return null;
  let i = 0;
  while (i + 1 < shot.themes.length && f >= F(shot.themes[i + 1][0])) i++;
  const name = shot.themes[i][1];
  const k = 1 - clamp01((s - F(shot.themes[i][0]) / FPS) / 0.1); // a kick on every cut
  const p = clamp01((s - shot.from) / (shot.to - shot.from));
  const out = ramp(s, shot.to, shot.to + tail, Easing.in(Easing.cubic));
  return (
    <Win key={name} clip={`themes/${name}`} t={0} w={info.win.w} h={info.win.h} y={info.win.y} rim="theme"
      rx={2.2 - p} ry={-3 + 5 * p} scale={(1 + 0.014 * k + 0.012 * p) * (1 - 0.5 * out)} opacity={1 - out} />
  );
};

const ThemeTile: React.FC<{ name: string; w: number; h: number }> = ({ name, w, h }) => {
  const f = useFootage(`themes/${name}`);
  if (!f) return null;
  return (
    <div style={{ width: w, height: h, borderRadius: 8, overflow: 'hidden', background: f.bg, boxShadow: `0 0 0 1px ${css(rgb(accentOf(f)), 0.45)}, 0 18px 40px rgba(0,0,0,0.5)` }}>
      <Terminal footage={f} t={0} width={w} height={h} ss={2} />
    </div>
  );
};

// every stock theme at once (dark to light, row by row), then the fall to black
export const Wall: React.FC<{ size: number; preAt?: number }> = ({ size, preAt }) => {
  const { f, s } = useClock();
  const info = useCut();
  const t0 = info.cue('wall'), hitT = info.cue('wall_hit'), col0 = info.cue('collapse'), sil = info.cue('silence');
  if (f < F(t0) || f >= F(sil)) return null;
  const card = info.cut.cards.find((c) => c.where && Math.abs(c.from - hitT) < 1e-6);
  const cols = 6, rows = Math.ceil(ALL_THEMES.length / cols), tw = 292, th = 163, gap = 14;
  const gw = cols * tw + (cols - 1) * gap, gh = rows * th + (rows - 1) * gap;
  const pop = 0.18, step = (hitT - 2 / FPS - pop - t0) / (ALL_THEMES.length - 1); // the last tile lands just before the hit
  const col = ramp(s, col0, sil, Easing.in(Easing.cubic));
  const build = ramp(s, t0, hitT, ease);
  const hit = pulse(s, hitT, 0.3);
  const on = s >= hitT - 1e-6;
  const pre = preAt === undefined ? 0 : ramp(s, preAt, preAt + 0.25) * 0.35;
  const head = on ? 1 - ramp(s, col0, col0 + 0.14) : pre;
  return (
    <AbsoluteFill style={{ perspective: 2400 }}>
      <div style={{
        position: 'absolute', left: 960 - gw / 2, top: 548 - gh / 2, width: gw, height: gh, transformStyle: 'preserve-3d',
        transform: `scale(${(1.1 - 0.1 * build + 0.025 * hit) * (1 - 0.3 * col)}) rotateX(${9 - 3 * build + 34 * col}deg) rotateY(${-5 + 5 * build}deg) rotateZ(${-10 * col}deg)`,
      }}>
        {ALL_THEMES.map((name, k) => {
          const p = ramp(s, t0 + k * step, t0 + k * step + pop, ease);
          if (p <= 0) return null;
          const cx = (k % cols) * (tw + gap), cy = Math.floor(k / cols) * (th + gap);
          const dx = (gw - tw) / 2 - cx, dy = (gh - th) / 2 - cy; // to the centre
          const spin = (random(`w${k}`) - 0.5) * 70;
          return (
            <div key={name} style={{
              position: 'absolute', left: cx, top: cy, width: tw, height: th, opacity: p * (1 - ramp(s, col0 + 0.45 * (sil - col0), sil)),
              transform: `translate3d(${dx * col}px, ${dy * col}px, ${(1 - p) * -260}px) scale(${(0.8 + 0.2 * p) * (1 - 0.7 * col)}) rotateZ(${spin * col}deg)`,
            }}>
              <ThemeTile name={name} w={tw} h={th} />
            </div>
          );
        })}
      </div>
      {card && head > 0 ? (
        <>
          <AbsoluteFill style={{ background: 'radial-gradient(60% 46% at 50% 50%, rgba(2,3,8,0.9), rgba(2,3,8,0.5) 62%, transparent 100%)', opacity: on ? head : head * 1.6 }} />
          <AbsoluteFill style={{ alignItems: 'center', justifyContent: 'center' }}>
            <div style={{
              fontFamily: SANS, fontSize: size, fontWeight: 760, letterSpacing: '-0.03em', whiteSpace: 'pre', opacity: head,
              transform: `scale(${1 + 0.07 * hit - 0.1 * (on ? ramp(s, col0, col0 + 0.14) : 0)})`, filter: `drop-shadow(0 6px 30px rgba(0,0,0,0.8))`, ...gradText('#9dbcff', '#d3b8ff'),
            }}>{card.head}</div>
          </AbsoluteFill>
        </>
      ) : null}
    </AbsoluteFill>
  );
};

// ── finale: the real logo slams in, then the end card ──

export type EndLine = { at: number; y: number; text: string; size: number; font?: string; color?: string; weight?: number; pill?: boolean; snap?: boolean };

export const Finale: React.FC<{ cy: number; lines: EndLine[] }> = ({ cy, lines }) => {
  const { f, s } = useClock();
  const info = useCut();
  const shot = shotBy(info.cut, (x) => x.mg === 'finale');
  if (f < F(shot.from) || f >= F(info.cue('end'))) return null;
  const [w, h] = winOf(info.cut, shot);
  const L = cueLight(info, s);
  const slam = ramp(s, shot.from, shot.from + 0.28, Easing.out(Easing.cubic));
  const all = 1 - ramp(s, info.cue('fade'), info.cue('end'));
  // the clip is held at 5.0 s: logo, tagline typed, before `press any key`
  const t = Math.min(clipT(shot, s), 5.0);
  return (
    <AbsoluteFill style={{ opacity: all }}>
      <Win clip={shot.clip!} t={t} view={asView(viewAt(info.cut, shot, s))} w={w} h={h} x={L.dx} y={cy - 540 + L.dy} radius={0} chrome={false} bg={null}
        scale={(1.9 - 0.9 * slam) * (1 - 0.02 * ramp(s, shot.from + 0.28, shot.to))} bloom={0.16 + pulse(s, shot.from, 1.6) * 0.6} />
      {lines.map((l) => (
        <div key={l.text} style={{ position: 'absolute', left: 0, right: 0, top: l.y, display: 'flex', justifyContent: 'center' }}>
          {l.pill
            ? s >= l.at ? <Chip text={l.text} size={l.size} style={{ opacity: ramp(s, l.at, l.at + 0.2), transform: `scale(${1.25 - 0.25 * ramp(s, l.at, l.at + 0.26, ease)})` }} /> : null
            : l.snap
              ? <Punch at={l.at} style={{ fontFamily: l.font ?? SANS, fontSize: l.size, fontWeight: l.weight ?? 500, color: l.color ?? INK, lineHeight: 1.08, letterSpacing: l.font ? '0' : '-0.02em' }}>{l.text}</Punch>
              : <Words text={l.text} at={l.at} size={l.size} weight={l.weight ?? 500} font={l.font ?? SANS} color={l.color ?? INK} stagger={0.03} rise={0.3} />}
        </div>
      ))}
    </AbsoluteFill>
  );
};
