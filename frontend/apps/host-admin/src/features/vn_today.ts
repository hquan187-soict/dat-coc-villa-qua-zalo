import { vnToday } from "@villasync/vi-format";

/** Vietnam calendar day for admin defaults (the server re-validates every date). */
export const adminToday = (): string => vnToday(Date.now());
