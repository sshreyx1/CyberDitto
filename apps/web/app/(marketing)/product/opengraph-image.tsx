import { OG_CONTENT_TYPE, OG_SIZE, ogImage } from "@/lib/og";

export const alt = "CyberDitto: A security assessment you can rerun on a copy.";
export const size = OG_SIZE;
export const contentType = OG_CONTENT_TYPE;

export default function Image() {
  return ogImage({
    eyebrow: "Product",
    title: "A security assessment you can rerun on a copy.",
    subtitle: "Collector, twins with measured fidelity, assessment, emulation, evidence-weighted gaps and Ditto, a local assistant.",
  });
}
