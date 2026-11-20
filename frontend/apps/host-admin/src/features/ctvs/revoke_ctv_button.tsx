"use client";
/** Two-step revoke: nothing is sent until the Host confirms; live JWTs are revoked too. */
import { useState } from "react";
import { revokeCtv, type ApiClient } from "@villasync/api-contract";
import { adminErrorMessage } from "../shared/admin_error_message";
import { TwoStepConfirmButton } from "../shared/two_step_confirm_button";

interface Props {
  api: ApiClient;
  userId: string;
  displayName: string;
  onRevoked: () => void;
}

export function RevokeCtvButton({ api, userId, displayName, onRevoked }: Props) {
  const [error, setError] = useState<string | null>(null);

  const confirm = async () => {
    setError(null);
    try {
      await revokeCtv(api, userId);
      onRevoked();
    } catch (e: unknown) {
      setError(adminErrorMessage(e, "Không thu hồi được CTV. Vui lòng thử lại."));
    }
  };

  return (
    <span className="inline-flex flex-wrap items-center justify-end gap-2">
      <TwoStepConfirmButton
        label="Thu hồi"
        confirmLabel="Xác nhận thu hồi"
        confirmAriaLabel={`Xác nhận thu hồi ${displayName}`}
        onConfirm={confirm}
      />
      {error ? <span role="alert" className="font-semibold text-red-700">{error}</span> : null}
    </span>
  );
}
