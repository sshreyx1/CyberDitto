import fs from "node:fs/promises";
import path from "node:path";
import { ImageResponse } from "next/og";

// Open Graph cards, rendered at build time with next/og. Colours are sRGB
// approximations of the dark theme tokens in packages/ui (the renderer does
// not understand OKLCH). No logos and no third-party marks.

export const OG_SIZE = { width: 1200, height: 630 };
export const OG_CONTENT_TYPE = "image/png";

const C = {
  bg: "#0e0e11",
  surface: "#16171a",
  line: "rgba(255,255,255,0.09)",
  lineStrong: "rgba(255,255,255,0.16)",
  fg: "#eeeff2",
  muted: "#b9bcc3",
  subtle: "#9a9ea7",
  accent: "#8e95f2",
};

const FONT_DIR = path.join(process.cwd(), "node_modules", "geist", "dist", "fonts");

async function fonts() {
  const [regular, semibold, mono] = await Promise.all([
    fs.readFile(path.join(FONT_DIR, "geist-sans", "Geist-Regular.ttf")),
    fs.readFile(path.join(FONT_DIR, "geist-sans", "Geist-SemiBold.ttf")),
    fs.readFile(path.join(FONT_DIR, "geist-mono", "GeistMono-Regular.ttf")),
  ]);
  return [
    { name: "Geist", data: regular, weight: 400 as const, style: "normal" as const },
    { name: "Geist", data: semibold, weight: 600 as const, style: "normal" as const },
    { name: "GeistMono", data: mono, weight: 400 as const, style: "normal" as const },
  ];
}

const LOOP = ["Collect", "Twin", "Assess", "Attack", "Fix", "Re-test"];

export async function ogImage({ eyebrow, title, subtitle }: { eyebrow: string; title: string; subtitle?: string }) {
  return new ImageResponse(
    (
      <div
        style={{
          width: "100%",
          height: "100%",
          display: "flex",
          flexDirection: "column",
          background: C.bg,
          color: C.fg,
          fontFamily: "Geist",
          padding: 0,
        }}
      >
        <div
          style={{
            display: "flex",
            flexDirection: "column",
            justifyContent: "space-between",
            margin: 40,
            flex: 1,
            border: `1px solid ${C.line}`,
            borderRadius: 12,
            padding: "52px 60px",
          }}
        >
          <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between" }}>
            <div style={{ display: "flex", alignItems: "center", gap: 14 }}>
              <div
                style={{
                  width: 30,
                  height: 30,
                  borderRadius: 7,
                  border: `1px solid ${C.lineStrong}`,
                  background: C.surface,
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                }}
              >
                <div style={{ width: 10, height: 10, borderRadius: 3, background: C.accent }} />
              </div>
              <span style={{ fontSize: 26, fontWeight: 600, letterSpacing: -0.5 }}>CyberDitto</span>
            </div>
            <span style={{ fontFamily: "GeistMono", fontSize: 18, color: C.subtle, textTransform: "uppercase", letterSpacing: 2 }}>
              {eyebrow}
            </span>
          </div>

          <div style={{ display: "flex", flexDirection: "column", gap: 22 }}>
            <div style={{ fontSize: title.length > 42 ? 58 : 70, fontWeight: 600, lineHeight: 1.04, letterSpacing: -2.4, maxWidth: 960 }}>
              {title}
            </div>
            {subtitle && <div style={{ fontSize: 26, lineHeight: 1.4, color: C.muted, maxWidth: 900 }}>{subtitle}</div>}
          </div>

          <div style={{ display: "flex", alignItems: "center", gap: 10, fontFamily: "GeistMono", fontSize: 17, color: C.subtle }}>
            {LOOP.map((s, i) => (
              <div key={s} style={{ display: "flex", alignItems: "center", gap: 10 }}>
                <span
                  style={{
                    padding: "6px 12px",
                    borderRadius: 6,
                    border: `1px solid ${i === 3 ? C.accent : C.line}`,
                    color: i === 3 ? C.fg : C.subtle,
                  }}
                >
                  {s}
                </span>
                {i < LOOP.length - 1 && <span style={{ color: C.lineStrong }}>→</span>}
              </div>
            ))}
          </div>
        </div>
      </div>
    ),
    { ...OG_SIZE, fonts: await fonts() },
  );
}
