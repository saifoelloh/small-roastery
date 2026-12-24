import type { NextConfig } from "next";
import { indexingAllowed } from "./lib/site";

const nextConfig: NextConfig = {
  // Dev proxy mirroring Caddy in production: /api/* goes to the Go API on the same origin.
  async rewrites() {
    const api = process.env.API_ORIGIN ?? "http://127.0.0.1:8080";
    return [
      { source: "/api/:path*", destination: `${api}/api/:path*` },
      { source: "/uploads/:name", destination: `${api}/uploads/:name` },
    ];
  },
  // Staging: SITE_NOINDEX=true at build time marks every response noindex, including non-HTML files.
  async headers() {
    // Next does not add these to the responses it proxies, so /api and /uploads keep the Go server's own headers.
    const security = {
      source: "/:path*",
      headers: [
        { key: "Content-Security-Policy", value: "frame-ancestors 'none'; base-uri 'self'; object-src 'none'" },
        { key: "X-Frame-Options", value: "DENY" },
        { key: "X-Content-Type-Options", value: "nosniff" },
        { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
        // geolocation stays on for the delivery pin at checkout.
        { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=(self)" },
      ],
    };
    return indexingAllowed() ? [security] : [security, { source: "/:path*", headers: [{ key: "X-Robots-Tag", value: "noindex, nofollow" }] }];
  },
  poweredByHeader: false,
  // Only product photos are resized by the built-in optimizer; it fetches them through the /uploads rewrite.
  // `search: ""` rejects query strings, which would otherwise bust the optimizer cache at will.
  images: { localPatterns: [{ pathname: "/uploads/**", search: "" }] },
  cacheComponents: true,
  partialPrefetching: true,
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default nextConfig;
