"use client";

import { usePathname, useRouter } from "next/navigation";
import { toast } from "@cyberditto/ui";
import { api, type EmulationRun, type ScanRequest } from "@/lib/api";
import { useWorkFinishes, type Finish } from "@/lib/background";
import { useScanFinishes } from "@/lib/scans";
import { loadMachineDrift } from "@/lib/drift";

function runSummary(run: EmulationRun): string {
  const n: Record<string, number> = {};
  for (const e of run.executions ?? []) n[e.outcome] = (n[e.outcome] ?? 0) + 1;
  const parts = [
    n.blocked && `${n.blocked} blocked`,
    n.detected && `${n.detected} detected`,
    n.logged && `${n.logged} logged`,
    n.missed && `${n.missed} missed`,
  ].filter(Boolean);
  return parts.length ? parts.join(" · ") : "No test produced an outcome.";
}

/**
 * Reports background work as it finishes, on whatever page is open:
 * scans of a machine, twin builds and attack runs all keep going when you
 * leave the page that started them. Nothing is reported for the page
 * you're already looking at, which shows it itself.
 */
export function BackgroundWatcher() {
  const router = useRouter();
  const pathname = usePathname();

  // A finished scan that finds a fix the twin proved undone (an update, a
  // policy change or an admin exception put the setting back) gets its own
  // warning, which links to the machine's "Changes since the last scan".
  async function warnIfFixUndone(s: ScanRequest, name: string) {
    try {
      const drift = await loadMachineDrift(s.asset_id);
      if (drift.state !== "compared" || drift.undone.length === 0) return;
      if (s.assessment_id && drift.latest.id !== s.assessment_id) return;
      const n = drift.undone.length;
      const first = drift.undone[0]!;
      toast.error(n === 1 ? `A fix the twin proved was undone on ${name}` : `${n} fixes the twin proved were undone on ${name}`, {
        description:
          n === 1
            ? `"${first.title}" worked in the twin, but this scan finds it back as before.`
            : `"${first.title}" and ${n - 1} more worked in the twin, but this scan finds them back as before.`,
        action: { label: "See changes", onClick: () => router.push(`/assets/${s.asset_id}#changes`) },
        duration: 20000,
      });
    } catch {
      // The scan's own toast already went out; the machine page shows the changes.
    }
  }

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
      void warnIfFixUndone(s, name);
    } else {
      toast.error(`Scan of ${name} didn't finish`, {
        description: s.detail || undefined,
        action: { label: "Open", onClick: () => router.push(`/assets/${s.asset_id}`) },
        duration: 12000,
      });
    }
  });

  useWorkFinishes((f: Finish) => {
    if (f.kind === "twin") {
      const t = f.twin;
      if (pathname.startsWith("/twins")) return;
      if (t.state === "failed") {
        toast.error(`Twin ${t.name} couldn't be built`, {
          description: "Open it to see the build log.",
          action: { label: "Open", onClick: () => router.push("/twins") },
          duration: 12000,
        });
      } else {
        toast.success(`Twin ${t.name} is ready`, {
          description: t.fidelity_score != null ? `Fidelity ${t.fidelity_score.toFixed(1)}%: it's ready to attack.` : "It's ready to attack.",
          action: { label: "Attack it", onClick: () => router.push("/emulation") },
        });
      }
      return;
    }
    const r = f.run;
    const href = `/emulation/runs/${r.id}`;
    if (pathname === href) return;
    if (r.status === "completed") {
      toast.success("Attack run finished", { description: runSummary(r), action: { label: "Open", onClick: () => router.push(href) } });
    } else {
      toast.error(r.status === "aborted" ? "Attack run stopped" : "Attack run didn't finish", {
        description: r.detail || undefined,
        action: { label: "Open", onClick: () => router.push(href) },
        duration: 12000,
      });
    }
  });

  return null;
}
