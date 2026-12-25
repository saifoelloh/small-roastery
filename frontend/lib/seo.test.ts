/* eslint-disable @typescript-eslint/no-explicit-any -- JSON-LD assertions walk untyped trees */
import { describe, expect, it } from "vitest";
import type { PublicProduct } from "./api/public";
import { buildLlmsTxt } from "./llms";
import { alternatesFor, breadcrumbJsonLd, jsonLdString, productJsonLd, websiteJsonLd } from "./seo";

const base = "https://kopi.example";
const product = (over: Partial<PublicProduct> = {}): PublicProduct =>
  ({
    id: "1", slug: "guji", name: "Ethiopia Guji", type: "FILTER", series: "DAILY", origin: "Guji, Ethiopia",
    process: "Natural", tasting_notes: "Blueberry, jasmine", description: "Manis dan floral.",
    image_paths: ["/uploads/a.jpg"], is_active: true, is_archived: false, available: true,
    variants: [
      { id: "v1", sku: "guji-100g", weight_g: 100, price_idr: 75000, is_active: true },
      { id: "v2", sku: "guji-200g", weight_g: 200, price_idr: 140000, is_active: true },
      { id: "v3", sku: "guji-500g", weight_g: 500, price_idr: 1, is_active: false },
    ],
    ...over,
  }) as PublicProduct;

describe("[CAT-11] productJsonLd", () => {
  it("[CAT-06] describes the product as a ProductGroup with one priced variant per active size", () => {
    const ld = productJsonLd(product(), base, "en") as Record<string, any>;
    expect(ld["@context"]).toBe("https://schema.org");
    expect(ld["@type"]).toBe("ProductGroup");
    expect(ld.name).toBe("Ethiopia Guji");
    expect(ld.url).toBe("https://kopi.example/en/product/guji");
    expect(ld.inLanguage).toBe("en");
    expect(ld.image).toEqual(["https://kopi.example/uploads/a.jpg"]);
    expect(ld.hasVariant).toHaveLength(2);
    const v = ld.hasVariant[0];
    expect(v.sku).toBe("guji-100g");
    expect(v.offers).toMatchObject({ "@type": "Offer", price: "75000", priceCurrency: "IDR", availability: "https://schema.org/InStock", url: "https://kopi.example/en/product/guji" });
    expect(ld.hasVariant[1].offers.price).toBe("140000");
  });

  it("[CAT-06] never marks up an inactive variant", () => {
    const skus = (productJsonLd(product(), base, "en") as any).hasVariant.map((v: any) => v.sku);
    expect(skus).not.toContain("guji-500g");
  });

  it("[CAT-04][CAT-07] availability follows the product: in stock, out of stock, discontinued", () => {
    const avail = (p: PublicProduct) => (productJsonLd(p, base, "en") as any).hasVariant[0].offers.availability;
    expect(avail(product({ available: true }))).toBe("https://schema.org/InStock");
    expect(avail(product({ available: false }))).toBe("https://schema.org/OutOfStock");
    expect(avail(product({ available: false, is_archived: true }))).toBe("https://schema.org/Discontinued");
  });

  it("[CAT-14] a size without enough stock is not advertised as in stock", () => {
    const p = product();
    p.variants[1].in_stock = false;
    const offers = (productJsonLd(p, base, "en") as any).hasVariant.map((v: any) => v.offers.availability);
    expect(offers).toEqual(["https://schema.org/InStock", "https://schema.org/OutOfStock"]);
  });

  it("[CAT-06] carries origin, process, and tasting notes as properties, omits what is empty, and never a roast level", () => {
    const ld = productJsonLd(product(), base, "en") as any;
    expect(ld.additionalProperty).toEqual([
      { "@type": "PropertyValue", name: "Origin", value: "Guji, Ethiopia" },
      { "@type": "PropertyValue", name: "Process", value: "Natural" },
      { "@type": "PropertyValue", name: "Tasting notes", value: "Blueberry, jasmine" },
    ]);
    const legacy = productJsonLd({ ...product(), roast_level: "Light" } as PublicProduct, base, "en") as any;
    expect(JSON.stringify(legacy)).not.toMatch(/roast level/i);
    const bare = productJsonLd(product({ origin: "", process: "", tasting_notes: "", image_paths: [] }), base, "en") as any;
    expect(bare.additionalProperty).toBeUndefined();
    expect(bare.image).toBeUndefined();
  });

  it("[CAT-06] survives a JSON round trip with no undefined holes", () => {
    const text = JSON.stringify(productJsonLd(product(), base, "en"));
    expect(text).not.toContain("undefined");
    expect(JSON.parse(text)["@type"]).toBe("ProductGroup");
  });
});

