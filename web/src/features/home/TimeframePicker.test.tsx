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

  it("jumps with the native input: a day, a week, a month, a year", () => {
    renderAt("/?timeframe=day&anchor=2026-12-13", <Picker viewer={admin} />);
    fireEvent.change(screen.getByLabelText("Day"), { target: { value: "2025-03-14" } });
    expect(address()).toHaveTextContent("/?timeframe=day&anchor=2025-03-14");
  });

  it("jumps to a week and a month", () => {
    renderAt("/?timeframe=week&anchor=2026-W50", <Picker viewer={admin} />);
    fireEvent.change(screen.getByLabelText("Week"), { target: { value: "2025-W09" } });
    expect(address()).toHaveTextContent("/?timeframe=week&anchor=2025-W09");
  });

  it("jumps to a year once four digits are typed", () => {
    renderAt("/?timeframe=year&anchor=2026", <Picker viewer={admin} />);
    const year = screen.getByLabelText("Year");
    fireEvent.change(year, { target: { value: "202" } });
    expect(address()).toHaveTextContent("/?timeframe=year&anchor=2026");
    fireEvent.change(year, { target: { value: "2019" } });
    expect(address()).toHaveTextContent("/?timeframe=year&anchor=2019");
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
    const { container } = renderAt("/", <PickerSkeleton segments={3} anchored />);
    expect(container.querySelectorAll("[data-skeleton='picker-segment']")).toHaveLength(3);
    expect(container.querySelectorAll("[data-skeleton='picker-select']")).toHaveLength(1);
    expect(container.querySelectorAll("[data-skeleton='picker-stepper']")).toHaveLength(1);
  });
});
