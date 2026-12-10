"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { ChevronsUpDown, Keyboard, LogOut, Monitor, Moon, PanelLeft, Search, Settings, Sun } from "lucide-react";
import {
  cn,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  IconButton,
  Kbd,
  Tooltip,
} from "@cyberditto/ui";
import type { Me } from "@/lib/api";
import { useTheme, type ThemePreference } from "@/lib/theme";
import { visibleNav, type Features } from "./nav";
import { LogoMark } from "./logo";
import { ModKbd } from "./mod-key";

export function isActive(pathname: string, href: string): boolean {
  return pathname === href || pathname.startsWith(`${href}/`);
}

export function Sidebar({
  collapsed,
  onToggle,
  me,
  onOpenPalette,
  onOpenShortcuts,
  onLogout,
  features,
}: {
  features: Features;
  collapsed: boolean;
  onToggle: () => void;
  me: Me | null;
  onOpenPalette: () => void;
  onOpenShortcuts: () => void;
  onLogout: () => void;
}) {
  const pathname = usePathname();
  const router = useRouter();
  const { preference, setPreference } = useTheme();

  return (
    <aside
      aria-label="Primary"
      className={cn(
        "sticky top-0 flex h-dvh shrink-0 flex-col border-r border-line bg-sidebar transition-[width] duration-150",
        collapsed ? "w-[52px]" : "w-[228px]",
      )}
    >
      <div className={cn("flex h-12 items-center gap-1 px-2.5", collapsed && "justify-center px-0")}>
        <DropdownMenu>
          <DropdownMenuTrigger
            className={cn(
              "flex h-8 min-w-0 items-center gap-2 rounded-md px-1.5 text-left hover:bg-hover",
              collapsed ? "w-8 justify-center px-0" : "flex-1",
            )}
            aria-label={collapsed ? "Workspace and account" : undefined}
          >
            <span className="inline-flex size-5 shrink-0 items-center justify-center">
              <LogoMark className="size-5" motion="intro" />
            </span>
            {!collapsed && (
              <>
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-sm font-medium leading-tight text-fg">CyberDitto</span>
                  <span className="block truncate font-mono text-2xs leading-tight text-subtle">
                    {me ? `ws ${me.workspace_id.slice(0, 8)}` : "workspace"}
                  </span>
                </span>
                <ChevronsUpDown className="size-3.5 shrink-0 text-faint" aria-hidden />
              </>
            )}
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" className="w-60">
            {me && (
              <>
                <DropdownMenuLabel>
                  <span className="block truncate text-fg">{me.email}</span>
                  <span className="block text-2xs">
                    {me.role}
                    {me.approver ? " · approver" : ""}
                  </span>
                </DropdownMenuLabel>
                <DropdownMenuSeparator />
              </>
            )}
            <DropdownMenuLabel>Theme</DropdownMenuLabel>
            <DropdownMenuRadioGroup value={preference} onValueChange={(v) => setPreference(v as ThemePreference)}>
              <DropdownMenuRadioItem value="dark">
                <Moon aria-hidden /> Dark
              </DropdownMenuRadioItem>
              <DropdownMenuRadioItem value="light">
                <Sun aria-hidden /> Light
              </DropdownMenuRadioItem>
              <DropdownMenuRadioItem value="system">
                <Monitor aria-hidden /> System
              </DropdownMenuRadioItem>
            </DropdownMenuRadioGroup>
            <DropdownMenuSeparator />
            <DropdownMenuItem icon={<Settings />} onSelect={() => router.push("/settings")}>
              Settings and members
            </DropdownMenuItem>
            <DropdownMenuItem icon={<Keyboard />} shortcut="?" onSelect={onOpenShortcuts}>
              Keyboard shortcuts
            </DropdownMenuItem>
            <DropdownMenuItem icon={<LogOut />} onSelect={onLogout}>
              Log out
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>

      <div className={cn("px-2.5 pb-2", collapsed && "px-2")}>
        {collapsed ? (
          <Tooltip content="Search" side="right" shortcut={<ModKbd k="K" />}>
            <IconButton aria-label="Search and commands" onClick={onOpenPalette}>
              <Search />
            </IconButton>
          </Tooltip>
        ) : (
          <button
            type="button"
            onClick={onOpenPalette}
            className="flex h-8 w-full items-center gap-2 rounded-md border border-line bg-bg px-2 text-sm text-subtle transition-colors duration-100 hover:border-line-strong hover:text-muted"
          >
            <Search className="size-3.5" aria-hidden />
            <span className="flex-1 text-left">Search…</span>
            <ModKbd k="K" />
          </button>
        )}
      </div>

      <nav className="flex-1 overflow-y-auto px-2.5 pb-3" aria-label="Console">
        {visibleNav(features).map((section, i) => (
          <div key={section.label ?? i} className={cn(i > 0 && "mt-4")}>
            {section.label && !collapsed && (
              <div className="mb-1 px-2 text-2xs font-medium uppercase tracking-[0.06em] text-faint">{section.label}</div>
            )}
            {section.label && collapsed && <div className="mx-auto mb-2 h-px w-5 bg-line" aria-hidden />}
            <ul className="space-y-px">
              {section.items.map((item) => {
                const active = isActive(pathname, item.href);
                const Icon = item.icon;
                const link = (
                  <Link
                    href={item.href}
                    aria-current={active ? "page" : undefined}
                    className={cn(
                      "relative flex h-8 items-center gap-2.5 rounded-md px-2 text-sm transition-colors duration-100",
                      active ? "bg-active font-medium text-fg" : "text-muted hover:bg-hover hover:text-fg",
                      collapsed && "justify-center px-0",
                    )}
                  >
                    {active && <span className="absolute -left-2.5 top-1.5 h-5 w-0.5 rounded-r bg-accent" aria-hidden />}
                    <Icon className={cn("size-4 shrink-0", active ? "text-fg" : "text-subtle")} aria-hidden />
                    {collapsed ? <span className="sr-only">{item.label}</span> : item.label}
                  </Link>
                );
                return (
                  <li key={item.href}>
                    {collapsed ? (
                      <Tooltip content={item.label} side="right" shortcut={<Kbd>G {item.goKey.toUpperCase()}</Kbd>}>
                        {link}
                      </Tooltip>
                    ) : (
                      link
                    )}
                  </li>
                );
              })}
            </ul>
          </div>
        ))}
      </nav>

      <div className={cn("flex items-center border-t border-line p-2", collapsed ? "justify-center" : "justify-between")}>
        {!collapsed && <span className="truncate px-1 text-2xs text-faint">{me ? me.email : " "}</span>}
        <Tooltip content={collapsed ? "Expand sidebar" : "Collapse sidebar"} side="right" shortcut={<Kbd>[</Kbd>}>
          <IconButton aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"} size="sm" onClick={onToggle}>
            <PanelLeft />
          </IconButton>
        </Tooltip>
      </div>
    </aside>
  );
}
