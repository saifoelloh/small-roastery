import type { Metadata } from "next";
import { Stock } from "./stock";

export const metadata: Metadata = { title: "Roasted stock" };

export default function AdminStockPage() {
  return <Stock />;
}
