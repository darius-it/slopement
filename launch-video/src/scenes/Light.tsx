import React from "react";
import { C, MONO, SANS } from "../constants";
import { E, enter, lerp, p } from "../motion";
import { Camera } from "../ui";

const NUM = 280; // digit size
const LINE = 300; // digit line height

/** One digit rolling up an odometer, then locking with a small settle. */
const Digit: React.FC<{ digit: number; t: number; start: number }> = ({ digit, t, start }) => {
  const k = p(t, start, 0.8, E.out);
  const pos = lerp(0, 10 + digit, k); // a full turn, then to the digit
  const settle = t > start + 0.8 ? 1 + 0.05 * Math.max(0, 1 - (t - start - 0.8) / 0.25) : 1;
  return (
    <div style={{ width: NUM * 0.6, height: LINE, overflow: "hidden", transform: `scale(${settle})`, transformOrigin: "50% 60%" }}>
      <div style={{ transform: `translateY(${-pos * LINE}px)` }}>
        {Array.from({ length: 20 }, (_, i) => (
          <div key={i} style={{ height: LINE, lineHeight: `${LINE}px`, textAlign: "center" }}>
            {i % 10}
          </div>
        ))}
      </div>
    </div>
  );
};

const LINES = [
  { text: "Native.", at: 1.1, accent: false },
  { text: "Drawn on your GPU.", at: 1.6, accent: false },
  { text: "No web view.", at: 2.1, accent: true },
];

/** 13-17.5 s: size and speed, said with one number. */
export const Light: React.FC<{ t: number }> = ({ t }) => {
  const out = p(t, 3.7, 0.7, E.inOut);
  const content = 1 - p(t, 3.7, 0.4);
  // The bar grows into the top edge of the window the next scene opens.
  const barW = lerp(640, 1460, out);
  const barX = lerp(150, 380, out);
  const barY = lerp(676, 190, out);
  const barDraw = p(t, 0.2, 0.7, E.out);

  return (
    <Camera scale={1 + 0.04 * p(t, 0, 4.5, E.drift)} origin="40% 45%">
      <div style={{ position: "absolute", left: 150, top: 300, display: "flex", alignItems: "flex-end", fontFamily: MONO, fontWeight: 500, fontSize: NUM, color: C.text, letterSpacing: -10, opacity: content }}>
        {/* the digits, a dash, and the unit */}
        <Digit digit={8} t={t} start={0} />
        <div style={{ width: NUM * 0.5, height: LINE, lineHeight: `${LINE}px`, textAlign: "center", color: C.muted, ...enter(t, 0.3, { y: 0, blur: 6, dur: 0.4 }) }}>–</div>
        <Digit digit={1} t={t} start={0.12} />
        <Digit digit={2} t={t} start={0.24} />
        <div style={{ fontSize: 110, height: LINE, lineHeight: `${LINE - 60}px`, marginLeft: 24, color: C.accent, letterSpacing: -2, ...enter(t, 0.6, { y: 20, blur: 6 }) }}>MB</div>
      </div>
      <div style={{ position: "absolute", left: 160, top: 716, opacity: content }}>
        <div style={{ fontFamily: SANS, fontWeight: 500, fontSize: 40, color: C.muted, ...enter(t, 0.7, { y: 14, blur: 4 }) }}>installer, all of it</div>
      </div>
      <div
        style={{
          position: "absolute",
          left: barX,
          top: barY,
          width: barW * (out > 0 ? 1 : barDraw),
          height: 3,
          borderRadius: 2,
          background: out > 0 ? C.border : C.accent,
        }}
      />
      <div style={{ position: "absolute", left: 1290, top: 360, fontFamily: SANS, fontWeight: 900, fontSize: 56, letterSpacing: -1.5, lineHeight: 1.25, opacity: content }}>
        {LINES.map((l, i) => {
          const next = LINES[i + 1]?.at ?? 3.0;
          const dim = i < LINES.length - 1 ? lerp(1, 0.5, p(t, next, 0.25)) : 1;
          const all = p(t, 3.0, 0.3);
          const slam = p(t, l.at, 0.35);
          return (
            <div
              key={l.text}
              style={{
                color: l.accent ? C.accent : C.text,
                opacity: p(t, l.at, 0.2) * lerp(dim, 1, all),
                transform: `translateX(${(1 - slam) * 40}px)`,
                filter: `blur(${(1 - slam) * 8}px)`,
              }}
            >
              {l.text}
            </div>
          );
        })}
      </div>
    </Camera>
  );
};
