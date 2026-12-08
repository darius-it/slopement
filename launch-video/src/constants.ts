// Tokens and timing. The palette is the app's own dark theme (kit/tokens.go).
export const FPS = 30;
export const W = 1920;
export const H = 1080;
export const DURATION_SEC = 30;

export const C = {
  bg: "#121116",
  subtle: "#18171D",
  inset: "#1E1D24",
  surface: "#1F1E25",
  border: "#2A2931",
  borderStrong: "#3A3843",
  text: "#ECEBF1",
  muted: "#9D9BA9",
  faint: "#6B6977",
  accent: "#BEA8F9",
  accentSubtle: "#28223A",
  onAccent: "#17141F",
  warning: "#E4AC59",
};

// The app's light theme, for the theme wipe.
export const LIGHT = {
  bg: "#FCFCFD",
  subtle: "#F5F5F8",
  inset: "#F1F0F5",
  surface: "#FFFFFF",
  border: "#E8E7EE",
  text: "#18171D",
  muted: "#686676",
  accent: "#835FCE",
  accentSubtle: "#F1EDFF",
  onAccent: "#FFFFFF",
};

// Username colours at the dark theme's lightness: used for the invented GIF art.
export const USERS = [
  "#F0A090",
  "#E5B27A",
  "#C9BA6E",
  "#86CF9D",
  "#6FCFD0",
  "#8FB8F2",
  "#E5A0D6",
  "#F29DB0",
];

export const SANS = "Satoshi, system-ui, sans-serif";
export const MONO = "'JetBrains Mono', ui-monospace, monospace";

// Where each scene starts (seconds) and how long it lasts.
export const SCENES = {
  stage: { start: 0, dur: 8 },
  lanes: { start: 8, dur: 5 },
  light: { start: 13, dur: 4.5 },
  design: { start: 17.5, dur: 5 },
  wall: { start: 22.5, dur: 3.5 },
  close: { start: 26, dur: 4 },
} as const;

// The status line in the corner: only facts from storyboard.json.
export const READOUT: { at: number; text: string }[] = [
  { at: 0, text: "slopement  alpha" },
  { at: 3.5, text: "gifs  stickers  emoji" },
  { at: 8, text: "favorites  folders  discord import" },
  { at: 13, text: "v0.3.0-alpha.2 release assets" },
  { at: 17.5, text: "macos  windows  linux" },
  { at: 22.5, text: "one small app" },
  { at: 26, text: "early alpha  expect rough edges" },
];

// The composer: where it sits, and where its GIF button is.
export const COMPOSER = { x: 320, y: 738, w: 1280, h: 84 };
export const GIF_BUTTON = { x: COMPOSER.x + 1180, y: COMPOSER.y + COMPOSER.h / 2 };
