import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, adminLogin, adminLogout, adminMe } from "./admin";

const session = { admin: { id: "1", email: "a@b.com" }, csrf_token: "tok" };

function mockFetch(status: number, body?: unknown) {
  const fn = vi.fn().mockResolvedValue(
    new Response(body === undefined ? null : JSON.stringify(body), { status }),
  );
  vi.stubGlobal("fetch", fn);
  return fn;
}

afterEach(() => vi.unstubAllGlobals());

describe("admin api client", () => {
  it("[ADM-01] login posts credentials as JSON with same-origin cookies and returns the session", async () => {
    const fn = mockFetch(200, session);
    await expect(adminLogin("a@b.com", "pw")).resolves.toEqual(session);
    const [url, init] = fn.mock.calls[0];
    expect(url).toBe("/api/admin/login");
    expect(init.method).toBe("POST");
    expect(init.credentials).toBe("same-origin");
    expect(JSON.parse(init.body)).toEqual({ email: "a@b.com", password: "pw" });
  });

  it("[ADM-01] login failure throws ApiError carrying status and code", async () => {
    mockFetch(401, { code: "invalid_credentials", message: "wrong" });
    await expect(adminLogin("a@b.com", "x")).rejects.toMatchObject({
      status: 401,
      code: "invalid_credentials",
    });
    mockFetch(429, { code: "rate_limited", message: "slow down" });
    await expect(adminLogin("a@b.com", "x")).rejects.toBeInstanceOf(ApiError);
  });

  it("[ADM-01] me returns null when unauthenticated and throws on other failures", async () => {
    mockFetch(401, { code: "unauthenticated", message: "login" });
    await expect(adminMe()).resolves.toBeNull();
    mockFetch(500, { code: "internal", message: "boom" });
    await expect(adminMe()).rejects.toMatchObject({ status: 500 });
  });

  it("[ADM-01] logout sends the CSRF token header", async () => {
    const fn = mockFetch(204);
    await adminLogout("tok");
    expect(fn.mock.calls[0][1].headers["X-CSRF-Token"]).toBe("tok");
  });

  it("a non-JSON error body still yields an ApiError", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("<html>", { status: 502 })));
    await expect(adminMe()).rejects.toMatchObject({ status: 502, code: "unknown" });
  });
});
