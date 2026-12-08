# 0016: Console visual language

- **Status:** accepted
- **Date:** 2026-12-07
- **Amends:** MASTER_PLAN §8.1 (accent colour), ADR 0010 (component tooling)

## Context

Phase 6.5 (ADR 0013) designs the console. The owner's bar: it should look like a professional tool, not like a generated template. That rules out the usual giveaways: purple-to-pink gradients, glassmorphism, emoji icons, centred hero cards, big soft shadows, pastel `rounded-3xl` cards and filler microcopy.

MASTER_PLAN §8.1 suggested a violet→fuchsia accent. In a dense security console, a two-hue gradient competes with the outcome colours (blocked/detected/logged/missed), and those colours carry the actual meaning.

We studied the patterns of well-regarded tools and borrowed patterns only. No assets, copy or branding were taken.
- **Vercel / Geist:** role-based colour scales, monochrome primary actions, Geist type.
- **Linear:** neutral chrome tuned in a perceptual colour space, a quiet sidebar with dense rows, the ⌘K palette and `g`-prefixed navigation.
- **Raycast:** command palette structure, shortcut hints.
- **Stripe docs / Resend:** split sign-in layout, calm empty states.
- **Sentry / Grafana:** dense tables, evidence drawers, terminal-style run output.
- **Wiz / Vanta:** posture summaries that lead to the next action.
- **PlanetScale:** hairline panels and inset code surfaces.

## Decision

**Colour**
- One solid accent, violet: `oklch(0.72 0.13 285)` dark and `oklch(0.5 0.17 285)` light. It is used only for focus rings, selection and the active-nav marker. No fuchsia and no gradients anywhere.
- Primary buttons are monochrome (inverted foreground and background). Destructive actions use a separate `danger-solid` fill. `danger` is the text tone.
- All tokens are OKLCH CSS variables (`--cd-*`) in `packages/ui/src/styles.css`. They are defined for `[data-theme=dark]` (default) and `[data-theme=light]` and mapped into Tailwind v4 with `@theme inline`.
- Surfaces step up in lightness: `bg`, `inset`, `sidebar`, `surface`, `raised`, `hover`, `active`.
- Outcome hues (blocked green, detected blue, logged amber, missed red, neutral grey) sit away from the accent hue.
- Outcome, severity and status are never shown by colour alone. Every `StatusPill` requires an icon and a text label.

**Shape and type**
- 1px hairlines (`line`, `line-strong`) instead of shadows.
- Radii are 4, 6 and 8px.
- Geist Sans and Geist Mono via the `geist` package. Tabular numerals for every number. Body text is 13px, with an 11/12/13/14px scale.
- Icons come from `lucide-react` only.

**Motion and theme**
- Animations are 200ms or less: fade, pop and sheet slide. A `prefers-reduced-motion` rule removes them.
- The theme is set before first paint by an inline script. The run console stays dark in the light theme, inside a `data-theme="dark"` subtree, because it represents terminal output.

**Components**
- `@cyberditto/ui` is built on `radix-ui`, with shadcn-style ownership: the source lives in the repo and is not a dependency.
- Tables use `@tanstack/react-table`, the command palette uses `cmdk`, and toasts use `sonner` (unstyled, themed by our tokens).
- Storybook/Ladle (ADR 0010) is still deferred. For now, Playwright screenshots in `docs/screenshots/` plus axe checks are the visual and accessibility gate.

**Accessibility gate**
- `apps/web/e2e` runs every console page in both themes against a mocked API with synthetic fixtures.
- It fails on any serious or critical axe violation for WCAG 2.0/2.1/2.2 A and AA. Text tokens were tuned until that passed.

## Tooling notes

- **TypeScript for ESLint:** `apps/web` compiles with TypeScript 7 (native, no JS API), which `typescript-eslint` cannot load. `packages/eslint-config` therefore pins TypeScript 6.0.3 for linting only, so the peer dependency resolves inside that package.
- **ESLint version:** pinned to 9.39.5 because `eslint-plugin-react` (via `eslint-config-next`) does not support ESLint 10 yet.
- **radix-ui version:** pinned to 1.8.1, not the newest release. The workspace's pnpm `minimumReleaseAge` policy rejects packages published too recently, and we keep that policy rather than add exclusions.
- **TanStack Table:** v9 (`tableFeatures` / `useTable` API).

## Consequences

- MASTER_PLAN §8.1's violet→fuchsia accent is superseded by the single violet accent above.
- New UI must use the tokens and `@cyberditto/ui` components, not raw colours. `shadow-lg`, `bg-gradient-*` and emoji icons are out of style.
- Adding an accent use beyond focus, selection and active state needs a reason in review.

## Rejected alternatives

- **The violet→fuchsia gradient accent:** it reads as generic and competes with the outcome colours.
- **A coloured (accent-filled) primary button:** it puts too much accent on screen. Monochrome primaries keep the accent meaningful.
- **Shadows and elevation for structure:** they are muddy in dark mode. Hairlines are crisper and denser.

## Revision (2026-12-08): a brand of its own

The first version read as a generic developer-tool template: Geist, near-black blue-grey, monochrome buttons, a violet accent. Owner feedback was that it looked machine-made and wasn't easy to follow. Changed:

- **Type:** Instrument Sans for text, Bricolage Grotesque for page titles and headings, JetBrains Mono for IDs, hashes and commands. All self-hosted by `next/font` at build time.
- **Colour:** a "signal" lime brand (`--cd-brand`, oklch 0.88 0.19 128) on green-black "ink" neutrals. In dark mode primary buttons are lime with ink text; in light mode, where lime can't carry text, they are deep forest and lime is kept for highlights. Outcome colours are unchanged, and the light theme's blocked and detected tones were darkened to keep 4.5:1 on the warmer background.
- **Flow over pages:** the home page is a five-step journey (scan, twin, weak spots, attack and prove the fixes, fix the real machine) that ticks itself off, and the navigation uses everyday words (Machines, Checks, Attack & verify, Coverage map, Ditto).
- **Plain language:** every control has a one-sentence problem and risk, shown wherever a failed control is listed.
- **The authorised-use notice** (§6.4 invariant 10) stays on every console page as a compact note in the top bar; the full warning moved into the attack flow, where it is relevant.

This supersedes "monochrome primaries" above: the brand colour now marks the one primary action on a screen.
