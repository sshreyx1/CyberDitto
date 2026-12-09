"use client";

import { useRouter } from "next/navigation";
import { toast } from "@cyberditto/ui";
import { api, type ScanRequest } from "@/lib/api";
import { useScanFinishes } from "@/lib/scans";

/**
 * Reports background scans as they finish, on whatever page is open: a
 * scan keeps running when you leave the page that started it.
 */
export function ScanWatcher() {
  const router = useRouter();
  useScanFinishes(async (s: ScanRequest) => {
    const name = await api
      .getAsset(s.asset_id)
      .then((a) => a.name)
      .catch(() => "the machine");
    if (s.status === "succeeded") {
      toast.success(`Scan of ${name} finished`, {
        description: s.score != null ? `Checked: ${Math.round(s.score)}/100.` : "Stored as a new snapshot.",
        action: { label: "Open", onClick: () => router.push(s.assessment_id ? `/assessments/${s.assessment_id}` : `/assets/${s.asset_id}`) },
      });
    } else {
      toast.error(`Scan of ${name} didn't finish`, {
        description: s.detail || undefined,
        action: { label: "Open", onClick: () => router.push(`/assets/${s.asset_id}`) },
        duration: 12000,
      });
    }
  });
  return null;
}
