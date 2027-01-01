import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { join } from "node:path";

import { expect, type Page, type Route } from "@playwright/test";

import { releaseNotes } from "../../web/src/features/about/changelog.ts";
import { SHORTCUTS, type ShortcutId } from "../../web/src/shortcuts/registry.ts";
import { adminPassword, logOf } from "../playwright.config";

export const csrf = { "X-Cassetta-CSRF": "1" };

// setPassword stores adminPassword in the database of the server on dir, while that runs, with the command that the admin has for it.
export function setPassword(dir: string): void {
  execFileSync(join(import.meta.dirname, "../../bin/cassetta-e2e"), ["set-password"], {
    input: `${adminPassword}\n`,
    env: { CASSETTA_DATA_DIR: dir },
  });
}

// setupCode is the code in the log of the server on dir, the last one if there are several.
export function setupCode(dir: string): string {
  const codes = [...readFileSync(logOf(dir), "utf8").matchAll(/"setupCode":"([^"]+)"/g)];
  const code = codes.at(-1)?.[1];
  if (code === undefined) throw new Error("no setup code in the log");
  return code;
}

// signIn starts an admin session in the page's browser context (page.request shares its cookies).
export async function signIn(page: Page): Promise<void> {
  const r = await page.request.post("/api/session", {
    headers: csrf,
    data: { password: adminPassword },
  });
  expect(r.status()).toBe(200);
}

// runs has the server's pages say that they are a version of Cassetta, with its section of the changelog, as an image's build writes it
// (web/vite.config.ts). The e2e build is a development build, which has none.
export async function runs(
  page: Page,
  version: string,
  changelog = readFileSync("../CHANGELOG.md", "utf8"),
): Promise<void> {
  const blocks = releaseNotes(changelog, version);
  if (!blocks) throw new Error(`no notes for ${version}`);
  const notes = JSON.stringify({ version, blocks }).replaceAll("<", "\\u003c");
  await page.route("**/about", async (route) => {
    const response = await route.fetch();
    const html = await response.text();
    const body = html
      .replace('{"version":"dev"}', JSON.stringify({ version }))
      .replace(
        "</head>",
        () =>
          `<script type="application/json" id="cassetta-release-notes">${notes}</script></head>`,
      );
    expect(body).toContain(`{"version":"${version}"}`);
    await route.fulfill({ response, body });
  });
}

// shortcuts waits until the page knows whether the viewer's keyboard shortcuts are on (ADR-0036): until then no key does anything.
export async function shortcuts(page: Page, want: "on" | "off" = "on"): Promise<void> {
  await expect(page.locator("[data-shortcuts]")).toHaveAttribute("data-shortcuts", want);
}

// pressShortcut presses a shortcut's key as the page's registry has it.
export async function pressShortcut(page: Page, id: ShortcutId): Promise<void> {
  const s = SHORTCUTS.find((s) => s.id === id)!;
  await page.keyboard.press("shift" in s ? `Shift+${s.key}` : s.key);
}

// received collects every answer the page's browser gets from now on: its address, headers and body.
export function received(page: Page): Promise<string>[] {
  const answers: Promise<string>[] = [];
  page.on("response", (r) => {
    const headers = JSON.stringify(r.headers());
    answers.push(
      r.text().then(
        (body) => `${r.url()} ${headers} ${body}`,
        () => `${r.url()} ${headers}`, // a redirect has no body
      ),
    );
  });
  return answers;
}

export interface Box {
  x: number;
  y: number;
  width: number;
  height: number;
}

// geometry is every [data-geometry] element's box, by its name.
export async function geometry(page: Page): Promise<Record<string, Box>> {
  return page.$$eval("[data-geometry]", (els) =>
    Object.fromEntries(
      els.map((el) => {
        const r = el.getBoundingClientRect();
        return [
          el.getAttribute("data-geometry") ?? "",
          { x: r.x, y: r.y, width: r.width, height: r.height },
        ];
      }),
    ),
  );
}

