import type { CSSProperties } from "react";
import { Easing, interpolate, spring } from "remotion";
import { FPS } from "./constants";

// Everything is in seconds of the scene; frames only appear in spring().
export const E = {
  out: Easing.bezier(0.16, 1, 0.3, 1),
  inOut: Easing.bezier(0.77, 0, 0.175, 1),
  smooth: Easing.bezier(0.25, 0.1, 0.25, 1),
  drift: Easing.bezier(0.4, 0, 0.6, 1),
};

const clamp = { extrapolateLeft: "clamp", extrapolateRight: "clamp" } as const;

/** Progress 0..1 of a move that starts at `start` and lasts `dur`. */
export function p(t: number, start: number, dur: number, easing: (x: number) => number = E.out): number {
  return interpolate(t, [start, start + dur], [0, 1], { ...clamp, easing });
}

export function lerp(a: number, b: number, k: number): number {
  return a + (b - a) * k;
}

export type SpringKind = "ui" | "bounce";
const SPRINGS = {
  ui: { damping: 200, stiffness: 220, mass: 1 },
  bounce: { damping: 14, stiffness: 180, mass: 0.7 },
};

/** A spring from 0 to 1 starting at `start` seconds. */
export function sp(t: number, start: number, kind: SpringKind = "ui"): number {
  const frame = Math.round((t - start) * FPS);
  if (frame < 0) return 0;
  return spring({ frame, fps: FPS, config: SPRINGS[kind] });
}

/** An entrance: opacity, a rise and a blur that clears, together. */
export function enter(
  t: number,
  start: number,
  o: { y?: number; x?: number; dur?: number; blur?: number; scale?: number } = {},
): CSSProperties {
  const { y = 28, x = 0, dur = 0.5, blur = 8, scale = 1 } = o;
  const k = p(t, start, dur);
  const s = lerp(scale, 1, k);
  return {
    opacity: p(t, start, dur * 0.6),
    transform: `translate(${(1 - k) * x}px, ${(1 - k) * y}px) scale(${s})`,
    filter: `blur(${(1 - k) * blur}px)`,
  };
}

/** A leaving: faster than the entrance, opacity, scale and blur together. */
export function leave(t: number, start: number, dur = 0.3): CSSProperties {
  const k = p(t, start, dur, E.smooth);
  return {
    opacity: 1 - k,
    transform: `scale(${lerp(1, 0.97, k)})`,
    filter: `blur(${k * 6}px)`,
  };
}

/** What has been typed by `t`, at `cps` characters a second from `start`. */
export function typed(text: string, t: number, start: number, cps = 45): string {
  const n = Math.floor(Math.max(0, t - start) * cps);
  return text.slice(0, Math.min(n, text.length));
}

/** A blink at 1 Hz. */
export function blink(t: number): boolean {
  return t % 1 < 0.55;
}

/** Slow ambient sway, in px. */
export function sway(t: number, amp: number, period: number, phase = 0): number {
  return Math.sin(((t + phase) / period) * Math.PI * 2) * amp;
}
