"use client";

import "./globals.css";
import { ErrorScreen } from "@/components/shell/error-screen";

// Replaces the root layout when it fails itself, so it brings its own
// html and body. Dark by default, like the site.
export default function GlobalError({ error, reset }: { error: Error & { digest?: string }; reset: () => void }) {
  return (
    <html lang="en" className="dark">
      <body className="bg-bg text-fg">
        <ErrorScreen error={error} reset={reset} home="/" className="min-h-dvh" />
      </body>
    </html>
  );
}
