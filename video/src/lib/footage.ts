import { useEffect, useRef, useState } from 'react';
import { continueRender, delayRender, staticFile } from 'remotion';

export type Run = [string, string | null, string | null, number];
export type Frame = { t: number; rows: Run[][] };
export type Footage = {
  cols: number;
  rows: number;
  fps: number;
  fg: string;
  bg: string;
  duration: number;
  frames: Frame[];
};

const cache = new Map<string, Promise<Footage>>();
const loaded = new Map<string, Footage>();

export function loadFootage(name: string): Promise<Footage> {
  let p = cache.get(name);
  if (!p) {
    p = fetch(staticFile(`footage/${name}.json`))
      .then((r) => {
        if (!r.ok) throw new Error(`footage ${name}: ${r.status}`);
        return r.json();
      })
      .then((d: Footage) => {
        loaded.set(name, d);
        return d;
      });
    cache.set(name, p);
  }
  return p;
}

// The footage for `name`, or null while it loads (the frame waits for it).
// A component must be remounted (key) to switch clips: the wait is per mount,
// and data for another name is never returned.
export function useFootage(name: string): Footage | null {
  const [data, setData] = useState<{ name: string; f: Footage } | null>(() => {
    const f = loaded.get(name);
    return f ? { name, f } : null;
  });
  const [handle] = useState(() => (loaded.has(name) ? null : delayRender(`footage ${name}`, { timeoutInMilliseconds: 120000 })));
  const released = useRef(false);
  const release = () => {
    if (handle !== null && !released.current) {
      released.current = true;
      continueRender(handle);
    }
  };
  useEffect(() => {
    if (data?.name === name) {
      release();
      return;
    }
    let live = true;
    loadFootage(name)
      .then((d) => {
        if (live) setData({ name, f: d });
      })
      .catch((e) => {
        console.error(e);
        release();
      });
    return () => {
      live = false;
    };
  }, [name, handle, data]);
  return data && data.name === name ? data.f : null;
}

// The frame shown at time t (seconds into the clip): the last one with f.t <= t.
export function frameAt(f: Footage, t: number): Frame {
  const fr = f.frames;
  let lo = 0;
  let hi = fr.length - 1;
  if (t <= fr[0].t) return fr[0];
  while (lo < hi) {
    const mid = (lo + hi + 1) >> 1;
    if (fr[mid].t <= t) lo = mid;
    else hi = mid - 1;
  }
  return fr[lo];
}