// skeletonGeometry opens path with the API answers matching held back, records every [data-geometry] element's box
// in the loading layout, lets the answers through, waits for loaded, and returns both (ADR-0005: a skeleton takes the
// loaded view's space).
export async function skeletonGeometry(
  page: Page,
  path: string,
  held: RegExp,
  loaded: () => Promise<void>,
): Promise<{ loading: Record<string, Box>; ready: Record<string, Box> }> {
  const waiting: Route[] = [];
  let release = false;
  await page.route(held, async (route) => {
    if (release) await route.continue();
    else waiting.push(route);
  });
  await page.goto(path);
  await expect.poll(() => waiting.length, { timeout: 10_000 }).toBeGreaterThan(0);
  await expect(
    page
      .getByRole("status")
      .filter({ hasText: /^Loading / })
      .first(),
  ).toBeAttached();
  const loading = await geometry(page);
  release = true;
  await Promise.all(waiting.map((r) => r.continue()));
  await loaded();
  await expect(page.getByRole("status").filter({ hasText: /^Loading / })).toHaveCount(0);
  return { loading, ready: await geometry(page) };
}

export function expectSameGeometry(got: {
  loading: Record<string, Box>;
  ready: Record<string, Box>;
}): void {
  expect(Object.keys(got.loading).length).toBeGreaterThan(0);
  expect(Object.keys(got.loading).sort()).toEqual(Object.keys(got.ready).sort());
  for (const [name, box] of Object.entries(got.loading)) {
    const ready = got.ready[name];
    for (const k of ["x", "y", "width", "height"] as const) {
      expect(Math.abs(box[k] - (ready?.[k] ?? NaN)), `${name}.${k}`).toBeLessThanOrEqual(0.5);
    }
  }
}

// violations runs axe on the page as it is at this moment.
export async function violations(page: Page): Promise<string[]> {
  const { default: AxeBuilder } = await import("@axe-core/playwright");
  // Playwright's Firefox (1572) crashes, at once or a moment later, when a script reads the element references of ARIA
  // attributes, such as ariaLabelledByElements, on some pages (the setup page always). axe reads them; without them it uses
  // the attributes, the only way Cassetta sets them.
  await page.evaluate(() => {
    for (const name of Object.getOwnPropertyNames(Element.prototype))
      if (/^aria[A-Za-z]+Elements?$/.test(name)) Reflect.deleteProperty(Element.prototype, name);
  });
  const result = await new AxeBuilder({ page }).analyze();
  return result.violations.map(
    (v) =>
      `${v.id} (${v.nodes.map((n) => `${n.target.join(" ")}: ${n.failureSummary ?? ""}`).join(", ")})`,
  );
}

// expectAccessible runs axe on the page as it is, in the light and the dark color scheme (ADR-0005: WCAG AA). Reduced
// motion makes the scheme switch instant: axe would otherwise measure colors halfway through their transition.
export async function expectAccessible(
  page: Page,
  schemes: readonly ("light" | "dark")[] = ["light", "dark"],
): Promise<void> {
  for (const colorScheme of schemes) {
    await page.emulateMedia({ colorScheme, reducedMotion: "reduce" });
    // What had begun before goes on, such as a tooltip's fade: axe would measure it halfway.
    await page.evaluate(() => {
      for (const a of document.getAnimations())
        if (a.effect?.getTiming().iterations !== Infinity) a.finish();
    });
    expect((await violations(page)).map((v) => `${colorScheme}: ${v}`)).toEqual([]);
  }
  await page.emulateMedia({ colorScheme: null }); // at once too: a second run may follow right away
  await page.emulateMedia({ reducedMotion: null });
}

// settled waits until the page has been laid out for a new width: measured, rendered and painted.
export const settled = (page: Page) =>
  page.evaluate(
    () =>
      new Promise((done) => {
        requestAnimationFrame(() => requestAnimationFrame(() => requestAnimationFrame(done)));
      }),
  );
