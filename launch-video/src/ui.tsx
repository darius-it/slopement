import React from "react";
import { C, COMPOSER, MONO, READOUT, SANS, USERS } from "./constants";
import { blink, E, lerp, p, sway, typed } from "./motion";

// ---------------------------------------------------------------- backdrop

/** The page: flat colour, a dot grid drifting 24 px over the whole video, and a
 *  soft key light from the top left that rises with `light` (0..1). */
export const Backdrop: React.FC<{ time: number; light?: number }> = ({ time, light = 0.4 }) => {
  const drift = (time / 30) * 24;
  const key = 0.05 + light * 0.05;
  return (
    <div style={{ position: "absolute", inset: 0, background: C.bg }}>
      <div
        style={{
          position: "absolute",
          inset: 0,
          backgroundImage: `radial-gradient(${C.border} 1.3px, transparent 1.7px)`,
          backgroundSize: "48px 48px",
          backgroundPosition: `${drift}px ${drift}px`,
          opacity: 0.9,
        }}
      />
      <div
        style={{
          position: "absolute",
          inset: 0,
          background: `radial-gradient(ellipse 60% 55% at 28% 30%, rgba(236,235,241,${key}), transparent 70%)`,
        }}
      />
    </div>
  );
};

/** The status line: it retypes at each change, and says only what is true. */
export const Readout: React.FC<{ time: number }> = ({ time }) => {
  let i = 0;
  READOUT.forEach((r, k) => {
    if (time >= r.at) i = k;
  });
  const { at, text } = READOUT[i];
  const local = time - at;
  return (
    <div
      style={{
        position: "absolute",
        left: 48,
        bottom: 36,
        padding: "10px 18px",
        borderRadius: 12,
        background: "rgba(18,17,22,0.78)", // legible over the busiest frames too
        fontFamily: MONO,
        fontSize: 22,
        color: C.muted,
        letterSpacing: 0.4,
        whiteSpace: "pre",
      }}
    >
      <span style={{ color: C.accent }}>{"> "}</span>
      {typed(text, local, 0.1, 45)}
      <span style={{ opacity: blink(time) ? 1 : 0, color: C.accent }}>▌</span>
    </div>
  );
};

/** A slow push in on the scene, around one point. */
export const Camera: React.FC<{
  scale: number;
  origin?: string;
  rotate?: number;
  style?: React.CSSProperties;
  children: React.ReactNode;
}> = ({ scale, origin = "50% 50%", rotate = 0, style, children }) => (
  <div
    style={{
      position: "absolute",
      inset: 0,
      transform: `scale(${scale}) rotate(${rotate}deg)`,
      transformOrigin: origin,
      ...style,
    }}
  >
    {children}
  </div>
);

// -------------------------------------------------------------------- icons

export const Plus: React.FC<{ size?: number; color?: string }> = ({ size = 30, color = C.muted }) => (
  <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke={color} strokeWidth={2} strokeLinecap="round">
    <path d="M12 5v14M5 12h14" />
  </svg>
);

export const Smile: React.FC<{ size?: number; color?: string }> = ({ size = 32, color = C.muted }) => (
  <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke={color} strokeWidth={1.8} strokeLinecap="round">
    <circle cx="12" cy="12" r="9" />
    <path d="M8.5 14.2c.9 1.3 2.1 2 3.5 2s2.6-.7 3.5-2" />
    <path d="M9 9.5h.01M15 9.5h.01" strokeWidth={2.6} />
  </svg>
);

export const Send: React.FC<{ size?: number; color?: string }> = ({ size = 28, color = C.onAccent }) => (
  <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke={color} strokeWidth={2} strokeLinecap="round" strokeLinejoin="round">
    <path d="M5 12 20 5l-5 15-3-6-7-2Z" />
  </svg>
);

export const Search: React.FC<{ size?: number; color?: string }> = ({ size = 26, color = C.muted }) => (
  <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke={color} strokeWidth={2} strokeLinecap="round">
    <circle cx="11" cy="11" r="7" />
    <path d="m20 20-3.5-3.5" />
  </svg>
);

export const Star: React.FC<{ size?: number; color?: string }> = ({ size = 28, color = C.warning }) => (
  <svg width={size} height={size} viewBox="0 0 24 24" fill={color} stroke={color} strokeWidth={1.4} strokeLinejoin="round">
    <path d="m12 3 2.7 5.6 6.1.9-4.4 4.3 1 6.1L12 17l-5.4 2.9 1-6.1L3.2 9.5l6.1-.9Z" />
  </svg>
);

