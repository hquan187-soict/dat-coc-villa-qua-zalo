/**
 * The three non-data states of an admin list, drawn inside the list's own frame: loading (flat
 * bars at the rows' real pitch, no shimmer), empty (one sentence in a dashed slot) and error (what
 * failed + a retry, never a full-screen banner).
 */
import type { ReactNode } from "react";
import { TEXT_ACTION } from "./control_classes";

export function ListLoading({ rows = 3 }: { rows?: number }) {
  return (
    <div role="status" aria-label="Đang tải" className="divide-y divide-slate-200 border-y border-slate-200">
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="space-y-2 px-3 py-3">
          <div className="h-5 w-56 max-w-full rounded bg-slate-200" />
          <div className="h-4 w-80 max-w-full rounded bg-slate-200" />
        </div>
      ))}
    </div>
  );
}

export function ListEmpty({ children }: { children: ReactNode }) {
  return <p className="rounded-lg border border-dashed border-slate-400 px-4 py-6 text-slate-700">{children}</p>;
}

export function ListError({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-1 rounded-lg border border-red-300 bg-red-50 px-4 py-3">
      <p role="alert" className="font-semibold text-red-800">{message}</p>
      <button type="button" onClick={onRetry} className={TEXT_ACTION}>Thử lại</button>
    </div>
  );
}
