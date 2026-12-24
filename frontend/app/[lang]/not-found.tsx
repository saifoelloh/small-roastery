import type { Metadata } from "next";
import { Suspense } from "react";
import { NotFoundView } from "@/components/not-found-view";
import { getDict } from "@/lib/i18n/dict";

// not-found gets no params, so the tab title carries both languages' wording.
export const metadata: Metadata = { title: `${getDict("en").notFound.title} · ${getDict("id").notFound.title}` };

export default function NotFound() {
  return (
    <Suspense fallback={null}>
      <NotFoundView text={{ en: getDict("en").notFound, id: getDict("id").notFound }} />
    </Suspense>
  );
}