export const FileIcon: React.FC<{ size?: number; color?: string }> = ({ size = 28, color = C.accent }) => (
  <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke={color} strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round">
    <path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8Z" />
    <path d="M14 3v5h5" />
  </svg>
);

export const Cursor: React.FC<{ x: number; y: number; press?: number }> = ({ x, y, press = 0 }) => (
  <svg
    width={40}
    height={40}
    viewBox="0 0 24 24"
    style={{
      position: "absolute",
      left: x,
      top: y,
      transform: `scale(${1 - press * 0.12})`,
      transformOrigin: "3px 2px",
      filter: "drop-shadow(0 3px 6px rgba(0,0,0,0.45))",
    }}
  >
    <path d="M4 2.5v17l4.6-4.4 3 6.4 2.6-1.2-3-6.3H18Z" fill="#fff" stroke="#17141F" strokeWidth={1.4} strokeLinejoin="round" />
  </svg>
);

// ------------------------------------------------------------ invented GIFs

/** A flat looping character: no real GIFs, no one else's art. */
export const Art: React.FC<{ seed: number; w: number; h: number; t: number; radius?: number }> = ({
  seed,
  w,
  h,
  t,
  radius = 14,
}) => {
  const col = USERS[seed % 8];
  const col2 = USERS[(seed + 3) % 8];
  const kind = seed % 6;
  const ph = t * (1.5 + (seed % 3) * 0.35) + seed;
  const s = Math.min(w, h);
  const cx = w / 2;
  const cy = h / 2;
  let shape: React.ReactNode = null;

  if (kind === 0) {
    const b = Math.abs(Math.sin(ph * 1.6));
    const size = s * 0.3;
    shape = (
      <>
        <div style={{ position: "absolute", left: w * 0.15, right: w * 0.15, top: h * 0.82, height: 3, background: col, opacity: 0.35 }} />
        <div
          style={{
            position: "absolute",
            width: size,
            height: size,
            borderRadius: "50%",
            background: col,
            left: cx + Math.sin(ph * 0.8) * w * 0.2 - size / 2,
            top: h * 0.8 - size - b * h * 0.4,
            transform: `scale(${1.2 - 0.2 * b}, ${0.8 + 0.2 * b})`,
            transformOrigin: "50% 100%",
          }}
        />
      </>
    );
  } else if (kind === 1) {
    const size = s * 0.52;
    const blinking = ph % 3.4 < 0.16;
    const eye = (dx: number) => (
      <div
        style={{
          position: "absolute",
          width: size * 0.12,
          height: size * 0.12,
          borderRadius: "50%",
          background: C.bg,
          left: size / 2 + dx - size * 0.06,
          top: size * 0.36,
          transform: `scaleY(${blinking ? 0.12 : 1})`,
        }}
      />
    );
    shape = (
      <div
        style={{
          position: "absolute",
          width: size,
          height: size,
          borderRadius: "50%",
          background: col,
          left: cx - size / 2,
          top: cy - size / 2 + Math.sin(ph * 1.7) * h * 0.06,
          transform: `rotate(${Math.sin(ph * 0.9) * 8}deg)`,
        }}
      >
        {eye(-size * 0.2)}
        {eye(size * 0.2)}
        <div
          style={{
            position: "absolute",
            left: size * 0.3,
            width: size * 0.4,
            top: size * 0.55,
            height: size * 0.2 * (0.6 + 0.4 * Math.abs(Math.sin(ph * 1.7))),
            borderRadius: `0 0 ${size}px ${size}px`,
            background: C.bg,
          }}
        />
      </div>
    );
  } else if (kind === 2) {
    const size = s * 0.42;
    const r = 8 + (0.5 + 0.5 * Math.sin(ph * 1.4)) * 42;
    shape = (
      <div
        style={{
          position: "absolute",
          width: size,
          height: size,
          left: cx - size / 2,
          top: cy - size / 2,
          background: col,
          borderRadius: `${r}%`,
          transform: `rotate(${ph * 55}deg) scale(${0.9 + 0.1 * Math.sin(ph * 2.3)})`,
        }}
      />
    );
  } else if (kind === 3) {
    const bars = [0, 1, 2, 3, 4];
    shape = (
      <>
        {bars.map((i) => {
          const bh = s * (0.14 + 0.3 * (0.5 + 0.5 * Math.sin(ph * 2.2 + i * 1.1)));
          const bw = s * 0.1;
          return (
            <div
              key={i}
              style={{
                position: "absolute",
                width: bw,
                height: bh,
                borderRadius: bw / 2,
                background: i % 2 ? col : col2,
                left: cx + (i - 2) * bw * 1.6 - bw / 2,
                top: cy + s * 0.2 - bh,
              }}
            />
          );
        })}
      </>
    );
  } else if (kind === 4) {
    const dots = [0, 1, 2, 3, 4, 5, 6];
    shape = (
      <>
        {dots.map((i) => {
          const d = s * 0.1;
          return (
            <div
              key={i}
              style={{
                position: "absolute",
                width: d,
                height: d,
                borderRadius: "50%",
                background: i % 2 ? col : col2,
                left: cx + (i - 3) * d * 1.7 - d / 2,
                top: cy - d / 2 + Math.sin(ph * 2.4 + i * 0.7) * s * 0.18,
              }}
            />
          );
        })}
      </>
    );
  } else {
    const size = s * 0.5;
    const th = size * 0.2;
    const k = 0.9 + 0.1 * Math.sin(ph * 2);
    shape = (
      <div
        style={{
          position: "absolute",
          width: size,
          height: size,
          left: cx - size / 2,
          top: cy - size / 2,
          transform: `rotate(${ph * 70}deg) scale(${k})`,
        }}
      >
        <div style={{ position: "absolute", left: 0, right: 0, top: (size - th) / 2, height: th, borderRadius: th / 2, background: col }} />
        <div style={{ position: "absolute", top: 0, bottom: 0, left: (size - th) / 2, width: th, borderRadius: th / 2, background: col2 }} />
      </div>
    );
  }

  return (
    <div style={{ position: "relative", width: w, height: h, borderRadius: radius, overflow: "hidden", background: "#1A191F" }}>
      <div style={{ position: "absolute", inset: 0, background: col, opacity: 0.16 }} />
      {shape}
    </div>
  );
};

