/** "1.500.000", "1 500 000 ₫" -> 1500000; anything else -> NaN (zod then reports the range). */
export function parseVnd(text: string): number {
  const digits = text.replace(/[.\s,₫đ]/g, "");
  return /^\d{1,13}$/.test(digits) ? Number(digits) : Number.NaN;
}

export const RATE_MESSAGE = "Giá phải từ 1 đến 1.000.000.000 ₫ (số nguyên).";
export const PERCENT_MESSAGE = "Cọc phải từ 1 đến 100%.";
