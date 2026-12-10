"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import { BadgeCheck, CircleAlert, Crosshair, FileSignature, ShieldAlert, ShieldCheck, ShieldOff } from "lucide-react";
import {
  Badge,
  Button,
  Checkbox,
  Dialog,
  DialogBody,
  DialogContent,
  DialogFooter,
  DialogHeader,
  EmptyState,
  ErrorNotice,
  Field,
  Input,
  NativeSelect,
  Panel,
  PanelHeader,
  SkeletonRows,
  Textarea,
  toast,
} from "@cyberditto/ui";
import {
  api,
  ApiError,
  continuousApi,
  type Me,
  type ProvenFix,
  type ProvenFixes,
  type ScheduledScan,
  type StandingAuthorisation,
  type StandingAuthorisations,
  type StandingPeriod,
} from "@/lib/api";
import { formatDateTime, formatRelative, plural } from "@/lib/format";
import { stoppedVerb } from "@/lib/drift";
import { useInfoToggle } from "@/components/info-toggle";

const PERIOD_WORD: Record<StandingPeriod, string> = { day: "day", week: "week" };
const EVERY_WORD: Record<StandingPeriod, string> = { day: "every day", week: "every week" };

/** "Last validated" for a fix: when an attack last proved it, and whether the latest re-run held. */
function Validated({ fix }: { fix: ProvenFix }) {
  return (
    <span className="text-xs text-muted">
      <span title={formatDateTime(fix.last_validated_at)}>{formatRelative(fix.last_validated_at)}</span>
      {fix.last_check && !fix.last_check.held && (
        <Badge size="sm" tone="danger" className="ml-1.5" title={`The re-run on ${formatDateTime(fix.last_check.at)} no longer showed this fix working`}>
          did not hold {formatRelative(fix.last_check.at)}
        </Badge>
      )}
    </span>
  );
}

/**
 * "Proven fixes and re-tests" on a machine's page. Lists what the
 * machine's twins proved, when each fix was last validated, and the
 * machine's standing authorisation: an approver's signed, bounded,
 * revocable permission for CyberDitto to re-run exactly those fixes'
 * proving attacks on the twin when a scheduled scan shows one undone, and
 * optionally on a fixed interval. Without one, an undone fix is only
 * flagged and an approver starts each re-test.
 */
