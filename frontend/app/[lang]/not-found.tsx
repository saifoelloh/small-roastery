import { Suspense } from "react";
import { NotFoundView } from "@/components/not-found-view";
import { getDict } from "@/lib/i18n/dict";

export default function NotFound() {
  return (
    <Suspense fallback={null}>
      <NotFoundView text={{ en: getDict("en").notFound, id: getDict("id").notFound }} />
    </Suspense>
  );
}
