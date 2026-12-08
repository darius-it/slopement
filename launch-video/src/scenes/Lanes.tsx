import React from "react";
import { C, MONO, SANS } from "../constants";
import { E, enter, leave, lerp, p, sp } from "../motion";
import { Art, Camera, FileIcon, Star } from "../ui";

const TILE = { w: 240, h: 180, gap: 16 };
const LANES = [
  { speed: 90, y: -2 },
  { speed: -70, y: -1 },
  { speed: 110, y: 0 },
  { speed: -80, y: 1 },
  { speed: 100, y: 2 },
];

const CARD = { x: 460, y: 340, w: 1000, h: 400 };
const CHIPS = [
  { name: "Reactions", x: CARD.x + 48, w: 220 },
  { name: "Cats", x: CARD.x + 48 + 236, w: 140 },
  { name: "Friday", x: CARD.x + 48 + 236 + 156, w: 160 },
];
const CHIP_Y = CARD.y + 276;

// Where the tiles of the imported favorites land: a ring around the card.
const BURST = [
  [150, 120], [420, 90], [700, 70], [1000, 70], [1280, 90], [1560, 120],
  [110, 450], [1810, 450], [150, 860], [560, 900], [1360, 900], [1740, 840],
];

/** 8-13 s: favorites in counter-scrolling lanes, folders, and Discord's import. */
export const Lanes: React.FC<{ t: number }> = ({ t }) => {
  const rush = Math.max(0, t - 3.9);
  const blur = p(t, 3.9, 1.1) * 7;
  const enterX = (1 - p(t, 0, 0.9)) * 320; // arrives from the right: the stage left that way
  const pan = (t / 5) * -40;

  // The headline, swapped at 2.6.
  const swap = p(t, 2.6, 0.4, E.inOut);

  // The favorited tile: it pops a star, then drops into the first folder.
  const hero = { x: 1420, y: 150, w: 240, h: 180 };
  const chip1 = { x: CHIPS[0].x + 110, y: CHIP_Y + 28 };
  const fly = p(t, 1.4, 0.55, E.inOut);
  const hx = lerp(hero.x + hero.w / 2, chip1.x, fly);
  const hy = lerp(hero.y + hero.h / 2, chip1.y, fly) - Math.sin(Math.PI * fly) * 80;
  const hs = lerp(1, 0.18, fly);
  const bump = 1 + 0.06 * Math.sin(Math.PI * p(t, 1.9, 0.3));

  return (
    <Camera scale={1} style={{ transform: `translateX(${pan}px)` }}>
      <div style={{ position: "absolute", inset: 0, transform: `translateX(${enterX}px)`, filter: `blur(${blur}px)` }}>
        <div style={{ position: "absolute", left: -400, top: 540 - 90, width: 2800, transform: "rotate(-6deg) scale(1.1)", transformOrigin: "50% 90px" }}>
          {LANES.map((lane, li) => {
            const period = TILE.w + TILE.gap;
            const travel = lane.speed * (t + (rush * rush * 2.5) / 2.2 * (lane.speed > 0 ? 5 : 5));
            const dir = lane.speed > 0 ? 1 : -1;
            const off = (((Math.abs(travel) * dir) % period) + period) % period;
            return (
              <div key={li} style={{ position: "absolute", left: 0, top: lane.y * (TILE.h + TILE.gap), height: TILE.h, width: 2800, opacity: 0.55 }}>
                {Array.from({ length: 13 }, (_, j) => (
                  <div key={j} style={{ position: "absolute", left: j * period - off - period, top: 0 }}>
                    <Art seed={li * 5 + j * 3 + 1} w={TILE.w} h={TILE.h} t={t + 8} />
                  </div>
                ))}
              </div>
            );
          })}
        </div>

        {/* Imported favorites land around the card */}
        {BURST.map(([bx, by], i) => {
          const k = sp(t, 3.3 + i * 0.06, "bounce");
          const w = 220;
          const h = 165;
          return (
            <div
              key={i}
              style={{
                position: "absolute",
                left: lerp(960, bx, k) - w / 2,
                top: lerp(500, by, k) - h / 2,
                opacity: Math.min(1, k * 3),
                transform: `scale(${lerp(0.25, 1, k)})`,
                boxShadow: "0 18px 40px -20px rgba(0,0,0,0.7)",
                borderRadius: 14,
              }}
            >
              <Art seed={i * 7 + 2} w={w} h={h} t={t + 8} />
            </div>
          );
        })}

        {/* The card */}
        <div
          style={{
            position: "absolute",
            left: CARD.x,
            top: CARD.y,
            width: CARD.w,
            height: CARD.h,
            borderRadius: 28,
            background: C.bg,
            border: `1.5px solid ${C.border}`,
            boxShadow: "0 30px 70px -24px rgba(0,0,0,0.8)",
            fontFamily: SANS,
            ...enter(t, 0.5, { y: 24, blur: 8, scale: 0.95 }),
          }}
        >
          <div style={{ position: "absolute", left: 48, top: 48, width: CARD.w - 96, height: 110, overflow: "hidden" }}>
            <div
              style={{
                fontWeight: 900,
                fontSize: 72,
                letterSpacing: -2,
                lineHeight: "110px",
                color: C.text,
                transform: `translateY(${-swap * 120}px)`,
                opacity: 1 - swap,
                filter: `blur(${swap * 8}px)`,
                whiteSpace: "nowrap",
              }}
            >
              Keep your <span style={{ color: C.accent }}>favorites.</span>
            </div>
            <div
              style={{
                position: "absolute",
                left: 0,
                top: 0,
                fontWeight: 900,
                fontSize: 72,
                letterSpacing: -2,
                lineHeight: "110px",
                color: C.text,
                transform: `translateY(${(1 - swap) * 120}px)`,
                opacity: swap,
                filter: `blur(${(1 - swap) * 8}px)`,
                whiteSpace: "nowrap",
              }}
            >
              Bring them from <span style={{ color: C.accent }}>Discord.</span>
            </div>
          </div>
          <div style={{ position: "absolute", left: 48, top: 176, fontFamily: MONO, fontSize: 24, color: C.muted, opacity: 1 - swap }}>
            search · favorites · folders
          </div>
        </div>

        {/* Folder chips, then the file that replaces them */}
        {CHIPS.map((chip, i) => {
          const showAt = i === 0 ? 0.9 : 1.9 + (i - 1) * 0.15;
          return (
            <div
              key={chip.name}
              style={{
                position: "absolute",
                left: chip.x,
                top: CHIP_Y,
                width: chip.w,
                height: 56,
                borderRadius: 16,
                border: `1.5px solid ${i === 0 && t > 1.9 ? C.accent : C.borderStrong}`,
                background: i === 0 && t > 1.9 ? C.accentSubtle : C.surface,
                color: i === 0 && t > 1.9 ? C.accent : C.muted,
                fontFamily: SANS,
                fontWeight: 700,
                fontSize: 26,
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
                gap: 10,
                transform: `scale(${i === 0 ? bump : 1})`,
                ...(t < 2.6 ? enter(t, showAt, { y: 14, blur: 4, dur: 0.35 }) : leave(t, 2.6, 0.25)),
              }}
            >
              {i === 0 && t > 1.9 && <Star size={22} />}
              {chip.name}
            </div>
          );
        })}
        <div
          style={{
            position: "absolute",
            left: CHIPS[0].x,
            top: CHIP_Y,
            height: 56,
            padding: "0 22px",
            borderRadius: 16,
            border: `1.5px solid ${C.accent}`,
            background: C.accentSubtle,
            color: C.text,
            fontFamily: MONO,
            fontSize: 24,
            display: "flex",
            alignItems: "center",
            gap: 12,
            ...(t >= 3.0
              ? {
                  opacity: p(t, 3.0, 0.2),
                  transform: `translateY(${(1 - sp(t, 3.0)) * -70}px)`,
                }
              : { opacity: 0 }),
          }}
        >
          <FileIcon size={26} />
          discord-favorites.json
        </div>

        {/* The tile being favorited */}
        {t > 0.8 && t < 1.95 && (
          <div
            style={{
              position: "absolute",
              left: hx - hero.w / 2,
              top: hy - hero.h / 2,
              transform: `scale(${hs})`,
              opacity: (1 - p(t, 1.85, 0.1)) * p(t, 0.8, 0.3),
            }}
          >
            <Art seed={11} w={hero.w} h={hero.h} t={t + 8} />
            <div style={{ position: "absolute", right: 12, top: 12, transform: `scale(${sp(t, 1.0, "bounce")})`, opacity: 1 - fly }}>
              <Star size={40} />
            </div>
          </div>
        )}
      </div>
    </Camera>
  );
};
