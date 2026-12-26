import { fireEvent, screen, within } from "@testing-library/react";
import type { ReactNode } from "react";
import userEvent from "@testing-library/user-event";
import { useLocation } from "react-router";

import { rewindOffers } from "../../test/handlers";
import { renderAt } from "../../test/render";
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
    </>,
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

  describe("with the arrow keys", () => {
    const at = () => screen.getByLabelText("address").textContent;
    const press = (key: string, init: object = {}, on: Element = document.body) =>
      fireEvent.keyDown(on, { key, ...init });

    it.each([
      ["ArrowLeft", "/rewind/2025-02"],
      ["ArrowRight", "/rewind/2025-04"],
      ["ArrowUp", "/rewind/2025-03"],
      ["ArrowDown", "/rewind/2025-03"],
    ])("%s leads to %s", (key, want) => {
      show("2025-03");
      press(key);
      expect(at()).toBe(want);
    });

    it("stays at an end", () => {
      show("2024");
      press("ArrowLeft");
      expect(at()).toBe("/rewind/2024");
    });

    it("does nothing for all time", () => {
      show("all");
      press("ArrowLeft");
      expect(at()).toBe("/rewind/all");
    });

    // Alt and the arrow is the browser's way back; a held key would ask for every period on its way.
    it.each([
      { altKey: true },
      { ctrlKey: true },
      { metaKey: true },
      { shiftKey: true },
      { repeat: true },
    ])("leaves %o alone", (init) => {
      show("2025-03");
      expect(press("ArrowLeft", init)).toBe(true);
      expect(at()).toBe("/rewind/2025-03");
    });

    it.each([
      ["a field", <input key="" data-testid="on" />],
      ["a text area", <textarea key="" data-testid="on" />],
      ["a select", <select key="" data-testid="on" />],
      [
        "editable text",
        <div key="" data-testid="on" contentEditable suppressContentEditableWarning />,
      ],
      ["a menu", <div key="" data-testid="on" role="menu" />],
      ["a chart", <div key="" data-testid="on" role="listbox" />],
      ["a grid", <div key="" data-testid="on" role="grid" />],
    ])("leaves %s its own", (_, element) => {
      show("2025-03", rewindOffers(), element);
      expect(press("ArrowLeft", {}, screen.getByTestId("on"))).toBe(true);
      expect(at()).toBe("/rewind/2025-03");
    });

    it("does nothing under an open dialog, wherever the focus is", () => {
      show("2025-03", rewindOffers(), <dialog open />);
      press("ArrowLeft");
      expect(at()).toBe("/rewind/2025-03");
    });

    it("does nothing while the picker is open, and steps again once it is closed", () => {
      show("2025-03");
      fireEvent.click(screen.getByRole("button", { name: "March 2025" }));
      const panel = screen.getByRole("dialog", { name: "Choose a month" });
      press("ArrowLeft", {}, within(panel).getByRole("link", { current: true }));
      press("ArrowLeft");
      expect(at()).toBe("/rewind/2025-03");
      press("Escape", {}, panel);
      press("ArrowLeft");
      expect(at()).toBe("/rewind/2025-02");
    });

    it("leaves a key alone that something on the page has used", () => {
      show(
        "2025-03",
        rewindOffers(),
        <button
          data-testid="on"
          onKeyDown={(e) => {
            e.preventDefault();
          }}
        />,
      );
      press("ArrowLeft", {}, screen.getByTestId("on"));
      expect(at()).toBe("/rewind/2025-03");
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
