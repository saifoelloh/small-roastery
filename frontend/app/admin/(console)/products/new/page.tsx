import type { Metadata } from "next";
import { ProductEditor } from "../product-editor";

export const metadata: Metadata = { title: "Produk baru" };

export default function NewProductPage() {
  return <ProductEditor />;
}
