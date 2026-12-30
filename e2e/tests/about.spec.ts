import { expect } from "@playwright/test";

import { lbUser } from "../playwright.config";
import { cutOff } from "./cut";
import { LAYOUT, test } from "./fixtures";
import { expectAccessible, received, runs, signIn } from "./helpers";

// 0.4.0 has the longest section with everything in it: nested lists, code, links.
const VERSION = "0.4.0";

for (const [size, viewport] of [
  ["a small phone", { width: 320, height: 640 }],
  ["a phone", { width: 390, height: 844 }],
  ["a tablet", { width: 768, height: 1024 }],
  ["a desktop", { width: 1280, height: 800 }],
  ["a large screen", { width: 2560, height: 1440 }],
] as const) {
  test.describe(`on ${size}`, () => {
    test.use({ viewport });

    test(
      "About shows everything whole, with what is new in the version",
      LAYOUT,
      async ({ page }) => {
        const errors: string[] = [];
        page.on("console", (m) => {
          if (m.type() === "error") errors.push(m.text());
        });
        await runs(page, VERSION);
        await page.goto("/about");
        const section = page.getByRole("region", { name: `New in ${VERSION}` });
        await expect(section.getByRole("heading", { level: 3 })).toHaveText([
          "Added",
          "Changed",
          "Fixed",
        ]);
        await expect(section).not.toContainText("Before you upgrade");
        const main = page.getByRole("main");
        expect(await cutOff(main)).toEqual([]);
        // Its last line can be scrolled above the phone's bottom bar.
        await page.evaluate(() => {
          window.scrollTo(0, document.documentElement.scrollHeight);
        });
        const last = await section.getByRole("listitem").last().boundingBox();
        const nav = await page.getByRole("navigation", { name: "Main" }).boundingBox();
        const end = viewport.width < 768 ? (nav?.y ?? 0) : viewport.height;
        expect((last?.y ?? Infinity) + (last?.height ?? 0)).toBeLessThan(end);
        expect(errors).toEqual([]); // the Content-Security-Policy lets the page have the notes
      },
    );

    test("About shows everything whole in a development build", LAYOUT, async ({ page }) => {
      await page.goto("/about");
      const main = page.getByRole("main");
      await expect(main.getByRole("region")).toHaveCount(1);
      await expect(main.getByRole("region", { name: "Info" })).toContainText("Versiondev");
      expect(await cutOff(main)).toEqual([]);
    });
  });
}

for (const [size, viewport] of [
  ["desktop", { width: 1280, height: 800 }],
  ["phone", { width: 390, height: 844 }],
] as const) {
  test.describe(size, () => {
    test.use({ viewport });

    test("axe: About with what is new in the version", async ({ page }) => {
      await runs(page, VERSION);
      await page.goto("/about");
      await expect(page.getByRole("region", { name: `New in ${VERSION}` })).toBeVisible();
      await expectAccessible(page);
    });
  });
}

// The username is the admin's alone. The API's side, with every operation, is cmd/cassetta's TestNoAnswerToAGuestHasTheUsername.
test("nothing a guest's browser gets has the ListenBrainz username", async ({ page }) => {
  const answers = received(page);
  const shown: string[] = [];
  for (const path of [
    "/",
    "/?timeframe=all-time",
    "/?timeframe=all-time&top=artists",
    "/rewind",
    "/rewind/2023",
    "/rewind/2023-W46",
    "/about",
    "/login",
    "/setup",
    "/settings",
    "/settings/account",
    "/settings/sign-in",
    "/settings/info",
    "/no/such/page",
  ]) {
    await page.goto(path);
    await expect(page.getByRole("heading", { level: 1 })).toBeAttached();
    await page.waitForLoadState("networkidle");
    shown.push(`${path} ${await page.content()}`);
  }
  const sent = await Promise.all(answers);
  expect(sent.filter((a) => a.includes("/api/")).length).toBeGreaterThan(20);
  const name = new RegExp(lbUser, "i");
  expect([...sent, ...shown].filter((t) => name.test(t)).map((t) => t.slice(0, 120))).toEqual([]);
});

test("About doesn't show the admin their ListenBrainz username", async ({ page }) => {
  await signIn(page);
  await page.goto("/settings/account");
  await expect(page.getByRole("main")).toContainText(lbUser); // it would be found
  await page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "About" }).click();
  await expect(page.getByRole("region", { name: "Info" })).toBeVisible();
  expect(await page.content()).not.toMatch(new RegExp(lbUser, "i"));
});