describe("[CAT-12] product description in structured data", () => {
  const ld = (over: Partial<PublicProduct>) => productJsonLd(product(over), base, "en") as Record<string, any>;

  it("uses the server's plain text, never the Markdown source", () => {
    const got = ld({ description: "**Manis** dan [floral](/en/coffee)", description_text: "Manis dan floral" });
    expect(got.description).toBe("Manis dan floral");
  });

  it("falls back to origin, process, and notes when the description is empty", () => {
    const got = ld({ description: "", description_text: "" });
    expect(got.description).toBe("Guji, Ethiopia · Natural · Blueberry, jasmine");
  });
});

describe("jsonLdString", () => {
  it("[CAT-06] cannot be used to break out of the script tag", () => {
    const out = jsonLdString({ name: "</script><script>alert(1)</script>" });
    expect(out).not.toContain("<");
    expect(JSON.parse(out).name).toBe("</script><script>alert(1)</script>");
  });
});

describe("other structured data", () => {
  it("[CAT-06] website exposes a search action pointing at the catalog", () => {
    const ld = websiteJsonLd(base, "id") as any;
    expect(ld["@type"]).toBe("WebSite");
    expect(ld.inLanguage).toBe("id");
    expect(ld.potentialAction.target.urlTemplate).toBe("https://kopi.example/id/coffee?q={search_term_string}");
  });
  it("[CAT-06] breadcrumbs are numbered from 1 with absolute URLs", () => {
    const ld = breadcrumbJsonLd(base, [{ name: "Home", path: "/en" }, { name: "Coffee", path: "/en/coffee" }]) as any;
    expect(ld.itemListElement.map((i: any) => [i.position, i.item])).toEqual([[1, "https://kopi.example/en"], [2, "https://kopi.example/en/coffee"]]);
  });
});

describe("buildLlmsTxt", () => {
  it("[CAT-06] is Markdown with the site name, a link to every product, and honest availability", () => {
    const text = buildLlmsTxt([product(), product({ slug: "papua", name: "Papua", available: false, is_archived: true })], base);
    expect(text.startsWith("# ")).toBe(true);
    expect(text).toContain("[Ethiopia Guji](https://kopi.example/en/product/guji)");
    expect(text).toContain("From Rp 75,000");
    expect(text).toContain("available");
    expect(text).toMatch(/Papua.*archived/i);
    expect(text).toContain("https://kopi.example/id");
    expect(text).toContain("https://kopi.example/sitemap.xml");
  });

  it("[CAT-11] lists type, origin, process, and tasting notes as the facts, with no roast level", () => {
    const text = buildLlmsTxt([{ ...product(), roast_level: "Light" } as PublicProduct], base);
    expect(text).toContain("Filter · Guji, Ethiopia · Natural · Blueberry, jasmine.");
    expect(text).not.toContain("Light");
  });
});

describe("alternatesFor", () => {
  it("[I18N-03] gives each language its own canonical and links every translation, English as x-default", () => {
    expect(alternatesFor("/coffee", "id")).toEqual({
      canonical: "/id/coffee",
      languages: { en: "/en/coffee", id: "/id/coffee", "x-default": "/en/coffee" },
    });
    expect(alternatesFor("/", "en")).toEqual({ canonical: "/en", languages: { en: "/en", id: "/id", "x-default": "/en" } });
  });
});
