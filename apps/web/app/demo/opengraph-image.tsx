import { OG_CONTENT_TYPE, OG_SIZE, ogImage } from "@/lib/og";

export const alt = "CyberDitto: The real console, on synthetic data.";
export const size = OG_SIZE;
export const contentType = OG_CONTENT_TYPE;

export default function Image() {
  return ogImage({
    eyebrow: "Demo",
    title: "The real console, on synthetic data.",
    subtitle: "Runs entirely in your browser. No account, no backend.",
  });
}
