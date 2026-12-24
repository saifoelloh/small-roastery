import type { Metadata } from "next";
import { Suspense } from "react";
import { ProductEditor } from "../product-editor";

export const metadata: Metadata = { title: "Edit product" };

async function Editor({ params }: { params: Promise<{ id: string }> }) {
  return <ProductEditor id={(await params).id} />;
}

export default function EditProductPage({ params }: { params: Promise<{ id: string }> }) {
  return (
    <Suspense fallback={<p className="text-muted">Memuat...</p>}>
      <Editor params={params} />
    </Suspense>
  );
}
