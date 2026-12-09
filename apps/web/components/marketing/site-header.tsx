"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState, useSyncExternalStore } from "react";
import { Menu, Moon, Sun, X } from "lucide-react";
import { buttonVariants, cn, IconButton } from "@cyberditto/ui";
import { Wordmark } from "@/components/shell/logo";
import { useTheme } from "@/lib/theme";
import { GITHUB_URL, MARKETING_NAV } from "@/lib/site";

function active(pathname: string, href: string) {
  return pathname === href || pathname.startsWith(`${href}/`);
}

function subscribeScroll(onChange: () => void) {
  window.addEventListener("scroll", onChange, { passive: true });
  return () => window.removeEventListener("scroll", onChange);
}

/** True once the page has scrolled past `y` pixels. */
function useScrolledPast(y: number): boolean {
  return useSyncExternalStore(
    subscribeScroll,
    () => window.scrollY > y,
    () => false,
  );
}

export function SiteHeader() {
  const pathname = usePathname();
  const { resolved, toggle } = useTheme();
  const [open, setOpen] = useState(false);
  const [lastPath, setLastPath] = useState(pathname);

  // Close the mobile menu on navigation.
  if (lastPath !== pathname) {
    setLastPath(pathname);
    setOpen(false);
  }

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open]);

  const themeLabel = resolved === "dark" ? "Switch to light theme" : "Switch to dark theme";
  // The home page opens on the brand: a tall, clear header with a large
  // mark. Scrolling folds it into the compact bar, and the nav slides in.
  const home = pathname === "/";
  const scrolled = useScrolledPast(48);
  const hero = home && !scrolled && !open;

  return (
    <header
      data-hero={hero || undefined}
      className={cn(
        "top-0 z-40 border-b transition-[background-color,border-color,backdrop-filter] duration-500 ease-out",
        home ? "fixed inset-x-0" : "sticky",
        hero ? "border-transparent bg-transparent" : "border-line bg-bg/85 backdrop-blur-md supports-[backdrop-filter]:bg-bg/70",
      )}
    >
      <a
        href="#content"
        className="sr-only z-50 rounded-md bg-primary px-3 py-2 text-sm text-primary-fg focus:not-sr-only focus:fixed focus:left-3 focus:top-3"
      >
        Skip to content
      </a>
      <div className={cn("mx-auto flex max-w-[1200px] items-center gap-6 px-6 transition-[height] duration-500 ease-out sm:px-10", hero ? "h-20" : "h-14")}>
        <Link
          href="/"
          aria-label="CyberDitto home"
          inert={hero || undefined}
          className={cn(
            "rounded-md transition-[opacity,transform,filter] duration-500 ease-out",
            hero ? "pointer-events-none -translate-y-2 opacity-0 blur-[2px]" : "translate-y-0 opacity-100 blur-0",
          )}
        >
          <Wordmark className="text-[16px]" motion="loop" />
        </Link>
        <nav aria-label="Main" className="hidden md:block" inert={hero || undefined}>
          <ul className="flex items-center gap-1">
            {MARKETING_NAV.map((n, i) => (
              <li
                key={n.href}
                className={cn("transition-[opacity,transform] duration-500 ease-out", hero ? "-translate-y-2 opacity-0" : "translate-y-0 opacity-100")}
                style={{ transitionDelay: hero ? "0ms" : `${80 + i * 45}ms` }}
              >
                <Link
                  href={n.href}
                  aria-current={active(pathname, n.href) ? "page" : undefined}
                  className={cn(
                    "rounded-md px-2.5 py-1.5 text-[13px] transition-colors duration-100",
                    active(pathname, n.href) ? "text-fg" : "text-subtle hover:text-fg",
                  )}
                >
                  {n.label}
                </Link>
              </li>
            ))}
          </ul>
        </nav>
        <div className="ml-auto flex items-center gap-1.5">
          <a href={GITHUB_URL} target="_blank" rel="noreferrer" className="hidden rounded-md px-2.5 py-1.5 text-[13px] text-subtle hover:text-fg lg:inline-block">
            GitHub<span className="sr-only"> (opens in a new tab)</span>
          </a>
          <IconButton aria-label={themeLabel} title={themeLabel} onClick={toggle}>
            {resolved === "dark" ? <Sun /> : <Moon />}
          </IconButton>
          <Link href="/login" className={cn(buttonVariants({ variant: "ghost", size: "md" }), "hidden sm:inline-flex")}>
            Sign in
          </Link>
          <Link href="/demo" className={buttonVariants({ variant: "primary", size: "md" })}>
            Try the demo
          </Link>
          <IconButton className="md:hidden" aria-label={open ? "Close menu" : "Open menu"} aria-expanded={open} aria-controls="mobile-nav" onClick={() => setOpen((o) => !o)}>
            {open ? <X /> : <Menu />}
          </IconButton>
        </div>
      </div>
      {open && (
        <nav id="mobile-nav" aria-label="Main" className="border-t border-line bg-bg md:hidden">
          <ul className="mx-auto max-w-[1200px] px-6 py-3">
            {[...MARKETING_NAV, { href: "/login", label: "Sign in" }].map((n) => (
              <li key={n.href}>
                <Link href={n.href} className="block rounded-md px-2 py-2 text-sm text-muted hover:bg-hover hover:text-fg">
                  {n.label}
                </Link>
              </li>
            ))}
          </ul>
        </nav>
      )}
    </header>
  );
}
