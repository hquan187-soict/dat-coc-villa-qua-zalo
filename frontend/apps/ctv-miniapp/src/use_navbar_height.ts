/**
 * Publishes the real height of the zmp bottom navigation (--ctv-navbar) and visible .ctv-thumb-bar
 * (--ctv-thumb) so fixed bars never overlap scrolling controls on any screen size.
 * Disconnects MutationObserver once .zaui-bottom-navigation mounts to avoid layout thrash.
 */
import { useCallback, useEffect, useRef } from "react";

export const FALLBACK_NAVBAR_PX = 60;
export const FALLBACK_THUMB_PX = 180;

function syncThumbVar(): void {
  const thumb = Array.from(document.querySelectorAll(".ctv-thumb-bar")).find(
    (el) => el instanceof HTMLElement && !el.closest("[hidden]"),
  );
  const thumbH = thumb instanceof HTMLElement ? thumb.getBoundingClientRect().height : 0;
  document.documentElement.style.setProperty("--ctv-thumb", `${thumbH > 0 ? Math.round(thumbH) : FALLBACK_THUMB_PX}px`);
}

export function useThumbBarHeight(): (node: HTMLDivElement | null) => void {
  const roRef = useRef<ResizeObserver | null>(null);
  return useCallback((node: HTMLDivElement | null) => {
    roRef.current?.disconnect();
    roRef.current = null;
    if (node) {
      const ro = new ResizeObserver(syncThumbVar);
      ro.observe(node);
      roRef.current = ro;
    }
    syncThumbVar();
  }, []);
}

export function useNavbarHeight(selector = ".zaui-bottom-navigation", activeTab?: string): void {
  useEffect(() => {
    syncThumbVar();
  }, [activeTab]);

  useEffect(() => {
    const applyNav = () => {
      const nav = document.querySelector(selector);
      const navH = nav instanceof HTMLElement ? nav.getBoundingClientRect().height : 0;
      document.documentElement.style.setProperty("--ctv-navbar", `${navH > 0 ? Math.round(navH) : FALLBACK_NAVBAR_PX}px`);
      syncThumbVar();
    };
    applyNav();
    const resize = new ResizeObserver(applyNav);
    let mutation: MutationObserver | null = null;
    const attachNav = (): boolean => {
      const nav = document.querySelector(selector);
      if (!(nav instanceof HTMLElement)) return false;
      resize.observe(nav);
      applyNav();
      mutation?.disconnect();
      mutation = null;
      return true;
    };
    if (!attachNav()) {
      mutation = new MutationObserver(() => {
        attachNav();
      });
      mutation.observe(document.body, { childList: true, subtree: true });
    }
    window.addEventListener("resize", applyNav);
    return () => {
      resize.disconnect();
      mutation?.disconnect();
      window.removeEventListener("resize", applyNav);
    };
  }, [selector]);
}
