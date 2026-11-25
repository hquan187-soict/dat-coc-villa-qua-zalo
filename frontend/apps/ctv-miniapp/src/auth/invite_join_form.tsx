/**
 * Invite code entry: code + display name, checked locally with the server's rules
 * before any request. Large inputs/buttons (18px+, 48px+) for the thumb zone.
 */
import { useState } from "react";
import { Button, Input } from "zmp-ui";
import { cleanDisplayName, normalizeInviteCode } from "@villasync/api-contract";

export type JoinOutcome = "ok" | "invite_invalid" | "retry_later";

const MESSAGES: Record<Exclude<JoinOutcome, "ok">, string> = {
  invite_invalid: "Mã mời không đúng, đã dùng hoặc đã hết hạn. Nhờ chủ nhà tạo mã mới.",
  retry_later: "Mất kết nối máy chủ. Thử lại sau ít phút.",
};

export function InviteJoinForm({ onJoin }: { onJoin: (code: string, displayName: string) => Promise<JoinOutcome> }) {
  const [code, setCode] = useState("");
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async () => {
    if (busy) return;
    if (normalizeInviteCode(code) === null) return setError("Mã mời có dạng VI-XXXXX-XXXXX.");
    if (cleanDisplayName(name) === null) return setError("Nhập tên của bạn (1–80 ký tự).");
    setBusy(true);
    setError(null);
    try {
      const outcome = await onJoin(code, name);
      if (outcome !== "ok") setError(MESSAGES[outcome]);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="ctv-invite">
      <Input label="Mã mời" aria-label="Mã mời" className="ctv-mono" value={code} placeholder="VI-XXXXX-XXXXX" autoCapitalize="characters" autoComplete="off"
        spellCheck={false} onChange={(e) => setCode(e.target.value.slice(0, 40))} />
      <Input label="Tên của bạn" aria-label="Tên của bạn" value={name} maxLength={80} onChange={(e) => setName(e.target.value)} />
      {error ? <p role="alert" className="ctv-banner ctv-banner-warn">{error}</p> : null}
      <Button fullWidth size="large" loading={busy} onClick={() => void submit()}>Vào bằng mã mời</Button>
    </div>
  );
}
