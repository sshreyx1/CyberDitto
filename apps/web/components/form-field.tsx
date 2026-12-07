"use client";

import { Field as DsField, Input } from "@cyberditto/ui";

interface FieldProps {
  label: string;
  type?: string;
  value: string;
  onChange: (value: string) => void;
  required?: boolean;
  minLength?: number;
  autoComplete?: string;
  hint?: string;
  autoFocus?: boolean;
}

export function Field({ label, type = "text", value, onChange, required, minLength, autoComplete, hint, autoFocus }: FieldProps) {
  return (
    <DsField label={label} hint={hint}>
      {({ id, describedBy }) => (
        <Input
          id={id}
          type={type}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          required={required}
          minLength={minLength}
          autoComplete={autoComplete}
          aria-describedby={describedBy}
          autoFocus={autoFocus}
          className="h-9"
        />
      )}
    </DsField>
  );
}
