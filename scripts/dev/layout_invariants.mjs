// The two layout faults that only showed on a real phone, measured in a browser:
//   1. the page wider than the screen (horizontalOverflow, in dev_env.mjs);
//   2. a control the user cannot reach because another (fixed) element sits on it — the tab bar
//      over the "Giữ căn" button, the thumb bar over the last room buttons.
// Reusable by any Playwright page (admin or Mini App). No app import, so either app's e2e can use it.

/**
 * Visible elements whose box crosses the left or right edge of the screen. The document's own
 * scrollWidth misses these when the app scrolls inside a container (zmp-ui Page clips its content):
 * the row is cut off on the phone while the page reports no overflow.
 */
export function pastScreenEdge(page) {
  return page.evaluate(() => {
    const bad = [];
    for (const el of document.body.querySelectorAll("*")) {
      const r = el.getBoundingClientRect();
      if (r.width < 1 || r.height < 1) continue;
      if (r.right <= window.innerWidth + 1 && r.left >= -1) continue;
      const style = getComputedStyle(el);
      if (style.visibility === "hidden" || style.display === "none" || Number(style.opacity) === 0) continue;
      if (el.parentElement && bad.includes(el.parentElement)) continue; // report the outermost offender only
      bad.push(el);
      if (bad.length >= 5) break;
    }
    return bad.map((el) => {
      const r = el.getBoundingClientRect();
      const name = typeof el.className === "string" && el.className ? `.${el.className.split(" ")[0]}` : el.tagName.toLowerCase();
      return `${name} (${Math.round(r.left)}..${Math.round(r.right)} / ${window.innerWidth})`;
    });
  });
}

/**
 * Enabled, visible buttons/links that stay covered even after being scrolled to the middle of the
 * screen. Scrolling first matters: content passing under a fixed bar is normal; a control that
 * cannot be brought out from under it (no room left to scroll) is the fault.
 */
export function coveredControls(page) {
  return page.evaluate(() => {
    const bad = [];
    for (const el of document.querySelectorAll("button, [role=button], a[href]")) {
      const style = getComputedStyle(el);
      if (style.visibility === "hidden" || style.display === "none" || el.hasAttribute("disabled")) continue;
      el.scrollIntoView({ block: "center", inline: "nearest", behavior: "instant" });
      const r = el.getBoundingClientRect();
      if (r.width < 4 || r.height < 4) continue;
      const cx = r.left + r.width / 2;
      const cy = r.top + r.height / 2;
      if (cx < 0 || cy < 0 || cx > window.innerWidth || cy > window.innerHeight) continue; // off-screen: the overflow check's job
      const top = document.elementFromPoint(cx, cy);
      if (!top || top === el || el.contains(top) || top.contains(el)) continue; // the control itself, its label or its wrapper
      const label = (el.textContent || el.getAttribute("aria-label") || "").trim().replace(/\s+/g, " ").slice(0, 30);
      const by = (typeof top.className === "string" && top.className ? top.className : top.tagName).slice(0, 40);
      bad.push(`"${label}" ⟵ ${by}`);
    }
    return bad;
  });
}
