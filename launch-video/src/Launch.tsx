import React from "react";
import { AbsoluteFill, Sequence, useCurrentFrame } from "remotion";
import { FPS, SCENES } from "./constants";
import { Close } from "./scenes/Close";
import { Design } from "./scenes/Design";
import { Lanes } from "./scenes/Lanes";
import { Light } from "./scenes/Light";
import { Stage } from "./scenes/Stage";
import { Wall } from "./scenes/Wall";
import { Backdrop, Readout } from "./ui";

/** The key light rises on a send and at the close. */
function lightAt(time: number): number {
  const peak = (at: number, width: number) => Math.max(0, 1 - Math.abs(time - at) / width);
  return Math.max(0.3, peak(7.5, 0.8), peak(23.2, 0.9), peak(27.5, 1.5) * 1);
}

/** A scene on its own clock, in seconds since it began. */
const Scene: React.FC<{
  start: number;
  dur: number;
  children: (t: number) => React.ReactNode;
}> = ({ start, dur, children }) => (
  <Sequence from={Math.round(start * FPS)} durationInFrames={Math.round(dur * FPS)} premountFor={FPS}>
    <SceneInner>{children}</SceneInner>
  </Sequence>
);

// Inside a Sequence, the frame is the scene's own.
const SceneInner: React.FC<{ children: (t: number) => React.ReactNode }> = ({ children }) => {
  const frame = useCurrentFrame();
  return <AbsoluteFill>{children(frame / FPS)}</AbsoluteFill>;
};

export const Launch: React.FC = () => {
  const frame = useCurrentFrame();
  const time = frame / FPS;
  return (
    <AbsoluteFill style={{ background: "#121116", overflow: "hidden" }}>
      <Backdrop time={frame} light={lightAt(time)} />
      <Scene {...SCENES.stage}>{(t) => <Stage t={t} />}</Scene>
      <Scene {...SCENES.lanes}>{(t) => <Lanes t={t} />}</Scene>
      <Scene {...SCENES.light}>{(t) => <Light t={t} />}</Scene>
      <Scene {...SCENES.design}>{(t) => <Design t={t} />}</Scene>
      <Scene {...SCENES.wall}>{(t) => <Wall t={t} />}</Scene>
      <Scene {...SCENES.close}>{(t) => <Close t={t} />}</Scene>
      <Readout time={time} />
    </AbsoluteFill>
  );
};
