"use client";
/**
 * A VND amount field that groups thousands while the Host types: 1000000 shows as 1.000.000 after
 * every keystroke. The caret stays beside the digit it was next to, so editing in the middle of a
 * number does not throw it to the end. The value handed up is the dotted text parseVnd reads.
 */
import { useLayoutEffect, useRef, type ChangeEvent } from "react";
import { caretAfterDigits, groupVnd, vndDigits } from "./money_input";

interface Props {
  id: string;
  value: string;
  onChange: (value: string) => void;
  className: string;
  describedBy?: string;
}

export function MoneyField({ id, value, onChange, className, describedBy }: Props) {
  const input = useRef<HTMLInputElement>(null);
  const digitsBeforeCaret = useRef<number | null>(null);

  const restoreCaret = () => {
    const el = input.current;
    const count = digitsBeforeCaret.current;
    digitsBeforeCaret.current = null;
    if (!el || count === null) return;
    const at = caretAfterDigits(el.value, count);
    el.setSelectionRange(at, at);
  };
  // After React has written the regrouped value back into the field.
  useLayoutEffect(restoreCaret);

  const change = (e: ChangeEvent<HTMLInputElement>) => {
    const typed = e.target.value;
    const caret = e.target.selectionStart ?? typed.length;
    digitsBeforeCaret.current = vndDigits(typed.slice(0, caret)).length;
    const next = groupVnd(vndDigits(typed));
    onChange(next);
    // Same value as before (a letter was typed): no render follows, but React still rewrites the
    // field after this handler, so put the caret back once that is done.
    if (next === value) queueMicrotask(restoreCaret);
  };

  return <input ref={input} id={id} inputMode="numeric" autoComplete="off" className={className} value={value} aria-describedby={describedBy} onChange={change} />;
}
