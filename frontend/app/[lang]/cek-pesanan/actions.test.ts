import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("next/headers", () => ({ headers: async () => new Headers() }));
vi.mock("next/navigation", () => ({
  redirect: (to: string) => {
    throw new Error(`redirect:${to}`);
  },
}));

import { lookupAction } from "./actions";

const form = () => {
  const f = new FormData();
  f.set("lang", "en");
  f.set("order_number", "RST-250101-ABCD");
  f.set("method", "email");
  f.set("email", "buyer@example.com");
  return f;
};

beforeEach(() => vi.useFakeTimers());
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("[NFR-10] order lookup waits at most 10 seconds", () => {
  it("no answer after 10 s: 'no_answer' (not 'unavailable') and the typed values come back", async () => {
    vi.stubGlobal("fetch", vi.fn((_u: unknown, init?: RequestInit) => new Promise<Response>((_, reject) => init?.signal?.addEventListener("abort", () => reject(init.signal?.reason)))));
    let state: Awaited<ReturnType<typeof lookupAction>> | null = null;
    void lookupAction({}, form()).then((s) => (state = s));
    await vi.advanceTimersByTimeAsync(9_999);
    expect(state, "still waiting before 10 s").toBeNull();
    await vi.advanceTimersByTimeAsync(1);
    expect(state).toMatchObject({ error: "no_answer", values: { orderNumber: "RST-250101-ABCD", email: "buyer@example.com" } });
  });

  it("a connection that fails at once is still 'unavailable' (negative control)", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => Promise.reject(new TypeError("fetch failed"))));
    await expect(lookupAction({}, form())).resolves.toMatchObject({ error: "unavailable" });
  });

  it("an answer in time is classified as before", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response("{}", { status: 404 })));
    await expect(lookupAction({}, form())).resolves.toMatchObject({ error: "not_found" });
  });
});
