/**
 * Seconds left until deadline on SERVER time, re-evaluated every second and whenever refreshKey
 * changes (a poll just re-synced the clock). onLastMinute fires once when ≤ 60s remain.
 */
import { useEffect, useRef, useState } from "react";
import type { ServerClock } from "./server_clock";
import { secondsUntil } from "@villasync/vi-format";

export function useCountdown(deadlineIso: string, clock: ServerClock, onLastMinute: () => void, refreshKey: unknown): number {
  const [left, setLeft] = useState(() => secondsUntil(deadlineIso, clock.now()));
  const warned = useRef(false);
  const warn = useRef(onLastMinute);
  warn.current = onLastMinute;

  useEffect(() => {
    const update = () => {
      const s = secondsUntil(deadlineIso, clock.now());
      setLeft(s);
      if (!warned.current && s > 0 && s <= 60) {
        warned.current = true;
        warn.current();
      }
    };
    update();
    const id = setInterval(update, 1_000);
    return () => clearInterval(id);
  }, [deadlineIso, clock, refreshKey]);

  return left;
}
