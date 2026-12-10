"use client";

import { Suspense, useCallback, useEffect, useState, useSyncExternalStore, type FormEvent } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { Fingerprint, KeyRound, Link2, ShieldCheck, Trash2, UserPlus, Users } from "lucide-react";
import {
  Badge,
  Button,
  Callout,
  Checkbox,
  CodeBlock,
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  EmptyState,
  ErrorNotice,
  Field,
  Input,
  Label,
  NativeSelect,
  Panel,
  PanelHeader,
  SkeletonRows,
  Table,
  TableContainer,
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
  TBody,
  TD,
  TH,
  THead,
  TR,
  toast,
} from "@cyberditto/ui";
import { api, ApiError, type ApiToken, type Invite, type Member, type Passkey, type Role } from "@/lib/api";
import { formatDateTime, formatRelative } from "@/lib/format";
import { passkeyCancelled, passkeysSupported, registerPasskey } from "@/lib/passkeys";
import { Page, PageHeader } from "@/components/page";
import { useShell } from "@/components/shell/shell-context";

type Tab = "account" | "members" | "tokens";
const TABS: Tab[] = ["account", "members", "tokens"];

const ROLES: { value: Role; label: string; hint: string }[] = [
  { value: "owner", label: "Owner", hint: "Everything, including other owners" },
  { value: "admin", label: "Admin", hint: "Everything except changing owners" },
  { value: "analyst", label: "Analyst", hint: "Scan, build twins, run checks" },
  { value: "viewer", label: "Viewer", hint: "Read only" },
];

function message(err: unknown, fallback: string): string {
  return err instanceof ApiError ? err.detail || err.message : fallback;
}

export default function SettingsPage() {
  return (
    <Suspense>
      <Settings />
    </Suspense>
  );
}

function Settings() {
  const params = useSearchParams();
  const router = useRouter();
  const tab = (TABS as string[]).includes(params.get("tab") ?? "") ? (params.get("tab") as Tab) : "account";

  return (
    <Page>
      <PageHeader title="Settings" description="Your account, the people in this workspace, and API tokens." />
      <Tabs value={tab} onValueChange={(v) => router.replace(v === "account" ? "/settings" : `/settings?tab=${v}`, { scroll: false })}>
        <TabsList className="mb-4">
          <TabsTrigger value="account">Account</TabsTrigger>
          <TabsTrigger value="members">Members</TabsTrigger>
          <TabsTrigger value="tokens">API tokens</TabsTrigger>
        </TabsList>
        <TabsContent value="account">
          <Account />
        </TabsContent>
        <TabsContent value="members">
          <MembersTab />
        </TabsContent>
        <TabsContent value="tokens">
          <Tokens />
        </TabsContent>
      </Tabs>
    </Page>
  );
}

// ---- account ---------------------------------------------------------------

