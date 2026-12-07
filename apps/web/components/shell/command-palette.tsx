"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState, type ReactNode } from "react";
import { Command } from "cmdk";
import { Dialog as DialogPrimitive } from "radix-ui";
import { ClipboardCheck, Crosshair, Grid3x3, Keyboard, Layers, LogOut, Moon, Server, Sun } from "lucide-react";
import { Kbd } from "@cyberditto/ui";
import { api, type Asset, type Assessment, type AttackCatalog, type EmulationRun, type Twin } from "@/lib/api";
import { formatDateTime, formatScore, shortId } from "@/lib/format";
import { useTheme } from "@/lib/theme";
import { visibleNav, type Features } from "./nav";

interface Entities {
  assets: Asset[];
  twins: Twin[];
  assessments: Assessment[];
  runs: EmulationRun[];
  techniques: { id: string; name: string }[];
}

const EMPTY: Entities = { assets: [], twins: [], assessments: [], runs: [], techniques: [] };

function techniquesOf(catalog: AttackCatalog): Entities["techniques"] {
  const seen = new Map<string, string>();
  catalog.tests.forEach((t) => seen.set(t.technique_id, t.technique_name));
  return [...seen].map(([id, name]) => ({ id, name })).sort((a, b) => a.id.localeCompare(b.id));
}

function Item({ value, keywords, onSelect, icon, children, hint }: { value: string; keywords?: string[]; onSelect: () => void; icon: ReactNode; children: ReactNode; hint?: ReactNode }) {
  return (
    <Command.Item
      value={value}
      keywords={keywords}
      onSelect={onSelect}
      className="flex h-9 cursor-default select-none items-center gap-2.5 rounded-md px-2.5 text-sm text-muted data-[selected=true]:bg-hover data-[selected=true]:text-fg [&_svg]:size-4 [&_svg]:shrink-0 [&_svg]:text-subtle"
    >
      {icon}
      <span className="min-w-0 flex-1 truncate">{children}</span>
      {hint && <span className="shrink-0 text-xs text-faint">{hint}</span>}
    </Command.Item>
  );
}

const groupClass =
  "[&_[cmdk-group-heading]]:px-2.5 [&_[cmdk-group-heading]]:pb-1 [&_[cmdk-group-heading]]:pt-2.5 [&_[cmdk-group-heading]]:text-2xs [&_[cmdk-group-heading]]:font-medium [&_[cmdk-group-heading]]:uppercase [&_[cmdk-group-heading]]:tracking-[0.06em] [&_[cmdk-group-heading]]:text-faint";

/**
 * ⌘K: go anywhere, and search what the API returns for this workspace
 * (assets, twins, assessments, runs, catalog techniques). Entities are
 * fetched when the palette opens, with the same read-only list calls the
 * pages use.
 */