export function StandingAuthorisationPanel({ assetId, me }: { assetId: string; me: Me | null }) {
  const [fixes, setFixes] = useState<ProvenFixes | null>(null);
  const [auths, setAuths] = useState<StandingAuthorisations | null>(null);
  const [recent, setRecent] = useState<ScheduledScan[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [signOpen, setSignOpen] = useState(false);
  const [retest, setRetest] = useState<ProvenFix[] | null>(null);
  const [revoking, setRevoking] = useState(false);
  const approver = me?.approver === true && me.role !== "viewer";

  const info = useInfoToggle(
    "How standing authorisations work",
    <>
      <p>
        <span className="font-medium text-fg">Proven fixes.</span> A fix is proven when a twin of this machine ran an attack, applied the fix and
        ran the attack again, and the attack was then stopped, raised an alert or got recorded. Those attacks are the fix&apos;s proving tests.
      </p>
      <p>
        <span className="font-medium text-fg">Without an authorisation</span>, CyberDitto only alerts when a scan shows a proven fix undone. An
        approver starts each re-test, as for any run.
      </p>
      <p>
        <span className="font-medium text-fg">With one</span>, an approver signs once, with their password, for CyberDitto to re-run{" "}
        <span className="text-fg">only</span> the proving tests of the fixes they pick, <span className="text-fg">only</span> on the twin they
        pick, at most a set number of times a day or week, for up to 90 days. Every run still goes through the normal preflight (lab isolation,
        the pinned attack catalog, run limits) and can be stopped with its kill switch. It is recorded in the audit log and can be revoked at any
        time. The Copilot can&apos;t create one or start its runs.
      </p>
      <p>
        <span className="font-medium text-fg">Keep validating</span> re-runs every authorised proving test daily or weekly even when nothing
        changed, so a fix that silently stops working (an update, a new exception) shows up in the trend.
      </p>
    </>,
  );

  const load = useCallback(async () => {
    try {
      const [f, a, sched] = await Promise.all([
        continuousApi.getProvenFixes(assetId),
        continuousApi.listStandingAuthorisations(assetId),
        continuousApi.getScanSchedule(assetId).catch(() => null),
      ]);
      setFixes(f);
      setAuths(a);
      setRecent(sched?.recent ?? []);
      setError(null);
    } catch (err) {
      setError(err instanceof ApiError && err.status === 404 ? "Proven fixes and re-tests are not available on this server." : "Could not load the proven fixes.");
    }
  }, [assetId]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- data fetch on mount; state is set after the request resolves
    load();
  }, [load]);

  const active = auths?.authorisations.find((a) => a.active) ?? null;
  const retestable = useMemo(() => (fixes?.fixes ?? []).filter((f) => f.tests.length > 0), [fixes]);
  // The newest scheduled scan's undone fixes, when nothing re-tested them.
  const undone = useMemo(() => {
    const last = recent.find((r) => r.checked_at);
    if (!last || (last.outcome !== "undone_alert" && last.outcome !== "retest_refused")) return [];
    return retestable.filter((f) => last.undone_controls.includes(f.control_id));
  }, [recent, retestable]);

  async function revoke(a: StandingAuthorisation) {
    setRevoking(true);
    try {
      await continuousApi.revokeStandingAuthorisation(a.id);
      toast.success("Standing authorisation revoked", { description: "CyberDitto will not start any more runs under it." });
      await load();
    } catch (err) {
      toast.error(err instanceof ApiError ? err.detail || err.message : "Could not revoke it.");
    } finally {
      setRevoking(false);
    }
  }

  const twinName = (id: string) => fixes?.twins.find((t) => t.id === id)?.name ?? "a twin";

  return (
    <Panel aria-labelledby="proven-fixes-h" id="proven-fixes" className="scroll-mt-20">
      <PanelHeader
        id="proven-fixes-h"
        title="Proven fixes and re-tests"
        description="Fixes a twin of this machine proved against real attacks, when each was last validated, and who may re-test them automatically."
        actions={
          <div className="flex items-center gap-2">
            {approver && retestable.length > 0 && (
              <Button size="sm" variant="secondary" leadingIcon={<Crosshair />} onClick={() => setRetest(retestable)}>
                Re-test now
              </Button>
            )}
            {info.button}
          </div>
        }
      />
      {info.panel}
      {error ? (
        <ErrorNotice className="m-4">{error}</ErrorNotice>
      ) : fixes === null || auths === null ? (
        <SkeletonRows rows={3} />
      ) : fixes.fixes.length === 0 ? (
        <EmptyState
          compact
          icon={<ShieldCheck />}
          title="No fix proved on a twin of this machine yet"
          description="Build a twin, then run an attack scenario with “Prove the fixes”. Fixes that change an attack's result are listed here and can then be re-tested on a schedule."
          action={
            <Button asChild size="sm" variant="secondary">
              <Link href="/emulation">Run an attack scenario</Link>
            </Button>
          }
        />
      ) : (
        <div className="space-y-4 px-4 py-4">
          {undone.length > 0 && (
            <div role="alert" className="flex flex-wrap items-start gap-3 rounded-lg border border-danger/40 bg-danger/[0.08] px-4 py-3">
              <ShieldAlert className="mt-0.5 size-5 shrink-0 text-danger" aria-hidden />
              <div className="min-w-0 flex-1 text-sm">
                <p className="font-medium text-fg">The last scheduled scan undid {plural(undone.length, "proven fix", "proven fixes")}</p>
                <p className="mt-0.5 text-muted">
                  {!active
                    ? `Nothing re-tested ${undone.length === 1 ? "it" : "them"}: there is no standing authorisation for this machine.`
                    : undone.some((f) => active.control_ids.includes(f.control_id))
                      ? "The standing authorisation's re-test did not start (see its runs below)."
                      : `The standing authorisation does not cover ${undone.length === 1 ? "it" : "them"}, so nothing re-tested ${undone.length === 1 ? "it" : "them"}.`}{" "}
                  {approver ? "Re-test now to see whether the attacks get through again." : "An approver can re-test now."}
                </p>
              </div>
              {approver && (
                <Button size="sm" variant="primary" leadingIcon={<Crosshair />} onClick={() => setRetest(undone)}>
                  Re-test now
                </Button>
              )}
            </div>
          )}

          <ul className="divide-y divide-line rounded-md border border-line" aria-label="Proven fixes">
            {fixes.fixes.map((f) => (
              <li key={f.control_id} className="px-3 py-2.5">
                <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
                  <span className="min-w-0 flex-1">
                    <span className="block text-sm text-fg">{f.title || f.control_id}</span>
                    <span className="block text-2xs text-subtle">
                      <span className="font-mono">{f.control_id}</span> ·{" "}
                      {f.tests.length > 0 ? plural(f.tests.length, "proving attack") : "proved by the twin's own check, no attack to re-run"}
                      {active?.control_ids.includes(f.control_id) && (
                        <Badge size="sm" tone="accent" className="ml-1.5">
                          authorised
                        </Badge>
                      )}
                    </span>
                  </span>
                  <span className="text-2xs text-subtle">
                    Last validated <Validated fix={f} />
                  </span>
                </div>
                {f.tests.length > 0 && (
                  <ul className="mt-1 space-y-0.5 text-xs text-muted">
                    {f.tests.map((t) => (
                      <li key={t.guid}>
                        {stoppedVerb(t.after)} the attack <span className="text-fg">{t.name}</span> <span className="font-mono text-subtle">({t.technique_id})</span>
                      </li>
                    ))}
                  </ul>
                )}
              </li>
            ))}
          </ul>

          {active ? (
            <ActiveAuthorisation a={active} twinName={twinName(active.twin_id)} me={me} approver={approver} revoking={revoking} onRevoke={() => revoke(active)} />
          ) : (
            <div className="flex flex-wrap items-start gap-3 rounded-lg border border-line bg-inset px-4 py-3">
              <ShieldOff className="mt-0.5 size-5 shrink-0 text-subtle" aria-hidden />
              <div className="min-w-0 flex-1 text-sm">
                <p className="font-medium text-fg">No standing authorisation</p>
                <p className="mt-0.5 text-xs text-muted">
                  When a scan shows one of these fixes undone, CyberDitto alerts you and an approver starts the re-test. An approver can instead
                  authorise CyberDitto to re-run the proving attacks itself, within limits they set.
                </p>
              </div>
              {approver && retestable.length > 0 && (fixes.twins.some((t) => t.state !== "destroyed") ? (
                <Button size="sm" variant="secondary" leadingIcon={<FileSignature />} onClick={() => setSignOpen(true)}>
                  Authorise re-tests
                </Button>
              ) : (
                <p className="text-xs text-subtle">Build a twin of this machine first.</p>
              ))}
            </div>
          )}

          {auths.authorisations.filter((a) => !a.active).length > 0 && (
            <details className="text-xs text-muted">
              <summary className="cursor-pointer text-subtle hover:text-fg">Earlier authorisations</summary>
              <ul className="mt-2 space-y-1">
                {auths.authorisations
                  .filter((a) => !a.active)
                  .map((a) => (
                    <li key={a.id}>
                      Signed {formatDateTime(a.created_at)} for {plural(a.control_ids.length, "fix", "fixes")};{" "}
                      {a.revoked_at ? `revoked ${formatDateTime(a.revoked_at)}` : `expired ${formatDateTime(a.expires_at)}`}; {plural(a.runs.length, "run")} started.
                    </li>
                  ))}
              </ul>
            </details>
          )}
        </div>
      )}

      {fixes && auths && signOpen && (
        <SignDialog
          assetId={assetId}
          fixes={retestable}
          twins={fixes.twins.filter((t) => t.state !== "destroyed")}
          statement={auths.statement}
          limits={auths.limits}
          onClose={() => setSignOpen(false)}
          onSigned={async () => {
            setSignOpen(false);
            await load();
          }}
        />
      )}
      {fixes && retest && <RetestDialog fixes={retest} twins={fixes.twins.filter((t) => t.state !== "destroyed")} onClose={() => setRetest(null)} />}
    </Panel>
  );
}

