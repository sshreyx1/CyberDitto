"use client";

import Link from "next/link";
import { useMemo, useState } from "react";
import {
  columnFilteringFeature,
  columnGroupingFeature,
  createColumnHelper,
  createExpandedRowModel,
  createFilteredRowModel,
  createGroupedRowModel,
  createSortedRowModel,
  filterFn_equalsString,
  filterFn_includesString,
  globalFilteringFeature,
  rowExpandingFeature,
  rowSortingFeature,
  sortFn_alphanumeric,
  tableFeatures,
  useTable,
  type ColumnFiltersState,
  type ExpandedState,
  type GroupingState,
  type SortingState,
} from "@tanstack/react-table";
import { ArrowDown, ArrowUp, ChevronRight, ListFilter, Search, X } from "lucide-react";
import {
  Badge,
  Button,
  CodeBlock,
  cn,
  EmptyState,
  Input,
  MetaList,
  Segmented,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Sheet,
  SheetContent,
  SheetSection,
  Table,
  TableContainer,
  TBody,
  TD,
  TH,
  THead,
  TR,
} from "@cyberditto/ui";
import type { Finding, FindingStatus, Severity } from "@/lib/api";
import { techniqueName } from "@/lib/attack";
import { FINDING_STATUS, FindingStatusPill, SEVERITY, SeverityLabel } from "@/lib/status";

const STATUS_ORDER: FindingStatus[] = ["fail", "unknown", "pass", "not_applicable"];
const SEVERITY_ORDER: Severity[] = ["high", "medium", "low"];

const features = tableFeatures({
  columnFilteringFeature,
  globalFilteringFeature,
  filteredRowModel: createFilteredRowModel(),
  filterFns: { includesString: filterFn_includesString, equalsString: filterFn_equalsString },
  rowSortingFeature,
  sortedRowModel: createSortedRowModel(),
  sortFns: { alphanumeric: sortFn_alphanumeric },
  columnGroupingFeature,
  groupedRowModel: createGroupedRowModel(),
  rowExpandingFeature,
  expandedRowModel: createExpandedRowModel(),
});

const helper = createColumnHelper<typeof features, Finding>();

const columns = helper.columns([
  helper.accessor("status", {
    header: "Status",
    sortFn: (a, b) => STATUS_ORDER.indexOf(a.original.status) - STATUS_ORDER.indexOf(b.original.status),
    filterFn: "equalsString",
    enableGlobalFilter: false,
    cell: (info) => <FindingStatusPill status={info.getValue()} bare />,
  }),
  helper.accessor("severity", {
    header: "Severity",
    sortFn: (a, b) => SEVERITY_ORDER.indexOf(a.original.severity) - SEVERITY_ORDER.indexOf(b.original.severity),
    filterFn: "equalsString",
    enableGlobalFilter: false,
    cell: (info) => <SeverityLabel severity={info.getValue()} />,
  }),
  helper.accessor("control_id", {
    header: "Control",
    sortFn: "alphanumeric",
    filterFn: "includesString",
    cell: (info) => <span className="font-mono text-xs text-muted">{info.getValue()}</span>,
  }),
  helper.accessor("title", {
    header: "Title",
    sortFn: "alphanumeric",
    filterFn: "includesString",
    cell: (info) => {
      const f = info.row.original;
      return (
        <span className="block">
          <span className="text-fg">{info.getValue()}</span>
          {f.status === "fail" && f.risk && <span className="block text-xs text-subtle">{f.risk}</span>}
        </span>
      );
    },
  }),
  helper.accessor("category", {
    header: "Category",
    sortFn: "alphanumeric",
    filterFn: "includesString",
    cell: (info) => <span className="text-muted">{info.getValue()}</span>,
  }),
  helper.accessor((f) => f.techniques.join(" "), {
    id: "techniques",
    header: "ATT&CK",
    enableSorting: false,
    filterFn: "includesString",
    cell: (info) => {
      const list = info.row.original.techniques;
      if (list.length === 0) return <span className="text-faint">—</span>;
      return (
        <span className="flex flex-wrap gap-1">
          {list.slice(0, 2).map((t) => (
            <Badge key={t} size="sm" tone="outline" className="font-mono">
              {t}
            </Badge>
          ))}
          {list.length > 2 && <span className="text-2xs text-subtle">+{list.length - 2}</span>}
        </span>
      );
    },
  }),
]);

const DEFAULT_SORT: SortingState = [
  { id: "status", desc: false },
  { id: "severity", desc: false },
  { id: "control_id", desc: false },
];

type GroupBy = "none" | "category" | "status" | "severity";

const GROUP_LABEL: Record<string, (v: string) => string> = {
  status: (v) => FINDING_STATUS[v as FindingStatus]?.label ?? v,
  severity: (v) => SEVERITY[v as Severity]?.label ?? v,
  category: (v) => v,
};

