import React from "react";
import { C, LIGHT, MONO, SANS, USERS } from "../constants";
import { E, enter, lerp, p } from "../motion";
import { Smile, Star } from "../ui";

export const WINDOW = { x: 380, y: 190, w: 1460, h: 780 };
/** Where the window's GIF button is: the next scene bursts from here. */
export const WINDOW_GIF = { x: WINDOW.x + WINDOW.w - 150, y: WINDOW.y + WINDOW.h - 52 };

type Theme = typeof LIGHT;
const DARK: Theme = { bg: C.bg, subtle: C.subtle, inset: C.inset, surface: C.surface, border: C.border, text: C.text, muted: C.muted, accent: C.accent, accentSubtle: C.accentSubtle, onAccent: C.onAccent };

const ROOMS = [
  { name: "weekend", preview: "Kai: me. also the good snacks", color: 5 },
  { name: "Mira", preview: "the rail spacing is in", color: 6 },
  { name: "Lisbon trip", preview: "flights booked", color: 3 },
  { name: "Design crit", preview: "see you thursday", color: 1 },
  { name: "Sam", preview: "who's up for lunch", color: 4 },
];

/** The app, redrawn from its own layout, in either theme. */
const AppWindow: React.FC<{ th: Theme; t: number }> = ({ th, t }) => {
  const rail = enter(t, 0.3, { y: 16, blur: 6 });
  const list = enter(t, 0.42, { y: 16, blur: 6 });
  const line = enter(t, 0.54, { y: 16, blur: 6 });
  const newMsg = p(t, 1.8, 0.4);
  const pill = p(t, 2.4, 0.3);
  return (
    <div style={{ position: "absolute", inset: 0, background: th.bg, borderRadius: 22, overflow: "hidden", display: "flex", fontFamily: SANS, border: `1.5px solid ${th.border}` }}>
      <div style={{ width: 84, background: th.subtle, borderRight: `1.5px solid ${th.border}`, padding: "28px 0", display: "flex", flexDirection: "column", alignItems: "center", gap: 18, ...rail }}>
        <div style={{ width: 52, height: 52, borderRadius: 16, background: th.accent, display: "flex", alignItems: "center", justifyContent: "center" }}>
          <div style={{ width: 22, height: 22, borderRadius: "50%", border: `3px solid ${th.onAccent}` }} />
        </div>
        {[0, 1, 2].map((i) => (
          <div key={i} style={{ width: 52, height: 52, borderRadius: 16, background: USERS[(i * 3 + 1) % 8], opacity: th === DARK ? 0.35 : 0.5 }} />
        ))}
      </div>
      <div style={{ width: 340, background: th.subtle, borderRight: `1.5px solid ${th.border}`, padding: "26px 16px", ...list }}>
        <div style={{ fontSize: 34, fontWeight: 900, color: th.text, padding: "0 10px 18px", letterSpacing: -0.5 }}>Chats</div>
        {ROOMS.map((r, i) => (
          <div key={r.name} style={{ display: "flex", gap: 16, alignItems: "center", padding: "14px 10px", borderRadius: 14, background: i === 0 ? th.accentSubtle : "transparent" }}>
            <div style={{ width: 52, height: 52, borderRadius: 16, background: USERS[r.color], opacity: th === DARK ? 0.55 : 0.75, flexShrink: 0 }} />
            <div style={{ minWidth: 0 }}>
              <div style={{ fontSize: 25, fontWeight: 700, color: i === 0 ? th.accent : th.text }}>{r.name}</div>
              <div style={{ fontSize: 21, color: th.muted, whiteSpace: "nowrap", overflow: "hidden", textOverflow: "ellipsis" }}>{r.preview}</div>
            </div>
          </div>
        ))}
      </div>
      <div style={{ flex: 1, position: "relative", ...line }}>
        <div style={{ height: 76, borderBottom: `1.5px solid ${th.border}`, display: "flex", alignItems: "center", padding: "0 30px", fontSize: 30, fontWeight: 900, color: th.text }}>
          <span style={{ color: th.muted, marginRight: 8 }}>#</span>weekend
        </div>
        <div style={{ padding: "26px 30px", display: "flex", flexDirection: "column", gap: 26 }}>
          {[
            { who: "Mira", c: 6, text: "who's bringing the speaker?" },
            { who: "Sam", c: 4, text: "i can, if someone carries the table" },
          ].map((m) => (
            <div key={m.who} style={{ display: "flex", gap: 16 }}>
              <div style={{ width: 52, height: 52, borderRadius: "50%", background: USERS[m.c], opacity: th === DARK ? 0.6 : 0.8, flexShrink: 0 }} />
              <div>
                <div style={{ fontSize: 24, fontWeight: 700, color: th === DARK ? USERS[m.c] : th.text }}>
                  {m.who} <span style={{ fontFamily: MONO, fontSize: 17, fontWeight: 400, color: th.muted }}>20:3{m.who === "Mira" ? 6 : 8}</span>
                </div>
                <div style={{ fontSize: 26, color: th.text, marginTop: 2 }}>{m.text}</div>
              </div>
            </div>
          ))}
          <div style={{ display: "flex", gap: 16, opacity: newMsg, transform: `translateY(${(1 - newMsg) * 8}px)` }}>
            <div style={{ width: 52, height: 52, borderRadius: "50%", background: USERS[5], opacity: th === DARK ? 0.6 : 0.8, flexShrink: 0 }} />
            <div>
              <div style={{ fontSize: 24, fontWeight: 700, color: th === DARK ? USERS[5] : th.text }}>
                Kai <span style={{ fontFamily: MONO, fontSize: 17, fontWeight: 400, color: th.muted }}>20:41</span>
              </div>
              <div style={{ fontSize: 26, color: th.text, marginTop: 2 }}>me. also the good snacks</div>
              <div style={{ marginTop: 10, display: "inline-flex", alignItems: "center", gap: 8, height: 38, padding: "0 14px", borderRadius: 19, background: th.accentSubtle, color: th.accent, fontSize: 22, fontWeight: 700, transform: `scale(${pill})`, opacity: pill, transformOrigin: "0 50%" }}>
                <Star size={20} color={th.accent} /> 2
              </div>
            </div>
          </div>
        </div>
        <div style={{ position: "absolute", left: 28, right: 28, bottom: 24, height: 72, borderRadius: 20, background: th.inset, border: `1.5px solid ${th.border}`, display: "flex", alignItems: "center", padding: "0 22px", fontSize: 26, color: th.muted }}>
          <span style={{ flex: 1 }}>Message #weekend</span>
          <Smile size={30} color={th.muted} />
          <div style={{ marginLeft: 18, height: 40, padding: "0 14px", borderRadius: 11, border: `1.5px solid ${th.border}`, fontSize: 19, fontWeight: 700, display: "flex", alignItems: "center", letterSpacing: 1 }}>GIF</div>
        </div>
      </div>
    </div>
  );
};

