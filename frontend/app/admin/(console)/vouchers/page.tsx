import type { Metadata } from "next";
import { Suspense } from "react";
import { Vouchers } from "./vouchers";

export const metadata: Metadata = { title: "Discounts" };

export default function AdminVouchersPage() {
  // The list keeps its state in the URL (useSearchParams), which needs a Suspense boundary.
  return (
    <Suspense fallback={<p className="text-muted">…</p>}>
      <Vouchers />
    </Suspense>
  );
}
