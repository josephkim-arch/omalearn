import React from 'react';
import { AbsoluteFill } from 'remotion';
import { Terminal, View } from './components/Terminal';
import { useFootage } from './lib/footage';
import { ALL_THEMES } from './lib/cuts';

// README stills (tools/readme-media.sh): real footage in a clean window on a
// transparent background, so the image sits well on GitHub light and dark.

const PAD = 56; // room for the shadow

export type ShotProps = { clip: string; t: number; view?: View; width: number; height: number };

export const ReadmeShot: React.FC<ShotProps> = ({ clip, t, view, width, height }) => {
  const f = useFootage(clip);
  if (!f) return null;
  const w = width - 2 * PAD, h = height - 2 * PAD, inset = 20;
  return (
    <AbsoluteFill style={{ background: 'transparent', padding: PAD }}>
      <div style={{
        width: w, height: h, borderRadius: 20, overflow: 'hidden', background: f.bg, padding: inset, boxSizing: 'border-box',
        boxShadow: '0 0 0 2px rgba(122,162,247,0.45), 0 24px 60px rgba(0,0,0,0.38)',
      }}>
        <Terminal footage={f} t={t} width={w - 2 * inset} height={h - 2 * inset} view={view} />
      </div>
    </AbsoluteFill>
  );
};

const Tile: React.FC<{ name: string; w: number; h: number }> = ({ name, w, h }) => {
  const f = useFootage(`themes/${name}`);
  if (!f) return null;
  return (
    <div style={{ width: w, height: h, borderRadius: 12, overflow: 'hidden', background: f.bg, padding: 8, boxSizing: 'border-box', boxShadow: '0 0 0 1.5px rgba(128,128,128,0.35), 0 10px 26px rgba(0,0,0,0.28)' }}>
      <Terminal footage={f} t={0} width={w - 16} height={h - 16} />
    </div>
  );
};

// every stock Omarchy theme, dark to light, row by row (the film's wall order)
export const ReadmeThemes: React.FC<{ width: number; height: number }> = ({ width, height }) => {
  const cols = 6, gap = 22, pad = 36;
  const tw = Math.floor((width - 2 * pad - (cols - 1) * gap) / cols);
  const th = tw / 1.79;
  return (
    <AbsoluteFill style={{ background: 'transparent', padding: pad, display: 'flex', flexDirection: 'row', flexWrap: 'wrap', gap, alignContent: 'flex-start' }}>
      {ALL_THEMES.map((n) => <Tile key={n} name={n} w={tw} h={th} />)}
    </AbsoluteFill>
  );
};
