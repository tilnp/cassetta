import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

test("the app shell renders without console errors or axe violations", async ({
  page,
  browserName,
}) => {
  const errors: string[] = [];
  page.on("console", (msg) => {
    if (msg.type() === "error") errors.push(msg.text()); // CSP violations are reported here too
  });
  page.on("pageerror", (err) => errors.push(err.message));

  const response = await page.goto("/");
  expect(response?.status()).toBe(200);
  expect(response?.headers()["content-security-policy"]).toContain("default-src 'self'");
  // Left out only in WebKit, whose navigation can stall on it (ADR-0023, until #134 is done).
  expect(response?.headers()["cross-origin-opener-policy"]).toBe(
    browserName === "webkit" ? undefined : "same-origin",
  );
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
  await page.goto("/import"); // an admin alias: a guest is sent to sign in
  await expect(page.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();
});

test("the server is ready", async ({ request }) => {
  const response = await request.get("/readyz");
  expect(response.status()).toBe(200);
  expect(await response.json()).toEqual({ status: "ok", version: expect.any(String) });
});
