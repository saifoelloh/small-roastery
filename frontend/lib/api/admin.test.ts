import { afterEach, describe, expect, it, vi } from "vitest";
import {
  ApiError,
  adminCreateProduct,
  adminCreateVariant,
  adminListProducts,
  adminLogin,
  adminLogout,
  adminMe,
  adminUpdateProduct,
  adminUpdateVariant,
  adminUploadImage,
} from "./admin";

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

describe("admin product api", () => {
  const input = {
    slug: "a", name: "A", type: "FILTER" as const, series: "DAILY" as const,
    variants: [{ weight_g: 100, price_idr: 65000 }],
  };

  it("[CAT-01] create sends JSON with the CSRF token and returns the product", async () => {
    const fn = mockFetch(201, { id: "1", slug: "a" });
    await expect(adminCreateProduct("tok", input)).resolves.toMatchObject({ id: "1" });
    const [url, init] = fn.mock.calls[0];
    expect(url).toBe("/api/admin/products");
    expect(init.method).toBe("POST");
    expect(init.headers["X-CSRF-Token"]).toBe("tok");
    expect(init.headers["Content-Type"]).toBe("application/json");
    expect(JSON.parse(init.body)).toEqual(input);
  });

  it("[CAT-01] update uses PUT on the product id; variant calls hit the variant routes", async () => {
    let fn = mockFetch(200, {});
    await adminUpdateProduct("t", "p1", { slug: "a", name: "A", type: "FILTER", series: "DAILY" });
    expect([fn.mock.calls[0][0], fn.mock.calls[0][1].method]).toEqual(["/api/admin/products/p1", "PUT"]);
    fn = mockFetch(201, {});
    await adminCreateVariant("t", "p1", { weight_g: 500, price_idr: 1 });
    expect([fn.mock.calls[0][0], fn.mock.calls[0][1].method]).toEqual(["/api/admin/products/p1/variants", "POST"]);
    fn = mockFetch(200, {});
    await adminUpdateVariant("t", "v1", { price_idr: 2 });
    expect([fn.mock.calls[0][0], fn.mock.calls[0][1].method]).toEqual(["/api/admin/variants/v1", "PUT"]);
  });

  it("[CAT-01] a conflict surfaces as ApiError with its code", async () => {
    mockFetch(409, { code: "conflict", message: "dup" });
    await expect(adminCreateProduct("t", input)).rejects.toMatchObject({ status: 409, code: "conflict" });
  });

  it("[ADM-01] list unwraps items and a 401 is an ApiError", async () => {
    mockFetch(200, { items: [{ id: "1" }], total: 1, page: 1, page_size: 20, summary: { all: 1 } });
    const page = await adminListProducts({ status: "all", sort: "newest", page: 1, size: 20 });
    expect(page.items).toHaveLength(1);
    expect(page.summary.all).toBe(1);
    mockFetch(401, { code: "unauthenticated", message: "x" });
    await expect(adminListProducts({ status: "all", sort: "newest", page: 1, size: 20 })).rejects.toMatchObject({ status: 401 });
  });

  it("[ADM-09] sends the query, leaving defaults out", async () => {
    const fn = mockFetch(200, { items: [], total: 0, page: 1, page_size: 20, summary: {} });
    await adminListProducts({ q: "guji", status: "archived", sort: "name", page: 3, size: 50 });
    expect(Object.fromEntries(new URL(fn.mock.calls[0][0], "http://x").searchParams)).toEqual({
      q: "guji", status: "archived", sort: "name", page: "3", page_size: "50",
    });
    const fn2 = mockFetch(200, { items: [], total: 0, page: 1, page_size: 20, summary: {} });
    await adminListProducts({ status: "all", sort: "newest", page: 1, size: 20 });
    expect(Object.fromEntries(new URL(fn2.mock.calls[0][0], "http://x").searchParams)).toEqual({ page_size: "20" });
  });
});

describe("admin image upload", () => {
  it("[CAT-01] posts the file as multipart with the CSRF token and no JSON content type", async () => {
    const fn = mockFetch(201, { path: "/uploads/abc.jpg" });
    const file = new File([new Uint8Array([1, 2, 3])], "photo.png", { type: "image/png" });
    await expect(adminUploadImage("tok", file)).resolves.toBe("/uploads/abc.jpg");
    const [url, init] = fn.mock.calls[0];
    expect(url).toBe("/api/admin/uploads");
    expect(init.method).toBe("POST");
    expect(init.headers["X-CSRF-Token"]).toBe("tok");
    expect(init.headers["Content-Type"]).toBeUndefined(); // the browser must set the multipart boundary
    expect(init.body).toBeInstanceOf(FormData);
    expect((init.body as FormData).get("file")).toBeInstanceOf(File);
  });

  it("[CAT-01] a rejected image surfaces its error code", async () => {
    mockFetch(400, { code: "invalid_image", message: "x" });
    const file = new File(["x"], "a.txt", { type: "text/plain" });
    await expect(adminUploadImage("t", file)).rejects.toMatchObject({ status: 400, code: "invalid_image" });
  });
});
