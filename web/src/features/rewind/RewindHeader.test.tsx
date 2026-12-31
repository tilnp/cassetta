import { fireEvent, screen, within } from "@testing-library/react";
import type { ReactNode } from "react";
import userEvent from "@testing-library/user-event";
import { useLocation } from "react-router";

import { rewindOffers } from "../../test/handlers";
import { Shortcuts } from "../../shortcuts/Shortcuts";
import { renderAt } from "../../test/render";
import { press, said } from "../../test/shortcuts";
import { parsePeriod, type Offer } from "./periods";
import { RewindHeader } from "./RewindHeader";

function Where() {
  return <output aria-label="address">{useLocation().pathname}</output>;
}

function show(address: string, offers: Offer[] | null = rewindOffers(), beside: ReactNode = null) {
  const period = parsePeriod(address);
  if (!period) throw new Error(address);
  return renderAt(
    `/rewind/${address}`,
    <>
      <RewindHeader period={period} offers={offers ?? undefined} kinds={["week", "all-time"]} />
      <Where />
      {beside}
      <Shortcuts />
    </>,
    "guest",
  );
}

const kinds = () => screen.getByRole("navigation", { name: "Kind of period" });
const steps = () => screen.getByRole("navigation", { name: "Previous and next period" });

describe("the header of Rewind", () => {
  it("names the period in the page's heading, a week with its days", () => {
    show("2025-W14");
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("Week 14, 2025");
    expect(screen.getByText("31 Mar – 6 Apr")).toBeVisible();
  });

  it("offers the kinds the viewer may open, each leading to the matching period", () => {
    show("2025-W01");
    const links = within(kinds()).getAllByRole("link");
    expect(links.map((a) => [a.textContent, a.getAttribute("href")])).toEqual([
      ["Week", "/rewind/2025-W01"],
      ["Month", "/rewind/2025-01"],
      ["Year", "/rewind/2025"],
      ["All time", "/rewind/all"],
    ]);
    expect(within(kinds()).getByRole("link", { current: true })).toHaveTextContent("Week");
  });

  it("leaves out the kinds that are closed to a guest", () => {
    show(
      "2025",
      rewindOffers().filter((o) => o.kind === "year" || o.kind === "month"),
    );
    const links = within(kinds()).getAllByRole("link");
    expect(links.map((a) => a.textContent)).toEqual(["Month", "Year"]);
  });

  it("steps to the periods beside it", () => {
    show("2025-03");
    expect(within(steps()).getByRole("link", { name: "Previous: February 2025" })).toHaveAttribute(
      "href",
      "/rewind/2025-02",
    );
    expect(within(steps()).getByRole("link", { name: "Next: April 2025" })).toHaveAttribute(
      "href",
      "/rewind/2025-04",
    );
  });

  it("stops at the first period", () => {
    show("2024");
    const previous = within(steps()).getByRole("link", { name: "Previous" });
    expect(previous).toHaveAttribute("aria-disabled", "true");
    expect(previous).not.toHaveAttribute("href");
  });

  it("keeps the focus on the step that led to the first period", async () => {
    function Follows() {
      const period = parsePeriod(useLocation().pathname.split("/").at(-1) ?? "");
      return period && <RewindHeader period={period} offers={rewindOffers()} />;
    }
    renderAt("/rewind/2025", <Follows />);
    const previous = within(steps()).getByRole("link", { name: "Previous: 2024" });
    previous.focus();
    await userEvent.keyboard("{Enter}");
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("2024");
    expect(within(steps()).getByRole("link", { name: "Previous" })).toHaveFocus();
    await userEvent.tab();
    expect(within(steps()).getByRole("link", { name: "Next: 2025" })).toHaveFocus();
    await userEvent.tab({ shift: true });
    expect(within(steps()).getByRole("link", { name: "Previous" })).not.toHaveFocus(); // no tab stop
  });

  it("has the upcoming period as its last entry, marked", () => {
    show("2026-11");
    expect(
      within(steps()).getByRole("link", { name: "Next: December 2026, upcoming" }),
    ).toHaveAttribute("href", "/rewind/2026-12");
    expect(screen.queryByText("Upcoming")).toBeNull();
  });

  it("marks an open upcoming period and stops there", () => {
    show("2026-12");
    expect(screen.getByText("Upcoming")).toBeVisible();
    expect(within(steps()).getByRole("link", { name: "Next" })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
  });

  it("has no steps for all time", () => {
    show("all");
    expect(screen.queryByRole("navigation", { name: "Previous and next period" })).toBeNull();
  });

  it("keeps its places while the periods load, with nothing to press", () => {
    show("2025-03", null);
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent("March 2025");
    expect(document.querySelectorAll("[data-skeleton='segment']")).toHaveLength(2);
    expect(screen.queryAllByRole("link")).toHaveLength(0);
  });

  describe("with its shortcuts", () => {
    const at = () => screen.getByLabelText("address").textContent;

    it.each([
      ["rewind.previous", "2025-03", "2025-02", "February 2025"],
      ["rewind.next", "2025-03", "2025-04", "April 2025"],
      ["rewind.previous", "2025", "2024", "2024"],
      ["rewind.next", "2025-W14", "2025-W15", "Week 15, 2025"],
      ["rewind.next", "2026-11", "2026-12", "December 2026, upcoming"],
    ] as const)("%s leads from %s to %s, and says so", (id, from, to, title) => {
      show(from);
      expect(press(id)).toBe(false);
      expect(at()).toBe(`/rewind/${to}`);
      expect(said()).toBe(title);
      expect(document.body).toHaveFocus(); // it stays where it was
    });

    it.each([
      ["rewind.previous", "2024"],
      ["rewind.next", "2026-12"],
    ] as const)("%s stays at an end, %s, and keeps the key", (id, end) => {
      show(end);
      expect(press(id)).toBe(false);
      expect(at()).toBe(`/rewind/${end}`);
      expect(said()).toBe("");
    });

    it("has no steps for all time, nor while the periods load", () => {
      const { unmount } = show("all");
      expect(press("rewind.previous")).toBe(true);
      expect(at()).toBe("/rewind/all");
      unmount();
      show("2025-03", null);
      expect(press("rewind.previous")).toBe(true);
      expect(at()).toBe("/rewind/2025-03");
    });

    it("steps once, however long the key is held: each step would ask for a period on the way", () => {
      show("2025-03");
      expect(press("rewind.previous", { repeat: true })).toBe(false);
      expect(at()).toBe("/rewind/2025-03");
    });

    it.each([
      ["rewind.longer", "2025-W14", "2025-04", "April 2025"],
      ["rewind.longer", "2025-03", "2025", "2025"],
      ["rewind.longer", "2025", "all", "All time"],
      ["rewind.shorter", "all", "2025", "2025"],
      ["rewind.shorter", "2025", "2025-12", "December 2025"],
    ] as const)("%s leads from %s to %s, where the kind's link leads", (id, from, to, name) => {
      show(from);
      const links = within(kinds()).getAllByRole("link");
      const i = links.findIndex((a) => a.getAttribute("aria-current"));
      const link = links[i + (id === "rewind.longer" ? 1 : -1)];
      expect(press(id)).toBe(false);
      expect(at()).toBe(link?.getAttribute("href"));
      expect(said()).toBe(link?.getAttribute("title"));
      expect([at(), said()]).toEqual([`/rewind/${to}`, name]);
      expect(document.body).toHaveFocus();
    });

    it.each([
      ["rewind.longer", "all"],
      ["rewind.shorter", "2025-W14"],
    ] as const)("%s stays at the last kind, %s, and keeps the key", (id, end) => {
      show(end);
      expect(press(id)).toBe(false);
      expect(at()).toBe(`/rewind/${end}`);
    });

    const only = (...open: string[]) => rewindOffers().filter((o) => open.includes(o.kind));

    it("skips a kind that is closed to a guest", () => {
      show("2025-W14", only("week", "year"));
      press("rewind.longer");
      expect(at()).toBe("/rewind/2025");
      expect(press("rewind.longer")).toBe(false);
      expect(at()).toBe("/rewind/2025");
    });

    it("has no kinds to change with only one, nor while the periods load", () => {
      const { unmount } = show("2025", only("year"));
      for (const id of ["rewind.longer", "rewind.shorter"] as const) expect(press(id)).toBe(true);
      unmount();
      show("2025", null);
      for (const id of ["rewind.longer", "rewind.shorter"] as const) expect(press(id)).toBe(true);
      expect(at()).toBe("/rewind/2025");
    });

    it("leaves up and down to the page's scrolling, with Shift too", () => {
      show("2025-03");
      for (const key of ["ArrowUp", "ArrowDown"])
        for (const shiftKey of [false, true])
          expect(fireEvent.keyDown(document.body, { key, shiftKey })).toBe(true);
      expect(at()).toBe("/rewind/2025-03");
    });

    it("leaves Shift with an arrow alone while text is selected, which it extends", () => {
      show("2025-03");
      getSelection()?.selectAllChildren(screen.getByRole("heading", { level: 1 }));
      expect(press("rewind.longer")).toBe(true);
      expect(at()).toBe("/rewind/2025-03");
      getSelection()?.removeAllRanges();
      expect(press("rewind.longer")).toBe(false);
      expect(at()).toBe("/rewind/2025");
    });

    it("leaves the arrow keys to a chart or a menu in it", () => {
      show("2025-03", rewindOffers(), <div data-testid="on" role="listbox" />);
      for (const id of [
        "rewind.previous",
        "rewind.next",
        "rewind.longer",
        "rewind.shorter",
      ] as const)
        expect(press(id, {}, screen.getByTestId("on"))).toBe(true);
      expect(at()).toBe("/rewind/2025-03");
    });

    it("does nothing while the picker is open, and steps again once it is closed", () => {
      show("2025-03");
      fireEvent.click(screen.getByRole("button", { name: "March 2025" }));
      const panel = screen.getByRole("dialog", { name: "Choose a month" });
      press("rewind.previous", {}, within(panel).getByRole("link", { current: true }));
      press("rewind.previous", {}, document.body);
      expect(at()).toBe("/rewind/2025-03");
      fireEvent.keyDown(panel, { key: "Escape" });
      press("rewind.previous", {}, document.body);
      expect(at()).toBe("/rewind/2025-02");
    });
  });

  // The spec has no swipe navigation: a horizontal swipe is the browser's or the system's own gesture.
  it("doesn't step on a swipe", () => {
    show("2025-03");
    const header = screen.getByRole("heading", { level: 1 });
    fireEvent.touchStart(header, { touches: [{ clientX: 300, clientY: 20 }] });
    fireEvent.touchMove(header, { touches: [{ clientX: 40, clientY: 22 }] });
    fireEvent.touchEnd(header, { changedTouches: [{ clientX: 40, clientY: 22 }] });
    expect(screen.getByLabelText("address")).toHaveTextContent("/rewind/2025-03");
  });
});
