import React, { useContext, useEffect, useRef } from 'react';
import { AbsoluteFill, Easing, interpolate, random, Sequence, useCurrentFrame } from 'remotion';
import { Terminal, View } from './components/Terminal';
import { useFootage } from './lib/footage';

// omalearn 0.2.0 — product intro, 1920x1080 @ 60 fps, cut to the score's
// cue sheet (notes/PLAN.md): 120 BPM, bar n starts at (n-1)*2 s. Times below
// are cue-sheet seconds; the film opens at HEAD (the blinking cursor).

export const FPS = 60;
export const HEAD = 6; // matches HEAD in audio/render_score.py
export const DURATION = 72 - HEAD; // seconds of film

const INK = '#e9edf8';
const DIM = 'rgba(233,237,248,0.58)';
const ACCENT = '#7aa2f7'; // tokyo-night blue (the footage theme)
const MAGENTA = '#bb9af7';
const SANS = 'Inter, sans-serif';
const MONO = 'JBM, monospace';

const clamp = { extrapolateLeft: 'clamp', extrapolateRight: 'clamp' } as const;
const ease = Easing.bezier(0.22, 1, 0.36, 1); // fast out, long settle
const inOut = Easing.bezier(0.65, 0, 0.35, 1);

// Sequences restart the frame count; At puts the absolute clock back, so
// every component below works in composition seconds.
const OffsetCtx = React.createContext(0);
const useSec = () => useCurrentFrame() / FPS + useContext(OffsetCtx);
const At: React.FC<{ from: number; to: number; children: React.ReactNode }> = ({ from, to, children }) => (
  <Sequence from={Math.round(from * FPS)} durationInFrames={Math.round((to - from) * FPS)}>
    <OffsetCtx.Provider value={from}>{children}</OffsetCtx.Provider>
  </Sequence>
);
// decaying pulse after a hit (1 at the hit, ~0 after `len` s)
const pulse = (s: number, at: number, len = 0.6) => (s < at ? 0 : Math.exp(-((s - at) / len) * 4));
const lerpView = (a: View, b: View, p: number): View => ({ x: a.x + (b.x - a.x) * p, y: a.y + (b.y - a.y) * p, w: a.w + (b.w - a.w) * p });

// ── world: background light, grain, vignette ───────────────────────

const World: React.FC<{ children?: React.ReactNode }> = ({ children }) => {
  const s = useSec();
  const gx = 50 + Math.sin(s * 0.21) * 18;
  const gy = 42 + Math.cos(s * 0.17) * 12;
  return (
    <AbsoluteFill style={{ background: '#030409' }}>
      <AbsoluteFill
        style={{
          background: `radial-gradient(60% 55% at ${gx}% ${gy}%, rgba(122,162,247,0.10), transparent 70%),
                       radial-gradient(45% 40% at ${100 - gx}% ${100 - gy}%, rgba(187,154,247,0.07), transparent 70%)`,
        }}
      />
      {children}
      <AbsoluteFill style={{ background: 'radial-gradient(120% 95% at 50% 50%, transparent 55%, rgba(0,0,0,0.72) 100%)', pointerEvents: 'none' }} />
      <Grain />
    </AbsoluteFill>
  );
};

// film grain: fresh noise every frame at half resolution, soft-light blended
const Grain: React.FC = () => {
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
  return <canvas ref={ref} width={960} height={540} style={{ position: 'absolute', inset: 0, width: '100%', height: '100%', opacity: 0.07, mixBlendMode: 'overlay', pointerEvents: 'none' }} />;
};

const Flash: React.FC<{ at: number[]; len?: number; max?: number }> = ({ at, len = 0.35, max = 0.85 }) => {
  const s = useSec();
  const o = Math.max(...at.map((a) => pulse(s, a, len))) * max;
  return o > 0.002 ? <AbsoluteFill style={{ background: '#fff', opacity: o, mixBlendMode: 'screen' }} /> : null;
};

// ── text ────────────────────────────────────────────────────────────

