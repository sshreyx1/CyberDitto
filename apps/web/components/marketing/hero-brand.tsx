"use client";

import { useEffect, useRef } from "react";
import { Wordmark } from "@/components/shell/logo";

/*
 * The landing page's large lockup. As the page scrolls it shrinks and flies
 * into the header's logo slot ([data-dock-target]); once it lands, the
 * header's own lockup takes over (the two are the same component, scaled, so
 * the hand-over is seamless). The header reads --cd-dock-in for its logo's
 * opacity; on every other page the variable is unset and the logo shows.
 */

const ease = (t: number) => (t < 0.5 ? 4 * t * t * t : 1 - Math.pow(-2 * t + 2, 3) / 2);
const clamp01 = (n: number) => Math.min(1, Math.max(0, n));

export function HeroBrand() {
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const el = ref.current;
    const root = document.documentElement;
    if (!el) return;
    const reduce = window.matchMedia("(prefers-reduced-motion: reduce)");

    // Natural position (document coordinates, untransformed) and the slot.
    let nat = { left: 0, top: 0, height: 1 };
    let slot = { left: 0, top: 0, height: 1 };
    const measure = () => {
      const prev = el.style.transform;
      el.style.transform = "none";
      const r = el.getBoundingClientRect();
      nat = { left: r.left, top: r.top + window.scrollY, height: r.height };
      el.style.transform = prev;
      const t = document.querySelector<HTMLElement>("[data-dock-target]");
      if (t) {
        const tr = t.getBoundingClientRect();
        slot = { left: tr.left, top: tr.top, height: tr.height };
      }
    };

    let frame = 0;
    const paint = () => {
      frame = 0;
      const y = window.scrollY;
      if (reduce.matches) {
        el.style.transform = "";
        el.style.opacity = "";
        const docked = y > nat.top - slot.top;
        root.style.setProperty("--cd-dock-in", docked ? "1" : "0");
        root.toggleAttribute("data-brand-undocked", !docked);
        return;
      }
      const span = Math.max(120, nat.top - slot.top);
      const p = clamp01(y / span);
      const e = ease(p);
      const s = 1 + (slot.height / nat.height - 1) * e;
      const dx = (slot.left - nat.left) * e;
      const dy = (slot.top - (nat.top - y)) * e;
      // Only promote the lockup to its own layer while it is in flight. A
      // layer that stays promoted keeps the bitmap it had at its smallest
      // size, and back at full size the lockup looks blurred.
      const flying = p > 0 && p < 1;
      el.style.willChange = flying ? "transform" : "auto";
      el.style.transform = p === 0 ? "" : `translate(${dx}px, ${dy}px) scale(${s})`;
      // Hand over to the header's lockup over the last stretch of the flight.
      const hand = p >= 1 ? 1 : clamp01((p - 0.92) / 0.08);
      el.style.opacity = String(1 - hand);
      el.style.visibility = hand >= 1 ? "hidden" : "";
      root.style.setProperty("--cd-dock-in", String(hand));
      // Only the lockup on show keeps animating.
      root.toggleAttribute("data-brand-undocked", hand === 0);
      el.toggleAttribute("data-brand-away", hand >= 1);
    };
    const schedule = () => {
      if (!frame) frame = requestAnimationFrame(paint);
    };
    const remeasure = () => {
      measure();
      schedule();
    };

    measure();
    paint();
    window.addEventListener("scroll", schedule, { passive: true });
    window.addEventListener("resize", remeasure);
    reduce.addEventListener("change", remeasure);
    // Web fonts change the lockup's width once they load.
    document.fonts?.ready.then(remeasure).catch(() => {});
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener("scroll", schedule);
      window.removeEventListener("resize", remeasure);
      reduce.removeEventListener("change", remeasure);
      root.style.removeProperty("--cd-dock-in");
      root.removeAttribute("data-brand-undocked");
    };
  }, []);

  return (
    <div className="relative flex">
      <span
        aria-hidden
        className="pointer-events-none absolute inset-x-[-12%] inset-y-[-45%] -z-10 bg-[radial-gradient(closest-side,color-mix(in_oklch,var(--cd-accent)_22%,transparent),transparent)] blur-2xl"
      />
      <div ref={ref} aria-hidden className="relative z-[45] flex origin-top-left">
        <Wordmark motion="intro" className="text-[clamp(40px,min(7.4vw,11vh),100px)]" />
      </div>
    </div>
  );
}
