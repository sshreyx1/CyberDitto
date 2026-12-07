import { OG_CONTENT_TYPE, OG_SIZE, ogImage } from "@/lib/og";

export const alt = "CyberDitto: Proof over guesses.";
export const size = OG_SIZE;
export const contentType = OG_CONTENT_TYPE;

export default function Image() {
  return ogImage({
    eyebrow: "About",
    title: "Proof over guesses.",
    subtitle: "Why CyberDitto exists, what changed from the first version, and what comes next.",
  });
}
