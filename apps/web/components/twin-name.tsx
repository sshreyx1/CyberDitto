"use client";

import { useState, type FormEvent } from "react";
import { Check, Pencil, X } from "lucide-react";
import { IconButton, Input, toast } from "@cyberditto/ui";
import { api, ApiError, type Twin } from "@/lib/api";

/** A twin's name, editable in place. */
export function TwinName({ twin, onRenamed }: { twin: Twin; onRenamed: (t: Twin) => void }) {
  const [editing, setEditing] = useState(false);
  const [value, setValue] = useState(twin.name);
  const [busy, setBusy] = useState(false);
  const label = twin.name || `Twin ${twin.id.slice(0, 8)}`;

  async function save(e: FormEvent) {
    e.preventDefault();
    const name = value.trim();
    if (!name || name === twin.name) {
      setEditing(false);
      return;
    }
    setBusy(true);
    try {
      onRenamed(await api.renameTwin(twin.id, name));
      setEditing(false);
    } catch (err) {
      toast.error(err instanceof ApiError ? err.detail || err.message : "Could not rename the twin.");
    } finally {
      setBusy(false);
    }
  }

  if (!editing) {
    return (
      <span className="inline-flex min-w-0 items-center gap-1">
        <span className="truncate font-display text-base font-semibold text-fg">{label}</span>
        {twin.state !== "destroyed" && (
          <IconButton
            size="sm"
            aria-label={`Rename ${label}`}
            onClick={() => {
              setValue(twin.name);
              setEditing(true);
            }}
          >
            <Pencil />
          </IconButton>
        )}
      </span>
    );
  }
  return (
    <form onSubmit={save} className="inline-flex items-center gap-1">
      <Input
        value={value}
        onChange={(e) => setValue(e.target.value)}
        onKeyDown={(e) => e.key === "Escape" && setEditing(false)}
        maxLength={80}
        autoFocus
        aria-label="Twin name"
        className="h-7 w-64"
      />
      <IconButton size="sm" type="submit" aria-label="Save name" disabled={busy}>
        <Check />
      </IconButton>
      <IconButton size="sm" type="button" aria-label="Cancel renaming" onClick={() => setEditing(false)}>
        <X />
      </IconButton>
    </form>
  );
}
