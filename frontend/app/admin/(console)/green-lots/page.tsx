import type { Metadata } from "next";
import { Suspense } from "react";
import { GreenLots } from "./green-lots";

export const metadata: Metadata = { title: "Green bean lots" };

export default function AdminGreenLotsPage() {
  // The list keeps its state in the URL (useSearchParams), which needs a Suspense boundary.
  return (
    <Suspense fallback={<p className="text-muted">…</p>}>
      <GreenLots />
    </Suspense>
  );
}
