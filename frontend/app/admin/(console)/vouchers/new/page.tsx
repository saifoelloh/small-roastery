import type { Metadata } from "next";
import { Suspense } from "react";
import { VoucherEditor } from "../voucher-form";

export const metadata: Metadata = { title: "New voucher" };

export default function AdminNewVoucherPage() {
  return (
    <Suspense fallback={<p className="text-muted">…</p>}>
      <VoucherEditor />
    </Suspense>
  );
}