function EvidenceDrawer({ finding, onClose }: { finding: Finding | null; onClose: () => void }) {
  return (
    <Sheet open={finding !== null} onOpenChange={(o) => !o && onClose()}>
      {finding && (
        <SheetContent
          size="lg"
          title={finding.title}
          meta={
            <>
              <FindingStatusPill status={finding.status} />
              <Badge tone="outline">
                <span className="font-mono">{finding.control_id}</span>
              </Badge>
            </>
          }
          description={`${finding.category} control`}
        >
          <SheetSection title="Summary">
            <MetaList
              items={[
                { label: "Status", value: <FindingStatusPill status={finding.status} bare /> },
                { label: "Severity", value: <SeverityLabel severity={finding.severity} /> },
                { label: "Category", value: finding.category },
                { label: "Control", value: <span className="font-mono text-xs">{finding.control_id}</span> },
              ]}
            />
          </SheetSection>
          {finding.status === "fail" && finding.problem && (
            <SheetSection title="In plain words">
              <p className="text-sm text-fg">{finding.problem}</p>
              {finding.risk && <p className="mt-1 text-sm text-muted">What could happen: {finding.risk}</p>}
            </SheetSection>
          )}
          {finding.reason && (
            <SheetSection title="Why">
              <p className="text-sm text-fg">{finding.reason}</p>
            </SheetSection>
          )}
          {finding.expected && (
            <SheetSection title="Expected">
              <p className="text-sm text-fg">{finding.expected}</p>
            </SheetSection>
          )}
          {finding.observed !== null && finding.observed !== undefined && (
            <SheetSection title="Observed (from the snapshot)">
              <CodeBlock>{JSON.stringify(finding.observed, null, 2)}</CodeBlock>
            </SheetSection>
          )}
          {finding.status === "fail" && (
            <SheetSection title="Fix">
              <p className="text-sm text-fg">{finding.remediation}</p>
            </SheetSection>
          )}
          {finding.techniques.length > 0 && (
            <SheetSection title="ATT&CK techniques">
              <ul className="space-y-1">
                {finding.techniques.map((t) => (
                  <li key={t}>
                    <Link href={`/attack?technique=${encodeURIComponent(t)}`} className="group flex items-center gap-2 rounded-md px-1 py-1 text-sm hover:bg-hover">
                      <span className="w-20 font-mono text-xs text-muted">{t}</span>
                      <span className="flex-1 text-fg">{techniqueName(t)}</span>
                      <ChevronRight className="size-3.5 text-faint group-hover:text-fg" aria-hidden />
                    </Link>
                  </li>
                ))}
              </ul>
            </SheetSection>
          )}
        </SheetContent>
      )}
    </Sheet>
  );
}

/**
 * Controls table: search, filter by status/severity, sort by any column,
 * group by category/status/severity, and an evidence drawer per row.
 */