function ActiveAuthorisation({
  a,
  twinName,
  me,
  approver,
  revoking,
  onRevoke,
}: {
  a: StandingAuthorisation;
  twinName: string;
  me: Me | null;
  approver: boolean;
  revoking: boolean;
  onRevoke: () => void;
}) {
  const [now] = useState(() => Date.now());
  const daysLeft = Math.max(0, Math.ceil((new Date(a.expires_at).getTime() - now) / 86_400_000));
  return (
    <section aria-labelledby="standing-auth-h" className="rounded-lg border border-accent/30 bg-accent-soft/40 px-4 py-3">
      <div className="flex flex-wrap items-start gap-3">
        <BadgeCheck className="mt-0.5 size-5 shrink-0 text-accent" aria-hidden />
        <div className="min-w-0 flex-1 text-sm">
          <h3 id="standing-auth-h" className="font-medium text-fg">
            Standing authorisation: active
          </h3>
          <ul className="mt-1 space-y-0.5 text-xs text-muted">
            <li>
              Re-runs {plural(a.test_guids.length, "proving attack")} for {plural(a.control_ids.length, "fix", "fixes")} on{" "}
              <span className="text-fg">{twinName}</span> when a scheduled scan shows one undone.
            </li>
            <li>
              At most {plural(a.max_runs, "run")} per {PERIOD_WORD[a.period]}.{" "}
              {a.validate_every
                ? `Keeps validating ${EVERY_WORD[a.validate_every]}${a.next_validation_at ? `, next ${formatRelative(a.next_validation_at)}` : ""}.`
                : "Does not re-run on a timer."}
            </li>
            <li>
              Signed by {a.created_by === me?.user_id ? "you" : <span className="font-mono">{a.created_by.slice(0, 8)}</span>} on{" "}
              {formatDateTime(a.created_at)}; expires {formatDateTime(a.expires_at)} ({plural(daysLeft, "day")} left).
            </li>
            {a.note && <li>Note: {a.note}</li>}
          </ul>
        </div>
        {approver && (
          <Button size="sm" variant="danger-outline" loading={revoking} onClick={onRevoke}>
            Revoke
          </Button>
        )}
      </div>
      {a.runs.length > 0 ? (
        <ul className="mt-3 divide-y divide-line rounded-md border border-line bg-surface text-xs" aria-label="Runs started under this authorisation">
          {a.runs.map((r) => (
            <li key={r.id} className="flex flex-wrap items-start gap-x-3 gap-y-1 px-3 py-2">
              <span className="w-28 shrink-0 text-subtle" title={formatDateTime(r.created_at)}>
                {formatRelative(r.created_at)}
              </span>
              <Badge size="sm" tone={r.reason === "regression" ? "danger" : "neutral"}>
                {r.reason === "regression" ? "fix undone" : "keep validating"}
              </Badge>
              <span className="min-w-0 flex-1 text-muted">
                {r.detail || "starting"}
                {r.run_id && (
                  <>
                    {" "}
                    <Link href={`/emulation/runs/${r.run_id}`} className="whitespace-nowrap text-fg underline underline-offset-2 hover:text-accent">
                      Open the run
                    </Link>
                  </>
                )}
              </span>
            </li>
          ))}
        </ul>
      ) : (
        <p className="mt-2 text-xs text-subtle">No run has been started under it yet.</p>
      )}
    </section>
  );
}

