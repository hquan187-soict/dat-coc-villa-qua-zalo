"use client";
/** Two-step revoke (Y6): nothing is sent until the Host confirms; the CTV's next login fails. */
import { useState } from "react";
import { ApiError, revokeCtv, type ApiClient } from "@villasync/api-contract";

interface Props {
  api: ApiClient;
  userId: string;
  displayName: string;
  onRevoked: () => void;
}

export function RevokeCtvButton({ api, userId, displayName, onRevoked }: Props) {
  const [step, setStep] = useState<"idle" | "confirm" | "busy">("idle");
  const [error, setError] = useState<string | null>(null);

  const confirm = async () => {
    setStep("busy");
    setError(null);
    try {
      await revokeCtv(api, userId);
      onRevoked();
    } catch (e: unknown) {
      setError(`Không thu hồi được (mã: ${e instanceof ApiError ? e.code : "network"}).`);
    } finally {
      setStep("idle");
    }
  };

  if (step === "idle") {
    return (
      <span>
        <button type="button" onClick={() => setStep("confirm")} className="rounded-lg border border-red-700 px-3 py-1 font-semibold text-red-800">Thu hồi</button>
        {error ? <span role="alert" className="ml-2 font-semibold text-red-700">{error}</span> : null}
      </span>
    );
  }
  return (
    <span className="space-x-2">
      <button type="button" disabled={step === "busy"} onClick={() => void confirm()} aria-label={`Xác nhận thu hồi ${displayName}`}
        className="rounded-lg bg-red-800 px-3 py-1 font-semibold text-white disabled:opacity-60">Xác nhận thu hồi</button>
      <button type="button" disabled={step === "busy"} onClick={() => setStep("idle")} className="rounded-lg border border-slate-400 px-3 py-1">Hủy</button>
    </span>
  );
}
