"use client";

import { Suspense } from "react";
import { Skeleton } from "@cyberditto/ui";
import { CoverageTabs } from "@/components/coverage-tabs";
import { Page, PageHeader } from "@/components/page";
import { ThreatGroupsView } from "@/components/threat-groups";
import { useCrumb } from "@/components/shell/shell-context";

export default function ThreatGroupsPage() {
  useCrumb("groups", "Threat groups");
  return (
    <Page wide>
      <PageHeader
        title="Coverage map"
        description="How well your twins held up against the techniques MITRE ATT&CK has seen each known attacker group use. Technique overlap only: it is not an emulation of any group."
      />
      <Suspense fallback={<Skeleton className="h-64" />}>
        <CoverageTabs />
        <ThreatGroupsView />
      </Suspense>
    </Page>
  );
}
