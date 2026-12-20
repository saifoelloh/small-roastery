import type { Metadata } from "next";
import { Suspense } from "react";
import { ProductList } from "./product-list";

export const metadata: Metadata = { title: "Products" };

export default function AdminProductsPage() {
  // The list keeps its state in the URL (useSearchParams), which needs a Suspense boundary.
  return (
    <Suspense fallback={<p className="text-muted">…</p>}>
      <ProductList />
    </Suspense>
  );
}
