import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // Dev proxy mirroring Caddy in production: /api/* goes to the Go API on the same origin.
  async rewrites() {
    const api = process.env.API_ORIGIN ?? "http://127.0.0.1:8080";
    return [
      { source: "/api/:path*", destination: `${api}/api/:path*` },
      { source: "/uploads/:name", destination: `${api}/uploads/:name` },
    ];
  },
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
