import { OG_CONTENT_TYPE, OG_SIZE, ogImage } from "@/lib/og";

export const alt = "CyberDitto: Attack your twin, not your production.";
export const size = OG_SIZE;
export const contentType = OG_CONTENT_TYPE;

export default function Image() {
  return ogImage({
    eyebrow: "Digital twin security",
    title: "Attack your twin, not your production.",
    subtitle: "Copy a Windows machine into an isolated lab, run ATT&CK techniques on the copy, and fix what the attacks proved.",
  });
}
