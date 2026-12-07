import { clsx, type ClassValue } from "clsx";
import { extendTailwindMerge } from "tailwind-merge";

// tailwind-merge needs to know about the custom tokens in styles.css, or it
// would treat `text-2xs` and `text-muted` as the same class group and drop
// one of them.
const twMerge = extendTailwindMerge({
  extend: {
    theme: {
      text: ["2xs"],
      color: [
        "bg",
        "inset",
        "sidebar",
        "surface",
        "raised",
        "hover",
        "active",
        "line",
        "line-strong",
        "fg",
        "muted",
        "subtle",
        "faint",
        "primary",
        "primary-hover",
        "primary-fg",
        "accent",
        "accent-soft",
        "ring",
        "blocked",
        "detected",
        "logged",
        "missed",
        "neutral",
        "danger",
        "danger-solid",
        "danger-hover",
        "danger-fg",
        "overlay",
      ],
    },
  },
});

export function cn(...inputs: ClassValue[]): string {
  return twMerge(clsx(inputs));
}
