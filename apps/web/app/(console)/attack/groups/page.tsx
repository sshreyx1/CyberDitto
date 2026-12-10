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
        title="Threat groups"
        description="The techniques MITRE ATT&CK has seen each group use, set against what the pinned catalog can test and what your twins showed. Technique overlap only: it is not an emulation of any group."
      />
      <Suspense fallback={<Skeleton className="h-64" />}>
        <CoverageTabs />
        <ThreatGroupsView />
      </Suspense>
    </Page>
  );
}