const CALLOUTS = [
  { text: "Chats and communities", at: 0.9, y: 330 },
  { text: "Replies, reactions, polls", at: 1.4, y: 560 },
  { text: "Light and dark", at: 3.2, y: 790 },
];

/** 17.5-22.5 s: the whole app, quiet, in both themes. */
export const Design: React.FC<{ t: number }> = ({ t }) => {
  const unfold = p(t, 0, 0.8, E.out);
  const wipe = p(t, 3.2, 0.6, E.inOut) - p(t, 4.2, 0.6, E.inOut); // 0 dark, 1 light, 0 again
  const toLight = p(t, 3.2, 0.6, E.inOut);
  const back = p(t, 4.2, 0.6, E.inOut);
  // A diagonal edge sweeping across: light enters from the left, leaves to the right.
  const edgeIn = lerp(-25, 125, toLight);
  const edgeOut = lerp(-25, 125, back);
  const clip = back > 0
    ? `polygon(${edgeOut}% 0, 100% 0, 100% 100%, ${edgeOut - 20}% 100%)`
    : `polygon(0 0, ${edgeIn}% 0, ${edgeIn - 20}% 100%, 0 100%)`;
  void wipe;
  const tilt = lerp(-8, -3, p(t, 0, 5, E.drift));
  const drift = lerp(0, -30, p(t, 0, 5, E.drift));
  const dive = p(t, 4.55, 0.45, E.inOut);

  return (
    <div style={{ position: "absolute", inset: 0, opacity: 1 - p(t, 4.7, 0.3), transform: `scale(${lerp(1, 1.5, dive)})`, transformOrigin: `${WINDOW_GIF.x}px ${WINDOW_GIF.y}px` }}>
      <div style={{ position: "absolute", left: 64, top: 52, fontFamily: SANS, fontWeight: 900, fontSize: 80, letterSpacing: -2.5, color: C.text, ...enter(t, 0.2, { y: 30, blur: 10 }) }}>
        Quiet by <span style={{ color: C.accent }}>design.</span>
      </div>

      <div style={{ position: "absolute", left: WINDOW.x, top: WINDOW.y, width: WINDOW.w, height: WINDOW.h, perspective: 2600, transform: `translateX(${drift}px)` }}>
        <div
          style={{
            position: "absolute",
            inset: 0,
            transform: `rotateY(${tilt}deg)`,
            transformOrigin: "50% 50%",
            clipPath: `inset(0 0 ${(1 - unfold) * 100}% 0 round 22px)`,
            boxShadow: "0 40px 90px -30px rgba(0,0,0,0.85)",
            borderRadius: 22,
          }}
        >
          <AppWindow th={DARK} t={t} />
          {toLight > 0 && (
            <div style={{ position: "absolute", inset: 0, clipPath: clip }}>
              <AppWindow th={LIGHT} t={t} />
            </div>
          )}
        </div>
      </div>

      {CALLOUTS.map((c) => {
        const draw = p(t, c.at, 0.35, E.out);
        return (
          <div key={c.text} style={{ position: "absolute", left: 64, top: c.y, width: 316, fontFamily: SANS }}>
            <div style={{ fontSize: 28, fontWeight: 500, color: C.text, opacity: p(t, c.at + 0.2, 0.3), transform: `translateX(${(1 - p(t, c.at + 0.2, 0.3)) * -12}px)` }}>{c.text}</div>
            <div style={{ marginTop: 12, height: 2, width: 300 * draw, background: C.accent, opacity: 0.8, borderRadius: 1 }} />
            <div style={{ position: "absolute", left: 300 * draw - 4, top: 49, width: 8, height: 8, borderRadius: 4, background: C.accent, opacity: draw }} />
          </div>
        );
      })}
    </div>
  );
};
