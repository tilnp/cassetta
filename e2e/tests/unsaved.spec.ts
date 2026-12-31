import { expect, type Page, type Route } from "@playwright/test";

import { cutOff } from "./cut";
import { LAYOUT, test } from "./fixtures";
import { expectAccessible, pressShortcut, settled, shortcuts, signIn } from "./helpers";

// Leaving a settings form with unsaved changes asks first (ADR-0005), in a real browser: its history, its own question before a tab closes, dialogs over
// each other. Every rule of its own is in web/src/unsaved/. Nothing here is stored on the server that the tests share: a save is answered in the browser.

const QUESTION = "Discard unsaved changes?";
const question = (page: Page) => page.getByRole("dialog", { name: QUESTION });
const covers = (page: Page) => page.getByRole("checkbox", { name: "Show covers" });
const answer = (page: Page, name: string) =>
  page.getByRole("dialog").last().getByRole("button", { name, exact: true }).click();
const link = (page: Page, name: string) => page.getByRole("link", { name, exact: true }).first();

// back and forward are the browser's buttons. page.goBack waits for a page that the question holds back.
const back = (page: Page) =>
  page.evaluate(() => {
    history.back();
  });
const forward = (page: Page) =>
  page.evaluate(() => {
    history.forward();
  });

// open shows Settings › Cover art with a change; Sync and About are before it in the history, Data after it.
async function open(page: Page) {
  await signIn(page);
  await page.goto("/about");
  await link(page, "Settings").click();
  await link(page, "Sync").click();
  await link(page, "Cover art").click();
  await link(page, "Data").click();
  await expect(page).toHaveURL("/settings/data");
  await back(page);
  await expect(page).toHaveURL("/settings/cover-art");
  await shortcuts(page);
  await expect(covers(page)).toBeChecked();
  await covers(page).click();
  await expect(covers(page)).not.toBeChecked();
}

const WAYS: [string, (page: Page) => Promise<unknown>, string][] = [
  ["a click in the navigation", (page) => link(page, "About").click(), "/about"],
  ["a click on another section", (page) => link(page, "Timezone").click(), "/settings/timezone"],
  ["a page's key", (page) => pressShortcut(page, "page.about"), "/about"],
  ["a section's key", (page) => pressShortcut(page, "settings.next"), "/settings/data"],
  ["Back", back, "/settings/sync"],
  ["Forward", forward, "/settings/data"],
];

for (const [name, leave, to] of WAYS)
  test(`${name} asks: Stay keeps everything, Discard goes there`, async ({ page, browserName }) => {
    await open(page);
    for (const stay of [() => answer(page, "Stay"), () => page.keyboard.press("Escape")]) {
      await leave(page);
      await expect(question(page).getByRole("button", { name: "Stay" })).toBeFocused();
      await stay();
      await expect(question(page)).toHaveCount(0);
      await expect(page).toHaveURL("/settings/cover-art");
      await expect(covers(page)).not.toBeChecked();
      // Safari doesn't focus a clicked checkbox.
      if (browserName !== "webkit") await expect(covers(page)).toBeFocused();
    }
    await leave(page);
    await answer(page, "Discard changes");
    await expect(page).toHaveURL(to);
    await expect(page.getByRole("dialog")).toHaveCount(0);

    // The history is as if nobody had asked: Back leads to the form, which shows what is stored.
    await (name === "Back" ? forward(page) : back(page));
    await expect(page).toHaveURL("/settings/cover-art");
    await expect(covers(page)).toBeChecked();
    await link(page, "About").click();
    await expect(page).toHaveURL("/about");
    await expect(page.getByRole("dialog")).toHaveCount(0);
  });

