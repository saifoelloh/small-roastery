import type { Metadata } from "next";
import { Suspense } from "react";
import { VoucherEditor } from "../voucher-form";

export const metadata: Metadata = { title: "Voucher" };

async function Editor({ params }: { params: Promise<{ id: string }> }) {
  return <VoucherEditor id={(await params).id} />;
}

export default function AdminVoucherPage({ params }: { params: Promise<{ id: string }> }) {
  return (
    <Suspense fallback={<p className="text-muted">…</p>}>
      <Editor params={params} />
    </Suspense>
  );
}
