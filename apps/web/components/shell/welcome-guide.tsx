"use client";

import { useEffect, useState, type ReactNode } from "react";
import { useRouter } from "next/navigation";
import { ArrowLeft, ArrowRight, ClipboardCheck, Crosshair, Laptop, Layers, MessagesSquare, RotateCcw, Wrench } from "lucide-react";
import { Button, cn, Dialog, DialogBody, DialogContent, DialogFooter, DialogHeader } from "@cyberditto/ui";
import { api } from "@/lib/api";
import { isDemoMode } from "@/lib/demo/mode";
import { LogoMark } from "./logo";

/** Bump to show the guide again to everyone after it changes. */
const SEEN_KEY = "cd-welcome-v1";
export const OPEN_WELCOME_EVENT = "cd-open-welcome";

interface Step {
  icon: ReactNode;
  title: string;
  body: ReactNode;
}

const STEPS: Step[] = [
  {
    icon: <LogoMark motion="intro" className="size-14" />,
    title: "Welcome to CyberDitto",
    body: "CyberDitto copies a Windows machine's security settings into a sealed virtual machine, its twin, attacks the twin, and tells you which fixes actually stop those attacks. Six steps, about ten minutes.",
  },
  {
    icon: <Laptop className="size-10 text-accent" />,
    title: "1 · Collect: scan a machine",
    body: "Start with the PC you're on. One command in PowerShell reads its security settings (nothing is changed, no files or browsing are read) and sends them here. Other machines work the same way.",
  },
  {
    icon: <Layers className="size-10 text-accent" />,
    title: "2 · Twin: build its copy",
    body: "From the scan, CyberDitto builds a disposable Windows VM with the same settings, on a network that reaches nothing. Every attack runs there, never on the real machine.",
  },
  {
    icon: <ClipboardCheck className="size-10 text-accent" />,
    title: "3 · Assess: see what's weak",
    body: "Each setting is checked against a hardening baseline and explained in plain words. Anything CyberDitto couldn't read is shown as unknown, never as a pass.",
  },
  {
    icon: <Crosshair className="size-10 text-accent" />,
    title: "4 · Attack the twin",
    body: "Pick attack scenarios (real MITRE ATT&CK techniques) and approve the run. Each attack is judged blocked, detected, logged or missed from the twin's own logs.",
  },
  {
    icon: <Wrench className="size-10 text-accent" />,
    title: "5 · Fix: in the twin first",
    body: "The weaknesses the attacks used are ranked, and their fixes are applied inside the twin. Nothing changes on the real machine yet.",
  },
  {
    icon: <RotateCcw className="size-10 text-accent" />,
    title: "6 · Re-test, then fix the real machine",
    body: (
      <>
        The same attacks run again on the fixed twin. Then download one reviewed PowerShell script with only the fixes that proved themselves, each with an undo. Stuck at any point? Ask{" "}
        <span className="inline-flex items-center gap-1 text-fg">
          <MessagesSquare className="size-3.5" aria-hidden />
          Ditto
        </span>
        , the assistant in the sidebar: it runs on this computer and cites everything it says.
      </>
    ),
  },
];

function seen(): boolean {
  try {
    return window.localStorage.getItem(SEEN_KEY) === "1";
  } catch {
    return true;
  }
}

function markSeen() {
  try {
    window.localStorage.setItem(SEEN_KEY, "1");
  } catch {
    // ignore
  }
}

/**
 * The first-run guide: shown once to someone whose workspace has no
 * machines yet, and again on request (the help dialog). Ends on the home
 * page, where step one is the scan.
 */
export function WelcomeGuide() {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [step, setStep] = useState(0);

  useEffect(() => {
    const show = () => {
      setStep(0);
      setOpen(true);
    };
    window.addEventListener(OPEN_WELCOME_EVENT, show);
    if (!isDemoMode() && !seen()) {
      api
        .listAssets()
        .then((r) => r.assets.length === 0 && show())
        .catch(() => undefined);
    }
    return () => window.removeEventListener(OPEN_WELCOME_EVENT, show);
  }, []);

  function close() {
    markSeen();
    setOpen(false);
  }

  const s = STEPS[step]!;
  const last = step === STEPS.length - 1;
  return (
    <Dialog open={open} onOpenChange={(o) => (o ? setOpen(true) : close())}>
      <DialogContent className="max-w-lg">
        <DialogHeader title={<span className="sr-only">Welcome guide</span>} />
        <DialogBody>
          <div key={step} className="animate-rise flex flex-col items-center px-2 pb-2 text-center">
            <div className="mb-5 flex size-20 items-center justify-center rounded-2xl border border-line bg-inset">{s.icon}</div>
            <h2 className="font-display text-xl font-semibold text-fg">{s.title}</h2>
            <p className="mt-2 text-sm leading-6 text-muted">{s.body}</p>
          </div>
          <ol className="mt-3 flex justify-center" aria-label={`Step ${step + 1} of ${STEPS.length}`}>
            {STEPS.map((x, i) => (
              <li key={x.title}>
                <button
                  type="button"
                  aria-label={`Go to step ${i + 1}`}
                  aria-current={i === step ? "step" : undefined}
                  onClick={() => setStep(i)}
                  className="group flex h-6 min-w-6 items-center justify-center"
                >
                  <span className={cn("block h-1.5 rounded-full transition-all duration-300", i === step ? "w-6 bg-accent" : "w-1.5 bg-line-strong group-hover:bg-subtle")} />
                </button>
              </li>
            ))}
          </ol>
        </DialogBody>
        <DialogFooter className="justify-between">
          {step === 0 ? (
            <Button variant="ghost" onClick={close}>
              Skip
            </Button>
          ) : (
            <Button variant="ghost" leadingIcon={<ArrowLeft />} onClick={() => setStep(step - 1)}>
              Back
            </Button>
          )}
          {last ? (
            <Button
              variant="primary"
              onClick={() => {
                close();
                router.push("/overview");
              }}
            >
              Start with step 1
            </Button>
          ) : (
            <Button variant="primary" onClick={() => setStep(step + 1)}>
              Next <ArrowRight />
            </Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