test("Back pressed twice asks once, and the history stays in step", async ({ page }) => {
  await open(page);
  // As fast as a double click. Within the same 20 ms Firefox can drop the question, and the form stays.
  await page.evaluate(async () => {
    history.back();
    await new Promise((later) => setTimeout(later, 80));
    history.back();
  });
  await expect(question(page)).toBeVisible();
  await expect(page).toHaveURL("/settings/cover-art");
  await answer(page, "Stay");
  await expect(question(page)).toHaveCount(0);
  await expect(page).toHaveURL("/settings/cover-art");
  await expect(covers(page)).not.toBeChecked();
  await back(page);
  await expect(question(page)).toBeVisible();
  await back(page); // with the question open
  await expect(page).toHaveURL("/settings/cover-art");
  await answer(page, "Discard changes");
  await expect(page).toHaveURL("/settings/sync");
  await forward(page);
  await expect(page).toHaveURL("/settings/cover-art");
  await forward(page);
  await expect(page).toHaveURL("/settings/data");
});

// As from the list that a long press on Back opens.
test("several entries back at once ask, and Discard goes that far", async ({ page }) => {
  await open(page);
  const jump = () =>
    page.evaluate(() => {
      history.go(-3);
    });
  await jump();
  await answer(page, "Stay");
  await expect(page).toHaveURL("/settings/cover-art");
  await expect(covers(page)).not.toBeChecked();
  await jump();
  await answer(page, "Discard changes");
  await expect(page).toHaveURL("/about");
});

test("Back asks after the skip link too", async ({ page }) => {
  await open(page);
  const skip = page.getByRole("link", { name: "Skip to content" });
  await skip.focus();
  await page.keyboard.press("Enter");
  await expect(page.locator("main")).toBeFocused();
  await expect(question(page)).toHaveCount(0);
  await back(page);
  await expect(question(page)).toBeVisible();
  await expect(page).toHaveURL("/settings/cover-art");
});

test("keys pressed fast, one after the other, lead to one question", async ({ page }) => {
  await open(page);
  await pressShortcut(page, "settings.next");
  await pressShortcut(page, "page.about");
  await expect(question(page)).toBeVisible();
  await expect(page.getByRole("dialog")).toHaveCount(1);
  await answer(page, "Stay");
  await expect(page).toHaveURL("/settings/cover-art");
  await covers(page).click(); // as it is stored: nothing holds them any more
  await pressShortcut(page, "settings.next");
  await pressShortcut(page, "page.about");
  await expect(page).toHaveURL("/about");
});

test("the browser asks before the tab is closed or loaded again, only with a change", async ({
  page,
  browserName,
}) => {
  const asked: string[] = [];
  page.on("dialog", (dialog) => {
    asked.push(dialog.type());
    void dialog.dismiss();
  });
  await open(page);
  await page.evaluate(() => {
    location.reload();
  });
  await expect.poll(() => asked).toEqual(["beforeunload"]);
  await expect(covers(page)).not.toBeChecked(); // the same page as before
  await page.close({ runBeforeUnload: true });
  await expect.poll(() => asked).toEqual(["beforeunload", "beforeunload"]);
  expect(page.isClosed()).toBe(false);

  await covers(page).click(); // as it is stored
  await page.reload();
  await expect(covers(page)).toBeChecked();
  // Playwright's WebKit never says that a tab closed this way is gone, on any page: there only that it asks nothing.
  const closed = browserName === "webkit" ? settled(page) : page.waitForEvent("close");
  await page.close({ runBeforeUnload: true });
  await closed;
  expect(asked).toHaveLength(2);
});