type TwinOption = ProvenFixes["twins"][number];

function SignDialog({
  assetId,
  fixes,
  twins,
  statement,
  limits,
  onClose,
  onSigned,
}: {
  assetId: string;
  fixes: ProvenFix[];
  twins: TwinOption[];
  statement: string;
  limits: StandingAuthorisations["limits"];
  onClose: () => void;
  onSigned: () => void | Promise<void>;
}) {
  const [twinId, setTwinId] = useState(twins.find((t) => t.state === "ready")?.id ?? twins[0]?.id ?? "");
  const [controls, setControls] = useState<string[]>(fixes.map((f) => f.control_id));
  const [maxRuns, setMaxRuns] = useState(1);
  const [period, setPeriod] = useState<StandingPeriod>("day");
  const [every, setEvery] = useState<StandingPeriod | "">("week");
  const [days, setDays] = useState(30);
  const [note, setNote] = useState("");
  const [ack, setAck] = useState(false);
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const tests = new Set(fixes.filter((f) => controls.includes(f.control_id)).flatMap((f) => f.tests.map((t) => t.guid)));

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await continuousApi.createStandingAuthorisation({
        asset_id: assetId,
        twin_id: twinId,
        control_ids: controls,
        max_runs: maxRuns,
        period,
        validate_every: every,
        expires_in_days: days,
        note,
        authorisation_acknowledged: ack,
        password,
      });
      toast.success("Standing authorisation signed", { description: "It is in the audit log, and you can revoke it at any time." });
      await onSigned();
    } catch (err) {
      setError(err instanceof ApiError ? err.detail || err.message : "Could not sign the authorisation.");
      setBusy(false);
    }
  }

  return (
    <Dialog open onOpenChange={(o) => !o && !busy && onClose()}>
      <DialogContent className="max-w-xl">
        <form onSubmit={submit}>
          <DialogHeader
            title="Authorise automatic re-tests"
            description="CyberDitto may then re-run the proving attacks of the fixes you pick, on the twin you pick, without asking again. Nothing else is allowed."
          />
          <DialogBody className="space-y-3">
            <Field label="Twin">
              {({ id }) => (
                <NativeSelect id={id} value={twinId} onChange={(e) => setTwinId(e.target.value)}>
                  {twins.map((t) => (
                    <option key={t.id} value={t.id}>
                      {t.name} ({t.state})
                    </option>
                  ))}
                </NativeSelect>
              )}
            </Field>
            <fieldset>
              <legend className="text-xs font-medium text-muted">Fixes to keep proving</legend>
              <div className="mt-1.5 space-y-1.5">
                {fixes.map((f) => (
                  <label key={f.control_id} className="flex cursor-pointer items-start gap-2 text-sm text-fg">
                    <Checkbox
                      className="mt-0.5"
                      checked={controls.includes(f.control_id)}
                      onCheckedChange={(v) => setControls((c) => (v === true ? [...c, f.control_id] : c.filter((x) => x !== f.control_id)))}
                      aria-label={f.title || f.control_id}
                    />
                    <span>
                      {f.title || f.control_id}
                      <span className="block text-2xs text-subtle">{plural(f.tests.length, "proving attack")}</span>
                    </span>
                  </label>
                ))}
              </div>
              <p className="mt-1 text-2xs text-subtle">{plural(tests.size, "attack")} will be pinned. A run never includes any other test.</p>
            </fieldset>
            <div className="grid gap-3 sm:grid-cols-3">
              <Field label="Most runs">
                {({ id }) => (
                  <Input id={id} type="number" min={1} max={limits.max_runs_per_period} value={maxRuns} onChange={(e) => setMaxRuns(Number(e.target.value))} />
                )}
              </Field>
              <Field label="Per">
                {({ id }) => (
                  <NativeSelect id={id} value={period} onChange={(e) => setPeriod(e.target.value as StandingPeriod)}>
                    <option value="day">day</option>
                    <option value="week">week</option>
                  </NativeSelect>
                )}
              </Field>
              <Field label="Lasts (days)" hint={`At most ${limits.max_days}`}>
                {({ id, describedBy }) => (
                  <Input id={id} type="number" min={1} max={limits.max_days} value={days} onChange={(e) => setDays(Number(e.target.value))} aria-describedby={describedBy} />
                )}
              </Field>
            </div>
            <Field label="Keep validating" hint="Re-run every pinned attack on a timer, even when no scan shows a change.">
              {({ id, describedBy }) => (
                <NativeSelect id={id} value={every} onChange={(e) => setEvery(e.target.value as StandingPeriod | "")} aria-describedby={describedBy}>
                  <option value="">Off: only when a scan shows a fix undone</option>
                  <option value="day">Every day</option>
                  <option value="week">Every week</option>
                </NativeSelect>
              )}
            </Field>
            <Field label="Note (optional)">
              {({ id }) => <Textarea id={id} maxLength={500} value={note} onChange={(e) => setNote(e.target.value)} placeholder="Why, or a ticket reference" />}
            </Field>
            <label className="flex cursor-pointer items-start gap-2.5 rounded-md border border-line bg-inset p-3 text-sm text-fg">
              <Checkbox checked={ack} onCheckedChange={(v) => setAck(v === true)} className="mt-0.5" aria-label="I confirm the standing authorisation statement" />
              <span>{statement}</span>
            </label>
            <Field label="Your password" hint="A standing permission outlives this session, so it needs your password.">
              {({ id, describedBy }) => (
                <Input id={id} type="password" autoComplete="current-password" required value={password} onChange={(e) => setPassword(e.target.value)} aria-describedby={describedBy} />
              )}
            </Field>
            {error && <ErrorNotice>{error}</ErrorNotice>}
          </DialogBody>
          <DialogFooter>
            <Button type="button" variant="ghost" onClick={onClose} disabled={busy}>
              Cancel
            </Button>
            <Button type="submit" variant="primary" loading={busy} disabled={!ack || !twinId || controls.length === 0 || !password} leadingIcon={<FileSignature />}>
              Sign
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

/** "Re-test now": an approver starts one run of the chosen fixes' proving attacks, with fix verification. */
function RetestDialog({ fixes, twins, onClose }: { fixes: ProvenFix[]; twins: TwinOption[]; onClose: () => void }) {
  const router = useRouter();
  const [twinId, setTwinId] = useState(twins.find((t) => t.state === "ready")?.id ?? twins[0]?.id ?? "");
  const [statement, setStatement] = useState<string | null>(null);
  const [ack, setAck] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const tests = [...new Map(fixes.flatMap((f) => f.tests).map((t) => [t.guid, t])).values()];

  useEffect(() => {
    api
      .getAttackCatalog()
      .then((c) => setStatement(c.authorisation_statement))
      .catch(() => setError("Could not load the authorisation statement."));
  }, []);

  async function start() {
    setBusy(true);
    setError(null);
    try {
      const run = await api.startRun({ twin_id: twinId, test_guids: tests.map((t) => t.guid), authorisation_acknowledged: ack, verify_fixes: true });
      if (run.status === "preflight_failed") toast.error("Preflight refused the run", { description: "Nothing was executed. The run page lists the checks." });
      router.push(`/emulation/runs/${run.id}`);
    } catch (err) {
      setError(err instanceof ApiError ? err.detail || err.message : "The run could not start.");
      setBusy(false);
    }
  }

  return (
    <Dialog open onOpenChange={(o) => !o && !busy && onClose()}>
      <DialogContent className="max-w-lg">
        <DialogHeader
          title={`Re-test ${plural(fixes.length, "proven fix", "proven fixes")}`}
          description="Runs these fixes' proving attacks on the twin, then applies the fixes there and runs them again, so you see whether the attacks get through without the fix and are stopped with it."
        />
        <DialogBody className="space-y-3">
          {twins.length === 0 ? (
            <ErrorNotice>This machine has no twin to re-test on. Build one first.</ErrorNotice>
          ) : (
            <Field label="Twin">
              {({ id }) => (
                <NativeSelect id={id} value={twinId} onChange={(e) => setTwinId(e.target.value)}>
                  {twins.map((t) => (
                    <option key={t.id} value={t.id}>
                      {t.name} ({t.state})
                    </option>
                  ))}
                </NativeSelect>
              )}
            </Field>
          )}
          <ul className="space-y-0.5 text-xs text-muted" aria-label="Attacks to run">
            {tests.map((t) => (
              <li key={t.guid}>
                <span className="text-fg">{t.name}</span> <span className="font-mono text-subtle">({t.technique_id})</span>
              </li>
            ))}
          </ul>
          {statement && (
            <label className="flex cursor-pointer items-start gap-2.5 rounded-md border border-line bg-inset p-3 text-sm text-fg">
              <Checkbox checked={ack} onCheckedChange={(v) => setAck(v === true)} className="mt-0.5" aria-label="I acknowledge the authorisation statement" />
              <span>{statement}</span>
            </label>
          )}
          <p className="flex items-start gap-1.5 text-xs text-subtle">
            <CircleAlert className="mt-0.5 size-3.5 shrink-0" aria-hidden />
            The run goes through preflight like any other, and its kill switch stays available on the run page.
          </p>
          {error && <ErrorNotice>{error}</ErrorNotice>}
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose} disabled={busy}>
            Cancel
          </Button>
          <Button variant="primary" onClick={start} loading={busy} disabled={!ack || !twinId} leadingIcon={<Crosshair />}>
            Run preflight and start
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
