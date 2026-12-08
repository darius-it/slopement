import React from "react";
import { Composition } from "remotion";
import { DURATION_SEC, FPS, H, W } from "./constants";
import { Launch } from "./Launch";

export const RemotionRoot: React.FC = () => (
  <Composition id="Launch" component={Launch} durationInFrames={DURATION_SEC * FPS} fps={FPS} width={W} height={H} />
);
