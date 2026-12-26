import { fireEvent, screen, within } from "@testing-library/react";
import { useLocation } from "react-router";

import { rewindOffers } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { parsePeriod, type Offer } from "./periods";
import { RewindHeader } from "./RewindHeader";

function Where() {
  return <output aria-label="address">{useLocation().pathname}</output>;
}

function show(address: string, offers: Offer[] | null = rewindOffers()) {
  const period = parsePeriod(address);
  if (!period) throw new Error(address);
  return renderAt(
    `/rewind/${address}`,
    <>
      <RewindHeader period={period} offers={offers ?? undefined} kinds={["week", "all-time"]} />
      <Where />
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
