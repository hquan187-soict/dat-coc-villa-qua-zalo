/**
 * "Giữ căn" state machine. One Idempotency-Key per press: kept across retries of the SAME input
 * (network loss / 5xx), so a lost 201 can never become a second hold; dropped after a definitive
 * answer or when the input changes. A press while a request is in flight is ignored.
 */
import { useCallback, useRef, useState } from "react";
import { ZodError } from "zod";
import { ApiError, NetworkError, createHold, type ApiClient, type CreateHoldInput, type HoldQr } from "@villasync/api-contract";
import type { ServerClock } from "./server_clock";

export type ReserveState =
  | { phase: "idle" }
  | { phase: "submitting" }
  | { phase: "failed"; code: string; retryable: boolean }
  | { phase: "held"; hold: HoldQr };

export function useReserve(api: ApiClient, clock: ServerClock, newKey: () => string) {
  const [state, setState] = useState<ReserveState>({ phase: "idle" });
  const keyRef = useRef<{ key: string; input: string } | null>(null);
  const lastInput = useRef<CreateHoldInput | null>(null);
  const inFlight = useRef(false);

  const submit = useCallback(
    async (input: CreateHoldInput) => {
      if (inFlight.current) return;
      inFlight.current = true;
      lastInput.current = input;
      const fingerprint = JSON.stringify(input);
      const attempt = keyRef.current?.input === fingerprint ? keyRef.current : { key: newKey(), input: fingerprint };
      keyRef.current = attempt;
      setState({ phase: "submitting" });
      try {
        const out = await createHold(api, input, attempt.key);
        clock.sync(out.serverTimeMs, out.sentAtMs, out.receivedAtMs);
        keyRef.current = null;
        setState({ phase: "held", hold: out.data });
      } catch (e: unknown) {
        setState(failure(e, keyRef));
      } finally {
        inFlight.current = false;
      }
    },
    [api, clock, newKey],
  );

  const retry = useCallback(async () => {
    if (lastInput.current) await submit(lastInput.current);
  }, [submit]);

  const reset = useCallback(() => {
    keyRef.current = null;
    setState({ phase: "idle" });
  }, []);

  const restore = useCallback((hold: HoldQr) => {
    keyRef.current = null;
    setState({ phase: "held", hold });
  }, []);

  return { state, submit, retry, reset, restore };
}

function failure(e: unknown, keyRef: { current: unknown }): ReserveState {
  if (e instanceof NetworkError) return { phase: "failed", code: "network", retryable: true };
  if (e instanceof ApiError && e.status >= 500) return { phase: "failed", code: "server", retryable: true };
  keyRef.current = null; // definitive answer: the next press is a new attempt
  if (e instanceof ApiError) return { phase: "failed", code: e.code, retryable: false };
  if (e instanceof ZodError) return { phase: "failed", code: "invalid_input", retryable: false };
  return { phase: "failed", code: "unknown", retryable: false }; // shown to the user, not swallowed
}
