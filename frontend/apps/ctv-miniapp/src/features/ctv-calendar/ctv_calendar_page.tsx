/**
 * CTV flow: pick villa -> night calendar -> rooms + guest name -> "Giữ căn" -> QR screen.
 * When a stay range is closed, RoomPicker + Tên khách jump to the top above the calendar so
 * one-handed phone users see rooms immediately without scrolling past 14 nights.
 */
import { useCallback, useEffect, useRef, useState } from "react";
import { Box, Input } from "zmp-ui";
import type { ApiClient, Property } from "@villasync/api-contract";
import { formatNightLabel } from "@villasync/vi-format";
import { ActiveHoldBanner } from "./active_hold_banner";
import { HoldQrScreen, type HoldBookingContext } from "./hold_qr_screen";
import { clearStoredHold, loadStoredHold, saveStoredHold, watchStoredHold, type StoredHold } from "./hold_storage";
import { NightCalendar } from "./night_calendar";
import { NightWindowNav } from "./night_window_nav";
import { addDays, freeNightCount, freeRoomsForRange, nextRange, stayDates, type NightRange } from "./night_selection";
import { PropertyPicker } from "./property_picker";
import { ReserveForm } from "./reserve_form";
import { STALE_CALENDAR_CODES, reserveErrorMessage } from "./reserve_errors";
import { RoomPicker } from "./room_picker";
import type { ServerClock } from "./server_clock";
import { WINDOW_NIGHTS, useCalendarData } from "./use_calendar_data";
import { useReserve } from "./use_reserve";

export interface CtvCalendarPageProps {
  api: ApiClient; clock: ServerClock; hostId?: number; active?: boolean;
  haptic: () => void; newKey: () => string; today: () => string;
}

