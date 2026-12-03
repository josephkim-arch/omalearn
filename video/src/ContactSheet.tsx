import React from 'react';
import { AbsoluteFill } from 'remotion';
import { Terminal } from './components/Terminal';
import { useFootage } from './lib/footage';

const Cell: React.FC<{ clip: string; t: number; w: number; h: number }> = ({ clip, t, w, h }) => {
  const f = useFootage(clip);
  if (!f) return null;
  return (
    <>
      <div style={{ color: '#ff0', font: '16px JBM', padding: 2 }}>{clip} t={t.toFixed(2)}</div>
      <Terminal footage={f} t={t} width={Math.floor(w - 8)} height={Math.floor(h - 26)} style={{ marginLeft: 4 }} />
    </>
  );
};

// Grid of frames for reviewing footage. items: "clip@t" strings, or clip + times.
export const ContactSheet: React.FC<{ clip?: string; times?: number[]; items?: string[]; cols: number }> = ({ clip, times, items, cols }) => {
  const list = items ? items.map((s) => { const [c, t] = s.split('@'); return { c, t: Number(t) }; }) : (times ?? []).map((t) => ({ c: clip!, t }));
  const rowsN = Math.ceil(list.length / cols);
  const cw = 1920 / cols, ch = 1080 / rowsN;
  return (
    <AbsoluteFill style={{ background: '#111' }}>
      {list.map((it, i) => (
        <div key={i} style={{ position: 'absolute', left: (i % cols) * cw, top: Math.floor(i / cols) * ch, width: cw, height: ch }}>
          <Cell clip={it.c} t={it.t} w={cw} h={ch} />
        </div>
      ))}
    </AbsoluteFill>
  );
};