// A line of kinetic type: words rise out of a blur, staggered; fades at `out`.
const Words: React.FC<{
  text: string; at: number; out?: number; size?: number; weight?: number; color?: string;
  grad?: boolean; stagger?: number; style?: React.CSSProperties; font?: string;
}> = ({ text, at, out = 1e9, size = 78, weight = 640, color = INK, grad, stagger = 0.055, style, font = SANS }) => {
  const s = useSec();
  if (s < at - 0.01 || s > out + 0.4) return null;
  const fade = interpolate(s, [out, out + 0.28], [1, 0], clamp);
  const words = text.split(' ');
  return (
    <div style={{ fontFamily: font, fontSize: size, fontWeight: weight, letterSpacing: font === SANS ? '-0.025em' : '0', lineHeight: 1.08, color, whiteSpace: 'nowrap', opacity: fade, ...style }}>
      {words.map((w, i) => {
        const p = interpolate(s, [at + i * stagger, at + i * stagger + 0.42], [0, 1], { ...clamp, easing: ease });
        const g = grad ? { backgroundImage: `linear-gradient(90deg, ${ACCENT}, ${MAGENTA})`, WebkitBackgroundClip: 'text', backgroundClip: 'text', color: 'transparent' } : {};
        return (
          <span key={i} style={{ display: 'inline-block', marginRight: '0.26em', opacity: p, transform: `translateY(${(1 - p) * 0.42}em)`, filter: `blur(${(1 - p) * 10}px)`, ...g }}>
            {w}
          </span>
        );
      })}
    </div>
  );
};

// A headline card in the top band (above the floating window).
const Card: React.FC<{ text: string; sub?: string; at: number; out: number; grad?: boolean }> = ({ text, sub, at, out, grad }) => (
  <div style={{ position: 'absolute', left: 0, right: 0, top: 56, display: 'flex', flexDirection: 'column', alignItems: 'center', gap: 14 }}>
    <Words text={text} at={at} out={out} size={70} grad={grad} />
    {sub ? <Words text={sub} at={at + 0.18} out={out} size={30} weight={450} color={DIM} stagger={0.03} /> : null}
  </div>
);

// ── the floating terminal window ────────────────────────────────────

type WinProps = {
  clip: string; t: number; view?: View; w: number; h: number; glow?: number;
  x?: number; y?: number; rx?: number; ry?: number; rz?: number; scale?: number; radius?: number;
  opacity?: number; blur?: number; border?: string; shadow?: boolean; bg?: string | null;
};

const Win: React.FC<WinProps> = ({ clip, t, view, w, h, glow = 0, x = 0, y = 0, rx = 0, ry = 0, rz = 0, scale = 1, radius = 18, opacity = 1, blur = 0, border = 'rgba(122,162,247,0.55)', shadow = true, bg }) => {
  const f = useFootage(clip);
  if (!f) return null;
  return (
    <AbsoluteFill style={{ perspective: 2200, perspectiveOrigin: '50% 45%' }}>
      <div
        style={{
          position: 'absolute', left: 960 - w / 2, top: 540 - h / 2, width: w, height: h,
          transform: `translate3d(${x}px, ${y}px, 0) rotateX(${rx}deg) rotateY(${ry}deg) rotateZ(${rz}deg) scale(${scale})`,
          borderRadius: radius, overflow: 'hidden', background: bg === null ? 'transparent' : bg ?? f.bg, opacity,
          boxShadow: shadow ? `0 0 0 1.5px ${border}, 0 50px 140px rgba(0,0,0,0.65), 0 0 90px rgba(122,162,247,${0.10 + glow * 0.25})` : 'none',
          filter: blur > 0.05 ? `blur(${blur}px)` : undefined,
        }}
      >
        <Terminal footage={f} t={Math.max(0, t)} width={w} height={h} view={view} glow={glow} bg={bg} />
      </div>
    </AbsoluteFill>
  );
};

// A 2 s shot inside a Sequence: the window punches in (slight overscale and
// blur), then drifts. `local` is seconds since the shot started.
const Shot: React.FC<{ len: number; render: (local: number, p: number) => React.ReactNode }> = ({ len, render }) => {
  const local = useCurrentFrame() / FPS;
  return <>{render(local, local / len)}</>;
};

const W_W = 1560, W_H = 820, W_Y = 70; // standard window: below the card band