export function CtvCalendarPage({ api, clock, hostId = 0, active = true, haptic, newKey, today }: CtvCalendarPageProps) {
  const data = useCalendarData(api, today());
  const reserve = useReserve(api, clock, newKey);
  const [property, setProperty] = useState<Property | null>(null);
  const [from, setFrom] = useState(data.today);
  const [range, setRange] = useState<NightRange | null>(null);
  const [rooms, setRooms] = useState<number[]>([]);
  const [guestName, setGuestName] = useState("");
  const [stored, setStored] = useState<StoredHold | null>(() => loadStoredHold(hostId, clock.now()));
  const [resumedSummary, setResumedSummary] = useState<HoldBookingContext | undefined>(undefined);
  const [resumedPoll, setResumedPoll] = useState(false);
  const savedHoldId = useRef<number | null>(null);
  const { loadNights } = data;

  useEffect(() => {
    if (reserve.state.phase !== "failed" || !STALE_CALENDAR_CODES.has(reserve.state.code) || !property) return;
    setRooms([]); void loadNights(property.id, from);
  }, [reserve.state, property, from, loadNights]);

  const stay = range && !range.pending ? stayDates(range) : null;
  useEffect(() => {
    if (reserve.state.phase !== "held" || !property || !stay || savedHoldId.current === reserve.state.hold.holdId) return;
    savedHoldId.current = reserve.state.hold.holdId;
    const nextStored: StoredHold = { hold: reserve.state.hold, property, summary: { propertyName: property.name, rooms, checkIn: stay.checkIn, checkOut: stay.checkOut } };
    saveStoredHold(hostId, nextStored); setStored(nextStored);
  }, [reserve.state, property, stay, rooms, hostId]);

  useEffect(() => (stored ? watchStoredHold(stored, clock.now(), () => setStored(loadStoredHold(hostId, clock.now()))) : undefined), [stored, clock, hostId]);

  const dropStored = useCallback(() => { clearStoredHold(hostId); setStored(null); }, [hostId]);
  const clearFailed = () => { if (reserve.state.phase === "failed") reserve.reset(); };
  const clearHold = (keepActive = false) => {
    savedHoldId.current = null; reserve.reset(); setResumedPoll(false);
    if (!keepActive) { dropStored(); setResumedSummary(undefined); }
  };
  const changeVilla = (keepActive = false) => { clearHold(keepActive); data.clearAvailability(); setProperty(null); setRange(null); setRooms([]); setGuestName(""); };
  const free = data.knownAvailability && range ? freeRoomsForRange(data.knownAvailability, range) : [];
  if (reserve.state.phase === "held") {
    const restart = (keepActive = false) => { clearHold(keepActive); setRange(null); setRooms([]); if (property) void data.loadNights(property.id, from); };
    const summary = property && stay ? { propertyName: property.name, rooms, checkIn: stay.checkIn, checkOut: stay.checkOut, guestName } : resumedSummary;
    const syncHold = (next: StoredHold["hold"]) => { setStored((prev) => (prev ? { ...prev, hold: next } : prev)); reserve.restore(next); };
    return <div className="ctv-page"><HoldQrScreen api={api} clock={clock} hold={reserve.state.hold} hostId={hostId} haptic={active ? haptic : () => undefined} active={active} immediatePoll={resumedPoll} onTerminal={dropStored} onHoldChange={syncHold} onNewHold={restart} onChangeProperty={changeVilla} summary={summary} /></div>;
  }
  const resumeStored = () => {
    if (!stored) return;
    if (stored.property) setProperty(stored.property);
    setResumedSummary(stored.summary); setResumedPoll(true); reserve.restore(stored.hold);
  };
  const toggleRoom = (r: number) => { clearFailed(); setRooms((s) => (s.includes(r) ? s.filter((x) => x !== r) : [...s, r].sort((a, b) => a - b))); };
  const roomPicker = range && data.availability ? <RoomPicker allowedRooms={data.availability.allowedRooms} freeRooms={free} selected={rooms} onToggle={toggleRoom} /> : null;
  const reload = () => (property ? data.loadNights(property.id, from) : data.loadProperties());
  const pick = (p: Property) => { setProperty(p); void data.loadNights(p.id, from); };
  const shift = (days: number) => {
    if (!property) return;
    clearFailed(); const next = addDays(from, days); setFrom(next);
    if (!range?.pending) setRange(null);
    setRooms([]); void data.loadNights(property.id, next);
  };
  const onReserve = async () => {
    if (property && stay) { setResumedPoll(false); await reserve.submit({ propertyId: property.id, rooms, checkIn: stay.checkIn, checkOut: stay.checkOut, guestName }); }
  };
  const onTapNight = (n: string) => {
    clearFailed();
    const activeEl = typeof document !== "undefined" ? (document.activeElement as HTMLElement | null) : null;
    const next = nextRange(range, n); setRange(next); setRooms([]);
    if (!next.pending) window.scrollTo?.({ top: 0, behavior: "smooth" });
    else if (stay && typeof requestAnimationFrame !== "undefined") requestAnimationFrame(() => activeEl?.scrollIntoView?.({ block: "center" }));
  };
  const resetDates = () => { clearFailed(); setRange(null); setRooms([]); };
  const calendarSection = data.availability ? (
    <>
      <NightWindowNav first={data.availability.nights[0]?.night ?? from} last={data.availability.nights.at(-1)?.night ?? from} canGoBack={from > data.today} onShift={shift} nights={WINDOW_NIGHTS} />
      {range?.pending ? <button type="button" className="ctv-retry" onClick={resetDates}>Chọn lại ngày</button> : null}
      <NightCalendar availability={data.availability} range={range} onTapNight={onTapNight} />
    </>
  ) : null;

  return (
    <div className="ctv-page">
      <Box p={4}>
        {stored ? <ActiveHoldBanner stored={stored} onResume={resumeStored} /> : null}
        {data.loadError ? <div className="ctv-banner ctv-banner-warn" role="alert">{reserveErrorMessage(data.loadError)}<button type="button" className="ctv-retry" onClick={() => void reload()}>Tải lại</button></div> : null}
        {!property ? (
          data.properties ? <PropertyPicker properties={data.properties} onPick={pick} /> : (
            <section><h1 className="ctv-title">Chọn căn</h1><p className="ctv-sub" aria-busy="true">Đang tải danh sách căn…</p><ul className="ctv-picks" aria-hidden="true"><li><span className="ctv-pick ctv-skeleton" /></li><li><span className="ctv-pick ctv-skeleton" /></li></ul></section>
          )
        ) : (
          <>
            {data.properties && data.properties.length > 0 ? <button type="button" className="ctv-back" onClick={() => changeVilla(true)}>‹ Chọn căn</button> : null}
            <h1 className="ctv-title">{property.name}</h1>
            <p className="ctv-sub">{data.availability ? <><b className={freeNightCount(data.availability) > 0 ? "ctv-free" : "ctv-zero"}>{freeNightCount(data.availability)}</b>/{data.availability.nights.length} đêm còn phòng</> : "Đang tải lịch…"}</p>
            {!data.availability && !data.loadError ? <ul className="ctv-picks" aria-hidden="true"><li><span className="ctv-pick ctv-skeleton" /></li><li><span className="ctv-pick ctv-skeleton" /></li></ul> : null}
            {stay && data.availability ? (
              <>
                <div className="ctv-selected-stay"><span>{formatNightLabel(stay.checkIn)} → {formatNightLabel(stay.checkOut)}</span><button type="button" className="ctv-retry" onClick={resetDates}>Đổi ngày</button></div>
                {roomPicker}
                <div className="ctv-guest-field"><Input label="Tên khách" aria-label="Tên khách" value={guestName} maxLength={100} onChange={(e) => { clearFailed(); setGuestName(e.target.value); }} /></div>
                <p className="ctv-section-head">Lịch các đêm <span className="ctv-section-meta">chạm để đổi</span></p>
                {calendarSection}
              </>
            ) : (
              <>{calendarSection}{roomPicker}</>
            )}
          </>
        )}
      </Box>
      {property ? <ReserveForm guestName={guestName} pendingNight={range?.pending ? range.first : null} summary={stay ? { ...stay, rooms } : null} state={reserve.state} onReserve={() => void onReserve()} onRetry={() => void reserve.retry()} /> : null}
    </div>
  );
}
