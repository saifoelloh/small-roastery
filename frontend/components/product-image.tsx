import Image from "next/image";

/** Square product image with a neutral fallback when the product has no photo yet. */
export function ProductImage({
  src,
  alt,
  sizes,
  priority,
  fallback,
}: {
  src?: string;
  alt: string;
  sizes: string;
  priority?: boolean;
  fallback: string;
}) {
  return (
    <div className="relative aspect-square w-full overflow-hidden rounded-xl bg-sand">
      {src ? (
        <Image src={src} alt={alt} fill sizes={sizes} priority={priority} className="object-cover" />
      ) : (
        <div className="flex h-full items-center justify-center text-sm text-muted" aria-hidden>
          {fallback}
        </div>
      )}
    </div>
  );
}