// a standard shot: window with a slow push and a little parallax tilt
const Std: React.FC<{ clip: string; t0: number; rate?: number; view?: View; view2?: View; len?: number; tilt?: number; glowAt?: number }> = ({ clip, t0, rate = 1, view, view2, len = 2, tilt = 1, glowAt }) => (
  <Shot
    len={len}
    render={(l, p) => {
      const inP = interpolate(l, [0, 0.22], [0, 1], { ...clamp, easing: ease });
      const v = view && view2 ? lerpView(view, view2, inOut(Math.min(1, p))) : view;
      const g = glowAt !== undefined ? pulse(l, glowAt, 0.9) * 0.9 : 0;
      return (
        <Win
          clip={clip} t={t0 + l * rate} view={v} w={W_W} h={W_H} y={W_Y} glow={g}
          scale={1.035 - 0.035 * inP + 0.025 * p} blur={(1 - inP) * 5}
          ry={tilt * (-4 + 3 * p)} rx={tilt * (3 - 1.5 * p)}
        />
      );
    }}
  />
);

// ── 0-12 s: the void, then `omalearn` typed at a prompt ────────────────

const KEYS = [8.6, 8.74, 8.86, 9.02, 9.14, 9.31, 9.44, 9.57]; // the score's key clicks
const Prompt: React.FC = () => {
  const s = useSec();
  const typed = 'omalearn'.slice(0, KEYS.filter((k) => s >= k).length);
  const blink = s < 8.6 || s > 9.7 ? Math.floor(s * 2) % 2 === 0 : true;
  const push = interpolate(s, [8, 12], [1, 1.18], { ...clamp, easing: Easing.in(Easing.quad) });
  const on = interpolate(s, [HEAD, HEAD + 0.6], [0, 1], { ...clamp, easing: ease });
  return (
    <AbsoluteFill style={{ alignItems: 'center', justifyContent: 'center', opacity: on }}>
      <div style={{ transform: `scale(${push})`, fontFamily: MONO, fontSize: 72, color: INK, display: 'flex', alignItems: 'center' }}>
        <span style={{ color: ACCENT }}>~ $&nbsp;</span>
        <span>{typed}</span>
        <span style={{ display: 'inline-block', width: '0.6em', height: '1.15em', marginLeft: 4, background: ACCENT, opacity: blink ? 0.95 : 0, boxShadow: `0 0 30px ${ACCENT}` }} />
      </div>
    </AbsoluteFill>
  );
};

// ── 12-24 s: the real intro, then Oma ─────────────────────────────────

const INTRO_OFF = 12.083; // footage logo lock 3.917 s lands on the 16.0 s hit
const INTRO_LAST = 8.8; // last home frame before the capture quits

const IntroScene: React.FC = () => {
  const s = useSec();
  const t = Math.min(s - INTRO_OFF, INTRO_LAST);
  const pull = interpolate(s, [18.55, 20], [0, 1], { ...clamp, easing: inOut });
  const w = 1920 - (1920 - W_W) * pull, h = 1080 - (1080 - W_H) * pull;
  const shake = pulse(s, 16, 0.35) * 7;
  const glow = pulse(s, 16, 1.4) * 0.85 + pulse(s, 12, 0.6) * 0.4;
  return (
    <Win
      clip="intro" t={t} w={w} h={h} y={W_Y * pull + Math.sin(s * 91) * shake} x={Math.cos(s * 77) * shake}
      radius={18 * pull} glow={glow} scale={interpolate(s, [12, 16, 18.55], [1.06, 1.0, 1.02], clamp) * (1 - 0.0 * pull)}
      rx={3 * pull} ry={-4 * pull} border={`rgba(122,162,247,${0.55 * pull})`} shadow={pull > 0}
    />
  );
};

const OMA_HOME: View = { x: 73.2, y: 2.1, w: 41 }; // with a 620 px tall window: rows 2.1-10.7, logo edge out
const OMA_LESSON: View = { x: 0, y: 15.3, w: 64 };

