import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Demo",
  description: "The CyberDitto console running offline in your browser on synthetic data, with a guided tour of the attack, fix and re-test loop.",
  alternates: { canonical: "/demo" },
};

export default function DemoLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return children;
}
