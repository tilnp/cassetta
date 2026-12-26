import { expect } from "@playwright/test";

import { cutOff } from "./cut";
import { LAYOUT, test } from "./fixtures";

const line = "overflow: hidden; text-overflow: ellipsis; white-space: nowrap; width: 5em";

// What the layout tests go by has to find what they are for.
for (const [what, html, found] of [
  ["a whole text", `<p>1,163 plays</p>`, []],
  ["a shortened name", `<p title="x" data-css="${line}">Artist of a long name</p>`, []],
  [
    "a name without its title",
    `<p data-css="${line}">Artist of a long name</p>`,
    ["without a title"],
  ],
  ["a shortened figure", `<p title="x" data-css="${line}">Played 1,163 times</p>`, [`"1,163"`]],
  ["a shortened heading", `<h2 title="x" data-css="${line}">Longest session</h2>`, ["is cut"]],
  ["a cut line", `<div data-css="overflow: hidden; height: 0.5em"><p>Artist</p></div>`, ["is cut"]],
  ["a text outside its card", `<p data-css="margin-left: -3em">Artist</p>`, ["is cut"]],
  ["two texts in one place", `<p>Artist</p><p data-css="margin-top: -1.5em">Album</p>`, ["is on"]],
  ["no text", ``, ["no text"]],
] as const) {
  test(
    `the check for cut texts finds ${found.length > 0 ? "" : "nothing in "}${what}`,
    LAYOUT,
    async ({ page }) => {
      await page.goto("/");
      await expect(page.getByRole("heading", { name: "All time" })).toBeVisible();
      await page.evaluate((content) => {
        const card = document.createElement("section");
        card.id = "made-up";
        card.style.cssText = "width: 20em; padding: 1em; line-height: 1.5";
        card.innerHTML = content;
        // Set one by one: the page's CSP lets no style attribute in.
        for (const el of card.querySelectorAll<HTMLElement>("[data-css]"))
          el.style.cssText = el.dataset["css"] ?? "";
        document.body.replaceChildren(card);
      }, html);
      const problems = await cutOff(page.locator("#made-up"));
      expect(problems).toHaveLength(found.length);
      for (const [i, part] of found.entries()) expect(problems[i]).toContain(part);
    },
  );
}
