"use client";
/**
 * ASM 15-column export. The Host picks a date range and downloads the residence
 * declaration sheet. The file holds personal data, so the download is gated behind an explicit
 * confirmation citing Luật Cư trú 68/2020/QH14 Điều 30. The Blob is downloaded, never persisted.
 */
import { useState } from "react";
import { exportCheckinsAsm, type ApiClient } from "@villasync/api-contract";
import { adminErrorMessage } from "../shared/admin_error_message";
import { BUTTON_OUTLINE, BUTTON_QUIET, LABEL } from "../shared/control_classes";
import { DateField } from "../shared/date_field";

function browserDownload(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.style.display = "none";
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

interface Props {
  api: ApiClient;
  download?: (blob: Blob, filename: string) => void;
  /** YYYY-MM-DD prefilled into both dates, so today's report is one click away. */
  defaultDay?: string;
}

export function AsmExportButton({ api, download = browserDownload, defaultDay = "" }: Props) {
  const [from, setFrom] = useState(defaultDay);
  const [to, setTo] = useState(defaultDay);
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const datesValid = /^\d{4}-\d{2}-\d{2}$/.test(from) && /^\d{4}-\d{2}-\d{2}$/.test(to);
  const badRange = datesValid && from > to;
  const ready = datesValid && !badRange;

  const run = async () => {
    setBusy(true);
    setError(null);
    try {
      const { blob, filename } = await exportCheckinsAsm(api, from, to);
      download(blob, filename);
      setConfirming(false);
    } catch (e: unknown) {
      setError(adminErrorMessage(e, "Không tải được báo cáo lưu trú. Vui lòng thử lại."));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="space-y-4 rounded-lg border border-slate-300 bg-white p-4">
      <div className="space-y-1">
        <h2 className="text-lg font-semibold">Xuất báo cáo lưu trú (ASM)</h2>
        <p className="text-sm text-slate-600">Tệp Excel 15 cột để khai báo. Hạn: trước 23:00 ngày khách đến.</p>
      </div>
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <label className={LABEL}>Từ ngày
          <DateField value={from} ariaLabel="Từ ngày" onChange={setFrom} />
        </label>
        <label className={LABEL}>Đến ngày
          <DateField value={to} ariaLabel="Đến ngày" onChange={setTo} />
        </label>
      </div>
      {badRange ? <p role="alert" className="text-sm font-semibold text-red-700">Từ ngày phải trước hoặc bằng Đến ngày.</p> : null}
      {!confirming ? (
        <button type="button" disabled={!ready} onClick={() => setConfirming(true)} className={`${BUTTON_OUTLINE} w-full`}>Tải Excel</button>
      ) : null}
      {error ? <p role="alert" className="font-semibold text-red-700">{error}</p> : null}
      {confirming ? (
        <div className="space-y-3 rounded-lg border border-amber-400 bg-amber-50 p-3">
          <p className="font-semibold text-amber-900">Tệp chứa dữ liệu cá nhân (số CCCD, họ tên khách). Chỉ dùng cho khai báo lưu trú theo Luật Cư trú 68/2020/QH14 Điều 30.</p>
          <div className="flex flex-wrap gap-3">
            <button type="button" disabled={busy} onClick={() => void run()} aria-label="Xác nhận tải tệp chứa dữ liệu cá nhân"
              className="inline-flex h-11 items-center rounded-lg bg-amber-800 px-4 font-semibold text-white hover:bg-amber-900 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-amber-900 active:translate-y-px disabled:opacity-60">
              Tôi hiểu, tải xuống
            </button>
            <button type="button" disabled={busy} onClick={() => setConfirming(false)} className={BUTTON_QUIET}>Hủy</button>
          </div>
        </div>
      ) : null}
    </div>
  );
}