const OmaScene: React.FC = () => {
  const s = useSec();
  const a = s < 22;
  const l = a ? s - 20 : s - 22;
  const p = interpolate(l, [0, 0.9], [0, 1], { ...clamp, easing: inOut });
  const v = a ? lerpView({ x: 0, y: 0, w: 120 }, OMA_HOME, p) : lerpView({ x: 0, y: 8, w: 90 }, OMA_LESSON, p);
  return (
    <>
      <Win key={a ? 'oma-home' : 'oma-lesson'} clip={a ? 'intro' : 'lesson'} t={a ? INTRO_LAST : 8.6 + l} view={v} w={W_W} h={a ? W_H - (W_H - 620) * p : W_H} y={W_Y}
        scale={1 + 0.02 * l} rx={2} ry={a ? -3 + l : 3 - l} glow={a ? 0 : pulse(l, 0.1, 0.8) * 0.4} />
      <Card text="Meet Oma." at={20.35} out={23.75} grad />
    </>
  );
};

// ── 52-62 s: themes ───────────────────────────────────────────────────

const BEAT_THEMES = ['tokyo-night', 'catppuccin', 'gruvbox', 'everforest', 'retro-82', 'hackerman', 'ristretto', 'nord'];
const HALF_THEMES = ['kanagawa', 'miasma', 'lumon', 'jade-horse', 'starship', 'matte-black', 'ethereal', 'anduril-bluechip'];
export const ALL_THEMES = ['vantablack', 'anduril-bluechip', 'last-horizon', 'ethereal', 'hackerman', 'matte-black', 'solitude', 'retro-82',
  'tokyo-night', 'starship', 'catppuccin', 'kanagawa', 'miasma', 'lumon', 'jade-horse', 'ristretto', 'gruvbox', 'nord', 'everforest',
  'catppuccin-latte', 'rose-pine', 'lupine', 'flexoki-light', 'white'];

const ThemeCascade: React.FC = () => {
  const s = useSec();
  const list = s < 56 ? BEAT_THEMES : HALF_THEMES;
  const step = s < 56 ? 0.5 : 0.25;
  const i = Math.min(list.length - 1, Math.floor((s - (s < 56 ? 52 : 56)) / step));
  const kick = (s - (s < 56 ? 52 : 56)) % step;
  return (
    <>
      <Win key={list[i]} clip={`themes/${list[i]}`} t={0} opacity={interpolate(s, [57.7, 57.95], [1, 0], clamp)} w={W_W} h={W_H} y={W_Y} scale={(1.012 - 0.012 * Math.min(1, kick / 0.12) + (s - 52) * 0.004) * interpolate(s, [57.4, 57.95], [1, 0.35], { ...clamp, easing: Easing.in(Easing.cubic) })}
        rx={2.5} ry={-5 + (s - 52) * 1.2} border="rgba(255,255,255,0.25)" />
      <Card text="Lives in your theme." sub="Follows every Omarchy theme, live." at={52.15} out={57.45} grad />
    </>
  );
};

const ThemeWall: React.FC = () => {
  const s = useSec();
  const cols = 6, rows = 4, tw = 300, th = 164, gap = 14;
  const gw = cols * tw + (cols - 1) * gap, gh = rows * th + (rows - 1) * gap;
  // 58-60 build, 60-62 hold and drift, 62-63.55 collapse to a point
  const zoom = interpolate(s, [57.5, 60, 62], [1.45, 1.0, 0.94], { ...clamp, easing: inOut });
  const col = interpolate(s, [62, 63.5], [0, 1], { ...clamp, easing: Easing.in(Easing.cubic) });
  const order = ALL_THEMES.map((_, k) => k).sort((a, b) => random(`o${a}`) - random(`o${b}`));
  return (
    <AbsoluteFill style={{ perspective: 2400 }}>
      <div style={{
        position: 'absolute', left: 960 - gw / 2, top: 560 - gh / 2, width: gw, height: gh,
        transform: `scale(${zoom * (1 - col)}) rotateX(${8 * (1 - col) + col * 40}deg) rotateZ(${col * -25}deg)`, opacity: 1 - interpolate(s, [63.3, 63.55], [0, 1], clamp),
      }}>
        {ALL_THEMES.map((name, k) => {
          const appear = 57.75 + Math.pow(order.indexOf(k) / 24, 0.8) * 2.05; // first tiles land while the cascade window shrinks away
          const p = interpolate(s, [appear, appear + 0.25], [0, 1], { ...clamp, easing: ease });
          const cx = (k % cols) * (tw + gap), cy = Math.floor(k / cols) * (th + gap);
          return (
            <div key={name} style={{ position: 'absolute', left: cx, top: cy, width: tw, height: th, opacity: p, transform: `translateZ(${(1 - p) * 500}px)` }}>
              <ThemeTile name={name} w={tw} h={th} />
            </div>
          );
        })}
      </div>
      <Card text="Every Omarchy theme." at={60.0} out={61.8} grad />
    </AbsoluteFill>
  );
};