function Account() {
  const { me } = useShell();
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [confirm, setConfirm] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    if (next !== confirm) {
      setError("The new passwords don't match.");
      return;
    }
    setError(null);
    setBusy(true);
    try {
      await api.changePassword(current, next);
      setCurrent("");
      setNext("");
      setConfirm("");
      toast.success("Password changed", { description: "You're still signed in here; other sessions were signed out." });
    } catch (err) {
      setError(message(err, "Could not change the password."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="grid gap-4 lg:grid-cols-[1fr_1.4fr]">
      <Panel aria-labelledby="you-h">
        <PanelHeader id="you-h" title="You" />
        <dl className="grid grid-cols-[7rem_1fr] gap-y-3 p-4 text-sm">
          <dt className="text-subtle">Email</dt>
          <dd className="truncate font-mono text-fg">{me?.email ?? "…"}</dd>
          <dt className="text-subtle">Role</dt>
          <dd className="capitalize text-fg">{me?.role ?? "…"}</dd>
          <dt className="text-subtle">Approver</dt>
          <dd className="text-fg">{me ? (me.approver ? "Yes: can approve attack runs and fixes" : "No") : "…"}</dd>
        </dl>
      </Panel>
      <Panel aria-labelledby="pw-h">
        <PanelHeader id="pw-h" title="Change password" description="Other places you're signed in are signed out; this one stays." />
        <form onSubmit={onSubmit} className="space-y-3 p-4">
          <Field label="Current password">
            {(ids) => <Input id={ids.id} aria-describedby={ids.describedBy} type="password" value={current} onChange={(e) => setCurrent(e.target.value)} required autoComplete="current-password" />}
          </Field>
          <Field label="New password" hint="At least 12 characters.">
            {(ids) => (
              <Input id={ids.id} aria-describedby={ids.describedBy} type="password" value={next} onChange={(e) => setNext(e.target.value)} required minLength={12} autoComplete="new-password" />
            )}
          </Field>
          <Field label="Confirm new password">
            {(ids) => (
              <Input id={ids.id} aria-describedby={ids.describedBy} type="password" value={confirm} onChange={(e) => setConfirm(e.target.value)} required minLength={12} autoComplete="new-password" />
            )}
          </Field>
          {error && <ErrorNotice>{error}</ErrorNotice>}
          <Button type="submit" variant="primary" loading={busy} leadingIcon={<KeyRound />}>
            Change password
          </Button>
        </form>
      </Panel>
      <Passkeys />
    </div>
  );
}

// ---- passkeys --------------------------------------------------------------

const noSubscribe = () => () => {};

function Passkeys() {
  const supported = useSyncExternalStore(noSubscribe, passkeysSupported, () => false);
  const [passkeys, setPasskeys] = useState<Passkey[] | null>(null);
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [removing, setRemoving] = useState<Passkey | null>(null);

  const load = useCallback(async () => {
    try {
      setPasskeys((await api.listPasskeys()).passkeys);
    } catch (err) {
      setPasskeys([]);
      setError(message(err, "Could not load your passkeys."));
    }
  }, []);
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- data fetch on mount; state is set after the request resolves
    void load();
  }, [load]);

  async function onAdd(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setBusy(true);
    try {
      const pk = await registerPasskey(name.trim(), password);
      setName("");
      setPassword("");
      toast.success("Passkey added", { description: `You can now sign in with “${pk.name}” instead of your password.` });
      void load();
    } catch (err) {
      if (!passkeyCancelled(err)) setError(message(err, "Could not add the passkey."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Panel aria-labelledby="pk-h" className="lg:col-span-2">
      <PanelHeader
        id="pk-h"
        title="Passkeys"
        description="Sign in with your device's fingerprint, face, PIN or a security key instead of your password. Your password keeps working."
      />
      <form onSubmit={onAdd} className="grid gap-3 p-4 sm:grid-cols-[1fr_1fr_auto] sm:items-end">
        <Field label="Name" hint="Which device or key it is, e.g. Work laptop">
          {(ids) => <Input id={ids.id} aria-describedby={ids.describedBy} value={name} onChange={(e) => setName(e.target.value)} maxLength={64} autoComplete="off" />}
        </Field>
        <Field label="Current password" hint="Needed to add a way to sign in">
          {(ids) => (
            <Input
              id={ids.id}
              aria-describedby={ids.describedBy}
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              required
              autoComplete="current-password"
            />
          )}
        </Field>
        <Button type="submit" variant="primary" loading={busy} disabled={!supported} leadingIcon={<Fingerprint />}>
          Add passkey
        </Button>
      </form>
      {!supported && (
        <div className="px-4 pb-4">
          <Callout>This browser can&apos;t create passkeys. Use a current browser on a device with a screen lock, or a security key.</Callout>
        </div>
      )}
      {error && (
        <div className="px-4 pb-4">
          <ErrorNotice>{error}</ErrorNotice>
        </div>
      )}
      {passkeys === null ? (
        <SkeletonRows rows={2} />
      ) : passkeys.length === 0 ? (
        <EmptyState icon={<Fingerprint />} title="No passkeys yet" description="Add one above to sign in without typing your password." />
      ) : (
        <TableContainer>
          <Table>
            <THead>
              <TR>
                <TH>Name</TH>
                <TH className="w-32">Added</TH>
                <TH className="w-32">Last used</TH>
                <TH className="w-12">
                  <span className="sr-only">Actions</span>
                </TH>
              </TR>
            </THead>
            <TBody>
              {passkeys.map((p) => (
                <TR key={p.id}>
                  <TD className="text-fg">{p.name}</TD>
                  <TD className="text-muted" title={formatDateTime(p.created_at)}>
                    {formatRelative(p.created_at)}
                  </TD>
                  <TD className="text-muted" title={p.last_used_at ? formatDateTime(p.last_used_at) : undefined}>
                    {p.last_used_at ? formatRelative(p.last_used_at) : "never"}
                  </TD>
                  <TD className="text-right">
                    <Button size="sm" variant="ghost" aria-label={`Remove passkey ${p.name}`} onClick={() => setRemoving(p)}>
                      <Trash2 aria-hidden />
                    </Button>
                  </TD>
                </TR>
              ))}
            </TBody>
          </Table>
        </TableContainer>
      )}
      <RemovePasskeyDialog passkey={removing} onClose={() => setRemoving(null)} onRemoved={load} />
    </Panel>
  );
}

function RemovePasskeyDialog({ passkey, onClose, onRemoved }: { passkey: Passkey | null; onClose: () => void; onRemoved: () => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  async function onRemove() {
    if (!passkey) return;
    setBusy(true);
    setError(null);
    try {
      await api.deletePasskey(passkey.id);
      toast.success(`Passkey “${passkey.name}” removed`);
      onRemoved();
      onClose();
    } catch (err) {
      setError(message(err, "Could not remove the passkey."));
    } finally {
      setBusy(false);
    }
  }
  return (
    <Dialog open={passkey !== null} onOpenChange={(o) => !o && !busy && (setError(null), onClose())}>
      <DialogContent>
        <DialogHeader
          title={`Remove passkey “${passkey?.name ?? ""}”?`}
          description="You can no longer sign in with it here. Your password and your other passkeys keep working. Also delete it from the device or password manager that holds it."
        />
        {error && (
          <div className="px-5 pb-2">
            <ErrorNotice>{error}</ErrorNotice>
          </div>
        )}
        <DialogFooter>
          <Button variant="ghost" onClick={onClose} disabled={busy}>
            Cancel
          </Button>
          <Button variant="danger" onClick={onRemove} loading={busy} leadingIcon={<Trash2 />}>
            Remove
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

// ---- members ---------------------------------------------------------------

function MembersTab() {
  const { me } = useShell();
  const canManage = me?.role === "owner" || me?.role === "admin";
  const isOwner = me?.role === "owner";
  const [members, setMembers] = useState<Member[] | null>(null);
  const [invites, setInvites] = useState<Invite[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [removing, setRemoving] = useState<Member | null>(null);

  const load = useCallback(async () => {
    try {
      const r = await api.listMembers();
      setMembers(r.members);
      setInvites(r.invites);
      setError(null);
    } catch (err) {
      setMembers([]);
      setError(message(err, "Could not load the members."));
    }
  }, []);
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- data fetch on mount; state is set after the request resolves
    void load();
  }, [load]);

  async function update(m: Member, patch: { role?: Role; approver?: boolean }) {
    try {
      const u = await api.updateMember(m.user_id, patch);
      setMembers((all) => all?.map((x) => (x.user_id === u.user_id ? { ...u, you: x.you } : x)) ?? null);
      toast.success(`${m.email} updated`);
    } catch (err) {
      toast.error(message(err, "Could not update the member."));
    }
  }

  // An owner can change anyone but themself; an admin can't touch owners.
  const editable = (m: Member) => canManage && !m.you && (isOwner || m.role !== "owner");

  return (
    <div className="space-y-4">
      {error && <ErrorNotice>{error}</ErrorNotice>}
      <Panel aria-labelledby="members-h">
        <PanelHeader id="members-h" title="Members" description="Roles decide what someone can do. Attack runs and fixes also need the approver mark." />
        {members === null ? (
          <SkeletonRows rows={3} />
        ) : members.length === 0 ? (
          <EmptyState icon={<Users />} title="No members to show" />
        ) : (
          <TableContainer>
            <Table>
              <THead>
                <TR>
                  <TH>Email</TH>
                  <TH className="w-44">Role</TH>
                  <TH className="w-28">Approver</TH>
                  <TH className="w-32">Joined</TH>
                  <TH className="w-12">
                    <span className="sr-only">Actions</span>
                  </TH>
                </TR>
              </THead>
              <TBody>
                {members.map((m) => (
                  <TR key={m.user_id}>
                    <TD className="font-mono text-sm text-fg">
                      {m.email}
                      {m.you && (
                        <Badge size="sm" className="ml-2">
                          you
                        </Badge>
                      )}
                    </TD>
                    <TD>
                      {editable(m) ? (
                        <NativeSelect
                          aria-label={`Role of ${m.email}`}
                          value={m.role}
                          onChange={(e) => update(m, { role: e.target.value as Role })}
                          className="h-8 text-sm"
                        >
                          {ROLES.filter((r) => isOwner || r.value !== "owner").map((r) => (
                            <option key={r.value} value={r.value}>
                              {r.label}
                            </option>
                          ))}
                        </NativeSelect>
                      ) : (
                        <span className="capitalize text-muted">{m.role}</span>
                      )}
                    </TD>
                    <TD>
                      {editable(m) && m.role !== "viewer" ? (
                        <Checkbox aria-label={`${m.email} can approve attack runs and fixes`} checked={m.approver} onCheckedChange={(v) => update(m, { approver: v === true })} />
                      ) : m.approver ? (
                        <ShieldCheck className="size-4 text-blocked" aria-label="Approver" />
                      ) : (
                        <span className="text-faint">–</span>
                      )}
                    </TD>
                    <TD className="text-muted" title={formatDateTime(m.joined_at)}>
                      {formatRelative(m.joined_at)}
                    </TD>
                    <TD className="text-right">
                      {editable(m) && (
                        <Button size="sm" variant="ghost" aria-label={`Remove ${m.email}`} onClick={() => setRemoving(m)}>
                          <Trash2 aria-hidden />
                        </Button>
                      )}
                    </TD>
                  </TR>
                ))}
              </TBody>
            </Table>
          </TableContainer>
        )}
      </Panel>

      {canManage && <InvitePanel isOwner={isOwner} invites={invites} onChanged={load} />}

      <RemoveDialog member={removing} onClose={() => setRemoving(null)} onRemoved={load} />
    </div>
  );
}

function RemoveDialog({ member, onClose, onRemoved }: { member: Member | null; onClose: () => void; onRemoved: () => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  async function onRemove() {
    if (!member) return;
    setBusy(true);
    setError(null);
    try {
      await api.removeMember(member.user_id);
      toast.success(`${member.email} was removed`);
      onRemoved();
      onClose();
    } catch (err) {
      setError(message(err, "Could not remove the member."));
    } finally {
      setBusy(false);
    }
  }
  return (
    <Dialog open={member !== null} onOpenChange={(o) => !o && !busy && (setError(null), onClose())}>
      <DialogContent>
        <DialogHeader
          title={`Remove ${member?.email ?? "this member"}?`}
          description="They lose access at once: their sessions end and their API tokens stop working. Their past actions stay in the audit log."
        />
        {error && (
          <div className="px-5 pb-2">
            <ErrorNotice>{error}</ErrorNotice>
          </div>
        )}
        <DialogFooter>
          <Button variant="ghost" onClick={onClose} disabled={busy}>
            Cancel
          </Button>
          <Button variant="danger" onClick={onRemove} loading={busy} leadingIcon={<Trash2 />}>
            Remove
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function InvitePanel({ isOwner, invites, onChanged }: { isOwner: boolean; invites: Invite[]; onChanged: () => void }) {
  const [email, setEmail] = useState("");
  const [role, setRole] = useState<Role>("analyst");
  const [approver, setApprover] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [link, setLink] = useState<{ email: string; url: string } | null>(null);

  async function onInvite(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setBusy(true);
    try {
      const r = await api.createInvite(email.trim(), role, approver && role !== "viewer");
      setLink({ email: r.invite.email, url: `${window.location.origin}/invite#${r.token}` });
      setEmail("");
      setApprover(false);
      onChanged();
    } catch (err) {
      setError(message(err, "Could not create the invite."));
    } finally {
      setBusy(false);
    }
  }

  async function onRevoke(i: Invite) {
    try {
      await api.revokeInvite(i.id);
      toast.success(`Invite for ${i.email} withdrawn`);
      onChanged();
    } catch (err) {
      toast.error(message(err, "Could not withdraw the invite."));
    }
  }

  return (
    <Panel aria-labelledby="invite-h">
      <PanelHeader id="invite-h" title="Invite someone" description="CyberDitto sends no email: you get a link to pass on. It works once, for that email, for 7 days." />
      <form onSubmit={onInvite} className="grid gap-3 p-4 sm:grid-cols-[1fr_13rem_auto_auto] sm:items-start">
        <Field label="Email">
          {(ids) => <Input id={ids.id} aria-describedby={ids.describedBy} type="email" value={email} onChange={(e) => setEmail(e.target.value)} required autoComplete="off" />}
        </Field>
        <Field label="Role" hint={ROLES.find((r) => r.value === role)?.hint}>
          {(ids) => (
            <NativeSelect id={ids.id} aria-describedby={ids.describedBy} value={role} onChange={(e) => setRole(e.target.value as Role)}>
              {ROLES.filter((r) => isOwner || r.value !== "owner").map((r) => (
                <option key={r.value} value={r.value}>
                  {r.label}
                </option>
              ))}
            </NativeSelect>
          )}
        </Field>
        <label className="flex h-9 items-center gap-2 text-sm text-muted sm:mt-6">
          <Checkbox checked={approver && role !== "viewer"} disabled={role === "viewer"} onCheckedChange={(v) => setApprover(v === true)} />
          Approver
        </label>
        <Button type="submit" variant="primary" loading={busy} leadingIcon={<UserPlus />} className="sm:mt-6">
          Create link
        </Button>
      </form>
      {error && (
        <div className="px-4 pb-4">
          <ErrorNotice>{error}</ErrorNotice>
        </div>
      )}
      {link && (
        <div className="animate-rise space-y-2 border-t border-line px-4 py-4">
          <p className="flex items-center gap-2 text-sm text-fg">
            <Link2 className="size-4 text-accent" aria-hidden /> Invite link for <span className="font-mono">{link.email}</span>
          </p>
          <CodeBlock caption="Send this privately: anyone with it can join as that email" wrap>
            {link.url}
          </CodeBlock>
          <p className="text-xs text-subtle">It is shown only now. If it&apos;s lost, withdraw the invite and create another.</p>
        </div>
      )}
      {invites.length > 0 && (
        <div className="border-t border-line">
          <p className="px-4 pt-3 text-xs font-medium uppercase tracking-[0.06em] text-faint">Waiting to join</p>
          <ul className="divide-y divide-line">
            {invites.map((i) => (
              <li key={i.id} className="flex items-center gap-3 px-4 py-2.5 text-sm">
                <span className="min-w-0 flex-1 truncate font-mono text-fg">{i.email}</span>
                <span className="capitalize text-muted">{i.role}</span>
                {i.approver && <ShieldCheck className="size-4 text-blocked" aria-label="Approver" />}
                <span className="text-xs text-subtle" title={formatDateTime(i.expires_at)}>
                  expires {formatRelative(i.expires_at)}
                </span>
                <Button size="sm" variant="ghost" onClick={() => onRevoke(i)}>
                  Withdraw
                </Button>
              </li>
            ))}
          </ul>
        </div>
      )}
    </Panel>
  );
}

// ---- API tokens ------------------------------------------------------------

const EXPIRY = [
  { days: 30, label: "30 days" },
  { days: 90, label: "90 days" },
  { days: 365, label: "1 year" },
];

function tokenState(t: ApiToken, now: number): { label: string; tone: "neutral" | "danger" | "blocked" } {
  if (t.revoked_at) return { label: "revoked", tone: "danger" };
  if (new Date(t.expires_at).getTime() < now) return { label: "expired", tone: "neutral" };
  return { label: "active", tone: "blocked" };
}

function Tokens() {
  const [tokens, setTokens] = useState<ApiToken[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [name, setName] = useState("");
  const [days, setDays] = useState(90);
  const [busy, setBusy] = useState(false);
  const [created, setCreated] = useState<string | null>(null);
  const [now] = useState(() => Date.now());

  const load = useCallback(async () => {
    try {
      setTokens((await api.listApiTokens()).tokens);
    } catch (err) {
      setTokens([]);
      setError(message(err, "Could not load the tokens."));
    }
  }, []);
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- data fetch on mount; state is set after the request resolves
    void load();
  }, [load]);

  async function onCreate(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setBusy(true);
    try {
      const t = await api.createApiToken(name.trim(), days);
      setCreated(t.token);
      setName("");
      void load();
    } catch (err) {
      setError(message(err, "Could not create the token."));
    } finally {
      setBusy(false);
    }
  }

  async function onRevoke(t: ApiToken) {
    try {
      await api.revokeApiToken(t.id);
      toast.success(`${t.name} revoked`);
      void load();
    } catch (err) {
      toast.error(message(err, "Could not revoke the token."));
    }
  }

  return (
    <div className="space-y-4">
      <Panel aria-labelledby="newtok-h">
        <PanelHeader
          id="newtok-h"
          title="New read-only token"
          description="For the MCP server and scripts: it can read posture data and nothing else. It can't start runs, change settings or ask Ditto."
        />
        {/* Labels, controls and the name's hint each share a grid row, so
            the input, the select and the button sit on one line with the
            hint beneath the input. Below sm it stacks in reading order. */}
        <form
          onSubmit={onCreate}
          className="grid grid-cols-1 gap-y-1.5 p-4 sm:grid-cols-[minmax(0,1fr)_10rem_auto] sm:grid-rows-[auto_auto_auto] sm:gap-x-3"
        >
          <Label htmlFor="newtok-name" className="sm:col-start-1 sm:row-start-1">
            Name
          </Label>
          <Input
            id="newtok-name"
            aria-describedby="newtok-name-hint"
            className="sm:col-start-1 sm:row-start-2"
            value={name}
            onChange={(e) => setName(e.target.value)}
            required
            maxLength={80}
          />
          <p id="newtok-name-hint" className="text-xs text-subtle sm:col-start-1 sm:row-start-3">
            What it&apos;s for, e.g. claude-desktop-mcp
          </p>
          <Label htmlFor="newtok-expiry" className="mt-2 sm:col-start-2 sm:row-start-1 sm:mt-0">
            Expires after
          </Label>
          <NativeSelect id="newtok-expiry" className="sm:col-start-2 sm:row-start-2" value={days} onChange={(e) => setDays(Number(e.target.value))}>
            {EXPIRY.map((x) => (
              <option key={x.days} value={x.days}>
                {x.label}
              </option>
            ))}
          </NativeSelect>
          <Button
            type="submit"
            variant="primary"
            loading={busy}
            leadingIcon={<KeyRound />}
            className="mt-3 w-full sm:col-start-3 sm:row-start-2 sm:mt-0 sm:w-auto"
          >
            Create token
          </Button>
        </form>
        {error && (
          <div className="px-4 pb-4">
            <ErrorNotice>{error}</ErrorNotice>
          </div>
        )}
        {created && (
          <div className="animate-rise space-y-2 border-t border-line px-4 py-4">
            <CodeBlock caption="Your token: copy it now, it isn't shown again" wrap>
              {created}
            </CodeBlock>
            <Callout>
              Give it to the MCP server as <span className="font-mono text-xs">CD_MCP_TOKEN</span> (docs/copilot.md). Revoke it here when you no longer need it.
            </Callout>
          </div>
        )}
      </Panel>

      <Panel aria-labelledby="toks-h">
        <PanelHeader id="toks-h" title="Your tokens" description="Upload tokens are made by “Scan from that machine” and last a day." />
        {tokens === null ? (
          <SkeletonRows rows={3} />
        ) : tokens.length === 0 ? (
          <EmptyState icon={<KeyRound />} title="No tokens yet" description="Create one above to connect the MCP server." />
        ) : (
          <TableContainer>
            <Table>
              <THead>
                <TR>
                  <TH>Name</TH>
                  <TH className="w-24">Scope</TH>
                  <TH className="w-28">State</TH>
                  <TH className="w-32">Last used</TH>
                  <TH className="w-32">Expires</TH>
                  <TH className="w-24">
                    <span className="sr-only">Actions</span>
                  </TH>
                </TR>
              </THead>
              <TBody>
                {tokens.map((t) => {
                  const st = tokenState(t, now);
                  return (
                    <TR key={t.id}>
                      <TD className="text-fg">{t.name}</TD>
                      <TD className="font-mono text-xs text-muted">{t.scope}</TD>
                      <TD>
                        <Badge size="sm" tone={st.tone}>
                          {st.label}
                        </Badge>
                      </TD>
                      <TD className="text-muted">{t.last_used_at ? formatRelative(t.last_used_at) : "never"}</TD>
                      <TD className="text-muted" title={formatDateTime(t.expires_at)}>
                        {formatRelative(t.expires_at)}
                      </TD>
                      <TD className="text-right">
                        {st.label === "active" && (
                          <Button size="sm" variant="ghost" onClick={() => onRevoke(t)}>
                            Revoke
                          </Button>
                        )}
                      </TD>
                    </TR>
                  );
                })}
              </TBody>
            </Table>
          </TableContainer>
        )}
      </Panel>
    </div>
  );
}
