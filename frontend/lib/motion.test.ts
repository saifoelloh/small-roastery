import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

const root = join(__dirname, "..");
const files = ["app", "components"].flatMap((d) =>
  (readdirSync(join(root, d), { recursive: true, encoding: "utf8" }) as string[]).filter((f) => /\.(tsx?|css)$/.test(f) && !/\.test\./.test(f)).map((f) => ({ name: `${d}/${f}`, src: readFileSync(join(root, d, f), "utf8") })),
);
const css = files.find((f) => f.name === "app/globals.css")!.src;

describe("[NFR-11] motion is CSS only, short, and off for reduced motion", () => {
  it("scans real files", () => {
    expect(files.length).toBeGreaterThan(50);
    expect(css).toContain("@theme");
  });

  it("no animation library is a dependency", () => {
    const pkg = JSON.parse(readFileSync(join(root, "package.json"), "utf8")) as { dependencies: Record<string, string>; devDependencies: Record<string, string> };
    const names = Object.keys({ ...pkg.dependencies, ...pkg.devDependencies });
    expect(names.filter((n) => /framer-motion|^motion$|gsap|animejs|react-spring|lottie|auto-animate|tw-animate|react-transition|react-flip/.test(n))).toEqual([]);
  });

  it("no pulsing, spinning or bouncing utilities: no skeletons, no shimmer", () => {
    const hits = files.filter((f) => /\banimate-(pulse|spin|ping|bounce)\b|@keyframes\s+(pulse|shimmer|spin|bounce|ping)/.test(f.src)).map((f) => f.name);
    expect(hits).toEqual([]);
  });

  it("every duration set in code is 150-250 ms", () => {
    const bad: string[] = [];
    for (const f of files) {
      for (const m of f.src.matchAll(/\bduration-\[?(\d+)(ms)?\]?/g)) if (+m[1] < 150 || +m[1] > 250) bad.push(`${f.name}: ${m[0]}`);
    }
    expect(bad).toEqual([]);
  });

  it("reduced motion switches transitions and animations off", () => {
    const block = /@media\s*\(prefers-reduced-motion:\s*reduce\)\s*\{([\s\S]*?)\n\}/.exec(css)?.[1] ?? "";
    expect(block).toMatch(/transition-duration:\s*0s\s*!important/);
    expect(block).toMatch(/animation-duration:\s*0s\s*!important/);
  });

  it("the floating message animation lives in CSS with a duration in range (a motion rule exists to be turned off)", () => {
    expect(css).toMatch(/@keyframes\s+toast-in/);
    expect(css).toMatch(/\.toast-in\s*\{[^}]*animation:[^;}]*\b(1[5-9]\d|2[0-4]\d|250)ms/);
  });
});
