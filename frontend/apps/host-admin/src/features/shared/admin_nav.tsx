/** The admin's one navigation bar: 3 daily ops links, a "Thiết lập" group (<=5 top items), and sign-out. */
"use client";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useRef, useState, type ReactNode } from "react";

const PRIMARY_NAV = [
  { href: "/", label: "Lịch" },
  { href: "/arrivals", label: "Khách đến" },
  { href: "/reports/deposits", label: "Báo cáo cọc" },
];

const SETUP_NAV = [
  { href: "/properties", label: "Căn hộ" },
  { href: "/ctvs", label: "CTV" },
  { href: "/bank-accounts", label: "Tài khoản nhận tiền" },
  { href: "/truststay", label: "TrustStay" },
];

function isCurrent(pathname: string | null, href: string): boolean {
  if (!pathname) return false;
  return href === "/" ? pathname === "/" : pathname === href || pathname.startsWith(`${href}/`);
}

const FOCUS = "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white";

function ShieldMark() {
  return (
    <svg aria-hidden="true" viewBox="0 0 20 20" className="h-6 w-6 shrink-0">
      <path d="M10 1.5 3 4v5.2c0 4.3 2.9 7.7 7 9.3 4.1-1.6 7-5 7-9.3V4l-7-2.5Z" className="fill-white" />
      <path d="m6.7 9.9 2.3 2.3 4.3-4.6" fill="none" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" className="stroke-emerald-900" />
    </svg>
  );
}

export function AdminNav({ actions, authenticated = true }: { actions?: ReactNode; authenticated?: boolean }) {
  const pathname = usePathname();
  const headerRef = useRef<HTMLElement>(null);
  const [open, setOpen] = useState(false);
  const [setupOpen, setSetupOpen] = useState(false);
  const setupActive = SETUP_NAV.some((n) => isCurrent(pathname, n.href));
  const currentLabel = [...PRIMARY_NAV, ...SETUP_NAV].find((n) => isCurrent(pathname, n.href))?.label;

  useEffect(() => {
    if (!open && !setupOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") { setOpen(false); setSetupOpen(false); }
    };
    const onPointerDown = (e: PointerEvent) => {
      if (headerRef.current && e.target instanceof Node && !headerRef.current.contains(e.target)) {
        setOpen(false);
        setSetupOpen(false);
      }
    };
    window.addEventListener("keydown", onKey);
    document.addEventListener("pointerdown", onPointerDown);
    return () => {
      window.removeEventListener("keydown", onKey);
      document.removeEventListener("pointerdown", onPointerDown);
    };
  }, [open, setupOpen]);

  const closeAll = () => { setOpen(false); setSetupOpen(false); };
  const linkClass = (active: boolean) =>
    `flex h-11 items-center rounded-lg px-3 font-semibold ${FOCUS} ${active ? "bg-emerald-800 text-white" : "text-emerald-50 hover:bg-emerald-800"}`;

  return (
    <header ref={headerRef} className="bg-emerald-900 text-white">
      <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-x-6 px-4 py-2">
        <Link href="/" onClick={closeAll} className={`flex h-11 items-center gap-2 rounded-lg text-lg font-bold ${FOCUS}`}>
          <ShieldMark />
          VillaSync
        </Link>
        {authenticated ? (
          <>
            <button type="button" aria-expanded={open} aria-controls="admin-nav" onClick={() => setOpen((v) => !v)}
              className={`h-11 rounded-lg border border-emerald-100 px-4 font-semibold lg:hidden ${FOCUS}`}>
              {currentLabel ? `Menu · ${currentLabel}` : "Menu"}
            </button>
            <nav id="admin-nav" aria-label="Quản trị" className={`${open ? "flex" : "hidden"} w-full flex-col gap-1 pb-2 lg:flex lg:w-auto lg:flex-row lg:flex-wrap lg:items-center lg:pb-0`}>
              {PRIMARY_NAV.map((n) => {
                const current = isCurrent(pathname, n.href);
                return <Link key={n.href} href={n.href} aria-current={current ? "page" : undefined} onClick={closeAll} className={linkClass(current)}>{n.label}</Link>;
              })}
              <div className="relative">
                <button type="button" aria-expanded={setupOpen} aria-controls="admin-setup-menu"
                  onClick={() => setSetupOpen((v) => !v)} className={`${linkClass(setupActive)} w-full justify-between gap-2 lg:w-auto`}>
                  <span>Thiết lập</span>
                  <span aria-hidden="true">{setupOpen ? "▴" : "▾"}</span>
                </button>
                {setupOpen ? (
                  <div id="admin-setup-menu" className="mt-1 flex flex-col gap-1 rounded-lg border border-emerald-700 bg-emerald-950 p-1 lg:absolute lg:right-0 lg:z-20 lg:min-w-52">
                    {SETUP_NAV.map((n) => {
                      const current = isCurrent(pathname, n.href);
                      return <Link key={n.href} href={n.href} aria-current={current ? "page" : undefined} onClick={closeAll} className={linkClass(current)}>{n.label}</Link>;
                    })}
                  </div>
                ) : null}
              </div>
              {actions}
            </nav>
          </>
        ) : null}
      </div>
    </header>
  );
}
