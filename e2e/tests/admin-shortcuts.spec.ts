import { expect, test, type Page } from "@playwright/test";

import { SHORTCUTS } from "../../web/src/shortcuts/registry.ts";
import { csrf, pressShortcut, shortcuts, signIn } from "./helpers";

// The admin's switch for the keyboard shortcuts (ADR-0036): for them on every device, and no guest hears of it. In a project of its own, since the other
// tests share the server and press the keys as the admin.
test.describe.configure({ mode: "serial" });

async function turn(page: Page, enabled: boolean) {
  const r = await page.request.put("/api/settings/keyboard-shortcuts", {
    headers: csrf,
    data: { enabled },
  });
  expect(r.status()).toBe(200);
}

test.afterAll(async ({ browser }) => {
  const page = await browser.newPage();
  await signIn(page);
  await turn(page, true);
  await page.close();
});

const box = (page: Page) => page.getByRole("checkbox", { name: "Keyboard shortcuts" });

test("the admin's switch follows them to another device; a guest keeps their own", async ({
  page,
  browser,
}) => {
  await signIn(page);
  await page.goto("/settings/appearance");
  await shortcuts(page);
  await expect(box(page)).toBeChecked();
  await box(page).uncheck();
  await shortcuts(page, "off");
  expect(await page.evaluate(() => localStorage.getItem("cassetta.shortcuts"))).toBeNull();

  const away = await browser.newContext();
  const device = await away.newPage();
  await device.goto("/about");
  await shortcuts(device, "on"); // a guest so far
  await signIn(device);
  for (const path of ["/", "/rewind/2023", "/settings/account", "/about"]) {
    await device.goto(path);
    await shortcuts(device, "off");
    for (const { id } of SHORTCUTS) await pressShortcut(device, id);
    await expect(device).toHaveURL(path);
    await expect(device.getByRole("dialog")).toHaveCount(0);
  }
  await device.getByRole("button", { name: "Keyboard shortcuts" }).click();
  await expect(device.getByText("Keyboard shortcuts are off.")).toBeVisible();
  await device.getByRole("link", { name: "Turn keyboard shortcuts on or off" }).click();
  await expect(box(device)).toBeFocused();
  await device.keyboard.press("Space");
  await shortcuts(device, "on");
  await pressShortcut(device, "page.about");
  await expect(device).toHaveURL("/about");
  await away.close();

  await page.reload();
  await expect(box(page)).toBeChecked();
});

// What a guest is sent is the same whether the admin has them on or off, and the setting itself isn't theirs.
test("no answer to a guest tells what the admin chose", async ({ page, browser }) => {
  await signIn(page);
  const sent: Record<string, string>[] = [];
  for (const enabled of [true, false]) {
    await turn(page, enabled);
    const context = await browser.newContext();
    const guest = await context.newPage();
    const answers: Promise<[string, string]>[] = [];
    guest.on("response", (r) => {
      const { pathname, search } = new URL(r.url());
      if (/^\/(assets|favicon|.*\.(svg|png|ico))/.test(pathname)) return;
      answers.push(
        r.text().then(
          (body): [string, string] => [
            pathname + search,
            `${r.status()} ${body.replace(/"requestId":"[^"]*"/, "")}`,
          ],
          (): [string, string] => [pathname + search, `${r.status()}`],
        ),
      );
    });
    for (const path of ["/", "/rewind/2023", "/settings/appearance", "/about"]) {
      await guest.goto(path);
      await shortcuts(guest, "on");
      await guest.waitForLoadState("networkidle");
    }
    for (const path of ["/api/viewer", "/api/session", "/api/setup"]) {
      const r = await guest.request.get(path);
      answers.push(r.text().then((body) => [`asked ${path}`, `${r.status()} ${body}`]));
    }
    const refused = await guest.request.get("/api/settings/keyboard-shortcuts");
    expect(refused.status()).toBe(401);
    expect(await refused.text()).not.toContain("enabled");
    sent.push(Object.fromEntries(await Promise.all(answers)));
    await context.close();
  }
  expect(Object.keys(sent[0]!).length).toBeGreaterThan(8);
  expect(Object.keys(sent[0]!)).not.toContain("/api/settings/keyboard-shortcuts");
  expect(sent[1]).toEqual(sent[0]);
});
