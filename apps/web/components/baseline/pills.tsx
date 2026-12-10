import { ArrowDown, ArrowUp, CircleCheck, CircleDashed, CircleHelp, CircleMinus, CircleX, LoaderCircle, Minus, OctagonX, ShieldCheck } from "lucide-react";
import type { ReactNode } from "react";
import { StatusPill } from "@cyberditto/ui";
import type { BaselineAttackDelta, BaselineControlDelta, BaselineVerdict } from "@/lib/api";
import { ATTACK_EFFECT, CONTROL_EFFECT, VERDICT } from "@/lib/baseline";

const VERDICT_ICON: Record<BaselineVerdict, ReactNode> = {
  go: <ShieldCheck />,
  no_go: <OctagonX />,
  inconclusive: <CircleHelp />,
  pending: <LoaderCircle className="animate-spin" />,
};

export function VerdictPill({ verdict, className }: { verdict: BaselineVerdict; className?: string }) {
  const v = VERDICT[verdict];
  return <StatusPill tone={v.tone} icon={VERDICT_ICON[verdict]} label={v.label} title={v.explain} className={className} />;
}

const CONTROL_ICON: Record<BaselineControlDelta["effect"], ReactNode> = {
  improved: <CircleCheck />,
  weakened: <CircleX />,
  changed: <CircleDashed />,
  unchanged: <CircleMinus />,
};

export function ControlEffectPill({ effect }: { effect: BaselineControlDelta["effect"] }) {
  const e = CONTROL_EFFECT[effect];
  return <StatusPill tone={e.tone} icon={CONTROL_ICON[effect]} label={e.label} />;
}

const ATTACK_ICON: Record<BaselineAttackDelta["effect"], ReactNode> = {
  improved: <ArrowUp />,
  worse: <ArrowDown />,
  same: <Minus />,
  unclear: <CircleHelp />,
};

export function AttackEffectPill({ effect }: { effect: BaselineAttackDelta["effect"] }) {
  const e = ATTACK_EFFECT[effect];
  return <StatusPill tone={e.tone} icon={ATTACK_ICON[effect]} label={e.label} />;
}
