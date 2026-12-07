import { OG_CONTENT_TYPE, OG_SIZE, ogImage } from "@/lib/og";

export const alt = "CyberDitto: Six steps, one machine, zero attacks on production.";
export const size = OG_SIZE;
export const contentType = OG_CONTENT_TYPE;

export default function Image() {
  return ogImage({
    eyebrow: "How it works",
    title: "Six steps, one machine, zero attacks on production.",
    subtitle: "Collect, twin, assess, attack, fix, re-test. Every number links back to evidence.",
  });
}
