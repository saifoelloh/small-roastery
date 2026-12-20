import { expect, test } from "@playwright/test";

// Needs a running stack and an admin created with `server admin-create`.
const email = process.env.E2E_ADMIN_EMAIL;
const password = process.env.E2E_ADMIN_PASSWORD;

test.describe("[ADM-01] admin login", () => {
  test.beforeAll(() => {
    if (!email || !password) throw new Error("E2E_ADMIN_EMAIL and E2E_ADMIN_PASSWORD must be set");
  });

  test("unauthenticated /admin redirects to the login page", async ({ page }) => {
    await page.goto("/admin");
    await expect(page).toHaveURL(/\/admin\/login$/);
  });

  test("wrong password shows an error and stays on login", async ({ page }) => {
    await page.goto("/admin/login");
    await page.getByLabel("Email").fill(email!);
    await page.getByLabel("Password").fill("definitely-wrong");
    await page.getByRole("button", { name: "Masuk" }).click();
    await expect(page.locator("p[role=alert]")).toHaveText("Email atau password salah.");
    await expect(page).toHaveURL(/\/admin\/login$/);
  });

  test("valid login reaches the dashboard, survives reload, and logout ends the session", async ({ page }) => {
    await page.goto("/admin/login");
    await page.getByLabel("Email").fill(email!);
    await page.getByLabel("Password").fill(password!);
    await page.getByRole("button", { name: "Masuk" }).click();
    await expect(page).toHaveURL(/\/admin$/);
    await expect(page.getByText(email!.toLowerCase())).toBeVisible();

    await page.reload();
    await expect(page.getByRole("heading", { name: "Dashboard" })).toBeVisible();

    await page.getByRole("button", { name: "Keluar" }).click();
    await expect(page).toHaveURL(/\/admin\/login$/);
    await page.goto("/admin");
    await expect(page).toHaveURL(/\/admin\/login$/);
  });
});
