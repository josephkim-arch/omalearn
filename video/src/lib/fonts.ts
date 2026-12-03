import { useEffect, useState } from 'react';
import { continueRender, delayRender, staticFile } from 'remotion';

const faces: [string, string, FontFaceDescriptors][] = [
  ['JBM', 'fonts/JBM-Regular.ttf', { weight: '400', style: 'normal' }],
  ['JBM', 'fonts/JBM-Bold.ttf', { weight: '700', style: 'normal' }],
  ['JBM', 'fonts/JBM-Italic.ttf', { weight: '400', style: 'italic' }],
  ['JBM', 'fonts/JBM-BoldItalic.ttf', { weight: '700', style: 'italic' }],
  ['Inter', 'fonts/InterVar.woff2', { weight: '100 900', style: 'normal' }],
];

let ready = false;
let promise: Promise<void> | null = null;

export function loadFonts(): Promise<void> {
  if (promise) return promise;
  const h = delayRender('fonts');
  promise = Promise.all(
    faces.map(([fam, file, desc]) => new FontFace(fam, `url(${staticFile(file)})`, desc).load().then((ff) => { document.fonts.add(ff); })),
  )
    .then(() => { ready = true; continueRender(h); })
    .catch((e) => { console.error('font load failed', e); ready = true; continueRender(h); });
  return promise;
}

export function useFontsReady(): boolean {
  const [ok, setOk] = useState(ready);
  useEffect(() => {
    if (ok) return;
    let live = true;
    loadFonts().then(() => live && setOk(true));
    return () => { live = false; };
  }, [ok]);
  return ok;
}
