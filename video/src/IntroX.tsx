import React from 'react';
import { asView, clipT, CUTS, F, Shot, shotBy, viewAt, winOf } from './lib/cuts';
import { C, Cards, Cascade, Chip, cueLight, CutCtx, DIM, ease, Finale, Flashes, gradInk, INK, makeCut, MONO, MOODS, Punch, ramp, SANS, Shots, useClock, useCut, VERSION, Wall, Win, World } from './lib/motion';

// omalearn 2.0.0, cut B: X, 32 s, 1920x1080 @ 60 fps. Built for a muted
// phone in a feed: frame 0 is the poster, one 92 px headline per beat, the
// larger window, the URL held 2 s. Data: notes/cuts.json (PLAN §6).

const B = makeCut(CUTS.B, {
  moods: [[0, MOODS.hook], ['logo_lock', MOODS.boot], ['drop', MOODS.learn], ['lesson_complete', MOODS.win], ['fireworks_end', MOODS.keep],
    ['play', MOODS.arcade], ['sl', MOODS.eggs], ['themes', MOODS.neutral], ['final_hit', MOODS.finale]],
  groove: [['drop', 'lesson_complete'], ['play', 'themes']],
});

// ── B01: the hook. DHH on the left, three lines on the right, all there on frame 0 ──

const Hook: React.FC = () => {
  const { f, s } = useClock();
  const info = useCut();
  const shot = shotBy(info.cut, (x) => x.mg === 'hook');
  if (f >= F(shot.to)) return null;
  const [w, h] = winOf(info.cut, shot);
  const hits = info.cues('hook');
  const lines = info.cut.cards[0].head.split(' / ');
  const L = cueLight(info, s);
  const line: React.CSSProperties = { fontFamily: SANS, fontSize: 104, fontWeight: 760, letterSpacing: '-0.035em', lineHeight: 1.14, color: INK };
  return (
    <>
      <Win clip={shot.clip!} t={clipT(shot, s)} view={asView(viewAt(info.cut, shot, s))} w={w} h={h} x={110 + w / 2 - 960} y={90 + h / 2 - 540}
        ry={5 - 1.4 * s} rx={1.2} rz={-0.6} scale={1 + 0.008 * s + 0.012 * L.hit.amt} rim={L.rim} glow={L.glow} />
      <div style={{ position: 'absolute', left: 800, top: 226, display: 'flex', flexDirection: 'column', alignItems: 'flex-start' }}>
        <Chip text="OMALEARN 2.0" size={34} style={{ marginBottom: 34 }} />
        {lines.map((t, i) => (
          <Punch key={t} at={hits[i] ?? 0} ghost={0.2} origin="left center" style={{ ...line, ...(i === lines.length - 1 ? gradInk() : {}) }}>{t}</Punch>
        ))}
        <div style={{ marginTop: 34, fontFamily: SANS, fontSize: 34, fontWeight: 480, color: DIM, whiteSpace: 'pre', opacity: ramp(s, hits[hits.length - 1] + 0.4, hits[hits.length - 1] + 0.62, ease) }}>
          free · open source · for Omarchy
        </div>
      </div>
    </>
  );
};

// ── chips that ride on the window ──

// a game's name: the subline cut A gives the shot of the same clip
const gameName = (clip: string) => {
  const a = CUTS.A.shots.find((x) => x.clip === clip);
  return a ? CUTS.A.cards.find((c) => c.from >= a.from && c.from < a.to)?.sub : undefined;
};
const overlay = (shot: Shot, l: number) => {
  const o = ramp(l, 0, 0.1), up = (1 - ramp(l, 0, 0.18, ease)) * 14;
  // a game's name: a tab on the window's top edge (inside, it would cover the score lines the hits land on)
  if (shot.clip?.startsWith('game-')) {
    const name = gameName(shot.clip);
    return name ? <Chip text={name} size={34} color={C.cyan} style={{ position: 'absolute', left: 26, bottom: '100%', marginBottom: 14, opacity: o, transform: `translateY(${up}px)` }} /> : null;
  }
  // the lock: the app prints its version outside this camera, so the window carries it
  if (shot.hits?.some((x) => x.cue === 'logo_lock')) return <Chip text={VERSION} size={34} style={{ position: 'absolute', right: 28, bottom: 26, opacity: o, transform: `translateY(${up}px)` }} />;
  return null;
};

// ── the cut ──

export const IntroX: React.FC = () => {
  const cta = B.cue('cta');
  return (
    <CutCtx.Provider value={B}>
      <World>
        <Hook />
        <Shots overlay={overlay} />
        <Cascade />
        <Wall size={130} preAt={B.cue('wall') + 0.3} />
        <Finale cy={330} lines={[
          { at: B.cue('final_tagline') + 0.1, y: 566, text: VERSION, size: 36, pill: true },
          { at: cta, y: 694, text: 'github.com/josephkim-arch/omalearn', size: 64, font: MONO, snap: true },
          { at: cta, y: 812, text: 'Super + Space → omalearn', size: 40, font: MONO, color: C.accent, snap: true },
          { at: cta, y: 896, text: 'Free · open source · for Omarchy', size: 34, color: DIM, weight: 480, snap: true },
        ]} />
        <Cards top={39} size={92} weight={720} quick />
      </World>
      <Flashes />
    </CutCtx.Provider>
  );
};