test.describe("during a save", () => {
  const stored = { status: 200, json: { enabled: false } };
  const refused = {
    status: 503,
    contentType: "application/problem+json",
    body: JSON.stringify({ title: "Service temporarily unavailable", status: 503 }),
  };

  // save sends the change and holds its answer back until the test gives it.
  async function save(page: Page): Promise<Route> {
    await open(page);
    const held = new Promise<Route>((sent) => {
      void page.route("**/api/settings/cover-art", sent);
    });
    await page.getByRole("button", { name: "Save cover art" }).click();
    return held;
  }

  test("a slow one says so, and goes on by itself once it is saved", async ({ page }) => {
    const route = await save(page);
    await back(page);
    const slow = page.getByRole("dialog", { name: "Leave before it is saved?" });
    await expect(slow.getByRole("button", { name: "Stay" })).toBeFocused();
    await expect(slow.getByRole("button", { name: "Leave anyway" })).toBeVisible();
    await expect(page).toHaveURL("/settings/cover-art");
    await route.fulfill(stored);
    await expect(page).toHaveURL("/settings/sync");
    await expect(page.getByRole("dialog")).toHaveCount(0);
  });

  test("one that fails says that nothing is saved", async ({ page }) => {
    const route = await save(page);
    await link(page, "About").click();
    await route.fulfill(refused);
    await expect(question(page)).toContainText("Your changes aren't saved.");
    await answer(page, "Stay");
    await expect(page).toHaveURL("/settings/cover-art");
    await expect(covers(page)).not.toBeChecked();
    await expect(page.getByRole("alert")).toBeVisible();
  });

  test("a quick one goes on without a dialog", async ({ page }) => {
    const route = await save(page);
    await page.evaluate(() => {
      new MutationObserver((changes) => {
        for (const { target } of changes)
          if (target instanceof HTMLDialogElement) document.title = "a dialog";
      }).observe(document.body, { subtree: true, attributeFilter: ["open"] });
    });
    await Promise.all([link(page, "About").click(), route.fulfill(stored)]);
    await expect(page).toHaveURL("/about");
    await expect(page).toHaveTitle(/^About/);
  });
});

test("signing out asks with a new password typed; Stay sends nothing", async ({ page }) => {
  await signIn(page);
  await page.goto("/settings/account");
  const typed = page.getByLabel("New password");
  await typed.fill("half a password");
  const sent: string[] = [];
  page.on("request", (r) => {
    if (r.method() === "DELETE") sent.push(r.url());
  });
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(question(page).getByRole("button", { name: "Stay" })).toBeFocused();
  await answer(page, "Stay");
  await expect(typed).toBeFocused();
  await expect(typed).toHaveValue("half a password");
  expect(sent).toEqual([]);
  await page.getByRole("button", { name: "Sign out" }).click();
  await answer(page, "Discard changes");
  await expect(page).toHaveURL(/\/settings\/sign-in/);
  await expect(page.getByRole("dialog")).toHaveCount(0);
  expect(sent).toHaveLength(1);
});

test("a session that ends elsewhere closes the question and leads to the sign-in", async ({
  page,
  context,
}) => {
  await open(page);
  const other = await context.newPage();
  await other.goto("/settings/account");
  await link(page, "About").click();
  await expect(question(page)).toBeVisible();
  await other.getByRole("button", { name: "Sign out" }).click();
  await expect(page).toHaveURL(/\/settings\/sign-in/);
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await link(page, "About").click();
  await expect(page).toHaveURL("/about");
});

