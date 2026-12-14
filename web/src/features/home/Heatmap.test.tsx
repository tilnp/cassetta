import { act, fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { Heatmap, HeatmapSkeleton, levels } from "./Heatmap";

// Sunday 13 December 2026: the last column is the week of Monday 7 December; 53 columns start Monday 8 Dec 2025.
const TODAY = "2026-12-13";

const days = [
  { date: "2025-12-01", plays: 99, durationMs: 0 }, // before the window: not shown
  { date: "2025-12-08", plays: 1, durationMs: 0 },
  { date: "2026-06-01", plays: 2, durationMs: 0 },
  { date: "2026-12-07", plays: 3, durationMs: 0 },
  { date: "2026-12-13", plays: 40, durationMs: 0 },
];

const grid = () => screen.getByRole("grid", { name: "Plays per day, the last 53 weeks" });

function active(): HTMLElement {
  const id = grid().getAttribute("aria-activedescendant") ?? "";
  const cell = document.getElementById(id);
  if (!cell) throw new Error(`no active cell ${id}`);
  return cell;
}

describe("levels", () => {
  it("are 0 without plays, then the quartiles of the days with plays", () => {
    const l = levels([1, 2, 3, 4, 5, 6, 7, 8]);
    expect([0, 1, 2, 3, 4, 5, 6, 7, 8].map(l)).toEqual([0, 1, 1, 2, 2, 3, 3, 4, 4]);
    expect(levels([])(0)).toBe(0);
    expect(levels([5])(5)).toBe(4);
  });
});

describe("Heatmap", () => {
  it("shows 53 weeks up to today in weekday rows, each day named with its plays", () => {
    render(<Heatmap days={days} today={TODAY} />);
    const rows = within(grid()).getAllByRole("row");
    expect(rows).toHaveLength(7);
    const monday = within(rows[0] as HTMLElement).getAllByRole("gridcell");
    expect(monday).toHaveLength(53);
    expect(monday[0]).toHaveAccessibleName("Mon, 8 Dec 2025: 1 play");
    expect(monday[52]).toHaveAccessibleName("Mon, 7 Dec 2026: 3 plays");
    const sunday = within(rows[6] as HTMLElement).getAllByRole("gridcell");
    expect(sunday[52]).toHaveAccessibleName("Sun, 13 Dec 2026: 40 plays");
    expect(sunday[0]).toHaveAccessibleName("Sun, 14 Dec 2025: no plays");
    expect(screen.queryByRole("gridcell", { name: /^Mon, 1 Dec 2025/ })).toBeNull();
  });

  it("leaves the days after today out of the last week", () => {
    render(<Heatmap days={[]} today="2026-12-09" />);
    const rows = within(grid()).getAllByRole("row");
    expect(within(rows[2] as HTMLElement).getAllByRole("gridcell")).toHaveLength(53); // Wednesday, today
    expect(within(rows[3] as HTMLElement).getAllByRole("gridcell")).toHaveLength(52); // Thursday
  });

  it("colours each day by its level", () => {
    render(<Heatmap days={days} today={TODAY} />);
    expect(screen.getByRole("gridcell", { name: "Sun, 13 Dec 2026: 40 plays" })).toHaveAttribute(
      "data-level",
      "4",
    );
    expect(screen.getByRole("gridcell", { name: "Tue, 9 Dec 2025: no plays" })).toHaveAttribute(
      "data-level",
      "0",
    );
  });

  it("is one tab stop; the arrows move the focused day, Home and End go to its week's ends", async () => {
    render(
      <>
        <button type="button">before</button>
        <Heatmap days={days} today={TODAY} />
        <button type="button">after</button>
      </>,
    );
    await userEvent.click(screen.getByRole("button", { name: "before" }));
    await userEvent.tab();
    expect(grid()).toHaveFocus();
    expect(active()).toHaveAccessibleName("Sun, 13 Dec 2026: 40 plays");
    await userEvent.keyboard("{ArrowRight}"); // the last day stays
    expect(active()).toHaveAccessibleName("Sun, 13 Dec 2026: 40 plays");
    await userEvent.keyboard("{ArrowLeft}");
    expect(active()).toHaveAccessibleName("Sun, 6 Dec 2026: no plays");
    await userEvent.keyboard("{ArrowUp}");
    expect(active()).toHaveAccessibleName("Sat, 5 Dec 2026: no plays");
    await userEvent.keyboard("{Home}");
    expect(active()).toHaveAccessibleName("Mon, 30 Nov 2026: no plays");
    await userEvent.keyboard("{ArrowDown}{End}");
    expect(active()).toHaveAccessibleName("Sun, 6 Dec 2026: no plays");
    await userEvent.keyboard("{ArrowRight}{Home}");
    expect(active()).toHaveAccessibleName("Mon, 7 Dec 2026: 3 plays");
    await userEvent.tab();
    expect(screen.getByRole("button", { name: "after" })).toHaveFocus();
  });

  it("stops at the first day", async () => {
    render(<Heatmap days={days} today={TODAY} />);
    act(() => {
      grid().focus();
    });
    for (let i = 0; i < 60; i++) fireEvent.keyDown(grid(), { key: "ArrowLeft" });
    await userEvent.keyboard("{Home}");
    expect(active()).toHaveAccessibleName("Mon, 8 Dec 2025: 1 play");
    await userEvent.keyboard("{ArrowUp}");
    expect(active()).toHaveAccessibleName("Mon, 8 Dec 2025: 1 play");
  });

  it("makes a clicked day the active one, the grid keeping focus, and the arrows move from it", async () => {
    render(<Heatmap days={days} today={TODAY} />);
    await userEvent.click(screen.getByRole("gridcell", { name: "Mon, 1 Jun 2026: 2 plays" }));
    expect(grid()).toHaveFocus();
    expect(active()).toHaveAccessibleName("Mon, 1 Jun 2026: 2 plays");
    await userEvent.keyboard("{ArrowDown}");
    expect(active()).toHaveAccessibleName("Tue, 2 Jun 2026: no plays");
  });

  it("scrolls the active day into view as the arrows move it", async () => {
    const scrolled: string[] = [];
    const original = Object.getOwnPropertyDescriptor(Element.prototype, "scrollIntoView");
    Object.defineProperty(Element.prototype, "scrollIntoView", {
      configurable: true,
      writable: true,
      value(this: Element) {
        scrolled.push(this.getAttribute("aria-label") ?? "");
      },
    });
    try {
      render(<Heatmap days={days} today={TODAY} />);
      act(() => {
        grid().focus();
      });
      await userEvent.keyboard("{ArrowLeft}");
      expect(scrolled.at(-1)).toBe("Sun, 6 Dec 2026: no plays");
    } finally {
      if (original) Object.defineProperty(Element.prototype, "scrollIntoView", original);
      else Reflect.deleteProperty(Element.prototype, "scrollIntoView");
    }
  });

  it("starts again at today when today changes", async () => {
    const { rerender } = render(<Heatmap days={days} today={TODAY} />);
    act(() => {
      grid().focus();
    });
    // Monday: the last week has one day, so the grid has six cells fewer.
    rerender(<Heatmap days={days} today="2026-12-14" />);
    expect(active()).toHaveAccessibleName("Mon, 14 Dec 2026: no plays");
    await userEvent.keyboard("{ArrowUp}");
    expect(active()).toHaveAccessibleName("Sun, 13 Dec 2026: 40 plays");
  });

  it("shows the focused or hovered day in a tooltip", async () => {
    render(<Heatmap days={days} today={TODAY} />);
    expect(screen.queryByRole("tooltip")).toBeNull();
    act(() => {
      grid().focus();
    });
    expect(screen.getByRole("tooltip")).toHaveTextContent("Sun, 13 Dec 2026 · 40 plays");
    await userEvent.keyboard("{ArrowUp}");
    expect(screen.getByRole("tooltip")).toHaveTextContent("Sat, 12 Dec 2026 · no plays");
    fireEvent.mouseEnter(screen.getByRole("gridcell", { name: "Mon, 7 Dec 2026: 3 plays" }));
    expect(screen.getByRole("tooltip")).toHaveTextContent("Mon, 7 Dec 2026 · 3 plays");
  });

  it("keeps the tooltip inside the grid: below a top row's day, inward at either end", () => {
    render(<Heatmap days={days} today={TODAY} />);
    const tip = (name: string) => {
      fireEvent.mouseEnter(screen.getByRole("gridcell", { name }));
      return screen.getByRole("tooltip").style;
    };
    // Monday 8 Dec 2025: the first week's top row.
    let style = tip("Mon, 8 Dec 2025: 1 play");
    expect(parseFloat(style.top)).toBeGreaterThanOrEqual(0);
    expect(style.transform).toBe("none");
    // Sunday 13 Dec 2026: the last week, bottom row: above it, ending at its right edge.
    style = tip("Sun, 13 Dec 2026: 40 plays");
    expect(parseFloat(style.top)).toBeGreaterThanOrEqual(0);
    expect(style.transform).toBe("translateX(-100%)");
    // A tooltip is up to about 210 px wide: centring it overflows the first five weeks and the last eight.
    expect(tip("Mon, 12 Jan 2026: no plays").transform).toBe("none"); // week 5
    expect(tip("Mon, 2 Nov 2026: no plays").transform).toBe("translateX(-100%)"); // week 47
    // A middle week: centred above.
    style = tip("Mon, 1 Jun 2026: 2 plays");
    expect(style.transform).toBe("translateX(-50%)");
  });

  it("has a legend from less to more", () => {
    render(<Heatmap days={days} today={TODAY} />);
    expect(screen.getByText("Less")).toBeInTheDocument();
    expect(screen.getByText("More")).toBeInTheDocument();
  });
});

describe("HeatmapSkeleton", () => {
  it("is the card with a block the grid's size", () => {
    const { container } = render(<HeatmapSkeleton />);
    expect(screen.getByRole("heading", { name: "Activity" })).toBeInTheDocument();
    expect(container.querySelectorAll("[data-skeleton='heatmap-grid']")).toHaveLength(1);
  });
});
