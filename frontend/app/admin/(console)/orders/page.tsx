import type { Metadata } from "next";
import { Suspense } from "react";
import { Orders } from "./orders";

export const metadata: Metadata = { title: "Orders" };

export default function AdminOrdersPage() {
  // The queue keeps its state in the URL (useSearchParams), which needs a Suspense boundary.
  return (
    <Suspense fallback={<p className="text-muted">…</p>}>
      <Orders />
    </Suspense>
  );
}
