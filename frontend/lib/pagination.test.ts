import { describe, expect, it } from "vitest";
import { pageCount, pageRange, pageWindow } from "./pagination";

describe("pageWindow", () => {
  it("[CAT-10] shows every page when there are few", () => {
    expect(pageWindow(1, 3)).toEqual([1, 2, 3]);
  });
  it("[CAT-10] keeps first, last, and the neighbours of the current page, with gaps", () => {
    expect(pageWindow(1, 10)).toEqual([1, 2, null, 10]);
    expect(pageWindow(5, 10)).toEqual([1, null, 4, 5, 6, null, 10]);
    expect(pageWindow(10, 10)).toEqual([1, null, 9, 10]);
  });
  it("[CAT-10] does not show a gap for a single missing page", () => {
    expect(pageWindow(3, 5)).toEqual([1, 2, 3, 4, 5]);
  });
  it("[ADM-09] stays small however many pages there are", () => {
    expect(pageWindow(500, 1000)).toEqual([1, null, 499, 500, 501, null, 1000]);
    expect(pageWindow(1, 1000)).toEqual([1, 2, null, 1000]);
    expect(pageWindow(1000, 1000)).toEqual([1, null, 999, 1000]);
    for (const current of [1, 2, 3, 250, 998, 999, 1000]) expect(pageWindow(current, 1000).length).toBeLessThanOrEqual(7);
  });
  it("[ADM-09] always contains the current page, first and last, in ascending order", () => {
    for (const [c, l] of [[1, 1], [4, 9], [50, 51], [1, 2]] as const) {
      const nums = pageWindow(c, l).filter((n): n is number => n !== null);
      expect(nums).toContain(c);
      expect(nums[0]).toBe(1);
      expect(nums.at(-1)).toBe(l);
      expect([...nums].sort((a, b) => a - b)).toEqual(nums);
    }
  });
});

describe("pageCount and pageRange", () => {
  it("[ADM-09] counts pages, with at least one for an empty list", () => {
    expect(pageCount(0, 20)).toBe(1);
    expect(pageCount(20, 20)).toBe(1);
    expect(pageCount(21, 20)).toBe(2);
    expect(pageCount(1000, 10)).toBe(100);
  });
  it("[ADM-09] reports the 1-based range shown on a page", () => {
    expect(pageRange(1, 20, 45, 20)).toEqual({ from: 1, to: 20 });
    expect(pageRange(3, 20, 45, 5)).toEqual({ from: 41, to: 45 });
    expect(pageRange(1, 20, 0, 0)).toEqual({ from: 0, to: 0 });
  });
});
