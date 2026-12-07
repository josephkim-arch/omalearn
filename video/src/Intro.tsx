import React from 'react';
import { AbsoluteFill, Easing } from 'remotion';
import { clipT, CUTS, F, FPS, shotBy } from './lib/cuts';
import { C, Cards, Cascade, Chip, cueLight, CutCtx, DIM, ease, Finale, Flashes, INK, inOut, makeCut, MONO, MOODS, pulse, ramp, Shots, takeMotion, useClock, useCut, VERSION, Wall, Win, World } from './lib/motion';

// omalearn 2.0.0, cut A: GitHub and the release, 56 s, 1920x1080 @ 60 fps.
// Shots, cameras, cards and cues come from notes/cuts.json (PLAN §5).

const A = makeCut(CUTS.A, {
  moods: [[0, MOODS.idle], ['enter', MOODS.boot], ['meet_dhh', MOODS.dhh], ['drop', MOODS.learn], ['lesson_complete', MOODS.win], ['fireworks_end', MOODS.keep],
    ['play', MOODS.arcade], ['sl', MOODS.eggs], ['themes', MOODS.neutral], ['final_hit', MOODS.finale]],
  groove: [['drop', 'lesson_complete'], ['play', 'themes']],
});

// ── A01: a prompt, `omalearn` typed on the key cues ──

const CELL = 46;
const Prompt: React.FC = () => {
  const { f, s } = useClock();
  const info = useCut();
  const enter = info.cue('enter');
  if (f >= F(enter)) return null;
  const keys = info.cues('keys');
  const n = keys.filter((k) => f >= F(k)).length;
  const pop = n ? pulse(s, F(keys[n - 1]) / FPS, 0.1) : 0;
  const typing = s > keys[0] - 0.12 && s < keys[keys.length - 1] + 0.24;
  const blink = typing || Math.floor(s / 0.3) % 2 === 0; // on at frame 0
  const press = ramp(s, info.cue('pre_enter_gap'), enter, Easing.in(Easing.quad)); // the Enter key going down
  const cell: React.CSSProperties = { display: 'inline-block', width: CELL, textAlign: 'center' };
  const text = '~ $ ' + 'omalearn'.slice(0, n);
  return (
    <AbsoluteFill style={{ alignItems: 'center', justifyContent: 'center' }}>
      <div style={{ width: 13 * CELL, transform: `scale(${1 + 0.05 * Easing.in(Easing.quad)(s / enter) - 0.03 * press})`, fontFamily: MONO, fontSize: CELL / 0.6, lineHeight: 1.2, color: INK, whiteSpace: 'pre', display: 'flex', alignItems: 'center' }}>
        {[...text].map((ch, i) => {
          const last = i === text.length - 1 && n > 0;
          return <span key={i} style={{ ...cell, color: i < 3 ? C.accent : INK, transform: last ? `translateY(${-5 * pop}px) scale(${1 + 0.16 * pop})` : undefined, textShadow: last ? `0 0 ${24 * pop}px ${C.accent}` : undefined }}>{ch}</span>;
        })}
        <span style={{ ...cell, height: '1.12em', background: C.accent, opacity: blink ? 0.95 : 0, boxShadow: `0 0 ${28 + 30 * pop}px ${C.accent}` }} />
      </div>
    </AbsoluteFill>
  );
};

// ── A02: the app's real intro, full bleed, then the pull back into the window ──

const Boot: React.FC = () => {
  const { f, s } = useClock();
  const info = useCut();
  const shot = shotBy(info.cut, (x) => typeof x.win === 'string');
  if (f < F(shot.from) || f >= F(shot.to)) return null;
  const m = /([\d.]+)–([\d.]+)/.exec(shot.win as string);
  if (!m) throw new Error(`${shot.id}: no pull times in "win"`);
  const pull = ramp(s, Number(m[1]), Number(m[2]), inOut);
  const lock = info.cue('logo_lock'), enter = info.cue('enter');
  const w = 1920 - (1920 - info.win.w) * pull, h = 1080 - (1080 - info.win.h) * pull;
  const L = cueLight(info, s), mo = takeMotion(info.takes.get(shot.id)!, s);
  const open = ramp(s, enter, enter + 0.13, ease); // the screen switches on from a line
  const zoom = s < lock ? 1 + 0.045 * ramp(s, enter, lock, Easing.in(Easing.quad)) : 1 + 0.09 * L.slam;
  return (
    <>
      <Win clip={shot.clip!} t={clipT(shot, s)} w={w} h={h} x={L.dx} y={info.win.y * pull + L.dy} radius={18 * pull} chrome={pull > 0}
        rx={mo.rx * pull} ry={mo.ry * pull} scale={zoom * (1 + mo.push * pull)} bloom={pulse(s, lock, 1.4) * 0.7 + pulse(s, enter, 0.5) * 0.3}
        rim={L.rim} glow={L.glow} clip2={open < 1 ? `inset(${(1 - open) * 49.6}% 0)` : undefined}>
        {/* the app prints its version small and dim in this corner: the chip sits on it, readable */}
        {s >= lock + 0.12 ? <Chip text={VERSION} size={34} style={{ position: 'absolute', right: 12, bottom: 10 - 8 * pull, opacity: ramp(s, lock + 0.12, lock + 0.24), transform: `scale(${1.2 - 0.2 * ramp(s, lock + 0.12, lock + 0.4, ease)})`, transformOrigin: 'right bottom' }} /> : null}
      </Win>
      {open < 1 ? <AbsoluteFill style={{ top: 538, height: 4, background: C.accent, opacity: 1 - open, boxShadow: `0 0 40px ${C.accent}` }} /> : null}
    </>
  );
};

// ── the cut ──

const OPENERS = ['meet_dhh', 'drop', 'play', 'sl', 'themes']; // the card that opens a section is set in the gradient
const STATS = '13 tracks · 53 lessons · 368 steps · 174 commands · 4 games · 30 easter eggs';

export const IntroGitHub: React.FC = () => {
  const cta = A.cue('cta');
  return (
    <CutCtx.Provider value={A}>
      <World>
        <Prompt />
        <Boot />
        <Shots skip={(s) => typeof s.win === 'string'} />
        <Cascade />
        <Wall size={120} />
        <Finale cy={380} lines={[
          { at: A.cue('final_tagline') + 0.15, y: 606, text: VERSION, size: 34, pill: true },
          { at: cta, y: 716, text: 'github.com/josephkim-arch/omalearn', size: 56, font: MONO },
          { at: cta + 0.7, y: 818, text: 'Super + Space → omalearn', size: 38, font: MONO, color: C.accent },
          { at: cta + 1.2, y: 896, text: STATS, size: 30, color: DIM, weight: 450 },
          { at: cta + 1.6, y: 950, text: `Built for Omarchy · Free and open source · MIT · ${VERSION}`, size: 28, color: DIM, weight: 450 },
        ]} />
        <Cards top={56} size={70} subSize={30} grad={(c) => OPENERS.some((n) => c.from >= A.cue(n) && c.from < A.cue(n) + 0.3)} />
      </World>
      <Flashes />
    </CutCtx.Provider>
  );
};
