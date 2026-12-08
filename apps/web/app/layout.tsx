import type { Metadata, Viewport } from "next";
import { Bricolage_Grotesque, Instrument_Sans, JetBrains_Mono } from "next/font/google";
import { ThemeProvider, THEME_INIT_SCRIPT } from "@/lib/theme";
import { DESCRIPTION, SITE_NAME, SITE_URL, TAGLINE } from "@/lib/site";
import "./globals.css";

// No analytics script is included: none is configured, and the plan's
// choice (a self-hosted, cookie-free one) needs a host the owner provides
// (docs/adr/0018-website-and-demo.md).
// Self-hosted at build time by next/font: no request to Google at runtime.
// Instrument Sans for reading, Bricolage Grotesque for headlines, JetBrains
// Mono for IDs, hashes and commands (docs/adr/0016-console-visual-language.md).
const sans = Instrument_Sans({ subsets: ["latin"], variable: "--font-brand-sans", display: "swap" });
const display = Bricolage_Grotesque({ subsets: ["latin"], variable: "--font-brand-display", display: "swap" });
const mono = JetBrains_Mono({ subsets: ["latin"], variable: "--font-brand-mono", display: "swap" });

export const metadata: Metadata = {
  metadataBase: new URL(SITE_URL),
  title: { default: `${SITE_NAME} · ${TAGLINE}`, template: "%s · CyberDitto" },
  description: DESCRIPTION,
  applicationName: SITE_NAME,
  openGraph: { type: "website", siteName: SITE_NAME, locale: "en_GB" },
  twitter: { card: "summary_large_image" },
};

export const viewport: Viewport = {
  themeColor: [
    { media: "(prefers-color-scheme: dark)", color: "#0d100f" },
    { media: "(prefers-color-scheme: light)", color: "#fbfbf8" },
  ],
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    // data-theme is set before paint by the inline script; the server
    // renders the dark default.
    <html lang="en" data-theme="dark" className={`${sans.variable} ${display.variable} ${mono.variable}`} suppressHydrationWarning>
      <head>
        <script dangerouslySetInnerHTML={{ __html: THEME_INIT_SCRIPT }} />
      </head>
      <body>
        <ThemeProvider>{children}</ThemeProvider>
      </body>
    </html>
  );
}
