import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ANSWER_MS, NoAnswer, fetchWithin } from "./fetch-within";

// A fetch that never answers but honours its signal, like the real one.
function hang() {
  return vi.fn<typeof fetch>(
    (_url, init) =>
      new Promise<Response>((_, reject) => {
        const stop = () => reject(new DOMException("aborted", "AbortError"));
        if (init?.signal?.aborted) stop();
        else init?.signal?.addEventListener("abort", stop);
      }),
  );
}

beforeEach(() => vi.useFakeTimers());
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("[NFR-10] fetchWithin", () => {
  it("waits 10 seconds for an answer, then gives up with NoAnswer", async () => {
    vi.stubGlobal("fetch", hang());
    let outcome: unknown = "pending";
    void fetchWithin("/api/x").then(() => (outcome = "ok"), (e: unknown) => (outcome = e));
    await vi.advanceTimersByTimeAsync(ANSWER_MS - 1);
    expect(outcome, "still waiting one millisecond before the limit").toBe("pending");
    await vi.advanceTimersByTimeAsync(1);
    expect(outcome).toBeInstanceOf(NoAnswer);
    expect(ANSWER_MS).toBe(10_000);
  });

  it("returns the response when it arrives in time, and stops the clock", async () => {
    const res = new Response("{}");
    vi.stubGlobal("fetch", vi.fn(async () => res));
    await expect(fetchWithin("/api/x")).resolves.toBe(res);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("a caller's own abort stays an AbortError, not a missing answer", async () => {
    vi.stubGlobal("fetch", hang());
    const ac = new AbortController();
    const p = fetchWithin("/api/x", { signal: ac.signal });
    const seen = p.catch((e: unknown) => e);
    ac.abort();
    const err = await seen;
    expect(err).not.toBeInstanceOf(NoAnswer);
    expect((err as DOMException).name).toBe("AbortError");
    expect(vi.getTimerCount()).toBe(0);
  });

  it("a connection that fails at once stays that error: only waiting too long is 'no answer'", async () => {
    vi.stubGlobal("fetch", vi.fn<typeof fetch>(async () => Promise.reject(new TypeError("fetch failed"))));
    const err = await fetchWithin("/api/x").catch((e: unknown) => e);
    expect(err).toBeInstanceOf(TypeError);
    expect(err).not.toBeInstanceOf(NoAnswer);
  });

  it("a body that stalls after the headers is still 'no answer'", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn<typeof fetch>(async (_url, init) => new Response(new ReadableStream({ start: (c) => init?.signal?.addEventListener("abort", () => c.error(new DOMException("aborted", "AbortError"))) }))),
    );
    let outcome: unknown = "pending";
    void fetchWithin("/api/x").then(() => (outcome = "ok"), (e: unknown) => (outcome = e));
    await vi.advanceTimersByTimeAsync(ANSWER_MS);
    expect(outcome).toBeInstanceOf(NoAnswer);
  });

  it("a signal that is already aborted never reaches the network", async () => {
    const f = hang();
    vi.stubGlobal("fetch", f);
    const ac = new AbortController();
    ac.abort();
    const err = await fetchWithin("/api/x", { signal: ac.signal }).catch((e: unknown) => e);
    expect(err).not.toBeInstanceOf(NoAnswer);
    expect(f.mock.calls[0][1]?.signal?.aborted).toBe(true);
  });

  it("passes the request through untouched (method, headers, body)", async () => {
    const f = vi.fn<typeof fetch>(async () => new Response("{}"));
    vi.stubGlobal("fetch", f);
    await fetchWithin("/api/orders", { method: "POST", headers: { "Idempotency-Key": "k" }, body: "b" });
    expect(f.mock.calls[0][0]).toBe("/api/orders");
    expect(f.mock.calls[0][1]).toMatchObject({ method: "POST", headers: { "Idempotency-Key": "k" }, body: "b" });
  });
});
