import { z } from "zod";
import { assertPositiveId, requestJson, type ApiClient } from "./http_client";
import { daySchema } from "./hold_schemas";

const roomsSchema = z.array(z.number().int().min(0).max(63));

export const propertySchema = z.object({
  id: z.number().int().positive(),
  name: z.string(),
  roomCount: z.number().int().min(1).max(64),
  allowedRooms: roomsSchema,
});

export type Property = z.infer<typeof propertySchema>;

export const availabilitySchema = z.object({
  propertyId: z.number().int().positive(),
  from: daySchema,
  to: daySchema,
  allowedRooms: roomsSchema,
  nights: z.array(z.object({ night: daySchema, bookedRooms: roomsSchema, heldRooms: roomsSchema })),
});

export type Availability = z.infer<typeof availabilitySchema>;

export const meSchema = z.object({
  sub: z.string(),
  hostId: z.number().int().positive(),
  role: z.enum(["host", "ctv"]),
});

export type Me = z.infer<typeof meSchema>;

export async function listProperties(client: ApiClient): Promise<Property[]> {
  const out = await requestJson(client, { method: "GET", path: "/api/properties" }, z.object({ properties: z.array(propertySchema) }));
  return out.data.properties;
}

/** Nights in [from, to) (to exclusive, ≤ 62 nights server-side). */
export async function getAvailability(client: ApiClient, propertyId: number, from: string, to: string): Promise<Availability> {
  assertPositiveId(propertyId, "propertyId");
  const q = new URLSearchParams({ from: daySchema.parse(from), to: daySchema.parse(to) });
  const out = await requestJson(client, { method: "GET", path: `/api/properties/${propertyId}/availability?${q.toString()}` }, availabilitySchema);
  return out.data;
}

/** GET /api/me — the server's view of the caller; UIs route on it (W2b), never on a decoded JWT. */
export async function getMe(client: ApiClient): Promise<Me> {
  return (await requestJson(client, { method: "GET", path: "/api/me" }, meSchema)).data;
}
