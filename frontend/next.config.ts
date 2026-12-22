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
    return indexingAllowed() ? [] : [{ source: "/:path*", headers: [{ key: "X-Robots-Tag", value: "noindex, nofollow" }] }];
  },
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