export function FindingsTable({ findings }: { findings: Finding[] }) {
  const [sorting, setSorting] = useState<SortingState>(DEFAULT_SORT);
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([]);
  const [globalFilter, setGlobalFilter] = useState("");
  const [grouping, setGrouping] = useState<GroupingState>([]);
  const [expanded, setExpanded] = useState<ExpandedState>(true);
  const [selected, setSelected] = useState<Finding | null>(null);

  const data = useMemo(() => findings, [findings]);

  const table = useTable({
    features,
    columns,
    data,
    state: { sorting, columnFilters, globalFilter, grouping, expanded },
    onSortingChange: setSorting,
    onColumnFiltersChange: setColumnFilters,
    onGlobalFilterChange: setGlobalFilter,
    onGroupingChange: setGrouping,
    onExpandedChange: setExpanded,
    globalFilterFn: "includesString",
    groupedColumnMode: false,
    enableMultiSort: true,
    getRowId: (f) => f.control_id,
  });

  const statusFilter = (columnFilters.find((f) => f.id === "status")?.value as string | undefined) ?? "all";
  const severityFilter = (columnFilters.find((f) => f.id === "severity")?.value as string | undefined) ?? "all";
  const groupBy: GroupBy = (grouping[0] as GroupBy | undefined) ?? "none";

  function setFilter(id: "status" | "severity", value: string) {
    setColumnFilters((prev) => [...prev.filter((f) => f.id !== id), ...(value === "all" ? [] : [{ id, value }])]);
  }

  const counts = useMemo(() => {
    const c: Record<string, number> = { all: findings.length };
    findings.forEach((f) => (c[f.status] = (c[f.status] ?? 0) + 1));
    return c;
  }, [findings]);

  const rows = table.getRowModel().rows;
  const filtered = columnFilters.length > 0 || globalFilter !== "";
  const leafCount = table.getFilteredRowModel().rows.length;

  return (
    <div>
      <div className="flex flex-wrap items-center gap-2 border-b border-line px-4 py-2.5">
        <Segmented
          label="Filter by status"
          value={statusFilter}
          onValueChange={(v) => setFilter("status", v)}
          options={[
            { value: "all", label: "All", count: counts.all },
            ...STATUS_ORDER.map((s) => ({ value: s, label: FINDING_STATUS[s].label, count: counts[s] ?? 0 })),
          ]}
        />
        <div className="relative ml-auto">
          <Search className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-faint" aria-hidden />
          <Input
            value={globalFilter}
            onChange={(e) => setGlobalFilter(e.target.value)}
            placeholder="Search controls"
            aria-label="Search controls"
            className="w-56 pl-8"
          />
        </div>
        <Select value={severityFilter} onValueChange={(v) => setFilter("severity", v)}>
          <SelectTrigger className="w-36" aria-label="Filter by severity">
            <ListFilter className="size-3.5 text-subtle" aria-hidden />
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">Any severity</SelectItem>
            {SEVERITY_ORDER.map((s) => (
              <SelectItem key={s} value={s}>
                {SEVERITY[s].label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Select value={groupBy} onValueChange={(v) => setGrouping(v === "none" ? [] : [v])}>
          <SelectTrigger className="w-40" aria-label="Group rows">
            <span className="text-subtle">Group:</span>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="none">None</SelectItem>
            <SelectItem value="category">Category</SelectItem>
            <SelectItem value="status">Status</SelectItem>
            <SelectItem value="severity">Severity</SelectItem>
          </SelectContent>
        </Select>
        {filtered && (
          <Button
            variant="ghost"
            size="sm"
            leadingIcon={<X />}
            onClick={() => {
              setColumnFilters([]);
              setGlobalFilter("");
            }}
          >
            Clear
          </Button>
        )}
      </div>

      {rows.length === 0 ? (
        <EmptyState compact title="No controls match" description="Try a different status, severity or search." />
      ) : (
        <TableContainer>
          <Table>
            <THead>
              {table.getHeaderGroups().map((group) => (
                <TR key={group.id}>
                  {group.headers.map((header) => {
                    const sorted = header.column.getIsSorted();
                    const canSort = header.column.getCanSort();
                    return (
                      <TH key={header.id} aria-sort={sorted === "asc" ? "ascending" : sorted === "desc" ? "descending" : undefined}>
                        {canSort ? (
                          <button
                            type="button"
                            onClick={header.column.getToggleSortingHandler()}
                            className="inline-flex items-center gap-1 uppercase hover:text-fg"
                          >
                            <table.FlexRender header={header} />
                            {sorted === "asc" && <ArrowUp className="size-3" aria-hidden />}
                            {sorted === "desc" && <ArrowDown className="size-3" aria-hidden />}
                          </button>
                        ) : (
                          <table.FlexRender header={header} />
                        )}
                      </TH>
                    );
                  })}
                </TR>
              ))}
            </THead>
            <TBody>
              {rows.map((row) => {
                if (row.getIsGrouped()) {
                  const groupId = row.groupingColumnId ?? "";
                  const value = String(row.groupingValue ?? "");
                  const open = row.getIsExpanded();
                  return (
                    <TR key={row.id} className="bg-inset">
                      <TD colSpan={columns.length} className="h-9">
                        <button type="button" onClick={row.getToggleExpandedHandler()} aria-expanded={open} className="inline-flex items-center gap-2 text-sm font-medium text-fg">
                          <ChevronRight className={cn("size-3.5 text-subtle transition-transform duration-100", open && "rotate-90")} aria-hidden />
                          {GROUP_LABEL[groupId]?.(value) ?? value}
                          <span className="font-normal tabular-nums text-subtle">{row.subRows.length}</span>
                        </button>
                      </TD>
                    </TR>
                  );
                }
                return (
                  <TR
                    key={row.id}
                    data-interactive="true"
                    data-selected={selected?.control_id === row.original.control_id}
                    onClick={() => setSelected(row.original)}
                  >
                    {row.getAllCells().map((cell) =>
                      cell.column.id === "title" ? (
                        <TD key={cell.id} className="max-w-[28rem]">
                          <button
                            type="button"
                            className="w-full truncate text-left hover:underline"
                            onClick={(e) => {
                              e.stopPropagation();
                              setSelected(row.original);
                            }}
                          >
                            <table.FlexRender cell={cell} />
                          </button>
                        </TD>
                      ) : (
                        <TD key={cell.id}>{cell.getIsPlaceholder() ? null : <table.FlexRender cell={cell} />}</TD>
                      ),
                    )}
                  </TR>
                );
              })}
            </TBody>
          </Table>
        </TableContainer>
      )}
      <div className="border-t border-line px-4 py-2 text-xs text-subtle">
        {leafCount === findings.length ? `${findings.length} controls` : `${leafCount} of ${findings.length} controls`}
        <span className="text-faint"> · click a row for evidence · shift-click a header to sort by several columns</span>
      </div>

      <EvidenceDrawer finding={selected} onClose={() => setSelected(null)} />
    </div>
  );
}
