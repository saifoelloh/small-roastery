import type { Metadata } from "next";
import { Suspense } from "react";
import { Batches } from "./batches";

export const metadata: Metadata = { title: "Roast batches" };

export default function AdminBatchesPage() {
  // The list keeps its state in the URL (useSearchParams), which needs a Suspense boundary.
  return (
    <Suspense fallback={<p className="text-muted">…</p>}>
      <Batches />
    </Suspense>
  );
}