export function CommandPalette({
  open,
  onOpenChange,
  onOpenShortcuts,
  onLogout,
  features,
}: {
  features: Features;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onOpenShortcuts: () => void;
  onLogout: () => void;
}) {
  const router = useRouter();
  const { resolved, toggle } = useTheme();
  // null while the entity lists for this opening are still loading.
  const [loaded, setLoaded] = useState<Entities | null>(null);
  const entities = loaded ?? EMPTY;
  const loading = loaded === null;

  function onOpenChangeInner(next: boolean) {
    if (!next) setLoaded(null);
    onOpenChange(next);
  }

  useEffect(() => {
    if (!open) return;
    let cancelled = false;
    Promise.allSettled([api.listAssets(), api.listTwins(), api.listAssessments(), api.listRuns(), api.getAttackCatalog()]).then(
      ([assets, twins, assessments, runs, catalog]) => {
        if (cancelled) return;
        setLoaded({
          assets: assets.status === "fulfilled" ? assets.value.assets : [],
          twins: twins.status === "fulfilled" ? twins.value.twins : [],
          assessments: assessments.status === "fulfilled" ? assessments.value.assessments.slice(0, 25) : [],
          runs: runs.status === "fulfilled" ? runs.value.runs.slice(0, 25) : [],
          techniques: catalog.status === "fulfilled" ? techniquesOf(catalog.value) : [],
        });
      },
    );
    return () => {
      cancelled = true;
    };
  }, [open]);

  function go(href: string) {
    onOpenChangeInner(false);
    router.push(href);
  }

  function run(action: () => void) {
    onOpenChangeInner(false);
    action();
  }

  return (
    <DialogPrimitive.Root open={open} onOpenChange={onOpenChangeInner}>
      <DialogPrimitive.Portal>
        <DialogPrimitive.Overlay className="fixed inset-0 z-50 bg-overlay data-[state=open]:animate-fade-in" />
        <DialogPrimitive.Content
          aria-describedby={undefined}
          className="fixed left-1/2 top-[14vh] z-50 w-[calc(100vw-2rem)] max-w-[600px] -translate-x-1/2 overflow-hidden rounded-xl border border-line-strong bg-raised shadow-pop focus-visible:outline-none data-[state=open]:animate-pop-in"
        >
          <DialogPrimitive.Title className="sr-only">Command palette</DialogPrimitive.Title>
          <Command label="Command palette" loop className="flex flex-col">
            <Command.Input
              autoFocus
              placeholder="Type a command or search…"
              className="h-12 w-full border-b border-line bg-transparent px-4 text-base text-fg outline-none placeholder:text-faint"
            />
            <Command.List className="max-h-[min(420px,60vh)] overflow-y-auto p-1.5">
              <Command.Empty className="px-3 py-6 text-center text-sm text-subtle">
                {loading ? "Searching…" : "No results."}
              </Command.Empty>

              <Command.Group heading="Go to" className={groupClass}>
                {visibleNav(features).flatMap((s) => s.items).map((item) => {
                  const Icon = item.icon;
                  return (
                    <Item key={item.href} value={`go ${item.label}`} keywords={item.keywords} onSelect={() => go(item.href)} icon={<Icon />} hint={<Kbd>G {item.goKey.toUpperCase()}</Kbd>}>
                      {item.label}
                    </Item>
                  );
                })}
              </Command.Group>

              {entities.assets.length > 0 && (
                <Command.Group heading="Assets" className={groupClass}>
                  {entities.assets.map((a) => (
                    <Item key={a.id} value={`asset ${a.name} ${a.id}`} onSelect={() => go(`/assets/${a.id}`)} icon={<Server />} hint={shortId(a.id)}>
                      {a.name}
                    </Item>
                  ))}
                </Command.Group>
              )}

              {entities.twins.length > 0 && (
                <Command.Group heading="Twins" className={groupClass}>
                  {entities.twins.map((t) => (
                    <Item key={t.id} value={`twin ${t.id} ${t.state}`} onSelect={() => go("/twins")} icon={<Layers />} hint={t.state}>
                      <span className="font-mono text-xs">{shortId(t.id)}</span> <span className="text-subtle">· {t.provider}</span>
                    </Item>
                  ))}
                </Command.Group>
              )}

              {entities.assessments.length > 0 && (
                <Command.Group heading="Assessments" className={groupClass}>
                  {entities.assessments.map((a) => (
                    <Item key={a.id} value={`assessment ${a.id} ${formatDateTime(a.created_at)}`} onSelect={() => go(`/assessments/${a.id}`)} icon={<ClipboardCheck />} hint={`score ${formatScore(a.score)}`}>
                      {formatDateTime(a.created_at)} <span className="text-subtle">· {a.twin_id ? "twin" : "snapshot"}</span>
                    </Item>
                  ))}
                </Command.Group>
              )}

              {entities.runs.length > 0 && (
                <Command.Group heading="Emulation runs" className={groupClass}>
                  {entities.runs.map((r) => (
                    <Item key={r.id} value={`run ${r.scenario_id || "custom"} ${r.id} ${r.status}`} onSelect={() => go(`/emulation/runs/${r.id}`)} icon={<Crosshair />} hint={r.status.replace("_", " ")}>
                      {r.scenario_id || "custom"} <span className="text-subtle">· {formatDateTime(r.created_at)}</span>
                    </Item>
                  ))}
                </Command.Group>
              )}

              {entities.techniques.length > 0 && (
                <Command.Group heading="Techniques" className={groupClass}>
                  {entities.techniques.map((t) => (
                    <Item key={t.id} value={`technique ${t.id} ${t.name}`} onSelect={() => go(`/attack?technique=${encodeURIComponent(t.id)}`)} icon={<Grid3x3 />} hint={t.id}>
                      {t.name}
                    </Item>
                  ))}
                </Command.Group>
              )}

              <Command.Group heading="Actions" className={groupClass}>
                <Item value="toggle theme" keywords={["dark", "light", "appearance"]} onSelect={() => run(toggle)} icon={resolved === "dark" ? <Sun /> : <Moon />}>
                  Switch to {resolved === "dark" ? "light" : "dark"} theme
                </Item>
                <Item value="keyboard shortcuts" keywords={["help", "keys"]} onSelect={() => run(onOpenShortcuts)} icon={<Keyboard />} hint={<Kbd>?</Kbd>}>
                  Keyboard shortcuts
                </Item>
                <Item value="log out" keywords={["sign out"]} onSelect={() => run(onLogout)} icon={<LogOut />}>
                  Log out
                </Item>
              </Command.Group>
            </Command.List>
            <div className="flex items-center gap-3 border-t border-line px-3 py-2 text-2xs text-faint">
              <span className="inline-flex items-center gap-1">
                <Kbd>↑</Kbd>
                <Kbd>↓</Kbd> navigate
              </span>
              <span className="inline-flex items-center gap-1">
                <Kbd>↵</Kbd> open
              </span>
              <span className="inline-flex items-center gap-1">
                <Kbd>Esc</Kbd> close
              </span>
            </div>
          </Command>
        </DialogPrimitive.Content>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  );
}
