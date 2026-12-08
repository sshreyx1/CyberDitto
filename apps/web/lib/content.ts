import type { ComponentType } from "react";

// Registry of the MDX under apps/web/content. Explicit imports (not a
// filesystem glob) so every page is known at build time and statically
// generated; the sitemap and search index read the same lists.

type Loader = () => Promise<{ default: ComponentType }>;

export interface DocPage {
  slug: string; // "" is the docs home
  title: string;
  description: string;
  section: "Start" | "Concepts" | "Guides" | "Reference";
  file: string;
  load: Loader;
}

export const DOCS: DocPage[] = [
  {
    slug: "",
    title: "Quickstart",
    description: "Check your machine with the doctor, run the stack locally and open the console.",
    section: "Start",
    file: "quickstart.mdx",
    load: () => import("@/content/docs/quickstart.mdx"),
  },
  {
    slug: "concepts",
    title: "Concepts",
    description: "Assets, snapshots, twins, assessments, runs, outcomes, gaps and the scores built on them.",
    section: "Concepts",
    file: "concepts.mdx",
    load: () => import("@/content/docs/concepts.mdx"),
  },
  {
    slug: "safety",
    title: "Safety model",
    description: "The lab safety invariants, how each is enforced, and what the operator is still responsible for.",
    section: "Concepts",
    file: "safety.mdx",
    load: () => import("@/content/docs/safety.mdx"),
  },
  {
    slug: "lab",
    title: "Lab guide",
    description: "Set up QEMU/KVM twins on Windows (any edition, via WSL2) or Linux, and how attacks are contained.",
    section: "Guides",
    file: "lab.mdx",
    load: () => import("@/content/docs/lab.mdx"),
  },
  {
    slug: "copilot",
    title: "Ditto and MCP",
    description: "How Ditto, the local-only assistant, answers, how to turn it on, and the read-only MCP server.",
    section: "Guides",
    file: "copilot.mdx",
    load: () => import("@/content/docs/copilot.mdx"),
  },
  {
    slug: "outcome-classification",
    title: "Outcome classification",
    description: "The rules that decide blocked, detected, logged or missed from what the twin recorded.",
    section: "Reference",
    file: "outcome-classification.mdx",
    load: () => import("@/content/docs/outcome-classification.mdx"),
  },
  {
    slug: "faq",
    title: "FAQ",
    description: "Short answers about licensing, data, the demo, hardware and what is not built yet.",
    section: "Reference",
    file: "faq.mdx",
    load: () => import("@/content/docs/faq.mdx"),
  },
  {
    slug: "acceptable-use",
    title: "Acceptable use",
    description: "What you may and may not do with CyberDitto, and what the product enforces.",
    section: "Reference",
    file: "acceptable-use.mdx",
    load: () => import("@/content/docs/acceptable-use.mdx"),
  },
];

export const DOC_SECTIONS = ["Start", "Concepts", "Guides", "Reference"] as const;

export const docHref = (slug: string) => (slug ? `/docs/${slug}` : "/docs");

export interface Post {
  slug: string;
  title: string;
  summary: string;
  date: string;
  load: Loader;
}

export const POSTS: Post[] = [
  {
    slug: "building-a-safe-attack-lab",
    title: "Building a safe attack lab",
    summary: "Three processes that do not trust each other, a network that reaches nothing, and jobs the lab daemon cannot forge.",
    date: "2026-12-08",
    load: () => import("@/content/blog/building-a-safe-attack-lab.mdx"),
  },
  {
    slug: "closing-the-loop",
    title: "Closing the loop: attack, fix, re-test",
    summary: "Why a failed control is only a guess until something exploits it, and how evidence decides what to fix first.",
    date: "2026-12-04",
    load: () => import("@/content/blog/closing-the-loop.mdx"),
  },
  {
    slug: "why-a-digital-twin",
    title: "Why a digital twin",
    summary: "Attack techniques are the honest test of a configuration, and production is the one place you cannot run them.",
    date: "2026-11-24",
    load: () => import("@/content/blog/why-a-digital-twin.mdx"),
  },
];
