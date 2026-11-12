/**
 * Vietnamese display formats: money as VND (vi-VN), clock times in Asia/Ho_Chi_Minh regardless of
 * the device time zone, nights as "T7 31/10".
 */
const vnd = new Intl.NumberFormat("vi-VN", { style: "currency", currency: "VND" });
const vnTime = new Intl.DateTimeFormat("vi-VN", { timeZone: "Asia/Ho_Chi_Minh", hour: "2-digit", minute: "2-digit", hour12: false });
const WEEKDAYS = ["CN", "T2", "T3", "T4", "T5", "T6", "T7"] as const;

export function formatVnd(amount: number): string {
  return vnd.format(amount);
}

export function formatVnTime(isoTime: string): string {
  return vnTime.format(new Date(isoTime));
}

/** day = YYYY-MM-DD -> "31/10". For a window header, where the weekday is noise. */
export function formatDayMonth(day: string): string {
  return `${day.slice(8, 10)}/${day.slice(5, 7)}`;
}

/** day = YYYY-MM-DD -> "31/10/2026". Shared Vietnamese date format across apps. */
export function formatDmy(day: string): string {
  return `${day.slice(8, 10)}/${day.slice(5, 7)}/${day.slice(0, 4)}`;
}

/** day = YYYY-MM-DD (a calendar day, no time zone involved). */
export function formatNightLabel(day: string): string {
  const d = new Date(`${day}T00:00:00Z`);
  return `${WEEKDAYS[d.getUTCDay()] ?? ""} ${formatDayMonth(day)}`;
}

/** day = YYYY-MM-DD -> "T7 31/10/2026" (disambiguates multi-year rate overrides). */
export function formatNightLabelWithYear(day: string): string {
  const d = new Date(`${day}T00:00:00Z`);
  return `${WEEKDAYS[d.getUTCDay()] ?? ""} ${formatDmy(day)}`;
}

/** Formats typed digits into progressive "dd/mm/yyyy" (locale-independent date input). */
export function formatDmyTyping(typed: string): string {
  const digits = typed.replace(/\D/g, "").slice(0, 8);
  if (digits.length <= 2) return digits;
  if (digits.length <= 4) return `${digits.slice(0, 2)}/${digits.slice(2)}`;
  return `${digits.slice(0, 2)}/${digits.slice(2, 4)}/${digits.slice(4)}`;
}

/** Parses "dd/mm/yyyy" (or "yyyy-mm-dd") into a validated "yyyy-mm-dd" calendar day, else null. */
export function parseDmyInput(raw: string): string | null {
  const s = raw.trim();
  let y: number;
  let m: number;
  let d: number;
  const iso = /^(\d{4})-(\d{2})-(\d{2})$/.exec(s);
  const dmy = /^(\d{2})\/(\d{2})\/(\d{4})$/.exec(s);
  if (iso) {
    y = Number(iso[1]); m = Number(iso[2]); d = Number(iso[3]);
  } else if (dmy) {
    d = Number(dmy[1]); m = Number(dmy[2]); y = Number(dmy[3]);
  } else {
    return null;
  }
  if (y < 1900 || y > 2100) return null;
  const dt = new Date(Date.UTC(y, m - 1, d));
  if (dt.getUTCFullYear() !== y || dt.getUTCMonth() !== m - 1 || dt.getUTCDate() !== d) return null;
  return `${String(y).padStart(4, "0")}-${String(m).padStart(2, "0")}-${String(d).padStart(2, "0")}`;
}

/** Whole seconds left until deadline at server time nowMs, rounded up (never shows 00:00 early). */
export function secondsUntil(deadlineIso: string, nowMs: number): number {
  return Math.max(0, Math.ceil((Date.parse(deadlineIso) - nowMs) / 1000));
}

export function formatMmSs(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  return `${String(Math.floor(s / 60)).padStart(2, "0")}:${String(s % 60).padStart(2, "0")}`;
}

const vnDay = new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Ho_Chi_Minh", year: "numeric", month: "2-digit", day: "2-digit" });

/** Vietnam calendar day (YYYY-MM-DD) of a server-time instant. */
export function vnToday(serverNowMs: number): string {
  return vnDay.format(new Date(serverNowMs));
}

const vnDateTime = new Intl.DateTimeFormat("en-GB", {
  timeZone: "Asia/Ho_Chi_Minh", day: "2-digit", month: "2-digit", year: "numeric", hour: "2-digit", minute: "2-digit", hourCycle: "h23",
});

/** "27/10/2026 09:15" in Vietnam time, whatever the viewer's time zone. */
export function formatVnDateTime(isoTime: string): string {
  return vnDateTime.format(new Date(isoTime)).replace(",", "");
}