// ----------------------------------------------------------------- composer

export const Composer: React.FC<{
  time: number;
  text?: string;
  /** 0..1: the accent ring drawn round the GIF button. */
  ring?: number;
  /** 0..1: the GIF button pressed. */
  press?: number;
  style?: React.CSSProperties;
}> = ({ time, text = "", ring = 0, press = 0, style }) => {
  const { x, y, w, h } = COMPOSER;
  const has = text.length > 0;
  return (
    <div
      style={{
        position: "absolute",
        left: x,
        top: y,
        width: w,
        height: h,
        borderRadius: 24,
        background: C.surface,
        border: `1.5px solid ${C.border}`,
        boxShadow: "0 18px 40px -18px rgba(0,0,0,0.55)",
        fontFamily: SANS,
        ...style,
      }}
    >
      <div style={{ position: "absolute", left: 26, top: 27 }}>
        <Plus />
      </div>
      <div style={{ position: "absolute", left: 82, top: 0, bottom: 0, display: "flex", alignItems: "center", fontSize: 30, color: has ? C.text : C.faint }}>
        {has ? text : "Message #weekend"}
        {has && <span style={{ marginLeft: 3, width: 3, height: 34, background: C.accent, opacity: blink(time) ? 1 : 0 }} />}
      </div>
      <div style={{ position: "absolute", left: 1100 - 16, top: 26 }}>
        <Smile />
      </div>
      <div
        style={{
          position: "absolute",
          left: 1180 - 34,
          top: 20,
          width: 68,
          height: 44,
          borderRadius: 12,
          border: `1.5px solid ${C.borderStrong}`,
          background: press > 0 ? C.accentSubtle : "transparent",
          color: C.muted,
          fontSize: 21,
          fontWeight: 700,
          letterSpacing: 1,
          display: "flex",
          alignItems: "center",
          justifyContent: "center",
          transform: `scale(${1 - press * 0.08})`,
        }}
      >
        GIF
      </div>
      {ring > 0 && (
        <svg width={92} height={92} viewBox="0 0 92 92" style={{ position: "absolute", left: 1180 - 46, top: 42 - 46 }}>
          <rect
            x={11}
            y={21}
            width={70}
            height={50}
            rx={16}
            fill="none"
            stroke={C.accent}
            strokeWidth={3}
            strokeLinecap="round"
            pathLength={1}
            strokeDasharray={`${ring} 1`}
          />
        </svg>
      )}
      <div
        style={{
          position: "absolute",
          left: 1240 - 24,
          top: 18,
          width: 48,
          height: 48,
          borderRadius: 14,
          background: has ? C.accent : C.inset,
          display: "flex",
          alignItems: "center",
          justifyContent: "center",
        }}
      >
        <Send color={has ? C.onAccent : C.faint} />
      </div>
    </div>
  );
};

// ------------------------------------------------------------------- picker

export const PICKER = { x: 900, y: 100, w: 700, h: 564 };

