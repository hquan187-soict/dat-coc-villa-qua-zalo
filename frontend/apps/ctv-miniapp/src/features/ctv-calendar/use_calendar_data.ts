/** Loads the tenant's properties once and the 14-night window of the picked property on demand. */
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { ApiError, getAvailability, listProperties, type ApiClient, type Availability, type Property } from "@villasync/api-contract";
import { addDays } from "./night_selection";

export const WINDOW_NIGHTS = 14;

export function useCalendarData(api: ApiClient, today: string) {
  const [properties, setProperties] = useState<Property[] | null>(null);
  const [availability, setAvailability] = useState<Availability | null>(null);
  const [seenNights, setSeenNights] = useState<Availability["nights"]>([]);
  const [loadError, setLoadError] = useState<string | null>(null);
  const reqSeq = useRef(0);
  const abortRef = useRef<AbortController | null>(null);
  const activePropertyId = useRef<number | null>(null);

  const loadProperties = useCallback(async () => {
    setLoadError(null);
    try {
      setProperties(await listProperties(api));
    } catch (e: unknown) {
      setLoadError(codeOf(e));
    }
  }, [api]);

  useEffect(() => {
    void loadProperties();
    return () => abortRef.current?.abort();
  }, [loadProperties]);

  const clearAvailability = useCallback(() => {
    abortRef.current?.abort();
    abortRef.current = null;
    reqSeq.current++;
    activePropertyId.current = null;
    setAvailability(null);
    setSeenNights([]);
  }, []);

  const loadNights = useCallback(
    async (propertyId: number, from: string) => {
      abortRef.current?.abort();
      const ac = new AbortController();
      abortRef.current = ac;
      const seq = ++reqSeq.current;
      if (activePropertyId.current !== propertyId) {
        activePropertyId.current = propertyId;
        setAvailability(null);
        setSeenNights([]);
      }
      setLoadError(null);
      try {
        const next = await getAvailability(api, propertyId, from, addDays(from, WINDOW_NIGHTS), ac.signal);
        if (seq !== reqSeq.current) return;
        setAvailability(next);
        setSeenNights((prev) => mergeNights(prev, next.nights));
      } catch (e: unknown) {
        if (seq !== reqSeq.current || (e instanceof Error && e.name === "AbortError")) return;
        setLoadError(codeOf(e));
      }
    },
    [api],
  );

  const knownAvailability = useMemo<Availability | null>(
    () => (availability ? { ...availability, nights: seenNights.length > 0 ? seenNights : availability.nights } : null),
    [availability, seenNights],
  );

  return { properties, availability, knownAvailability, loadError, loadNights, loadProperties, clearAvailability, today };
}

function mergeNights(prev: Availability["nights"], incoming: Availability["nights"]): Availability["nights"] {
  const byNight = new Map(prev.map((n) => [n.night, n]));
  for (const n of incoming) byNight.set(n.night, n);
  return Array.from(byNight.values()).sort((a, b) => a.night.localeCompare(b.night));
}

function codeOf(e: unknown): string {
  return e instanceof ApiError ? e.code : "network";
}
