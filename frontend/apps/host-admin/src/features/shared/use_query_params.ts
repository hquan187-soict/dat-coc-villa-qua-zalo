"use client";
import { useSearchParams } from "next/navigation";

/**
 * Reads URL query params via Next's useSearchParams() (wrapped in <Suspense> in page.tsx),
 * falling back to window.location.search when SearchParamsContext is null in standalone unit tests.
 */
export function useQueryParams(): URLSearchParams {
  const sp = useSearchParams() as URLSearchParams | null;
  if (sp !== null) return new URLSearchParams(sp.toString());
  return new URLSearchParams(typeof window === "undefined" ? "" : window.location.search);
}
