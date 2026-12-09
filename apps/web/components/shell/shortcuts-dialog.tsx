"use client";

import { Sparkles } from "lucide-react";
import { Button, Dialog, DialogBody, DialogContent, DialogFooter, DialogHeader, Kbd } from "@cyberditto/ui";
import { OPEN_WELCOME_EVENT } from "./welcome-guide";
import { NAV_ITEMS } from "./nav";
import { useModKey } from "./mod-key";

function Row({ keys, label }: { keys: string[]; label: string }) {
  return (
    <li className="flex h-8 items-center justify-between gap-4 text-sm">
      <span className="text-muted">{label}</span>
      <span className="flex items-center gap-1">
        {keys.map((k, i) => (
          <Kbd key={i}>{k}</Kbd>
        ))}
      </span>
    </li>
  );
}

export function ShortcutsDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const mod = useModKey();
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-xl">
        <DialogHeader title="Help and shortcuts" description="Shortcuts work anywhere except while typing in a field." />
        <DialogBody className="grid gap-6 sm:grid-cols-2">
          <section>
            <h3 className="mb-1 text-2xs font-medium uppercase tracking-[0.06em] text-faint">General</h3>
            <ul className="divide-y divide-line">
              <Row keys={[mod, "K"]} label="Command palette" />
              <Row keys={["?"]} label="This help" />
              <Row keys={["["]} label="Collapse sidebar" />
              <Row keys={["Esc"]} label="Close dialog or drawer" />
            </ul>
          </section>
          <section>
            <h3 className="mb-1 text-2xs font-medium uppercase tracking-[0.06em] text-faint">Go to</h3>
            <ul className="divide-y divide-line">
              {NAV_ITEMS.map((item) => (
                <Row key={item.href} keys={["G", item.goKey.toUpperCase()]} label={item.label} />
              ))}
            </ul>
          </section>
        </DialogBody>
        <DialogFooter className="justify-start">
          <Button
            variant="ghost"
            leadingIcon={<Sparkles />}
            onClick={() => {
              onOpenChange(false);
              window.dispatchEvent(new Event(OPEN_WELCOME_EVENT));
            }}
          >
            Show the welcome guide
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
