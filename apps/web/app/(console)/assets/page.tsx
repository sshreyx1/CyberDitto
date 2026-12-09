"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { Plus, Server } from "lucide-react";
import { Button, EmptyState, ErrorNotice, Input, Panel, SkeletonRows, Table, TableContainer, TBody, TD, TH, THead, TR, toast } from "@cyberditto/ui";
import { api, ApiError, type Asset } from "@/lib/api";
import { formatDateTime, formatRelative } from "@/lib/format";
import { Page, PageHeader } from "@/components/page";
import { AddMachineChoices, useScanStatus } from "@/components/scan-actions";

export default function AssetsPage() {
  const router = useRouter();
  const [assets, setAssets] = useState<Asset[] | null>(null);
  const [name, setName] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const scan = useScanStatus();

  const refresh = useCallback(async () => {
    try {
      const { assets: list } = await api.listAssets();
      setAssets(list);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Could not load assets.");
    }
  }, []);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- data fetch on mount; state is set after the request resolves
    refresh();
  }, [refresh]);

  async function onCreate(e: FormEvent) {
    e.preventDefault();
    setCreating(true);
    setError(null);
    try {
      await api.createAsset(name);
      toast.success(`Asset “${name}” added`);
      setName("");
      await refresh();
    } catch (err) {
      setError(err instanceof ApiError ? err.detail || err.message : "Could not create the asset.");
    } finally {
      setCreating(false);
    }
  }

  return (
    <Page>
      <PageHeader
        title="Machines"
        description="Each machine you scan. Its settings are read, stored as a snapshot and checked straight away."
        actions={
          <form onSubmit={onCreate} className="flex w-full items-center gap-2 sm:w-auto">
            <Input
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="Name, e.g. finance-laptop-01"
              required
              maxLength={200}
              aria-label="Asset name"
              className="min-w-0 flex-1 sm:w-72 sm:flex-none"
            />
            <Button type="submit" variant="secondary" loading={creating} leadingIcon={<Plus />}>
              {creating ? "Adding..." : "Add by name"}
            </Button>
          </form>
        }
      />

      {error && <ErrorNotice className="mb-4">{error}</ErrorNotice>}

      <div className="mb-6">
        <AddMachineChoices status={scan} onScanned={(_, assetId) => router.push(`/assets/${assetId}`)} />
      </div>

      <Panel>
        {assets === null ? (
          error ? null : <SkeletonRows rows={4} />
        ) : assets.length === 0 ? (
          <EmptyState
            icon={<Server />}
            title="No assets yet"
            description="Name the first machine above. You will upload its collector snapshot from the asset's page."
          />
        ) : (
          <TableContainer>
            <Table>
              <THead>
                <TR>
                  <TH>Name</TH>
                  <TH>Asset ID</TH>
                  <TH>Added</TH>
                  <TH className="text-right">Updated</TH>
                </TR>
              </THead>
              <TBody>
                {assets.map((a) => (
                  <TR key={a.id} data-interactive="true" onClick={() => router.push(`/assets/${a.id}`)}>
                    <TD>
                      <Link href={`/assets/${a.id}`} className="font-medium text-fg hover:underline" onClick={(e) => e.stopPropagation()}>
                        {a.name}
                      </Link>
                    </TD>
                    <TD className="font-mono text-xs text-subtle">{a.id}</TD>
                    <TD className="text-muted" title={formatDateTime(a.created_at)}>
                      {formatRelative(a.created_at)}
                    </TD>
                    <TD className="text-right text-muted" title={formatDateTime(a.updated_at)}>
                      {formatRelative(a.updated_at)}
                    </TD>
                  </TR>
                ))}
              </TBody>
            </Table>
          </TableContainer>
        )}
      </Panel>
    </Page>
  );
}
