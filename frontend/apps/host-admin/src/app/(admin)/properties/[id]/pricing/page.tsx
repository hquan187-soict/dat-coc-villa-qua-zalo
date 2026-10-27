import { notFound } from "next/navigation";
import { z } from "zod";
import { PricingRoute } from "../../../../../features/pricing/pricing_route";

// URL segment is untrusted input: positive integer id or 404.
const idSchema = z.string().regex(/^[1-9][0-9]{0,14}$/).transform(Number);

export default async function PricingPage({ params }: { params: Promise<{ id: string }> }) {
  const parsed = idSchema.safeParse((await params).id);
  if (!parsed.success) notFound();
  return <PricingRoute propertyId={parsed.data} />;
}
