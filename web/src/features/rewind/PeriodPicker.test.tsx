import { act, fireEvent, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Route, Routes, useNavigate, useParams } from "react-router";

import { rewindOffers } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { PeriodPicker } from "./PeriodPicker";
import { parsePeriod, type Offer, type RewindKind } from "./periods";

// In the app's <main>, which takes the focus of a press on what can't have it itself (AppShell).
function Shown({ offers }: { offers: Offer[] }) {
  const period = parsePeriod(useParams()["period"] ?? "");
  const navigate = useNavigate();
  return (
    <main tabIndex={-1}>
      {period && <PeriodPicker period={period} offers={offers} />}
      <button type="button">Elsewhere</button>
      {[-1, 1].map((by) => (
        <button key={by} type="button" onClick={() => void navigate(by)}>
          {by < 0 ? "Back" : "Forward"}
        </button>
      ))}
    </main>
  );
}

function show(address: string, over: Partial<Record<RewindKind, Partial<Offer>>> = {}) {
  const offers = rewindOffers().map((o) => ({ ...o, ...over[o.kind] }));
  return renderAt(
    `/rewind/${address}`,
    <Routes>
      <Route path="/rewind/:period" element={<Shown offers={offers} />} />
    </Routes>,
  );
}

async function openPicker(name: string) {
  await userEvent.click(screen.getByRole("button", { name }));
  return screen.getByRole("dialog");
}

const heading = () => screen.getByRole("heading", { level: 1 }).textContent;

describe("the picker of years", () => {
  it("lists every year the viewer may open and the upcoming one last", async () => {
    show("2024", { year: { from: "2022", heard: ["2025", "2024", "2022"] } });
    const picker = await openPicker("2024");
    expect(picker).toHaveAccessibleName("Choose a year");
    expect(
      within(picker)
        .getAllByRole("link")
        .map((a) => a.getAttribute("aria-label")),
    ).toEqual(["2022", "2023, no listens", "2024", "2025", "2026, upcoming, opens on 25 December"]);
  });

  it("marks a preview", async () => {
    show("2026", { year: { to: "2026", preview: true, upcoming: null, heard: ["2026"] } });
    const picker = await openPicker("2026");
    expect(within(picker).getByRole("link", { name: "2026, preview" })).toBeVisible();
  });

  it("opens a year without listens too, closes, and gives the focus back", async () => {
    show("2024", { year: { from: "2022", heard: ["2024"] } });
    const picker = await openPicker("2024");
    await userEvent.click(within(picker).getByRole("link", { name: "2023, no listens" }));
    expect(heading()).toBe("2023");
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getByRole("button", { name: "2023" })).toHaveFocus();
  });
});

describe("the picker of months", () => {
  it("shows the open month's year, with what can't be opened in its place", async () => {
    show("2024-06");
    const picker = await openPicker("June 2024");
    expect(picker).toHaveAccessibleName("Choose a month");
    const entries = within(picker).getAllByRole("link");
    expect(entries.map((a) => a.textContent)).toEqual(
      "Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec".split(" "),
    );
    expect(entries[2]).toHaveAttribute("aria-disabled", "true"); // before the first listen
    expect(entries[2]).not.toHaveAttribute("href");
    expect(entries[3]).toHaveAccessibleName("April 2024");
    expect(entries[4]).toHaveAccessibleName("May 2024, no listens");
    expect(entries[5]).toHaveFocus();
  });

  it("turns to another year and opens a month of it", async () => {
    show("2024-06");
    const picker = await openPicker("June 2024");
    const year = within(picker).getByRole("combobox", { name: "Year" });
    const turn = (name: string) => within(picker).getByRole("button", { name });
    expect(turn("Previous year")).toHaveAttribute("aria-disabled", "true");
    await userEvent.click(turn("Previous year"));
    expect(year).toHaveValue("2024");
    await userEvent.click(turn("Next year"));
    expect(year).toHaveValue("2025");
    expect(turn("Previous year")).toHaveAttribute("aria-disabled", "false");
    await userEvent.selectOptions(year, "2026");
    expect(turn("Next year")).toHaveAttribute("aria-disabled", "true");
    expect(
      within(picker).getByRole("link", { name: "December 2026, upcoming, opens on 1 January" }),
    ).toHaveAttribute("href", "/rewind/2026-12");
    await userEvent.click(within(picker).getByRole("link", { name: "October 2026" }));
    expect(heading()).toBe("October 2026");
  });
});

describe("the picker of weeks", () => {
  it("has a row per month, with a week under its Thursday's month", async () => {
    show("2025-W14");
    const picker = await openPicker("Week 14, 2025");
    expect(picker).toHaveAccessibleName("Choose a week");
    expect(within(picker).getAllByRole("link")).toHaveLength(52);
    const open = within(picker).getByRole("link", { current: true });
    expect(open).toHaveTextContent("31–6");
    expect(open).toHaveAccessibleName("Week 14, 2025, 31 Mar – 6 Apr, no listens");
    expect(open).toHaveFocus();
    await userEvent.keyboard("{ArrowUp}"); // from April's first to March's first
    expect(document.activeElement).toHaveTextContent("3–9");
    await userEvent.keyboard("{ArrowDown}{ArrowLeft}{Enter}");
    expect(heading()).toBe("Week 13, 2025");
  });

  it("ends with the upcoming week", async () => {
    show("2026-W49");
    const picker = await openPicker("Week 49, 2026");
    const entries = within(picker).getAllByRole("link");
    expect(
      within(picker).getByRole("link", {
        name: "Week 50, 2026, 7 – 13 Dec, upcoming, opens on 14 December",
      }),
    ).toBeVisible();
    expect(entries.filter((e) => e.hasAttribute("href")).at(-1)).toHaveTextContent("7–13");
  });
});

