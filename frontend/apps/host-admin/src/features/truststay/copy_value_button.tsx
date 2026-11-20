"use client";
/** One-tap clipboard copy button for public /v/[token] guests on mobile. */
import { useState } from "react";
import { BUTTON_OUTLINE } from "../shared/control_classes";

export function CopyValueButton({ value, label }: { value: string; label: string }) {
  const [status, setStatus] = useState<"idle" | "copied" | "failed">("idle");
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value);
      setStatus("copied");
      setTimeout(() => setStatus("idle"), 2000);
    } catch {
      setStatus("failed");
    }
  };
  return (
    <button type="button" onClick={() => void copy()} className={BUTTON_OUTLINE}>
      {status === "copied" ? "Đã chép" : status === "failed" ? "Chọn để chép" : label}
    </button>
  );
}
