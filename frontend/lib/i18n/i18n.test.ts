import { describe, expect, it } from "vitest";
import { en } from "./en";
import { id } from "./id";
import { defaultLocale, fmt, hasLocale, localePath, plural, swapLocale } from "./index";

type Tree = string | Tree[] | { [k: string]: Tree };

/** Every leaf as "path.to.leaf" -> text; array items are indexed. */
function leaves(node: Tree, path = ""): Record<string, string> {
  if (typeof node === "string") return { [path]: node };
  const entries = Array.isArray(node) ? node.map((v, i) => [String(i), v] as const) : Object.entries(node);
  return Object.assign({}, ...entries.map(([k, v]) => leaves(v, path ? `${path}.${k}` : k)));
}
const placeholders = (s: string) => [...s.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort();

describe("dictionaries", () => {
  const E = leaves(en as Tree);
  const I = leaves(id as Tree);

  it("[I18N-01] English and Indonesian define exactly the same keys", () => {
    expect(Object.keys(I).sort()).toEqual(Object.keys(E).sort());
  });

  it("[I18N-01] no text is empty", () => {
    expect(Object.entries(E).filter(([, v]) => !v.trim())).toEqual([]);
    expect(Object.entries(I).filter(([, v]) => !v.trim())).toEqual([]);
  });

  it("[I18N-01] both languages use the same {placeholders} for every text", () => {
    const bad = Object.keys(E).filter((k) => placeholders(E[k]).join() !== placeholders(I[k] ?? "").join());
    expect(bad).toEqual([]);
  });

  it("[I18N-01] Indonesian is really translated: most texts differ from English", () => {
    const same = Object.keys(E).filter((k) => E[k] === I[k]);
    expect(same.length / Object.keys(E).length).toBeLessThan(0.25);
  });
});

describe("locale helpers", () => {
  it("[I18N-02] English is the default and only en and id are accepted", () => {
    expect(defaultLocale).toBe("en");
    expect(hasLocale("en") && hasLocale("id")).toBe(true);
    for (const bad of ["fr", "EN", "", "en-US", "admin"]) expect(hasLocale(bad)).toBe(false);
  });

  it("[I18N-02] localePath prefixes the language and keeps the root clean", () => {
    expect(localePath("en", "/")).toBe("/en");
    expect(localePath("id", "/coffee")).toBe("/id/coffee");
    expect(localePath("en", "/coffee?q=a")).toBe("/en/coffee?q=a");
  });

  it("[I18N-02] swapLocale changes only the first path segment", () => {
    expect(swapLocale("/en/coffee", "id")).toBe("/id/coffee");
    expect(swapLocale("/id", "en")).toBe("/en");
    expect(swapLocale("/en/product/en-coffee", "id")).toBe("/id/product/en-coffee");
    expect(swapLocale("/en/", "id")).toBe("/id");
  });

  it("[I18N-02] fmt fills placeholders and leaves unknown ones visible", () => {
    expect(fmt("Showing {from}-{to}", { from: 1, to: 12 })).toBe("Showing 1-12");
    expect(fmt("{n} and {n}", { n: 2 })).toBe("2 and 2");
    expect(fmt("Hi {name}", {})).toBe("Hi {name}");
  });

  it("[I18N-02] plural picks one for exactly 1 in English; Indonesian has one form", () => {
    const p = { one: "{count} coffee", other: "{count} coffees" };
    expect(plural("en", p, 1)).toBe("1 coffee");
    expect(plural("en", p, 0)).toBe("0 coffees");
    expect(plural("en", p, 2)).toBe("2 coffees");
    const q = { one: "{count} kopi", other: "{count} kopi" };
    expect(plural("id", q, 1)).toBe("1 kopi");
    expect(plural("id", q, 5)).toBe("5 kopi");
  });
});
