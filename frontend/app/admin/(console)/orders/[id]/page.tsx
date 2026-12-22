import type { Metadata } from "next";
import { Suspense } from "react";
import { OrderDetail } from "../order-detail";

export const metadata: Metadata = { title: "Order" };

async function Detail({ params }: { params: Promise<{ id: string }> }) {
  return <OrderDetail id={(await params).id} />;
}

export default function AdminOrderPage({ params }: { params: Promise<{ id: string }> }) {
  return (
    <Suspense fallback={<p className="text-muted">…</p>}>
      <Detail params={params} />
    </Suspense>
  );
}
