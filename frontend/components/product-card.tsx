import Link from "next/link";
import type { PublicProduct } from "@/lib/api/public";
import { formatRupiah, startingPrice } from "@/lib/format";
import { getDict } from "@/lib/i18n/dict";
import { fmt, type Locale, localePath } from "@/lib/i18n";
import { ProductImage } from "./product-image";

/** `position` is set where the grid is the first thing on the page: the first row is not lazy-loaded. */
export function ProductCard({ product, lang, as: Heading = "h2", position }: { product: PublicProduct; lang: Locale; as?: "h2" | "h3"; position?: number }) {
  const t = getDict(lang);
  const price = startingPrice(product.variants);
  const soldOut = !product.available;
  const firstRow = position !== undefined && position < 4;
  return (
    <li className="flex">
      <Link href={localePath(lang, `/product/${product.slug}`)} className="group flex h-full w-full flex-col gap-3">
        <div className="relative">
          <div className={soldOut ? "opacity-60 grayscale-[40%]" : ""}>
            <ProductImage
              src={product.image_paths?.[0]}
              alt={product.name}
              fallback={t.common.photoSoon}
              sizes="(min-width: 1024px) 25vw, (min-width: 640px) 33vw, 50vw"
              loading={firstRow ? "eager" : undefined}
              fetchPriority={firstRow && position < 2 ? "high" : undefined}
            />
          </div>
          {soldOut && (
            <span className="absolute left-2 top-2 rounded-full bg-bean px-2.5 py-0.5 text-xs font-medium text-cream">
              {product.is_archived ? t.labels.archived : t.labels.soldOut}
            </span>
          )}
          {product.series === "LIMITED" && !soldOut && (
            <span className="absolute left-2 top-2 rounded-full bg-clay px-2.5 py-0.5 text-xs font-medium text-white">{t.labels.series.LIMITED}</span>
          )}
        </div>
        <div className="flex flex-1 flex-col gap-0.5">
          <p className="line-clamp-2 font-mono text-[11px] uppercase tracking-wider text-muted">
            {t.labels.type[product.type]}
            {product.origin ? ` · ${product.origin}` : ""}
          </p>
          <Heading className="font-serif text-lg leading-snug text-bean group-hover:text-clay">{product.name}</Heading>
          {product.tasting_notes && <p className="line-clamp-2 text-sm text-muted">{product.tasting_notes}</p>}
          <p className="mt-auto pt-2 font-mono text-sm font-medium tabular-nums text-bean">{price != null ? fmt(t.labels.priceFrom, { price: formatRupiah(price, lang) }) : "-"}</p>
        </div>
      </Link>
    </li>
  );
}