test.describe("the theme editor", () => {
  const editor = (page: Page) => page.getByRole("dialog", { name: "New theme" });
  const name = (page: Page) => editor(page).getByLabel("Name");

  // A guest's themes stay in the browser.
  async function edit(page: Page) {
    await page.goto("/about");
    await link(page, "Settings").click();
    await link(page, "Appearance").click();
    await page.getByRole("button", { name: "New theme" }).click();
    await name(page).fill("Harbor");
  }

  for (const [how, close] of [
    ["Esc", (page: Page) => page.keyboard.press("Escape")],
    ["the cross", (page: Page) => editor(page).getByRole("button", { name: "Close" }).click()],
    ["Cancel", (page: Page) => editor(page).getByRole("button", { name: "Cancel" }).click()],
  ] as const)
    test(`${how} asks, and Stay goes back to the field`, async ({ page }) => {
      await edit(page);
      await close(page);
      await expect(question(page).getByRole("button", { name: "Stay" })).toBeFocused();
      await answer(page, "Stay");
      await expect(question(page)).toHaveCount(0);
      await expect(name(page)).toBeFocused();
      await expect(name(page)).toHaveValue("Harbor");
      await close(page);
      await answer(page, "Discard changes");
      await expect(page.getByRole("dialog")).toHaveCount(0);
      await expect(page.getByRole("button", { name: "New theme" })).toBeFocused();
    });

  // Chrome lets a page keep a dialog open only once per click or key other than Esc.
  test("Esc over and over never loses what was typed", async ({ page }) => {
    await edit(page);
    for (let i = 0; i < 4; i++) {
      await page.keyboard.press("Escape");
      await expect(question(page).getByRole("button", { name: "Stay" })).toBeFocused();
      await expect(editor(page)).toHaveAttribute("open");
      await page.keyboard.press("Escape");
      await expect(question(page)).toHaveCount(0);
      await expect(name(page)).toBeFocused();
      await expect(name(page)).toHaveValue("Harbor");
    }
    await page.keyboard.type("!"); // it works as before
    await expect(name(page)).toHaveValue(/!/);
    await editor(page).getByRole("button", { name: "Cancel" }).click();
    await answer(page, "Discard changes");
    await expect(page.getByRole("dialog")).toHaveCount(0);
    // And so does the page behind it.
    await page.getByRole("button", { name: "New theme" }).click();
    await expect(editor(page)).toBeVisible();
  });

  test("Back asks once, and leaves with Discard", async ({ page }) => {
    await edit(page);
    await back(page);
    await expect(question(page)).toBeVisible();
    await answer(page, "Stay");
    await expect(name(page)).toBeFocused();
    await back(page);
    await answer(page, "Discard changes");
    await expect(page).not.toHaveURL(/appearance/);
    await expect(page.getByRole("dialog")).toHaveCount(0);
  });

  for (const [size, viewport] of [
    ["desktop", { width: 1280, height: 900 }],
    ["phone", { width: 390, height: 844 }],
  ] as const)
    test(`axe: the question over the editor, ${size}`, async ({ page }) => {
      await page.setViewportSize(viewport);
      await edit(page);
      await page.keyboard.press("Escape");
      await expect(question(page)).toBeVisible();
      await expectAccessible(page);
    });
});

test("the question fits every window, on phones as a sheet", LAYOUT, async ({ page }) => {
  await open(page);
  await link(page, "About").click();
  await expect(question(page)).toBeVisible();
  const dialog = page.locator("dialog");
  await dialog.evaluate((d) => Promise.all(d.getAnimations().map((a) => a.finished))); // it slides in
  const problems: Record<string, string[]> = {};
  for (const [width, height] of [
    ...[320, 360, 390, 480, 640, 767, 768, 1024, 1280, 1920, 2560].map((w) => [w, 900] as const),
    [844, 390], // a phone on its side
    [320, 300],
  ] as const) {
    await page.setViewportSize({ width, height });
    await settled(page);
    const found = await cutOff(dialog);
    const box = (await dialog.boundingBox())!;
    const phone = width < 768;
    if (Math.abs(box.width - (phone ? width : 640)) > 1) found.push(`${box.width} px wide`);
    if (phone && Math.abs(box.y + box.height - height) > 1) found.push("not at the bottom");
    if (Math.abs(box.x + box.width / 2 - width / 2) > 1) found.push("not in the middle");
    for (const name of ["Stay", "Discard changes"]) {
      const b = (await question(page).getByRole("button", { name }).boundingBox())!;
      if (b.x < box.x || b.x + b.width > box.x + box.width || b.y + b.height > height)
        found.push(`${name} is outside`);
    }
    if (found.length > 0) problems[`${width} × ${height}`] = found;
  }
  expect(problems).toEqual({});
});

for (const [size, viewport] of [
  ["desktop", { width: 1280, height: 900 }],
  ["phone", { width: 390, height: 844 }],
] as const)
  test(`axe: the question, ${size}`, async ({ page }) => {
    await page.setViewportSize(viewport);
    await open(page);
    await link(page, "About").click();
    await expect(question(page)).toBeVisible();
    await expectAccessible(page);
  });
