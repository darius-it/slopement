import React from "react";
import { C, SANS } from "../constants";
import { E, leave, lerp, p, sp } from "../motion";
import { Art, Camera } from "../ui";
import { WINDOW_GIF } from "./Design";

const COLS = 6;
const ROWS = 4;
const TW = 1920 / COLS;
const TH = 1080 / ROWS;
const ORIGIN = WINDOW_GIF;
const GATHER = { x: 960, y: 245 }; // where the close's logo forms

/** 22.5-26 s: the picker's energy fills the frame, holds still, and gathers into the mark. */
export const Wall: React.FC<{ t: number }> = ({ t }) => {
  const cells = Array.from({ length: COLS * ROWS }, (_, i) => {
    const col = i % COLS;
    const row = Math.floor(i / COLS);
    const cx = col * TW + TW / 2;
    const cy = row * TH + TH / 2;
    return { i, cx, cy, dist: Math.hypot(cx - ORIGIN.x, cy - ORIGIN.y) };
  });
  const order = [...cells].sort((a, b) => a.dist - b.dist).map((c) => c.i);
  const collapse = p(t, 2.7, 0.55, E.inOut);
  // The art holds still through the breath, so the stillness reads.
  const artT = t < 2.2 ? t : 2.2;

  return (
    <Camera scale={lerp(1.15, 1, p(t, 0, 1.2))} origin={`${ORIGIN.x}px ${ORIGIN.y}px`}>
      {cells.map((c) => {
        const rank = order.indexOf(c.i);
        const k = sp(t, rank * 0.025, "bounce");
        const x = lerp(ORIGIN.x, c.cx, k);
        const y = lerp(ORIGIN.y, c.cy, k);
        const gx = lerp(x, GATHER.x, collapse);
        const gy = lerp(y, GATHER.y, collapse);
        const s = lerp(0.2, 1, k) * lerp(1, 0.08, collapse);
        return (
          <div
            key={c.i}
            style={{
              position: "absolute",
              left: gx - (TW - 8) / 2,
              top: gy - (TH - 8) / 2,
              opacity: Math.min(1, k * 4) * (1 - p(t, 3.2, 0.2)),
              transform: `scale(${s})`,
            }}
          >
            <Art seed={c.i * 5 + 3} w={TW - 8} h={TH - 8} t={artT + 8} radius={10} />
          </div>
        );
      })}

      <div
        style={{
          position: "absolute",
          left: 960 - 650,
          top: 540 - 150,
          width: 1300,
          height: 300,
          borderRadius: 36,
          background: C.bg,
          border: `1.5px solid ${C.border}`,
          boxShadow: "0 40px 100px -30px rgba(0,0,0,0.9)",
          display: "flex",
          alignItems: "center",
          justifyContent: "center",
          fontFamily: SANS,
          fontWeight: 900,
          fontSize: 124,
          letterSpacing: -4,
          color: C.text,
          ...(t < 2.6
            ? { opacity: p(t, 0.9, 0.12), transform: `scale(${lerp(1.15, 1, sp(t, 0.9))})`, transformOrigin: "50% 50%" }
            : leave(t, 2.6, 0.25)),
        }}
      >
        Chat like it's <span style={{ color: C.accent, marginLeft: 28 }}>now.</span>
      </div>
    </Camera>
  );
};
