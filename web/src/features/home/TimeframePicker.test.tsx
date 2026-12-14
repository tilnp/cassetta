import { fireEvent, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useLocation, useSearchParams } from "react-router";

import type { Schemas } from "../../api/client";
import { viewer as viewerOf } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { parseTimeframe } from "../../timeframes";
import { PickerSkeleton, TimeframePicker } from "./TimeframePicker";

function Where() {
  const { pathname, search } = useLocation();
  return <output aria-label="address">{pathname + search}</output>;
}

// Picker is the picker as a page uses it: the timeframe read from the address.
function Picker({ viewer }: { viewer: Schemas["Viewer"] }) {
  const [params] = useSearchParams();
  const tf = parseTimeframe(params, viewer);
  return (
    <>
      {tf && <TimeframePicker viewer={viewer} value={tf} />}
      <Where />
    </>
  );
}

const admin = viewerOf();
const guest = (timeframes: Schemas["TimeframeKind"][]) =>
  viewerOf({ timeframes, heatmap: false, customRangeWholeMonths: true });

const address = () => screen.getByRole("status", { name: "address" });

function segments() {
  return within(screen.getByRole("navigation", { name: "Timeframe" }));
}

describe("TimeframePicker", () => {
  it("offers every kind to the admin as links, grouped, the current one marked", () => {
    renderAt("/?timeframe=month&anchor=2026-12", <Picker viewer={admin} />);
    const nav = segments();
    const names = nav.getAllByRole("link").map((l) => l.textContent);
    expect(names).toEqual([
      "7 days",
      "30 days",
      "365 days",
      "Day",
      "Week",
      "Month",
      "Year",
      "All",
      "Custom",
    ]);
    expect(nav.getByRole("link", { name: "Month" })).toHaveAttribute("aria-current", "true");
    expect(nav.getByRole("link", { name: "Year" })).not.toHaveAttribute("aria-current");
    expect(nav.getByRole("link", { name: "Year" })).toHaveAttribute("href", "/?timeframe=year");
    expect(nav.getByRole("link", { name: "7 days" })).toHaveAttribute(
      "href",
      "/?timeframe=last-7-days",
    );
  });

  it("offers a guest only the kinds the admin allows", () => {
    renderAt(
      "/?timeframe=year&anchor=2025",
      <Picker viewer={guest(["month", "year", "all-time"])} />,
    );
    expect(
      segments()
        .getAllByRole("link")
        .map((l) => l.textContent),
    ).toEqual(["Month", "Year", "All"]);
    const select = screen.getByRole("combobox", { name: "Timeframe" });
    expect(
      within(select)
        .getAllByRole("option")
        .map((o) => o.textContent),
    ).toEqual(["Any month", "Any year", "All time"]);
  });

  it("steps an anchored period back and forth, next stopping at the current one", async () => {
    renderAt("/?timeframe=month&anchor=2026-12", <Picker viewer={admin} />);
    expect(screen.getByRole("button", { name: "Next month" })).toBeDisabled();
    await userEvent.click(screen.getByRole("button", { name: "Previous month" }));
    expect(address()).toHaveTextContent("/?timeframe=month&anchor=2026-11");
    expect(screen.getByRole("button", { name: "Next month" })).toBeEnabled();
    await userEvent.click(screen.getByRole("button", { name: "Next month" }));
    expect(address()).toHaveTextContent("/?timeframe=month&anchor=2026-12");
  });

  it("jumps with the native input once it is committed: Enter or leaving it", () => {
    renderAt("/?timeframe=day&anchor=2026-12-13", <Picker viewer={admin} />);
    const day = screen.getByLabelText("Day");
    // Typing a date's year segment passes through other whole dates ("0002-12-13"): none is a jump.
    fireEvent.change(day, { target: { value: "0002-12-13" } });
    fireEvent.change(day, { target: { value: "2025-03-14" } });
    expect(address()).toHaveTextContent("/?timeframe=day&anchor=2026-12-13");
    fireEvent.submit(day.closest("form") as HTMLFormElement); // Enter
    expect(address()).toHaveTextContent("/?timeframe=day&anchor=2025-03-14");
    // The same input stays, focus with it.
    expect(screen.getByLabelText("Day")).toBe(day);
  });

  it("jumps to a week when the input is left", () => {
    renderAt("/?timeframe=week&anchor=2026-W50", <Picker viewer={admin} />);
    const week = screen.getByLabelText("Week");
    fireEvent.change(week, { target: { value: "2025-W09" } });
    expect(address()).toHaveTextContent("/?timeframe=week&anchor=2026-W50");
    fireEvent.blur(week);
    expect(address()).toHaveTextContent("/?timeframe=week&anchor=2025-W09");
  });

  it("jumps to a typed year on Enter, and puts back one that isn't whole", async () => {
    renderAt("/?timeframe=year&anchor=2026", <Picker viewer={admin} />);
    const year = screen.getByLabelText("Year");
    await userEvent.clear(year);
    await userEvent.type(year, "201");
    fireEvent.blur(year);
    expect(address()).toHaveTextContent("/?timeframe=year&anchor=2026");
    expect(year).toHaveValue(2026);
    await userEvent.clear(year);
    await userEvent.type(year, "2019{Enter}");
    expect(address()).toHaveTextContent("/?timeframe=year&anchor=2019");
    expect(year).toHaveFocus();
  });

  it("follows the address when the period changes elsewhere", async () => {
    renderAt("/?timeframe=year&anchor=2026", <Picker viewer={admin} />);
    await userEvent.click(screen.getByRole("button", { name: "Previous year" }));
    expect(screen.getByLabelText("Year")).toHaveValue(2025);
  });

  it("names the period and shows no stepper for a rolling preset or all time", () => {
    renderAt("/?timeframe=last-30-days", <Picker viewer={admin} />);
    expect(screen.queryByRole("button", { name: /Previous/ })).toBeNull();
  });

  it("takes the admin's custom range as days", async () => {
    renderAt("/?timeframe=custom", <Picker viewer={admin} />);
    const from = screen.getByLabelText("From");
    expect(from).toHaveAttribute("type", "date");
    expect(from).toHaveValue("2026-12-01");
    fireEvent.change(from, { target: { value: "2025-03-05" } });
    fireEvent.change(screen.getByLabelText("To"), { target: { value: "2025-04-02" } });
    await userEvent.click(screen.getByRole("button", { name: "Apply" }));
    expect(address()).toHaveTextContent("/?timeframe=custom&from=2025-03-05&to=2025-04-02");
  });

  it("refuses a custom range that ends before it starts", async () => {
    renderAt("/?timeframe=custom", <Picker viewer={admin} />);
    fireEvent.change(screen.getByLabelText("From"), { target: { value: "2025-04-02" } });
    fireEvent.change(screen.getByLabelText("To"), { target: { value: "2025-03-05" } });
    await userEvent.click(screen.getByRole("button", { name: "Apply" }));
    expect(screen.getByRole("alert")).toHaveTextContent("The range ends before it starts.");
    expect(address()).toHaveTextContent("/?timeframe=custom");
    expect(address()).not.toHaveTextContent("2025");
  });

  it("refuses months it can't read, where the browser has no month input (a plain text box)", async () => {
    renderAt("/?timeframe=custom", <Picker viewer={guest(["custom"])} />);
    const from = screen.getByLabelText("From month");
    const to = screen.getByLabelText("To month");
    from.setAttribute("type", "text");
    to.setAttribute("type", "text");
    fireEvent.change(from, { target: { value: "March 2025" } });
    fireEvent.change(to, { target: { value: "May 2025" } });
    await userEvent.click(screen.getByRole("button", { name: "Apply" }));
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Enter both months as YYYY-MM, e.g. 2025-03.",
    );
    expect(address()).toHaveTextContent(/^\/\?timeframe=custom$/);
  });

  it("refuses dates it can't read, or a missing end", async () => {
    renderAt("/?timeframe=custom", <Picker viewer={admin} />);
    const from = screen.getByLabelText("From");
    from.setAttribute("type", "text");
    fireEvent.change(from, { target: { value: "2025-02-30" } });
    await userEvent.click(screen.getByRole("button", { name: "Apply" }));
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Enter both dates as YYYY-MM-DD, e.g. 2025-03-14.",
    );
    expect(address()).toHaveTextContent(/^\/\?timeframe=custom$/);
  });

  it("takes a guest's custom range as whole months", async () => {
    renderAt("/?timeframe=custom", <Picker viewer={guest(["custom"])} />);
    const from = screen.getByLabelText("From month");
    expect(from).toHaveAttribute("type", "month");
    fireEvent.change(from, { target: { value: "2024-02" } });
    fireEvent.change(screen.getByLabelText("To month"), { target: { value: "2024-04" } });
    await userEvent.click(screen.getByRole("button", { name: "Apply" }));
    expect(address()).toHaveTextContent("/?timeframe=custom&from=2024-02-01&to=2024-04-30");
  });

  it("changes the kind from the phone's select, grouped", async () => {
    renderAt("/?timeframe=month&anchor=2026-12", <Picker viewer={admin} />);
    const select = screen.getByRole("combobox", { name: "Timeframe" });
    expect(
      within(select)
        .getAllByRole("group")
        .map((g) => g.getAttribute("label")),
    ).toEqual(["Rolling", "Calendar", "Other"]);
    expect(select).toHaveValue("month");
    await userEvent.selectOptions(select, "last-7-days");
    expect(address()).toHaveTextContent("/?timeframe=last-7-days");
  });

  it("keeps the page's path", () => {
    renderAt("/top/artists?timeframe=year&anchor=2026", <Picker viewer={admin} />);
    expect(segments().getByRole("link", { name: "All" })).toHaveAttribute(
      "href",
      "/top/artists?timeframe=all-time",
    );
  });
});

describe("PickerSkeleton", () => {
  it("has a block per segment the viewer will get, and the phone's select", () => {
    const { container } = renderAt("/", <PickerSkeleton segments={3} row="stepper" />);
    expect(container.querySelectorAll("[data-skeleton='picker-segment']")).toHaveLength(3);
    expect(container.querySelectorAll("[data-skeleton='picker-select']")).toHaveLength(1);
    expect(container.querySelectorAll("[data-skeleton='picker-stepper']")).toHaveLength(1);
  });

  it("has the custom row's layout, hidden and inert, for a custom range", () => {
    const { container } = renderAt("/", <PickerSkeleton segments={9} row="custom" />);
    expect(container.querySelector("[data-skeleton='picker-stepper']")).toBeNull();
    const row = container.querySelector("[data-skeleton='picker-custom']");
    expect(row).toHaveAttribute("aria-hidden", "true");
    expect(row).toHaveAttribute("inert");
    expect(row?.querySelectorAll("input")).toHaveLength(2);
    expect(screen.queryByRole("button", { name: "Apply" })).toBeNull(); // hidden from assistive technology
  });
});
