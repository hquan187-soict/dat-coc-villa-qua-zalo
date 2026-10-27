/**
 * Which login the shell renders. Inside Zalo: always the real Zalo exchange. A production build
 * outside Zalo only asks to open the app in Zalo (no dev token path ships). Dev builds outside
 * Zalo: a fake Zalo token (VITE_DEV_ZALO_ACCESS_TOKEN, for a fake Graph — never a real token)
 * drives the exchange flow end to end, otherwise the Week 4 dev token gate.
 */
export type LoginMode = "zalo" | "dev_zalo" | "dev_token" | "open_in_zalo";

export interface LoginEnv {
  insideZalo: boolean;
  dev: boolean;
  devZaloToken: string | undefined;
}

export function pickLoginMode({ insideZalo, dev, devZaloToken }: LoginEnv): LoginMode {
  if (insideZalo) return "zalo";
  if (!dev) return "open_in_zalo";
  return devZaloToken ? "dev_zalo" : "dev_token";
}

/** Dev-only port handing the same fake token to every exchange (fake Graph in local E2E). */
export function fixedTokenPort(token: string): { getAccessToken(): Promise<string> } {
  return { getAccessToken: async () => token };
}
