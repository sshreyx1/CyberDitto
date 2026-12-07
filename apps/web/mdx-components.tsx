import Link from "next/link";
import type { MDXComponents } from "mdx/types";
import type { ComponentProps, ReactNode } from "react";
import { Children, isValidElement } from "react";

// Typography for docs pages and blog posts (MDX under content/). Headings
// get ids from their text so the table of contents and search can link to
// them; external links open in a new tab.

function text(node: ReactNode): string {
  if (typeof node === "string" || typeof node === "number") return String(node);
  if (Array.isArray(node)) return node.map(text).join("");
  if (isValidElement<{ children?: ReactNode }>(node)) return text(node.props.children);
  return "";
}

export function slugify(value: string): string {
  return value
    .toLowerCase()
    .replace(/&/g, " and ")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-|-$/g, "");
}

function Heading({ level, children }: { level: 2 | 3; children: ReactNode }) {
  const id = slugify(text(Children.toArray(children)));
  const Tag = level === 2 ? "h2" : "h3";
  return (
    <Tag
      id={id}
      className={
        level === 2
          ? "group mt-12 scroll-mt-24 border-t border-line pt-8 text-xl font-semibold tracking-[-0.02em] text-fg first:mt-0 first:border-0 first:pt-0"
          : "group mt-8 scroll-mt-24 text-base font-semibold tracking-[-0.01em] text-fg"
      }
    >
      {children}
      <a href={`#${id}`} aria-label={`Link to this section: ${text(children)}`} className="ml-2 text-faint opacity-0 transition-opacity hover:text-fg focus-visible:opacity-100 group-hover:opacity-100">
        #
      </a>
    </Tag>
  );
}

function A({ href = "", children, ...props }: ComponentProps<"a">) {
  const cls = "font-medium text-fg underline decoration-line-strong underline-offset-4 hover:decoration-fg";
  if (href.startsWith("/") || href.startsWith("#")) {
    return (
      <Link href={href} className={cls}>
        {children}
      </Link>
    );
  }
  return (
    <a href={href} className={cls} target="_blank" rel="noreferrer" {...props}>
      {children}
      <span className="sr-only"> (opens in a new tab)</span>
    </a>
  );
}

const components: MDXComponents = {
  h1: ({ children }) => <h1 className="text-[32px] font-semibold leading-tight tracking-[-0.03em] text-fg">{children}</h1>,
  h2: ({ children }) => <Heading level={2}>{children}</Heading>,
  h3: ({ children }) => <Heading level={3}>{children}</Heading>,
  p: ({ children }) => <p className="mt-4 text-[15px] leading-7 text-muted">{children}</p>,
  a: A,
  strong: ({ children }) => <strong className="font-semibold text-fg">{children}</strong>,
  ul: ({ children }) => <ul className="mt-4 list-disc space-y-2 pl-5 text-[15px] leading-7 text-muted marker:text-faint">{children}</ul>,
  ol: ({ children }) => <ol className="mt-4 list-decimal space-y-2 pl-5 text-[15px] leading-7 text-muted marker:text-faint">{children}</ol>,
  li: ({ children }) => <li className="pl-1">{children}</li>,
  blockquote: ({ children }) => <blockquote className="mt-5 border-l-2 border-logged/60 bg-logged/[0.05] py-1 pl-4 pr-3 [&>p]:mt-2">{children}</blockquote>,
  hr: () => <hr className="my-10 border-line" />,
  code: ({ children }) => <code className="rounded-[4px] border border-line bg-inset px-1 py-px font-mono text-[0.85em] text-fg">{children}</code>,
  // tabIndex: a code block that scrolls sideways must be reachable by keyboard.
  pre: ({ children }) => (
    <pre tabIndex={0} className="mt-5 overflow-x-auto rounded-md border border-line bg-inset px-4 py-3 font-mono text-[13px] leading-6 text-fg [&_code]:border-0 [&_code]:bg-transparent [&_code]:p-0 [&_code]:text-[13px]">
      {children}
    </pre>
  ),
  table: ({ children }) => (
    <div className="mt-5 overflow-x-auto rounded-md border border-line">
      <table className="w-full border-collapse text-left text-[13px]">{children}</table>
    </div>
  ),
  thead: ({ children }) => <thead className="bg-surface">{children}</thead>,
  th: ({ children }) => <th className="border-b border-line px-3 py-2 font-medium text-fg">{children}</th>,
  td: ({ children }) => <td className="border-b border-line px-3 py-2 align-top text-muted [tr:last-child>&]:border-0">{children}</td>,
};

export function useMDXComponents(inherited: MDXComponents): MDXComponents {
  return { ...inherited, ...components };
}
