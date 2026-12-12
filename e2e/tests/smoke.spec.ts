import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

test("the app shell renders without console errors or axe violations", async ({ page }) => {
  const errors: string[] = [];
  page.on("console", (msg) => {
    if (msg.type() === "error") errors.push(msg.text()); // CSP violations are reported here too
  });
  page.on("pageerror", (err) => errors.push(err.message));

  const response = await page.goto("/");
  expect(response?.status()).toBe(200);
  expect(response?.headers()["content-security-policy"]).toContain("default-src 'self'");
  await expect(page.getByRole("banner")).toContainText("Cassetta");
  await expect(page.getByRole("heading", { level: 1, name: "Overview" })).toBeVisible();

  const axe = await new AxeBuilder({ page }).analyze();
  expect(axe.violations).toEqual([]);
  expect(errors).toEqual([]);
});

test("a deep link serves the app shell, and an unknown route the not-found page", async ({
  page,
}) => {
  const response = await page.goto("/some/deep/link");
  expect(response?.status()).toBe(200);
  await expect(page.getByRole("heading", { level: 1, name: "Page not found" })).toBeVisible();
  await page.goto("/settings"); // an admin page: a guest is sent to sign in
  await expect(page.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();
});

test("the server is ready", async ({ request }) => {
  const response = await request.get("/readyz");
  expect(response.status()).toBe(200);
  const body = await response.json();
  expect(body).toMatchObject({ status: "ok" });
  expect(body).toHaveProperty("lastSync"); // null until the sync test has run: the files run in parallel
});