/** The picker's beats, in seconds since it opened: shared by the panel and the stage. */
export const BEAT = {
  type: 1.0, // the search starts typing
  aOut: 1.68, // the first results leave
  bIn: 1.8, // the "party" results arrive
  move: 1.85, // the pointer sets off for the chosen tile
  hover: 2.5,
  press: 2.9,
  fly: 3.1, // the chosen tile leaves the grid for the chat
  flyDur: 0.5,
};
const TILE = { w: 212, h: 128, gap: 12, top: 236 };
export const SET_A = [0, 1, 2, 3, 4, 5, 6, 7, 8];
export const SET_B = [3, 8, 11, 14, 17, 20, 23, 26, 29]; // the "party" results
export const CHOSEN = 4; // the tile pressed in SET_B

/** The centre of tile i, in the page. */
export function tileCenter(i: number): { x: number; y: number } {
  const col = i % 3;
  const row = Math.floor(i / 3);
  return {
    x: PICKER.x + 20 + col * (TILE.w + TILE.gap) + TILE.w / 2,
    y: TILE.top + row * (TILE.h + TILE.gap) + TILE.h / 2,
  };
}
export const TILE_SIZE = { w: TILE.w, h: TILE.h };

/** The picker, on its own clock `r` (seconds since it opened). The parent owns the
 *  panel's opening and closing, the pointer and the flight of the chosen tile. */
export const Picker: React.FC<{ r: number; time: number }> = ({ r, time }) => {
  const query = typed("party", r, BEAT.type, 7);
  const setA = r < BEAT.bIn + 0.05;
  const hover = p(r, BEAT.hover, 0.2) * (1 - p(r, BEAT.press, 0.1));
  const press = p(r, BEAT.press, 0.1);
  return (
    <div
      style={{
        position: "absolute",
        left: PICKER.x,
        top: PICKER.y,
        width: PICKER.w,
        height: PICKER.h,
        borderRadius: 22,
        background: C.surface,
        border: `1.5px solid ${C.border}`,
        boxShadow: "0 28px 64px -20px rgba(0,0,0,0.65), 0 2px 4px rgba(0,0,0,0.3)",
        fontFamily: SANS,
      }}
    >
      <div style={{ position: "absolute", left: 20, top: 20, display: "flex", gap: 10 }}>
        {["GIFs", "Stickers", "Emoji"].map((name, i) => (
          <div
            key={name}
            style={{
              height: 44,
              padding: "0 22px",
              borderRadius: 12,
              display: "flex",
              alignItems: "center",
              fontSize: 24,
              fontWeight: 700,
              background: i === 0 ? C.accentSubtle : "transparent",
              color: i === 0 ? C.accent : C.muted,
            }}
          >
            {name}
          </div>
        ))}
      </div>
      <div
        style={{
          position: "absolute",
          left: 20,
          right: 20,
          top: 76,
          height: 48,
          borderRadius: 12,
          background: C.inset,
          border: `1.5px solid ${query ? C.borderStrong : C.border}`,
          display: "flex",
          alignItems: "center",
          gap: 12,
          padding: "0 16px",
          fontSize: 24,
          color: query ? C.text : C.faint,
        }}
      >
        <Search />
        {query || "Search GIFs"}
        {r > BEAT.type - 0.1 && r < BEAT.aOut && <span style={{ width: 2.5, height: 28, background: C.accent, opacity: blink(time) ? 1 : 0 }} />}
      </div>
      {SET_A.map((seedA, i) => {
        const set = setA ? seedA : SET_B[i];
        const start = setA ? 0.1 + diag(i) * 0.045 : BEAT.bIn + diag(i) * 0.045;
        const k = setA ? p(r, start, 0.4) * (1 - p(r, BEAT.aOut, 0.16, E.smooth)) : p(r, start, 0.4);
        const center = tileCenter(i);
        const chosen = !setA && i === CHOSEN;
        const lift = chosen ? 1 + hover * 0.04 - press * 0.07 : 1;
        const gone = chosen && r >= BEAT.fly;
        return (
          <div
            key={`${setA ? "a" : "b"}${i}`}
            style={{
              position: "absolute",
              left: center.x - PICKER.x - TILE.w / 2,
              top: center.y - PICKER.y - TILE.h / 2,
              opacity: gone ? 0 : k,
              transform: `scale(${lerp(0.9, 1, k) * lift})`,
              filter: `blur(${(1 - k) * 6}px)`,
              outline: chosen && hover > 0 ? `3px solid ${C.accent}` : "none",
              borderRadius: 14,
            }}
          >
            <Art seed={set} w={TILE.w} h={TILE.h} t={time} />
          </div>
        );
      })}
    </div>
  );
};

function diag(i: number): number {
  return (i % 3) + Math.floor(i / 3);
}

export { sway };
