"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { api, type Me } from "@/lib/api";
import { AppShell } from "@/components/shell/app-shell";

export default function ConsoleLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  const router = useRouter();
  const [me, setMe] = useState<Me | null>(null);

  useEffect(() => {
    let cancelled = false;
    api
      .me()
      .then((result) => {
        if (!cancelled) setMe(result);
      })
      .catch(() => {
        if (!cancelled) router.replace("/login");
      });
    return () => {
      cancelled = true;
    };
  }, [router]);

  async function onLogout() {
    try {
      await api.logout();
    } finally {
      router.replace("/login");
    }
  }

  // AppShell has two open slots for the Copilot drawer (MASTER_PLAN §8.3):
  // `topbarActions` (a toggle button) and `aside` (the drawer itself).
  return (
    <AppShell me={me} onLogout={onLogout}>
      {children}
    </AppShell>
  );
}
