import React from "react";
import { C, COMPOSER, GIF_BUTTON, MONO, SANS } from "../constants";
import { E, enter, leave, lerp, p, typed } from "../motion";
import {
  Art,
  BEAT,
  CHOSEN,
  Camera,
  Composer,
  Cursor,
  PICKER,
  Picker,
  SET_B,
  TILE_SIZE,
  tileCenter,
} from "../ui";

const TEXT = "ok but imagine a gif here";
const OPEN = 3.5; // the picker opens (seconds)
const SENT_BOX = { cx: 1420, cy: 587, w: 360, h: 270 };

/** 0-8 s: the missing button, then the picker. One continuous stage so the
 *  composer never moves between the two. */
export const Stage: React.FC<{ t: number }> = ({ t }) => {
  const r = t - OPEN;

  // Camera: a push toward the GIF button, then a pull back as the picker opens.
  const scale =
    t < OPEN
      ? 1 + 0.03 * p(t, 0, OPEN, E.drift)
      : t < 5
        ? lerp(1.03, 1, p(t, OPEN, 1.5))
        : 1 + 0.02 * p(t, 5, 3, E.drift);

  // The composer's text: typed, then deleted, then the GIF button is found.
  const typedAll = typed(TEXT, t, 0.2, 30);
  const text = t < 2.3 ? typedAll : TEXT.slice(0, Math.round(TEXT.length * (1 - p(t, 2.3, 0.4, E.inOut))));
  const ring = p(t, 2.8, 0.35);
  const press = p(t, 3.2, 0.1) * (1 - p(t, 3.4, 0.12));

  // The page leaves to the left at the end, carrying its motion into the lanes.
  const out = p(t, 7.7, 0.3, E.smooth);

  // The picker's panel: opens from the button, closes into it.
  const open = p(r, 0, 0.25);
  const close = p(r, BEAT.fly, 0.15, E.smooth);
  const panelOpacity = open * (1 - close);
  const panelScale = lerp(0.97, 1, open) * lerp(1, 0.97, close);

  // The pointer.
  const cur0 = { x: 1180, y: 620 };
  const tile = tileCenter(CHOSEN);
  const mv = p(r, BEAT.move, 0.65, E.inOut);
  const cx = lerp(cur0.x, tile.x + 14, mv);
  const cy = lerp(cur0.y, tile.y + 12, mv);
  const cursorOpacity = p(r, BEAT.move - 0.05, 0.15) * (1 - p(r, BEAT.fly + 0.05, 0.2));

  // The chosen tile's flight into the chat, along an arc.
  const k = p(r, BEAT.fly, BEAT.flyDur, E.inOut);
  const fx = lerp(tile.x, SENT_BOX.cx, k);
  const fy = lerp(tile.y, SENT_BOX.cy, k) - Math.sin(Math.PI * k) * 70;
  const fw = lerp(TILE_SIZE.w, SENT_BOX.w, k);
  const fh = lerp(TILE_SIZE.h, SENT_BOX.h, k);
  const landed = r >= BEAT.fly + BEAT.flyDur;

  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        transform: `translateX(${-out * 90}px)`,
        opacity: 1 - out,
        filter: `blur(${out * 6}px)`,
      }}
    >
      <Camera scale={scale} origin={`${GIF_BUTTON.x}px ${GIF_BUTTON.y}px`}>
        {/* Hook headline */}
        <div
          style={{
            position: "absolute",
            left: COMPOSER.x,
            top: 250,
            fontFamily: SANS,
            fontWeight: 900,
            fontSize: 88,
            letterSpacing: -2,
            color: C.text,
            display: "flex",
            gap: 24,
            ...(t > 3.2 ? leave(t, 3.2, 0.3) : {}),
          }}
        >
          {["Still", "pasting", "GIF", "links?"].map((w, i) => (
            <span key={w} style={{ ...enter(t, 0.7 + i * 0.09, { y: 32, blur: 10 }), color: w === "GIF" ? C.accent : C.text }}>
              {w}
            </span>
          ))}
        </div>

        <Composer
          time={t}
          text={text}
          ring={ring * (1 - p(t, 3.5, 0.2))}
          press={press}
          style={enter(t, 0, { y: 0, scale: 1.04, blur: 6, dur: 0.5 })}
        />

        {/* Reveal headline */}
        {r > 0 && (
          <div style={{ position: "absolute", left: COMPOSER.x, top: 290, fontFamily: SANS, fontWeight: 900, fontSize: 104, lineHeight: 1.04, letterSpacing: -3 }}>
            {["A GIF", "picker.", "Built in."].map((line, i) => (
              <div key={line} style={{ ...enter(r, 0.3 + i * 0.17, { y: 36, blur: 10 }), color: i === 2 ? C.accent : C.text }}>
                {line}
              </div>
            ))}
            <div style={{ ...enter(r, 1.0, { y: 14, blur: 4 }), marginTop: 22, fontFamily: MONO, fontWeight: 400, fontSize: 24, letterSpacing: 0, color: C.muted, lineHeight: 1.4 }}>
              GIF search uses your own
              <br />
              KLIPY API key
            </div>
          </div>
        )}

        {/* The picker */}
        {r > 0 && panelOpacity > 0.001 && (
          <div
            style={{
              position: "absolute",
              inset: 0,
              opacity: panelOpacity,
              transform: `translateY(${(1 - open) * 12}px) scale(${panelScale})`,
              transformOrigin: `${GIF_BUTTON.x}px ${PICKER.y + PICKER.h}px`,
            }}
          >
            <Picker r={r} time={t} />
          </div>
        )}

        {/* The tile on its way, and then the message it becomes */}
        {r >= BEAT.fly && (
          <div style={{ position: "absolute", left: (landed ? SENT_BOX.cx : fx) - (landed ? SENT_BOX.w : fw) / 2, top: (landed ? SENT_BOX.cy : fy) - (landed ? SENT_BOX.h : fh) / 2 }}>
            <Art seed={SET_B[CHOSEN]} w={landed ? SENT_BOX.w : fw} h={landed ? SENT_BOX.h : fh} t={t} radius={lerp(14, 20, k)} />
          </div>
        )}
        {landed && (
          <div style={{ position: "absolute", left: SENT_BOX.cx - SENT_BOX.w / 2 - 84, top: SENT_BOX.cy + SENT_BOX.h / 2 - 26, width: 70, textAlign: "right", fontFamily: MONO, fontSize: 18, color: C.faint, ...enter(r, BEAT.fly + BEAT.flyDur, { y: 6, blur: 2, dur: 0.3 }) }}>
            20:41
          </div>
        )}

        {cursorOpacity > 0.001 && (
          <div style={{ opacity: cursorOpacity }}>
            <Cursor x={cx} y={cy} press={r > BEAT.press ? p(r, BEAT.press, 0.1) * (1 - p(r, BEAT.press + 0.12, 0.1)) : 0} />
          </div>
        )}
      </Camera>
    </div>
  );
};