const ThemeTile: React.FC<{ name: string; w: number; h: number }> = ({ name, w, h }) => {
  const f = useFootage(`themes/${name}`);
  if (!f) return null;
  return (
    <div style={{ width: w, height: h, borderRadius: 8, overflow: 'hidden', background: f.bg, boxShadow: '0 0 0 1px rgba(255,255,255,0.14), 0 18px 40px rgba(0,0,0,0.5)' }}>
      <Terminal footage={f} t={0} width={w} height={h} />
    </div>
  );
};

// ── 64-72 s: logo, tagline, end card ─────────────────────────────────

const Finale: React.FC = () => {
  const s = useSec();
  const slam = interpolate(s, [64, 64.28], [1.9, 1], { ...clamp, easing: Easing.out(Easing.cubic) });
  const settle = interpolate(s, [64.28, 68], [1, 0.94], clamp);
  const up = interpolate(s, [67.6, 68.4], [0, 1], { ...clamp, easing: inOut });
  const fadeAll = interpolate(s, [71.0, 71.8], [1, 0], clamp);
  const glow = pulse(s, 64, 1.6);
  return (
    <AbsoluteFill style={{ opacity: fadeAll }}>
      <Win clip="intro" t={5.4} view={{ x: 26.6, y: 7.55, w: 65.6 }} w={1600} h={306} radius={0} shadow={false} bg={null}
        scale={slam * settle * (1 - 0.28 * up)} y={-40 - 150 * up} glow={0.35 + glow * 0.65} />
      <AbsoluteFill style={{ alignItems: 'center' }}>
        <div style={{ position: 'absolute', top: 760 - 150 * up }}>
          <Words text="Learn the Omarchy command line by doing it." at={65.0} size={54} weight={520} color={INK} stagger={0.07} />
        </div>
        <div style={{ position: 'absolute', top: 760, display: 'flex', gap: 46, alignItems: 'center' }}>
          <Words text="Super + Space  →  omalearn" at={68.3} size={40} weight={500} font={MONO} color={ACCENT} stagger={0.04} />
        </div>
        <div style={{ position: 'absolute', top: 850 }}>
          <Words text="Built for Omarchy  ·  v0.2.0" at={68.7} size={28} weight={450} color={DIM} stagger={0.04} />
        </div>
      </AbsoluteFill>
    </AbsoluteFill>
  );
};

// ── the timeline ──────────────────────────────────────────────────────

export const Intro: React.FC = () => (
  <Sequence from={-HEAD * FPS}>
    <Timeline />
  </Sequence>
);

