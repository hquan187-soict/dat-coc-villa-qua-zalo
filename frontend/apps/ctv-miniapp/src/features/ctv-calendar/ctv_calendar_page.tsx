/**
 * CTV flow (Week 4): pick villa -> night calendar (free / held / booked) -> rooms + dates + guest
 * name -> "Giữ căn" (Idempotency-Key, safe retry) -> QR screen (countdown on server time,
 * polling, remainder QR). All API data is zod-validated in @villasync/api-contract.
 * Router-free on purpose: the app shell wraps it in zmp-ui ZMPRouter + Page.
 */
import { useEffect, useState } from "react";
import { Box, Button, Text } from "zmp-ui";
import type { ApiClient, Property } from "@villasync/api-contract";
import { HoldQrScreen } from "./hold_qr_screen";
import { NightCalendar } from "./night_calendar";
import { addDays, freeRoomsForRange, nextRange, stayDates, type NightRange } from "./night_selection";
import { PropertyPicker } from "./property_picker";
import { ReserveForm } from "./reserve_form";
import { STALE_CALENDAR_CODES, reserveErrorMessage } from "./reserve_errors";
import { RoomPicker } from "./room_picker";
import type { ServerClock } from "./server_clock";
import { WINDOW_NIGHTS, useCalendarData } from "./use_calendar_data";
import { useReserve } from "./use_reserve";

export interface CtvCalendarPageProps {
  api: ApiClient;
  clock: ServerClock;
  haptic: () => void;
  newKey: () => string;
  /** Vietnam calendar day YYYY-MM-DD. */
  today: () => string;
}

export function CtvCalendarPage({ api, clock, haptic, newKey, today }: CtvCalendarPageProps) {
  const data = useCalendarData(api, today());
  const reserve = useReserve(api, clock, newKey);
  const [property, setProperty] = useState<Property | null>(null);
  const [from, setFrom] = useState(data.today);
  const [range, setRange] = useState<NightRange | null>(null);
  const [rooms, setRooms] = useState<number[]>([]);
  const [guestName, setGuestName] = useState("");
  const { loadNights } = data;

  // 409 room_held / rooms_unavailable: the calendar is stale -> clear the pick and reload once.
  useEffect(() => {
    if (reserve.state.phase !== "failed" || !STALE_CALENDAR_CODES.has(reserve.state.code) || !property) return;
    setRooms([]);
    void loadNights(property.id, from);
  }, [reserve.state, property, from, loadNights]);

  if (reserve.state.phase === "held") {
    const restart = () => {
      reserve.reset();
      setRange(null);
      setRooms([]);
      if (property) void data.loadNights(property.id, from);
    };
    return (
      <div className="ctv-page">
        <HoldQrScreen api={api} clock={clock} hold={reserve.state.hold} haptic={haptic} onNewHold={restart} />
      </div>
    );
  }

  const pick = (p: Property) => {
    setProperty(p);
    void data.loadNights(p.id, from);
  };
  const shift = (days: number) => {
    if (!property) return;
    const next = addDays(from, days);
    setFrom(next);
    setRange(null);
    setRooms([]);
    void data.loadNights(property.id, next);
  };
  const free = data.availability && range ? freeRoomsForRange(data.availability, range) : [];
  const stay = range && !range.pending ? stayDates(range) : null;
  const onReserve = async () => {
    if (!property || !stay) return;
    await reserve.submit({ propertyId: property.id, rooms, checkIn: stay.checkIn, checkOut: stay.checkOut, guestName });
  };

  return (
    <div className="ctv-page">
      <Box p={4}>
        {data.loadError ? <p role="alert">{reserveErrorMessage(data.loadError)}</p> : null}
        {!property ? (
          data.properties ? <PropertyPicker properties={data.properties} onPick={pick} /> : <p aria-busy="true">Đang tải…</p>
        ) : (
          <>
            <Text.Title size="large">{property.name}</Text.Title>
            {data.availability ? (
              <NightCalendar availability={data.availability} range={range} onTapNight={(n) => { setRange(nextRange(range, n)); setRooms([]); }} />
            ) : null}
            <Button size="large" variant="tertiary" disabled={from <= data.today} onClick={() => shift(-WINDOW_NIGHTS)}>‹ 14 đêm trước</Button>
            <Button size="large" variant="tertiary" onClick={() => shift(WINDOW_NIGHTS)}>14 đêm sau ›</Button>
            {range && data.availability ? (
              <RoomPicker allowedRooms={data.availability.allowedRooms} freeRooms={free} selected={rooms}
                onToggle={(r) => setRooms((s) => (s.includes(r) ? s.filter((x) => x !== r) : [...s, r].sort((a, b) => a - b)))} />
            ) : null}
          </>
        )}
      </Box>
      {property ? (
        <ReserveForm guestName={guestName} onGuestName={setGuestName} summary={stay ? { ...stay, rooms } : null}
          state={reserve.state} onReserve={() => void onReserve()} onRetry={() => void reserve.retry()} />
      ) : null}
    </div>
  );
}
