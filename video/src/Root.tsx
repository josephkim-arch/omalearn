import React from 'react';
import { AbsoluteFill, Composition, useCurrentFrame, useVideoConfig } from 'remotion';
import { Terminal } from './components/Terminal';
import { useFootage } from './lib/footage';
import { loadFonts } from './lib/fonts';
import { ContactSheet } from './ContactSheet';
import { Intro, FPS, DURATION } from './Intro';
import { ReadmeShot, ReadmeThemes, ShotProps } from './Readme';

loadFonts();

const Fidelity: React.FC<{ clip: string; at: number; view?: { x: number; y: number; w: number }; glow?: number }> = ({ clip, at, view, glow }) => {
  const f = useFootage(clip);
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  if (!f) return null;
  return (
    <AbsoluteFill style={{ background: '#000', alignItems: 'center', justifyContent: 'center' }}>
      <Terminal footage={f} t={at + frame / fps} width={1920} height={1080} view={view} glow={glow} />
    </AbsoluteFill>
  );
};

export const Root: React.FC = () => (
  <>
    <Composition id="Intro" component={Intro} durationInFrames={DURATION * FPS} fps={FPS} width={1920} height={1080} />
    <Composition id="ReadmeShot" component={ReadmeShot} durationInFrames={1} fps={60} width={1920} height={1080}
      defaultProps={{ clip: 'themes/tokyo-night', t: 0, width: 1920, height: 1080 } as ShotProps}
      calculateMetadata={({ props }) => ({ width: props.width, height: props.height })} />
    <Composition id="ReadmeThemes" component={ReadmeThemes} durationInFrames={1} fps={60} width={1920} height={1080}
      defaultProps={{ width: 1920, height: 1080 }} calculateMetadata={({ props }) => ({ width: props.width, height: props.height })} />
    <Composition id="Fidelity" component={Fidelity} durationInFrames={60} fps={60} width={1920} height={1080}
      defaultProps={{ clip: 'intro', at: 4.0 }} />
    <Composition id="Sheet" component={ContactSheet} durationInFrames={1} fps={60} width={1920} height={1080}
      defaultProps={{ clip: 'intro', times: [0.2, 0.6, 1.0, 1.4, 1.8, 2.2, 2.6, 3.0, 3.4, 3.8, 4.2, 4.6, 5.0, 5.4, 5.8, 6.2], cols: 4 }} />
  </>
);
