"use client";
/** Destructive action in two clicks: nothing runs until the Host confirms. */
import { useState } from "react";

interface Props {
  label: string;
  confirmLabel: string;
  confirmAriaLabel: string;
  onConfirm: () => Promise<void>;
}

export function TwoStepConfirmButton({ label, confirmLabel, confirmAriaLabel, onConfirm }: Props) {
  const [step, setStep] = useState<"idle" | "confirm" | "busy">("idle");
  const run = async () => {
    setStep("busy");
    try {
      await onConfirm();
    } finally {
      setStep("idle");
    }
  };
  if (step === "idle") {
    return <button type="button" onClick={() => setStep("confirm")} className="rounded-lg border border-red-700 px-3 py-1 font-semibold text-red-800">{label}</button>;
  }
  return (
    <span className="space-x-2">
      <button type="button" disabled={step === "busy"} onClick={() => void run()} aria-label={confirmAriaLabel}
        className="rounded-lg bg-red-800 px-3 py-1 font-semibold text-white disabled:opacity-60">{confirmLabel}</button>
      <button type="button" disabled={step === "busy"} onClick={() => setStep("idle")} className="rounded-lg border border-slate-400 px-3 py-1">Hủy</button>
    </span>
  );
}
