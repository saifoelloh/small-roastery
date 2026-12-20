import type { PublicProduct } from "./api/public";
import { formatRupiah, startingPrice } from "./format";
import { site } from "./site";

/** Markdown overview for AI crawlers (llms.txt proposal): what the shop is and every product with its facts. English; Indonesian pages are linked. */
export function buildLlmsTxt(products: PublicProduct[], base: string): string {
  const lines = [
    `# ${site.name}`,
    "",
    "> Specialty coffee beans roasted in small batches and shipped fresh across Indonesia.",
    "",
    "Online shop with guest checkout. Payment by manual bank transfer with a unique amount per order, 24-hour payment window. Regular and instant courier shipping. The site is available in English and Indonesian.",
    "",
    "## Coffee",
    "",
  ];
  for (const p of products) {
    const price = startingPrice(p.variants);
    const status = p.available ? "available" : p.is_archived ? "archived, no longer sold" : "sold out";
    const facts = [p.type === "ESPRESSO" ? "Espresso" : "Filter", p.origin, p.process, p.roast_level, p.tasting_notes].filter(Boolean).join(" · ");
    const sizes = p.variants.filter((v) => v.is_active).map((v) => `${v.weight_g} g`).join(", ");
    lines.push(`- [${p.name}](${base}/en/product/${p.slug}): ${facts}. ${price != null ? `From ${formatRupiah(price, "en")}` : "Price not available"}${sizes ? ` (${sizes})` : ""}. Status: ${status}.`);
  }
  lines.push("", "## More", "", `- [All coffee](${base}/en/coffee)`, `- [Bahasa Indonesia](${base}/id)`, `- [Sitemap](${base}/sitemap.xml)`, "");
  return lines.join("\n");
}
