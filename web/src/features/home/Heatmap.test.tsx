import { act, fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { setMotion } from "../../test/motion";
import { periodOf } from "../rewind/periods";
import { Heatmap, HeatmapSkeleton, levels, weeksFor } from "./Heatmap";

// Sunday 13 December 2026: the last column is the week of Monday 7 December; 53 columns start Monday 8 Dec 2025.
const TODAY = "2026-12-13";

const days = [
  { date: "2025-12-01", plays: 99, durationMs: 0 }, // before the window: not shown
  { date: "2025-12-08", plays: 1, durationMs: 0 },
  { date: "2026-06-01", plays: 2, durationMs: 0 },
  { date: "2026-12-07", plays: 3, durationMs: 0 },
  { date: "2026-12-13", plays: 40, durationMs: 0 },
];

const grid = () => screen.getByRole("grid", { name: /^Plays per day, the last \d+ weeks$/ });

// width gives every element a client width (jsdom lays nothing out), as the card's content would have.
function width(px: number) {
  const original = Object.getOwnPropertyDescriptor(HTMLElement.prototype, "clientWidth");
  Object.defineProperty(HTMLElement.prototype, "clientWidth", {
    configurable: true,
    get: () => px,
  });
  return () => {
    // jsdom defines clientWidth on Element.prototype: deleting the override restores it.
    if (original) Object.defineProperty(HTMLElement.prototype, "clientWidth", original);
    else Reflect.deleteProperty(HTMLElement.prototype, "clientWidth");
  };
}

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

describe("weeksFor", () => {
  // The weekday labels and their gap take 32 px; each week 14 px (an 11 px cell and a 3 px gap), the last no gap.
  it("fits as many weeks as the width holds, at least one", () => {
    expect(weeksFor(32 + 53 * 14 - 3)).toBe(53);
    expect(weeksFor(32 + 53 * 14 - 4)).toBe(52);
    expect(weeksFor(741)).toBe(50);
    expect(weeksFor(326)).toBe(21);
    expect(weeksFor(10)).toBe(1);
  });

  // docs/design.md (Scale on large screens): the sizes are rem, so a viewer's default font size 4/3 larger (21.33 px)
  // fits the same weeks in a card 4/3 wider.
  it("measures in the root's rem: a 4/3 larger root fits the same weeks in a 4/3 wider card", () => {
    const rem = 64 / 3;
    expect(weeksFor(((32 + 53 * 14 - 3) * rem) / 16, rem)).toBe(53);
    expect(weeksFor(((32 + 53 * 14 - 4) * rem) / 16, rem)).toBe(52);
    expect(weeksFor(741 * (rem / 16), rem)).toBe(50);
    expect(weeksFor(741, 16)).toBe(50);
  });
});

describe("Heatmap", () => {
  it("fits its weeks to the measured width, ending with today", () => {
    const restore = width(32 + 22 * 14 - 3);
    try {
      render(<Heatmap days={days} today={TODAY} />);
      expect(
        screen.getByRole("grid", { name: "Plays per day, the last 22 weeks" }),
      ).toBeInTheDocument();
      const rows = within(grid()).getAllByRole("row");
      const sunday = within(rows[6] as HTMLElement).getAllByRole("gridcell");
      expect(sunday).toHaveLength(22);
      expect(sunday.at(-1)).toHaveAccessibleName("Sun, 13 Dec 2026: 40 plays");
      expect(within(rows[0] as HTMLElement).getAllByRole("gridcell")[0]).toHaveAccessibleName(
        "Mon, 13 Jul 2026: no plays",
      );
    } finally {
      restore();
    }
  });

  it("labels every second weekday: Mon, Wed, Fri, Sun, and no months", () => {
    const { container } = render(<Heatmap days={days} today={TODAY} />);
    const labels = container.querySelector("[data-weekdays]");
    expect([...(labels?.children ?? [])].map((l) => l.textContent)).toEqual([
      "Mon",
      "",
      "Wed",
      "",
      "Fri",
      "",
      "Sun",
    ]);
    expect(screen.queryByText("Dec")).toBeNull();
  });

  it("shows the current streak bottom left and the legend bottom right", () => {
    const { rerender } = render(
      <Heatmap days={days} today={TODAY} current={{ days: 3, first: null, last: null }} />,
    );
    expect(screen.getByText("Current streak · 3 days")).toBeInTheDocument();
    rerender(<Heatmap days={days} today={TODAY} current={{ days: 1, first: null, last: null }} />);
    expect(screen.getByText("Current streak · 1 day")).toBeInTheDocument();
    rerender(<Heatmap days={days} today={TODAY} current={null} />);
    expect(screen.getByText("Current streak · 0 days")).toBeInTheDocument();
    // Unknown (the streaks still loading): the line keeps its place, empty.
    rerender(<Heatmap days={days} today={TODAY} />);
    expect(screen.queryByText(/^Current streak/)).toBeNull();
  });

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

  it("leaves the browser its own shortcuts, such as Alt and left for Back", () => {
    render(<Heatmap days={days} today={TODAY} />);
    act(() => {
      grid().focus();
    });
    for (const held of [{ altKey: true }, { ctrlKey: true }, { metaKey: true }, { shiftKey: true }])
      for (const key of ["ArrowLeft", "ArrowUp", "Home", "Enter"])
        expect(fireEvent.keyDown(grid(), { key, ...held })).toBe(true); // not prevented
    expect(active()).toHaveAccessibleName("Sun, 13 Dec 2026: 40 plays");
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

  // docs/design.md (Heatmap): the tooltip has two lines, the date without its weekday and the plays; the day's
  // accessible name keeps everything, the weekday included.
  const lines = () => [...screen.getByRole("tooltip").children].map((line) => line.textContent);

  it("shows the focused or hovered day in a tooltip: its date, then its plays", async () => {
    render(<Heatmap days={days} today={TODAY} />);
    expect(screen.queryByRole("tooltip")).toBeNull();
    act(() => {
      grid().focus();
    });
    expect(lines()).toEqual(["13 Dec 2026", "40 plays"]);
    expect(active()).toHaveAccessibleName("Sun, 13 Dec 2026: 40 plays");
    await userEvent.keyboard("{ArrowUp}");
    expect(lines()).toEqual(["12 Dec 2026", "0 plays"]);
    fireEvent.mouseEnter(screen.getByRole("gridcell", { name: "Mon, 7 Dec 2026: 3 plays" }));
    expect(lines()).toEqual(["7 Dec 2026", "3 plays"]);
    fireEvent.mouseEnter(screen.getByRole("gridcell", { name: "Mon, 8 Dec 2025: 1 play" }));
    expect(lines()).toEqual(["8 Dec 2025", "1 play"]);
  });

  it("follows the active day under the arrow keys, with the pointer resting on another", async () => {
    render(<Heatmap days={days} today={TODAY} />);
    act(() => {
      grid().focus();
    });
    fireEvent.mouseEnter(screen.getByRole("gridcell", { name: "Mon, 8 Dec 2025: 1 play" }));
    expect(lines()).toEqual(["8 Dec 2025", "1 play"]);
    await userEvent.keyboard("{ArrowUp}");
    expect(active()).toHaveAccessibleName("Sat, 12 Dec 2026: no plays");
    expect(lines()).toEqual(["12 Dec 2026", "0 plays"]);
    fireEvent.mouseEnter(screen.getByRole("gridcell", { name: "Mon, 7 Dec 2026: 3 plays" }));
    expect(lines()).toEqual(["7 Dec 2026", "3 plays"]); // the pointer moved again
  });

  // It floats above the page, so the card never clips it (placed by the day's box on the screen, checked in e2e).
  it("puts the tooltip in the page's body, outside the card", () => {
    render(<Heatmap days={days} today={TODAY} />);
    act(() => {
      grid().focus();
    });
    const tip = screen.getByRole("tooltip");
    expect(tip.parentElement).toBe(document.body);
    // No transition: under reduced motion every property would animate for an instant from the corner where it
    // mounts to its place (a flash, found in the review 7 screenshots).
    expect(tip).toHaveClass("fixed", "pointer-events-none", "transition-none");
    expect(screen.getByRole("region", { name: "Activity" })).not.toContainElement(tip);
  });

  // An open modal covers the rest of the page's body.
  it("puts the tooltip in the modal it is shown in", () => {
    render(
      <dialog open aria-label="Help">
        <Heatmap days={days} today={TODAY} />
      </dialog>,
    );
    act(() => {
      grid().focus();
    });
    expect(screen.getByRole("tooltip").parentElement).toBe(screen.getByRole("dialog"));
  });

  it("closes the tooltip on Esc until the day moves", async () => {
    render(<Heatmap days={days} today={TODAY} />);
    act(() => {
      grid().focus();
    });
    expect(screen.getByRole("tooltip")).toBeInTheDocument();
    await userEvent.keyboard("{Escape}");
    expect(screen.queryByRole("tooltip")).toBeNull();
    expect(grid()).toHaveFocus();
    await userEvent.keyboard("{ArrowUp}");
    expect(lines()).toEqual(["12 Dec 2026", "0 plays"]);
  });

  it("closes the tooltip when the pointer and the focus leave", () => {
    render(<Heatmap days={days} today={TODAY} />);
    fireEvent.mouseEnter(screen.getByRole("gridcell", { name: "Mon, 7 Dec 2026: 3 plays" }));
    expect(screen.getByRole("tooltip")).toBeInTheDocument();
    fireEvent.mouseLeave(grid());
    expect(screen.queryByRole("tooltip")).toBeNull();
  });

  // docs/design.md (Heatmap): a day opens its Rewind.
  describe("opening Rewind", () => {
    const monday = () => screen.getByRole("gridcell", { name: "Mon, 1 Jun 2026: 2 plays" });
    const none = () => screen.getByRole("gridcell", { name: "Mon, 7 Dec 2026: 3 plays" });
    function show() {
      const opened: string[] = [];
      render(
        <Heatmap
          days={days}
          today={TODAY}
          periodOf={(date) => (date < "2026-12-07" ? periodOf("week", date) : null)}
          onOpen={(p) => opened.push(p.address)}
        />,
      );
      return opened;
    }

    it("a click opens the day's, and says which", async () => {
      const opened = show();
      expect(monday()).toHaveAccessibleDescription("Opens Week 23, 2026");
      await userEvent.click(monday());
      expect(opened).toEqual(["2026-W23"]);
    });

    it("a day without one only shows its tooltip", async () => {
      const opened = show();
      expect(none()).not.toHaveAccessibleDescription();
      await userEvent.click(none());
      await userEvent.keyboard("{Enter}");
      expect(opened).toEqual([]);
      expect(lines()).toEqual(["7 Dec 2026", "3 plays"]);
    });

    it("Enter opens the active day's", async () => {
      const opened = show();
      act(() => {
        grid().focus();
      });
      await userEvent.keyboard("{Enter}");
      expect(opened).toEqual([]); // today
      await userEvent.keyboard("{ArrowLeft}{Enter}");
      expect(opened).toEqual(["2026-W49"]);
    });

    it("the first tap shows the day, a second on the same day opens it", async () => {
      const opened = show();
      const user = userEvent.setup();
      const tap = (target: Element) => user.pointer({ keys: "[TouchA]", target });
      await tap(monday());
      expect(opened).toEqual([]);
      expect(lines()).toEqual(["1 Jun 2026", "2 plays"]);
      const tuesday = screen.getByRole("gridcell", { name: "Tue, 2 Jun 2026: no plays" });
      await tap(tuesday); // another day: its tooltip
      await tap(monday());
      expect(opened).toEqual([]);
      await tap(monday());
      expect(opened).toEqual(["2026-W23"]);
    });

    it("a tap shows the day again once its tooltip was closed", async () => {
      const opened = show();
      const user = userEvent.setup();
      await user.pointer({ keys: "[TouchA]", target: monday() });
      await user.keyboard("{Escape}");
      await user.pointer({ keys: "[TouchA]", target: monday() });
      expect(opened).toEqual([]);
      expect(lines()).toEqual(["1 Jun 2026", "2 plays"]);
    });

    it("a mouse needs one click also after a tap", async () => {
      const opened = show();
      const user = userEvent.setup();
      await user.pointer({
        keys: "[TouchA]",
        target: screen.getByRole("gridcell", { name: "Tue, 2 Jun 2026: no plays" }),
      });
      await user.click(monday());
      expect(opened).toEqual(["2026-W23"]);
    });
  });

  it("has a legend from less to more", () => {
    render(<Heatmap days={days} today={TODAY} />);
    expect(screen.getByText("Less")).toBeInTheDocument();
    expect(screen.getByText("More")).toBeInTheDocument();
  });
});

// docs/design.md (Motion): the squares appear from left to right under a cover that slides off, once.
describe("the squares' appearing", () => {
  const cover = () => document.querySelector("[data-heat-cover]");
  // jsdom has no AnimationEvent, so React listens for the prefixed name.
  const ends = () => {
    const c = cover();
    if (c) fireEvent(c, new Event("webkitAnimationEnd", { bubbles: true }));
  };
  const show = () => render(<Heatmap days={days} today={TODAY} />);

  it("doesn't happen without motion, or in the skeleton", () => {
    show();
    expect(cover()).toBeNull();
    setMotion({ heatmap: "600ms" });
    render(<HeatmapSkeleton />);
    expect(cover()).toBeNull();
  });

  it("covers squares that are all there, for the eye only, and knows their columns", () => {
    setMotion({ heatmap: "600ms" });
    show();
    expect(cover()).toHaveAttribute("aria-hidden", "true");
    expect(cover()).toHaveStyle({ "--weeks": "53" });
    expect(screen.getAllByRole("gridcell")).toHaveLength(371);
    expect(grid().contains(cover())).toBe(false);
  });

  it("happens once: not for days read again, a new day or a new width", () => {
    setMotion({ heatmap: "600ms" });
    const { rerender } = show();
    ends();
    expect(cover()).toBeNull();
    rerender(<Heatmap days={[...days]} today={TODAY} />);
    rerender(<Heatmap days={days} today="2026-12-14" />);
    const restore = width(32 + 22 * 14 - 3);
    try {
      fireEvent(window, new Event("resize"));
      rerender(<Heatmap days={days} today="2026-12-15" />);
      expect(cover()).toBeNull();
    } finally {
      restore();
    }
  });

  it("is over with the focus or a press, not with a pointer that passes", () => {
    setMotion({ heatmap: "600ms" });
    const { unmount } = show();
    fireEvent.mouseEnter(screen.getAllByRole("gridcell")[3] as HTMLElement);
    expect(screen.getByRole("tooltip")).toBeInTheDocument();
    expect(cover()).not.toBeNull();
    act(() => {
      grid().focus();
    });
    expect(cover()).toBeNull();
    unmount();
    show();
    fireEvent.pointerDown(screen.getAllByRole("gridcell")[3] as HTMLElement);
    expect(cover()).toBeNull();
  });
});

describe("HeatmapSkeleton", () => {
  it("is the card with a block the grid's size, by the same measure", () => {
    const restore = width(32 + 22 * 14 - 3);
    try {
      const { container } = render(<HeatmapSkeleton />);
      expect(screen.getByRole("heading", { name: "Activity" })).toBeInTheDocument();
      const block = container.querySelector<HTMLElement>("[data-skeleton='heatmap-grid']");
      // In rem, so it scales with the root (docs/design.md, Scale on large screens).
      expect(block?.style.width).toBe(`${String((22 * 14 - 3) / 16)}rem`);
    } finally {
      restore();
    }
  });
});
