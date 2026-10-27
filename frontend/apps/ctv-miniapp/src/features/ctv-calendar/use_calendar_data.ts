/** Loads the tenant's properties once and the 14-night window of the picked property on demand. */
import { useCallback, useEffect, useState } from "react";
import { ApiError, getAvailability, listProperties, type ApiClient, type Availability, type Property } from "@villasync/api-contract";
import { addDays } from "./night_selection";

export const WINDOW_NIGHTS = 14;

export function useCalendarData(api: ApiClient, today: string) {
  const [properties, setProperties] = useState<Property[] | null>(null);
  const [availability, setAvailability] = useState<Availability | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    listProperties(api)
      .then((p) => !cancelled && setProperties(p))
      .catch((e: unknown) => !cancelled && setLoadError(codeOf(e)));
    return () => {
      cancelled = true;
    };
  }, [api]);

  const loadNights = useCallback(
    async (propertyId: number, from: string) => {
      setLoadError(null);
      try {
        setAvailability(await getAvailability(api, propertyId, from, addDays(from, WINDOW_NIGHTS)));
      } catch (e: unknown) {
        setLoadError(codeOf(e));
      }
    },
    [api],
  );

  return { properties, availability, loadError, loadNights, today };
}

function codeOf(e: unknown): string {
  return e instanceof ApiError ? e.code : "network";
}
