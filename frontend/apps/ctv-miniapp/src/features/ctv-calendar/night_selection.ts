/**
 * Stay selection on the night calendar: first tap = start (pending), second tap = last night;
 * a room is offered only if it is sellable and neither booked nor held on EVERY night.
 */
import type { Availability } from "@villasync/api-contract";

export interface NightRange {
  first: string;
  last: string;
  /** true until the second tap closes the range. */
  pending?: true;
}

export function nextRange(current: NightRange | null, night: string): NightRange {
  if (current?.pending) {
    return night < current.first ? { first: night, last: current.first } : { first: current.first, last: night };
  }
  return { first: night, last: night, pending: true };
}

export function nightsIn(av: Availability, range: NightRange) {
  return av.nights.filter((n) => n.night >= range.first && n.night <= range.last);
}

export function freeRoomsForRange(av: Availability, range: NightRange): number[] {
  const nights = nightsIn(av, range);
  if (nights.length === 0) return [];
  return av.allowedRooms.filter((room) => nights.every((n) => !n.bookedRooms.includes(room) && !n.heldRooms.includes(room)));
}

/** checkOut = the morning after the last night (half-open [checkIn, checkOut) like the API). */
export function stayDates(range: NightRange): { checkIn: string; checkOut: string } {
  const out = new Date(`${range.last}T00:00:00Z`);
  out.setUTCDate(out.getUTCDate() + 1);
  return { checkIn: range.first, checkOut: out.toISOString().slice(0, 10) };
}

/** Today + days as YYYY-MM-DD (pure calendar arithmetic). */
export function addDays(day: string, days: number): string {
  const d = new Date(`${day}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}
