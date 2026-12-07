import { OG_CONTENT_TYPE, OG_SIZE, ogImage } from "@/lib/og";

export const alt = "CyberDitto: CyberDitto documentation";
export const size = OG_SIZE;
export const contentType = OG_CONTENT_TYPE;

export default function Image() {
  return ogImage({
    eyebrow: "Docs",
    title: "CyberDitto documentation",
    subtitle: "Quickstart, concepts, the lab, outcome classification, the Copilot and the safety model.",
  });
}