const Timeline: React.FC = () => {
  return (
    <World>
      <At from={HEAD} to={12}><Prompt /></At>

      <At from={12} to={20}><IntroScene /></At>
      <At from={20} to={24}><OmaScene /></At>

      {/* LEARN BY DOING 24-36 */}
      <At from={24} to={26}><Std clip="lesson" t0={7.667} view={{ x: 0, y: 0, w: 120 }} view2={{ x: 30, y: 0, w: 90 }} /></At>
      <At from={26} to={28}><Std clip="lesson" t0={14.133} view={{ x: 65.5, y: -0.4, w: 56 }} view2={{ x: 65.5, y: -0.4, w: 50 }} tilt={-1} /></At>
      <At from={28} to={30}><Std clip="lesson" t0={18.733} view={{ x: 0, y: 13, w: 66 }} view2={{ x: 0, y: 14.5, w: 62 }} /></At>
      <At from={30} to={32}><Std clip="lesson" t0={24.18} rate={2.35} view={{ x: 65.5, y: -0.4, w: 56 }} tilt={-1} /></At>
      <At from={32} to={34}><Std clip="lesson" t0={29.15} view={{ x: 0, y: 0, w: 120 }} view2={{ x: 6, y: 0, w: 108 }} glowAt={0.05} /></At>
      <At from={34} to={36}><Std clip="lesson" t0={42.017} view={{ x: 0, y: 0, w: 120 }} glowAt={0.0} tilt={-1} /></At>
      <At from={24} to={26}><Card text="Learn by doing." at={24.15} out={25.8} grad /></At>
      <At from={26} to={28}><Card text="Real commands." sub="In a real shell." at={26.0} out={27.8} /></At>
      <At from={28} to={30}><Card text="Quizzes that explain why." at={28.0} out={29.8} /></At>
      <At from={30} to={32}><Card text="Break things freely." sub="It's a sandbox." at={30.0} out={31.8} /></At>
      <At from={32} to={34}><Card text="Level up." at={32.1} out={33.8} grad /></At>
      <At from={34} to={36}><Card text="382 hands-on steps." sub="13 tracks · 53 lessons" at={34.0} out={35.8} /></At>

      {/* PLAY 36-48 */}
      <At from={36} to={38}><Std clip="game-sprint" t0={8} view={{ x: 16, y: 3.5, w: 86 }} /></At>
      <At from={38} to={40}><Std clip="game-blitz" t0={11.5} view={{ x: 19, y: 4.5, w: 82 }} tilt={-1} /></At>
      <At from={40} to={42}><Std clip="game-pipeline" t0={11.883} view={{ x: 8, y: 3.5, w: 94 }} glowAt={1.0} /></At>
      <At from={42} to={44}><Std clip="game-rogue" t0={13.6} view={{ x: 15, y: 0.2, w: 96 }} tilt={-1} /></At>
      <At from={44} to={46}><Std clip="eggs" t0={6.3} view={{ x: 66, y: 17.2, w: 54 }} /></At>
      <At from={46} to={47}><Std clip="eggs" t0={16.3} len={1} view={{ x: 66, y: 1, w: 54 }} tilt={-1} /></At>
      <At from={47} to={48}><Std clip="eggs" t0={24.3} len={1} view={{ x: 66, y: 1, w: 54 }} /></At>
      <At from={36} to={44}><GameCards /></At>
      <At from={44} to={48}><Card text="30 easter eggs." sub="Try sl. Or cmatrix. Or fireworks." at={44.0} out={47.8} grad /></At>

      {/* COLLECT 48-52 */}
      <At from={48} to={52}><Std clip="trophies" t0={2.2} len={4} view={{ x: 0, y: 0, w: 76 }} view2={{ x: 44, y: 0, w: 76 }} /></At>
      <At from={48} to={52}><Card text="41 achievements." sub="Ranks, streaks and a daily challenge." at={48.1} out={51.8} /></At>

      {/* YOUR OMARCHY 52-63.55 */}
      <At from={52} to={58}><ThemeCascade /></At>
      <At from={57.5} to={64}><ThemeWall /></At>

      <At from={64} to={72}><Finale /></At>

      <Flash at={[12.0]} len={0.3} max={0.55} />
      <Flash at={[16.0]} len={0.45} max={0.8} />
      <Flash at={[64.0]} len={0.5} max={0.75} />
    </World>
  );
};

const GameCards: React.FC = () => {
  const names = ['Command Sprint', 'Man Page Blitz', 'Pipeline Puzzle', 'Runaway Processes'];
  return (
    <>
      <div style={{ position: 'absolute', left: 0, right: 0, top: 56, display: 'flex', flexDirection: 'column', alignItems: 'center', gap: 14 }}>
        <Words text="4 arcade games." at={36.0} out={43.8} size={70} grad />
        {names.map((n, i) => <Words key={n} text={n} at={36.15 + i * 2} out={37.85 + i * 2} size={30} weight={450} color={DIM} stagger={0.03} style={{ position: 'absolute', top: 92 }} />)}
      </div>
    </>
  );
};
