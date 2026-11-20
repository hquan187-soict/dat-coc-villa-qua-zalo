"use client";
/**
 * Locale-independent Vietnamese date input: always renders and accepts "dd/mm/yyyy"
 * (plus pasted/scripted ISO "yyyy-mm-dd") regardless of OS/browser locale.
 */
import { useEffect, useRef, useState } from "react";
import { formatDmy, formatDmyTyping, parseDmyInput } from "@villasync/vi-format";
import { FIELD } from "./control_classes";

export interface DateFieldProps {
  value: string;
  onChange: (iso: string) => void;
  min?: string;
  max?: string;
  id?: string;
  className?: string;
  ariaLabel?: string;
}

function toDisplay(iso: string): string {
  const valid = parseDmyInput(iso);
  return valid ? formatDmy(valid) : "";
}

export function DateField({ value, onChange, min, max, id, className, ariaLabel }: DateFieldProps) {
  const [draft, setDraft] = useState(() => toDisplay(value));
  const lastEmitted = useRef(value);

  useEffect(() => {
    if (value !== lastEmitted.current) {
      lastEmitted.current = value;
      setDraft(toDisplay(value));
    }
  }, [value]);

  const emit = (nextIso: string) => {
    lastEmitted.current = nextIso;
    if (nextIso !== value) onChange(nextIso);
  };

  const handleChange = (raw: string) => {
    if (raw.trim() === "") {
      setDraft("");
      emit("");
      return;
    }
    const directIso = parseDmyInput(raw);
    if (directIso) {
      setDraft(formatDmy(directIso));
      emit(directIso);
      return;
    }
    const formatted = formatDmyTyping(raw);
    setDraft(formatted);
    const typedIso = parseDmyInput(formatted);
    emit(typedIso ?? "");
  };

  const handleBlur = () => {
    const valid = parseDmyInput(draft);
    if (!valid) {
      setDraft("");
      emit("");
    } else {
      setDraft(formatDmy(valid));
    }
  };

  return (
    <input
      id={id}
      type="text"
      inputMode="numeric"
      autoComplete="off"
      placeholder="dd/mm/yyyy"
      aria-label={ariaLabel}
      data-min={min}
      data-max={max}
      className={className ?? `${FIELD} tabular-nums`}
      value={draft}
      onChange={(e) => handleChange(e.target.value)}
      onBlur={handleBlur}
    />
  );
}
