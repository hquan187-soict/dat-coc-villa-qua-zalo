import { z } from "zod";
import { assertPositiveId, requestJson, type ApiClient } from "./http_client";
import { daySchema } from "./hold_schemas";

const roomsSchema = z.array(z.number().int().min(0).max(63));

const MAX_PROPERTY_NAME = 120;
const MAX_ADDRESS = 300;

export const propertySchema = z.object({
  id: z.number().int().positive(),
  name: z.string(),
  roomCount: z.number().int().min(1).max(64),
  allowedRooms: roomsSchema,
  /** The stay's own address — ASM column 11 ("Địa chỉ hiện tại"). "" until the Host sets it. */
  address: z.string(),
});

export type Property = z.infer<typeof propertySchema>;

/** Mirrors the server's validation so a bad form never reaches the network. */
const nameSchema = z
  .string()
  .trim()
  .min(1, "invalid_name")
  .max(MAX_PROPERTY_NAME, "invalid_name")
  .refine((v) => !/\p{Cc}/u.test(v), "invalid_name");

const addressSchema = z
  .string()
  .trim()
  .max(MAX_ADDRESS, "invalid_address")
  .refine((v) => !/\p{Cc}/u.test(v), "invalid_address");

export const createPropertyInputSchema = z.object({
  name: nameSchema,
  roomCount: z.number("invalid_room_count").int("invalid_room_count").min(1, "invalid_room_count").max(64, "invalid_room_count"),
  address: addressSchema.default(""),
});

export type CreatePropertyInput = z.input<typeof createPropertyInputSchema>;

const allowedRoomsInputSchema = roomsSchema.refine((r) => new Set(r).size === r.length, "invalid_rooms");

export const updatePropertyInputSchema = z.object({
  name: nameSchema,
  address: addressSchema.default(""),
  allowedRooms: allowedRoomsInputSchema.optional(),
});

export type UpdatePropertyInput = z.input<typeof updatePropertyInputSchema>;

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

/**
 * Creates one property for the Host's own tenant (201). room_count fixes the room bitmask, so the
 * server does not allow changing it afterwards.
 */
export async function createProperty(client: ApiClient, input: CreatePropertyInput): Promise<Property> {
  const body = createPropertyInputSchema.parse(input);
  const out = await requestJson(client, { method: "POST", path: "/api/properties", body }, propertySchema);
  return out.data;
}

/** Renames a property and sets its address (ASM column 11). room_count is not updatable. */
export async function updateProperty(client: ApiClient, propertyId: number, input: UpdatePropertyInput): Promise<Property> {
  assertPositiveId(propertyId, "propertyId");
  const body = updatePropertyInputSchema.parse(input);
  const out = await requestJson(client, { method: "PUT", path: `/api/properties/${propertyId}`, body }, propertySchema);
  return out.data;
}

/** Nights in [from, to) (to exclusive, ≤ 62 nights server-side). */
export async function getAvailability(client: ApiClient, propertyId: number, from: string, to: string, signal?: AbortSignal): Promise<Availability> {
  assertPositiveId(propertyId, "propertyId");
  const q = new URLSearchParams({ from: daySchema.parse(from), to: daySchema.parse(to) });
  const out = await requestJson(client, { method: "GET", path: `/api/properties/${propertyId}/availability?${q.toString()}`, signal }, availabilitySchema);
  return out.data;
}

/** GET /api/me — the server's view of the caller; UIs route on it, never on a decoded JWT. */
export async function getMe(client: ApiClient): Promise<Me> {
  return (await requestJson(client, { method: "GET", path: "/api/me" }, meSchema)).data;
}
