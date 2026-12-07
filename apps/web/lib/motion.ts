"use client";

import { useEffect, useRef, useState, type RefObject } from "react";
import { useMediaQuery } from "./local-store";

/** True when the visitor asked for reduced motion; animations then show their end state. */
export function useReducedMotion(): boolean {
  return useMediaQuery("(prefers-reduced-motion: reduce)", false);
}

/** Whether the element is on screen, so looping animations pause off screen. */
export function useInView<T extends Element>(): [RefObject<T | null>, boolean] {
  const ref = useRef<T | null>(null);
  const [inView, setInView] = useState(false);
  useEffect(() => {
    const el = ref.current;
    if (!el || typeof IntersectionObserver === "undefined") return;
    const io = new IntersectionObserver(([entry]) => setInView(!!entry?.isIntersecting), { threshold: 0.15 });
    io.observe(el);
    return () => io.disconnect();
  }, []);
  return [ref, inView];
}

/**
 * Steps a counter from 0 to `steps` every `interval` ms while `running`,
 * holds the end for `hold` ms, then loops. Reduced motion pins it to the end.
 */
export function useLoopingStep(steps: number, interval: number, hold: number, running: boolean): number {
  const reduced = useReducedMotion();
  const [step, setStep] = useState(0);
  useEffect(() => {
    if (reduced || !running) return;
    const t = window.setTimeout(() => setStep((s) => (s >= steps ? 0 : s + 1)), step >= steps ? hold : interval);
    return () => window.clearTimeout(t);
  }, [step, steps, interval, hold, running, reduced]);
  return reduced ? steps : step;
}
