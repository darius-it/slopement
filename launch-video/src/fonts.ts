import { continueRender, delayRender, staticFile } from "remotion";
import { loadFont as loadMono } from "@remotion/google-fonts/JetBrainsMono";

// JetBrains Mono comes from Google Fonts; Satoshi is bundled in public/fonts.
loadMono("normal", { weights: ["400", "500"], subsets: ["latin"] });

const handle = delayRender("Loading Satoshi");
Promise.all(
  [400, 500, 700, 900].map((w) =>
    new FontFace("Satoshi", `url(${staticFile(`fonts/satoshi-${w}.woff2`)}) format("woff2")`, {
      weight: String(w),
    })
      .load()
      .then((f) => document.fonts.add(f)),
  ),
)
  .then(() => continueRender(handle))
  .catch((e) => {
    // Render without it rather than hang: the fallback is system-ui.
    console.error("Satoshi failed to load", e);
    continueRender(handle);
  });
