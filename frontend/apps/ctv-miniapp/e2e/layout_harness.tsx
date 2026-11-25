/**
 * Renders the real CTV shell (App > router > Page > MainTabs: both tabs + the bottom navigation)
 * with a browser-side fake API, for the Playwright layout checks (e2e/layout_check.mjs). No vitest,
 * no Zalo runtime: the shipping components + ctv_theme.css, so the measured DOM is what a phone
 * lays out, fixed bars included.
 */
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App, Page, ZMPRouter } from "zmp-ui";
import "zmp-ui/zaui.css";
import "@fontsource/be-vietnam-pro/400.css";
import "@fontsource/be-vietnam-pro/600.css";
import "@fontsource/be-vietnam-pro/700.css";
import "../src/styles/ctv_theme.css";
import "../src/styles/ctv_checkin.css";
import { createApiClient, type FetchFn } from "@villasync/api-contract";
import { createServerClock } from "../src/features/ctv-calendar/server_clock";
import type { Scanner } from "../src/features/guest-checkin/scan_port";
import { MainTabs } from "../src/main_tabs";

const iso = (ms: number) => new Date(ms).toISOString();
const day = (ms: number) => iso(ms).slice(0, 10);
const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json", Date: new Date().toUTCString() } });

const property = { id: 11, name: "Villa Sương Mai Hồ Tràm", roomCount: 6, allowedRooms: [0, 1, 2, 3, 4, 5], address: "Hồ Tràm, Bà Rịa" };

/** 14 nights from the requested day: the first booked out, the second partly held, the rest free. */
function availability(from: string) {
  const start = Date.parse(`${from}T00:00:00Z`);
  const nights = Array.from({ length: 14 }, (_, i) => ({
    night: day(start + i * 86_400_000),
    bookedRooms: i === 0 ? [0, 1, 2, 3, 4, 5] : [],
    heldRooms: i === 1 ? [1] : [],
  }));
  return { propertyId: property.id, from, to: day(start + 14 * 86_400_000), allowedRooms: property.allowedRooms, nights };
}

function hold(now: number) {
  return {
    holdId: 9, paymentRef: "VS7K3M9QX2", amount: 200000, totalAmount: 5000000,
    qr: "00020101021238570010A00000072701271970422012345678900208QRIBFTTA5303704",
    softExpiresAt: iso(now + 15 * 60_000), hardExpiresAt: iso(now + 18 * 60_000), serverTime: iso(now),
  };
}
let held = hold(Date.now());

// Long names + many rooms: the shape that pushed the list past the right edge.
const arrivals = [
  { bookingId: 740, propertyId: 11, propertyName: property.name, rooms: [1], checkIn: "2026-11-05", checkOut: "2026-11-06", guestName: "Nguyễn Văn Bình", checkedInAt: null },
  { bookingId: 741, propertyId: 11, propertyName: property.name, rooms: [0, 2, 3, 4, 5], checkIn: "2026-11-05", checkOut: "2026-11-06", guestName: "Trần Thị Hoa Phượng Linh Đan", checkedInAt: null },
  { bookingId: 742, propertyId: 12, propertyName: "Villa Biển Xanh Cửa Lò Nghệ An", rooms: [3], checkIn: "2026-11-05", checkOut: "2026-11-06", guestName: "Lê Quốc Anh", checkedInAt: iso(Date.now()) },
];

const fetchFn: FetchFn = async (url, init) => {
  const path = url.replace(/\?.*$/, "");
  const method = init.method ?? "GET";
  if (path === "/api/properties") return json(200, { properties: [property] });
  if (path === "/api/properties/11/availability") return json(200, availability(new URL(url, location.origin).searchParams.get("from") ?? day(Date.now())));
  if (path === "/api/holds" && method === "POST") {
    held = hold(Date.now());
    return json(201, held);
  }
  if (path === "/api/holds/9") {
    // A partial deposit: the fullest thumb bar (remainder QR + new hold).
    return json(200, {
      holdId: 9, propertyId: 11, rooms: [2], checkIn: "2026-11-03", checkOut: "2026-11-05", paymentRef: held.paymentRef,
      status: "ACTIVE", paymentFlag: null, requiredAmount: 500000, receivedAmount: 300000, remainingAmount: 200000,
      totalAmount: 5000000, payable: true, softExpiresAt: held.softExpiresAt, hardExpiresAt: held.hardExpiresAt,
      bookingId: null, serverTime: iso(Date.now()),
    });
  }
  if (path === "/api/holds/9/payment-qr") return json(200, held);
  if (path === "/api/bookings/arrivals") return json(200, { arrivals });
  throw new Error(`unexpected ${method} ${url}`);
};

const api = createApiClient({ fetchFn, baseUrl: "", getToken: () => "dev" });
const clock = createServerClock();
const scan: Scanner = () => Promise.reject(new Error("no camera in harness"));

const mount = document.getElementById("app");
if (mount) {
  createRoot(mount).render(
    <StrictMode>
      <App>
        <ZMPRouter memoryRouter>
          <Page className="ctv-root">
            <MainTabs api={api} clock={clock} scan={scan} />
          </Page>
        </ZMPRouter>
      </App>
    </StrictMode>,
  );
}
