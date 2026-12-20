import Link from "next/link";
import type { PublicProduct } from "@/lib/api/public";
import { formatRupiah, roastedLabel, startingPrice } from "@/lib/format";
import { getDict } from "@/lib/i18n/dict";
import { fmt, type Locale, localePath } from "@/lib/i18n";
import { ProductImage } from "./product-image";

export function ProductCard({ product, lang, as: Heading = "h2" }: { product: PublicProduct; lang: Locale; as?: "h2" | "h3" }) {
  const t = getDict(lang);
  const price = startingPrice(product.variants);
  const roasted = roastedLabel(product.roasted_days_ago, lang);
  const soldOut = !product.available;
  return (
    <li>
      <Link href={localePath(lang, `/product/${product.slug}`)} className="group block space-y-3">
        <div className="relative">
          <div className={soldOut ? "opacity-60 grayscale-[40%]" : ""}>
            <ProductImage
              src={product.image_paths?.[0]}
              alt={product.name}
              fallback={t.common.photoSoon}
              sizes="(min-width: 1024px) 25vw, (min-width: 640px) 33vw, 50vw"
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
        <div className="space-y-0.5">
          <p className="text-xs uppercase tracking-wide text-muted">
            {t.labels.type[product.type]}
            {product.origin ? ` · ${product.origin}` : ""}
          </p>
          <Heading className="font-serif text-lg leading-snug text-bean group-hover:text-clay">{product.name}</Heading>
          {product.tasting_notes && <p className="text-sm text-muted">{product.tasting_notes}</p>}
          <p className="pt-1 text-sm font-medium text-bean">{price != null ? fmt(t.labels.priceFrom, { price: formatRupiah(price, lang) }) : "-"}</p>
          {roasted && <p className="text-xs text-muted">{roasted}</p>}
        </div>
      </Link>
    </li>
  );
}
