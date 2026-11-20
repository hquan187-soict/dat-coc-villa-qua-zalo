/** "1.500.000", "1 500 000 ₫" -> 1500000; anything else -> NaN (zod then reports the range). */
export function parseVnd(text: string): number {
  const digits = text.replace(/[.\s,₫đ]/g, "");
  return /^\d{1,13}$/.test(digits) ? Number(digits) : Number.NaN;
}

export const RATE_MESSAGE = "Giá phải từ 1 đến 1.000.000.000 ₫ (số nguyên).";
export const PERCENT_MESSAGE = "Cọc phải từ 1 đến 100%.";

const MAX_DIGITS = 13; // what parseVnd accepts

/** Keeps the digits of whatever was typed or pasted: at most 13, no leading zeros except a lone "0". */
export function vndDigits(text: string): string {
  return text.replace(/\D/g, "").slice(0, MAX_DIGITS).replace(/^0+(?=\d)/, "");
}

/** "1500000" -> "1.500.000" (Vietnamese grouping). parseVnd reads the result back unchanged. */
export function groupVnd(digits: string): string {
  return digits.replace(/\B(?=(\d{3})+(?!\d))/g, ".");
}

/** Where the caret belongs in `text` so that exactly `digitCount` digits sit before it. */
export function caretAfterDigits(text: string, digitCount: number): number {
  let seen = 0;
  for (let i = 0; i < text.length; i += 1) {
    if (seen === digitCount) return i;
    if (/\d/.test(text.charAt(i))) seen += 1;
  }
  return text.length;
}