describe("the picker by keyboard", () => {
  it("starts on the open period, and the arrows move", async () => {
    show("2023", { year: { from: "2015", heard: [] } });
    screen.getByRole("button", { name: "2023" }).focus();
    await userEvent.keyboard("{Enter}");
    const focused = () => document.activeElement?.textContent;
    expect(focused()).toBe("2023");
    expect(document.activeElement).toHaveAttribute("aria-current", "true");
    await userEvent.keyboard("{ArrowRight}");
    expect(focused()).toBe("2024");
    await userEvent.keyboard("{ArrowUp}");
    expect(focused()).toBe("2020");
    await userEvent.keyboard("{ArrowDown}{ArrowLeft}");
    expect(focused()).toBe("2023");
    await userEvent.keyboard("{Home}");
    expect(focused()).toBe("2015");
    await userEvent.keyboard("{ArrowLeft}{ArrowUp}");
    expect(focused()).toBe("2015");
    await userEvent.keyboard("{End}");
    expect(focused()).toContain("2026");
    await userEvent.keyboard("{Enter}");
    expect(heading()).toBe("2026");
  });

  it("closes on Esc and gives the focus back", async () => {
    show("2024");
    await openPicker("2024");
    await userEvent.keyboard("{Escape}");
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getByRole("button", { name: "2024" })).toHaveFocus();
  });

  it("closes when the focus leaves it, and keeps it where it went", async () => {
    show("2024");
    await openPicker("2024");
    await userEvent.keyboard("{End}{Tab}");
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getByRole("button", { name: "Elsewhere" })).toHaveFocus();
  });
});

describe("the picker's last year", () => {
  it("keeps the focus on the button that led there, so Esc still closes it", async () => {
    show("2025-06");
    const picker = await openPicker("June 2025");
    const next = within(picker).getByRole("button", { name: "Next year" });
    next.focus();
    await userEvent.keyboard("{Enter}{Enter}");
    expect(within(picker).getByRole("combobox")).toHaveValue("2026");
    expect(next).toBeEnabled(); // a button that is disabled loses the focus
    expect(next).toHaveFocus();
    await userEvent.keyboard("{Escape}");
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

describe("the picker by mouse", () => {
  it("closes on a click elsewhere and on its own button", async () => {
    show("2024");
    await openPicker("2024");
    await userEvent.click(document.body);
    expect(screen.queryByRole("dialog")).toBeNull();
    await openPicker("2024");
    await userEvent.click(screen.getByRole("button", { name: "2024" }));
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

describe("a press inside the picker", () => {
  it.each([
    ["a month that can't be opened", (d: HTMLElement) => within(d).getByText("Mar")],
    ["the panel itself", (d: HTMLElement) => d],
  ])("on %s keeps it open, and Esc closes it still", async (_, target) => {
    show("2024-06");
    const picker = await openPicker("June 2024");
    await userEvent.click(target(picker));
    expect(picker).toBeInTheDocument();
    await userEvent.keyboard("{Escape}");
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getByRole("button", { name: "June 2024" })).toHaveFocus();
  });

  // Safari gives a link or a button no focus for a press: the nearest element around it that can have it gets it.
  function pressInSafari(on: HTMLElement) {
    fireEvent.pointerDown(on);
    act(() => {
      on.parentElement?.closest<HTMLElement>("[tabindex]")?.focus();
    });
  }

  it("on a link or a button that takes no focus leaves it there for the click (Safari)", async () => {
    show("2024-06");
    const picker = await openPicker("June 2024");
    pressInSafari(within(picker).getByRole("button", { name: "Next year" }));
    expect(picker).toBeInTheDocument();
    pressInSafari(within(picker).getByRole("link", { name: "April 2024" }));
    expect(picker).toBeInTheDocument();
    const title = screen.getByRole("button", { name: "June 2024" });
    pressInSafari(title);
    fireEvent.click(title);
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

describe("the picker and the browser's own steps", () => {
  it("is closed after Back and after Forward", async () => {
    show("2024");
    await openPicker("2024");
    await userEvent.keyboard("{ArrowRight}{Enter}");
    expect(heading()).toBe("2025");
    await openPicker("2025");
    fireEvent.click(screen.getByRole("button", { name: "Back" })); // the browser's: no press on the page
    expect(heading()).toBe("2024");
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getByRole("button", { name: "2024" })).toHaveFocus();
    fireEvent.click(screen.getByRole("button", { name: "Forward" }));
    expect(heading()).toBe("2025");
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

it("all time is a plain heading", () => {
  show("all");
  expect(heading()).toBe("All time");
  expect(within(screen.getByRole("heading", { level: 1 })).queryByRole("button")).toBeNull();
});
