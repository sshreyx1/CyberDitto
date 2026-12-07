import { OG_CONTENT_TYPE, OG_SIZE, ogImage } from "@/lib/og";

export const alt = "CyberDitto: Stricter than the machines it tests.";
export const size = OG_SIZE;
export const contentType = OG_CONTENT_TYPE;

export default function Image() {
  return ogImage({
    eyebrow: "Security",
    title: "Stricter than the machines it tests.",
    subtitle: "Safety invariants enforced in code, an isolated lab and signed jobs.",
  });
}
