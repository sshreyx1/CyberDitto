import { OG_CONTENT_TYPE, OG_SIZE, ogImage } from "@/lib/og";

export const alt = "CyberDitto: Notes from the build.";
export const size = OG_SIZE;
export const contentType = OG_CONTENT_TYPE;

export default function Image() {
  return ogImage({
    eyebrow: "Blog",
    title: "Notes from the build.",
    subtitle: "Digital twins, evidence-based outcomes and a safe attack lab.",
  });
}
