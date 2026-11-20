import type { Metadata } from "next";
import { headers } from "next/headers";
import { loadPublicCheck } from "../../../features/truststay/load_public_check";
import { TrustReportView } from "../../../features/truststay/trust_report_view";

// Public, no login. Rendered per request on the server: headers() opts into dynamic rendering.
export const metadata: Metadata = {
  title: "TrustStay — kiểm tra tài khoản nhận cọc",
  robots: { index: false, follow: false },
  referrer: "no-referrer",
};

export default async function TrustStayCheckPage({ params }: { params: Promise<{ token: string }> }) {
  const { token } = await params;
  const h = await headers();
  const clientIp = h.get("cf-connecting-ip") ?? h.get("x-forwarded-for")?.split(",")[0]?.trim() ?? null;
  const check = await loadPublicCheck(token, clientIp);
  return (
    <main className="mx-auto max-w-xl space-y-4 px-4 py-6">
      <p className="text-lg font-bold text-emerald-900">VillaSync TrustStay</p>
      <TrustReportView check={check} />
    </main>
  );
}
