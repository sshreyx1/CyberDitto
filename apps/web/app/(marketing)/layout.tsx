import { TooltipProvider } from "@cyberditto/ui";
import { SiteFooter } from "@/components/marketing/site-footer";
import { SiteHeader } from "@/components/marketing/site-header";

// The public site: landing, product, how it works, security, changelog,
// about and blog. Server-rendered and static; no analytics script is
// loaded (none is configured; see docs/adr/0018-website-and-demo.md).
export default function MarketingLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <TooltipProvider delayDuration={300}>
      <div className="flex min-h-dvh flex-col bg-bg">
        <SiteHeader />
        <main id="content" tabIndex={-1} className="flex-1 focus-visible:outline-none">
          {children}
        </main>
        <SiteFooter />
      </div>
    </TooltipProvider>
  );
}
