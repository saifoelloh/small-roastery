import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "./e2e",
  // One worker: the specs share one API and settings row (store_open, announcement, origin), so parallel files would overwrite each other.
  workers: 1,
  use: { baseURL: process.env.E2E_BASE_URL ?? "http://127.0.0.1:3000" },
  projects: [
    { name: "setup", testMatch: /auth\.setup\.ts/ },
    {
      name: "chromium",
      testIgnore: /auth\.setup\.ts/,
      dependencies: ["setup"],
      use: { storageState: "e2e/.auth/admin.json" },
    },
  ],
});
