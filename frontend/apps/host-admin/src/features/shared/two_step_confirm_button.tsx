/** A destructive action that asks once: the first tap arms it, the second does it. */
"use client";
/** Destructive action in two clicks: nothing runs until the Host confirms. */
import { useState } from "react";
import { BUTTON_DANGER, BUTTON_DANGER_OUTLINE, BUTTON_QUIET } from "./control_classes";

interface Props {
  label: string;
  confirmLabel: string;
  confirmAriaLabel: string;
  warning?: string;
  onConfirm: () => Promise<void>;
}

export function TwoStepConfirmButton({ label, confirmLabel, confirmAriaLabel, warning, onConfirm }: Props) {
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
    return <button type="button" onClick={() => setStep("confirm")} className={BUTTON_DANGER_OUTLINE}>{label}</button>;
  }
  return (
    <span className="inline-flex flex-wrap items-center gap-2">
      {warning ? <span className="text-sm font-semibold text-red-800">{warning}</span> : null}
      <button type="button" disabled={step === "busy"} onClick={() => void run()} aria-label={confirmAriaLabel}
        className={BUTTON_DANGER}>{confirmLabel}</button>
      <button type="button" disabled={step === "busy"} onClick={() => setStep("idle")} className={BUTTON_QUIET}>Hủy</button>
    </span>
  );
}
