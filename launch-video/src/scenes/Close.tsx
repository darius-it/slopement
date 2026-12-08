import React from "react";
import { Img, staticFile } from "remotion";
import { C, MONO, SANS } from "../constants";
import { E, enter, lerp, p, typed } from "../motion";
import { Camera } from "../ui";

/** 26-30 s: the mark, the ask, the address. It ends on a held frame. */
export const Close: React.FC<{ t: number }> = ({ t }) => {
  const press = p(t, 2.2, 0.1) * (1 - p(t, 2.32, 0.15));
  const form = p(t, 0, 0.5, E.out);
  return (
    <Camera scale={1 + 0.02 * p(t, 0, 4, E.drift)}>
      <div style={{ position: "absolute", left: 0, right: 0, top: 150, display: "flex", flexDirection: "column", alignItems: "center", fontFamily: SANS }}>
        <Img
          src={staticFile("logo-dark.svg")}
          style={{
            width: 190,
            height: 190,
            opacity: p(t, 0, 0.3),
            transform: `scale(${lerp(0.9, 1, form)})`,
            filter: `blur(${(1 - form) * 8}px)`,
          }}
        />
        <div style={{ marginTop: 14, fontWeight: 900, fontSize: 130, letterSpacing: -4, color: C.text, ...enter(t, 0.35, { y: 30, blur: 10 }) }}>slopement</div>
        <div
          style={{
            marginTop: 54,
            height: 100,
            padding: "0 62px",
            borderRadius: 26,
            background: C.accent,
            color: C.onAccent,
            fontWeight: 700,
            fontSize: 42,
            display: "flex",
            alignItems: "center",
            ...enter(t, 0.7, { y: 20, blur: 8, scale: 0.94 }),
            transform: `scale(${lerp(0.94, 1, p(t, 0.7, 0.5)) * (1 - press * 0.03)})`,
          }}
        >
          Try the alpha
        </div>
        <div style={{ marginTop: 52, fontFamily: MONO, fontSize: 38, color: C.text, height: 50, opacity: p(t, 1.0, 0.1) }}>
          {typed("github.com/darius-it/slopement", t, 1.0, 45)}
        </div>
        <div style={{ marginTop: 22, fontSize: 28, color: C.muted, ...enter(t, 1.9, { y: 10, blur: 3 }) }}>A Matrix client for macOS, Windows and Linux</div>
      </div>
    </Camera>
  );
};
