import raw from '../../notes/cuts.json';
import { RATIO, View } from '../components/Terminal';

// notes/cuts.json is the one source for both cuts: shots, cameras, cards, cue
// sheets and theme lists. tools/cuts.mjs checks that file against the footage;
// clipT and viewAt below are the same maths, so what it checked is what renders.

export type V3 = [number, number, number]; // x, y, w in cells
export type Hit = { at: number; cue: string; re?: string; fresh?: boolean };
export type Shot = {
  id: string; from: number; to: number; what: string;
  mg?: string; clip?: string; t0?: number; rate?: number;
  win?: string | [number, number]; view?: V3 | null; view2?: V3 | null; move?: [number, number];
  hits?: Hit[]; themes?: [number, string][];
};
export type CardData = { from: number; to: number; head: string; sub?: string; where?: string; keep_head?: boolean };
export type Cut = {
  id: string; seconds: number; window: 'std' | 'x';
  shots: Shot[]; cards: CardData[]; cues: Record<string, number | number[]>;
};
type CutsFile = {
  fps: number; bpm: number; windows: Record<'std' | 'x', V3>;
  all_themes: string[]; cascade: string[]; A: Cut; B: Cut;
};

export const CUTS = raw as unknown as CutsFile;
export const FPS = CUTS.fps;
export const BEAT = 60 / CUTS.bpm;
export const ALL_THEMES: string[] = CUTS.all_themes;

// the frame that shows an event with cue time t (PLAN §3)
export const F = (t: number) => Math.round(t * FPS);

export const cueList = (cut: Cut, name: string): number[] => {
  const c = cut.cues[name];
  if (c === undefined) throw new Error(`${cut.id}: no cue "${name}"`);
  return Array.isArray(c) ? c : [c];
};
export const cue = (cut: Cut, name: string): number => cueList(cut, name)[0];
export const shotBy = (cut: Cut, pick: (s: Shot) => boolean): Shot => {
  const s = cut.shots.find(pick);
  if (!s) throw new Error(`${cut.id}: shot not found`);
  return s;
};

const COLS = 120, ROWS = 34; // every clip
const inOut3 = (p: number) => (p < 0.5 ? 4 * p * p * p : 1 - Math.pow(-2 * p + 2, 3) / 2);
export const winOf = (cut: Cut, s: Shot): [number, number] => (Array.isArray(s.win) ? s.win : [CUTS.windows[cut.window][0], CUTS.windows[cut.window][1]]);
export const fitV = (win: [number, number]): V3 => {
  const w = ROWS / (win[1] / win[0] / RATIO);
  return [(COLS - w) / 2, 0, w];
};
export const viewAt = (cut: Cut, s: Shot, film: number): V3 => {
  const win = winOf(cut, s);
  const a = s.view ?? fitV(win);
  const b = s.view2 ?? (s.view2 === null ? fitV(win) : null);
  if (!b) return a;
  const [m0, m1] = s.move ?? [s.from, s.to];
  const p = inOut3(Math.min(1, Math.max(0, (film - m0) / (m1 - m0))));
  return [a[0] + (b[0] - a[0]) * p, a[1] + (b[1] - a[1]) * p, a[2] + (b[2] - a[2]) * p];
};
export const asView = (v: V3): View => ({ x: v[0], y: v[1], w: v[2] });
export const clipT = (s: Shot, film: number) => (s.t0 ?? 0) + (film - s.from) * (s.rate ?? 1);
