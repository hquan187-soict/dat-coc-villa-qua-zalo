"use client";
/**
 * Sign-out for the Host admin bar. The server revokes the refresh session; only then is the
 * browser really signed out. If that call fails the in-memory token is already gone but the
 * cookie is not, so a reload would sign back in: say so and keep the button for a retry.
 */
import { useState } from "react";
import { useAuth } from "./auth_context";

export function LogoutButton() {
  const { me, logout } = useAuth();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  if (!me && !failed) return null;

  const signOut = async () => {
    setBusy(true);
    try {
      await logout();
      setFailed(false);
    } catch (e: unknown) {
      if (!(e instanceof Error)) throw e;
      setFailed(true);
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <button type="button" disabled={busy} onClick={() => void signOut()}
        className="flex h-11 items-center rounded-lg border border-emerald-100 px-3 font-semibold text-white hover:bg-emerald-800 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white disabled:opacity-60 lg:ml-2">
        Đăng xuất
      </button>
      {failed ? <p role="alert" className="w-full rounded-lg bg-white px-3 py-2 font-semibold text-red-800">Chưa đăng xuất được khỏi máy chủ. Kiểm tra mạng rồi bấm Đăng xuất lại.</p> : null}
    </>
  );
}
