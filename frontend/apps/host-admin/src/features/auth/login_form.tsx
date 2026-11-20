"use client";
/**
 * Host sign-in. Primary path: the "Đăng nhập bằng Zalo" link starts the server OAuth flow
 * (/auth/zalo/web/start -> Zalo -> callback sets the refresh cookie). Dev-token fallback is
 * fail-closed in production builds unless NEXT_PUBLIC_DISABLE_DEV_TOKEN="false".
 */
import { useEffect, useState } from "react";
import { BUTTON_PRIMARY, FIELD, HINT } from "../shared/control_classes";
import { useAuth } from "./auth_context";

export function isDevTokenAllowed(nodeEnv = process.env.NODE_ENV, disableFlag = process.env.NEXT_PUBLIC_DISABLE_DEV_TOKEN): boolean {
  return disableFlag === "false" || (nodeEnv !== "production" && disableFlag !== "true");
}

const ALLOW_DEV_TOKEN = isDevTokenAllowed();

const AUTH_ERRORS: Record<string, string> = {
  not_host: "Tài khoản Zalo này chưa được cấp quyền Chủ nhà.",
  invalid_state: "Phiên đăng nhập Zalo đã hết hạn hoặc bị hủy. Vui lòng thử lại.",
  invalid_code: "Phiên đăng nhập Zalo đã hết hạn hoặc bị hủy. Vui lòng thử lại.",
  zalo_token_invalid: "Không xác thực được tài khoản Zalo. Vui lòng thử lại.",
  zalo_unavailable: "Zalo tạm thời không phản hồi. Vui lòng thử lại sau.",
};

export function LoginForm({ authError }: { authError?: string }) {
  const { login, error, busy } = useAuth();
  const [draft, setDraft] = useState("");
  const [urlError, setUrlError] = useState<string | null>(null);

  useEffect(() => {
    const code = authError ?? new URLSearchParams(window.location.search).get("auth_error");
    setUrlError(code && AUTH_ERRORS[code] ? AUTH_ERRORS[code] : null);
  }, [authError]);

  const submit = async () => {
    if (await login(draft)) setDraft("");
  };
  const shownError = error ?? urlError;

  return (
    <section className="mx-auto mt-16 max-w-md space-y-5 rounded-xl border border-slate-300 bg-white p-6">
      <div className="space-y-1">
        <h1 className="text-2xl font-bold">Đăng nhập Host</h1>
        <p className={HINT}>Quản lý lịch căn, tài khoản nhận cọc và cộng tác viên.</p>
      </div>
      {urlError && !error ? (
        <p role="alert" className="rounded-lg border border-red-300 bg-red-50 px-3 py-2 font-semibold text-red-800">{urlError}</p>
      ) : null}
      <a href="/auth/zalo/web/start"
        className="flex h-12 w-full items-center justify-center rounded-lg bg-blue-600 px-4 text-lg font-semibold text-white hover:bg-blue-700 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-700">
        Đăng nhập bằng Zalo
      </a>
      {ALLOW_DEV_TOKEN ? (
        <div className="space-y-3 border-t border-slate-200 pt-4">
          <p className={HINT}>Dành cho kiểm thử cục bộ (token từ <span className="font-mono">cmd/devtoken</span>)</p>
          <label htmlFor="dev-token" className="block text-sm font-semibold text-slate-700">Dev token</label>
          <textarea id="dev-token" rows={3} value={draft} autoComplete="off" spellCheck={false}
            className={`${FIELD} h-auto py-2 font-mono text-sm`} onChange={(e) => setDraft(e.target.value)} />
          {error ? <p role="alert" className="font-semibold text-red-700">{error}</p> : null}
          <button type="button" disabled={busy || draft.trim() === ""} onClick={() => void submit()} className={`${BUTTON_PRIMARY} w-full`}>
            Đăng nhập
          </button>
        </div>
      ) : shownError && !urlError ? <p role="alert" className="font-semibold text-red-700">{shownError}</p> : null}
    </section>
  );
}
