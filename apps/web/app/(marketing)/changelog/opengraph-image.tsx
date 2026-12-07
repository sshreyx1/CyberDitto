import { OG_CONTENT_TYPE, OG_SIZE, ogImage } from "@/lib/og";

export const alt = "CyberDitto: What changed, and when.";
export const size = OG_SIZE;
export const contentType = OG_CONTENT_TYPE;

export default function Image() {
  return ogImage({
    eyebrow: "Changelog",
    title: "What changed, and when.",
    subtitle: "Grouped from the repository's commit history.",
  });
}
