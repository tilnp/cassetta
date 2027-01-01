import { fireEvent, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useLocation, useSearchParams } from "react-router";

import type { Schemas } from "../../api/client";
import { Shortcuts } from "../../shortcuts/Shortcuts";
import { viewer as viewerOf } from "../../test/handlers";
import { setMotion } from "../../test/motion";
import { renderAt } from "../../test/render";
import { press, said } from "../../test/shortcuts";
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
  it("offers the admin the overview's kinds as links, each window named, the current one marked", () => {
    renderAt("/?timeframe=last-30-days", <Picker viewer={admin} />);
    const nav = segments();
    const links = nav.getAllByRole("link");
    expect(links.map((l) => l.textContent)).toEqual([
      "Day",
      "Week",
      "Month",
      "Year",
      "All",
      "Custom",
    ]);
    expect(links.map((l) => l.getAttribute("title"))).toEqual([
      "Last 24 hours",
      "Last 7 days",
      "Last 30 days",
      "Last 365 days",
      "All time",
      "Custom range",
    ]);
    expect(nav.getByRole("link", { name: "Month" })).toHaveAttribute("aria-current", "true");
    expect(nav.getByRole("link", { name: "Year" })).not.toHaveAttribute("aria-current");
    expect(nav.getByRole("link", { name: "Year" })).toHaveAttribute(
      "href",
      "/?timeframe=last-365-days",
    );
    expect(nav.getByRole("link", { name: "Day" })).toHaveAttribute(
      "href",
      "/?timeframe=last-24-hours",
    );
  });

  it("has no stepper, no select and no calendar kinds", () => {
    renderAt("/?timeframe=last-7-days", <Picker viewer={admin} />);
    expect(screen.queryByRole("button", { name: /Previous|Next/ })).toBeNull();
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(segments().getAllByRole("link")).toHaveLength(6);
  });

  it("offers a guest only the overview kinds the admin allows", () => {
    renderAt(
      "/?timeframe=all-time",
      <Picker viewer={guest(["last-30-days", "last-365-days", "month", "year", "all-time"])} />,
    );
    expect(
      segments()
        .getAllByRole("link")
        .map((l) => l.textContent),
    ).toEqual(["Month", "Year", "All"]);
    expect(segments().getByRole("link", { name: "All" })).toHaveAttribute("aria-current", "true");
  });

  it("goes to a kind's address when a segment is chosen", async () => {
    renderAt("/?timeframe=last-30-days", <Picker viewer={admin} />);
    await userEvent.click(segments().getByRole("link", { name: "Week" }));
    expect(address()).toHaveTextContent("/?timeframe=last-7-days");
    expect(segments().getByRole("link", { name: "Week" })).toHaveAttribute("aria-current", "true");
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

  // docs/design.md (Timeframe picker, owner 2026-12-15): the custom range sits to the right of the control, on its row,
  // each label before its input, so the top lists keep their space.
  it("puts the custom range in the control's row, after it", () => {
    renderAt("/?timeframe=custom", <Picker viewer={admin} />);
    const nav = screen.getByRole("navigation", { name: "Timeframe" });
    const form = screen.getByRole("form", { name: "Custom range" });
    expect(form.parentElement).toBe(nav.parentElement);
    expect(nav.compareDocumentPosition(form) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    for (const name of ["From", "To"]) {
      const input = within(form).getByLabelText(name);
      const label = form.querySelector(`label[for="${input.id}"]`);
      expect(label?.nextElementSibling).toBe(input);
    }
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

  // docs/design.md (Inputs): a screen reader hears why a field was refused, and the edge turns danger.
  it("links a refused range's error to both of its fields, until the range is right", async () => {
    renderAt("/?timeframe=custom", <Picker viewer={admin} />);
    const fields = [screen.getByLabelText("From"), screen.getByLabelText("To")];
    for (const field of fields) {
      expect(field).not.toHaveAttribute("aria-invalid");
      expect(field).not.toHaveAccessibleDescription();
      expect(field).toHaveClass("aria-invalid:border-danger");
    }
    fireEvent.change(screen.getByLabelText("From"), { target: { value: "2025-04-02" } });
    fireEvent.change(screen.getByLabelText("To"), { target: { value: "2025-03-05" } });
    await userEvent.click(screen.getByRole("button", { name: "Apply" }));
    for (const field of fields) {
      expect(field).toBeInvalid();
      expect(field).toHaveAccessibleDescription("The range ends before it starts.");
    }
    fireEvent.change(screen.getByLabelText("To"), { target: { value: "2025-04-05" } });
    await userEvent.click(screen.getByRole("button", { name: "Apply" }));
    expect(address()).toHaveTextContent("from=2025-04-02&to=2025-04-05");
    expect(screen.getByLabelText("From")).toBeValid();
    expect(screen.getByLabelText("From")).not.toHaveAccessibleDescription();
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

  it("keeps the page's path", () => {
    renderAt("/elsewhere?timeframe=last-365-days", <Picker viewer={admin} />);
    expect(segments().getByRole("link", { name: "All" })).toHaveAttribute(
      "href",
      "/elsewhere?timeframe=all-time",
    );
  });
});

describe("PickerSkeleton", () => {
  it("has a block per segment the viewer will get, and no custom row for another kind", () => {
    const { container } = renderAt("/", <PickerSkeleton segments={3} custom={false} />);
    expect(container.querySelectorAll("[data-skeleton='picker-segment']")).toHaveLength(3);
    expect(container.querySelector("[data-skeleton='picker-custom']")).toBeNull();
  });

  it("has the custom row's layout, hidden and inert, for a custom range", () => {
    const { container } = renderAt("/", <PickerSkeleton segments={6} custom />);
    const row = container.querySelector("[data-skeleton='picker-custom']");
    expect(row).toHaveAttribute("aria-hidden", "true");
    expect(row).toHaveAttribute("inert");
    expect(row?.querySelectorAll("input")).toHaveLength(2);
    expect(screen.queryByRole("button", { name: "Apply" })).toBeNull(); // hidden from assistive technology
  });
});

describe("the shortcuts for the time frame", () => {
  const open = (timeframe: string, viewer = admin) =>
    renderAt(
      `/?timeframe=${timeframe}`,
      <>
        <Picker viewer={viewer} />
        <Shortcuts />
      </>,
      "guest",
    );
  const at = () => address().textContent.replace("/?timeframe=", "");

  it("lead from Day to All and back, one at a time, and say each by its full name", () => {
    open("last-24-hours");
    const there = [
      ["last-7-days", "Last 7 days"],
      ["last-30-days", "Last 30 days"],
      ["last-365-days", "Last 365 days"],
      ["all-time", "All time"],
    ];
    for (const [kind, name] of there) {
      expect(press("overview.next")).toBe(false);
      expect([at(), said()]).toEqual([kind, name]);
    }
    const back = [...there.slice(0, -1).reverse(), ["last-24-hours", "Last 24 hours"]];
    for (const [kind, name] of back) {
      expect(press("overview.previous")).toBe(false);
      expect([at(), said()]).toEqual([kind, name]);
    }
    expect(document.body).toHaveFocus();
  });

  it.each([
    ["overview.previous", "last-24-hours"],
    ["overview.next", "all-time"], // Custom follows, but has dates to enter
    ["overview.next", "custom"],
  ] as const)("%s stays at %s", (id, end) => {
    open(end);
    expect(press(id)).toBe(false);
    expect(at()).toBe(end);
    expect(said()).toBe("");
  });

  it("lead back from a custom range to the last of the others, without its dates", () => {
    open("custom&from=2025-03-01&to=2025-03-31");
    press("overview.previous");
    expect(at()).toBe("all-time");
  });

  it("skip what a guest may not use", () => {
    open("last-365-days", guest(["last-7-days", "last-365-days", "custom"]));
    press("overview.previous");
    expect(at()).toBe("last-7-days");
  });

  it.each([
    ["one time frame", ["all-time"]],
    ["none", []],
    ["only a custom range", ["custom"]],
  ] as const)("don't exist for a guest with %s", (_, kinds) => {
    open(kinds[0] ?? "all-time", guest([...kinds]));
    expect(press("overview.previous")).toBe(true);
    expect(press("overview.next")).toBe(true);
  });

  it("lead from a custom range to the only other one, and not back", () => {
    open("custom", guest(["last-30-days", "custom"]));
    press("overview.previous");
    expect(at()).toBe("last-30-days");
    expect(press("overview.next")).toBe(true);
    expect(at()).toBe("last-30-days");
  });

  it("leave the arrow keys to the range's fields", () => {
    open("custom");
    expect(press("overview.previous", {}, screen.getByLabelText("From"))).toBe(true);
    expect(at()).toBe("custom");
  });
});

// docs/design.md (Motion): the custom range's fields slide in when Custom is chosen on the open page.
describe("the custom range's entrance", () => {
  const form = () => screen.getByRole("form", { name: "Custom range" });
  const custom = () => userEvent.click(segments().getByRole("link", { name: "Custom" }));

  beforeEach(() => {
    setMotion({ enter: "180ms" });
  });

  it("is there when Custom is chosen, each time", async () => {
    renderAt("/?timeframe=last-30-days", <Picker viewer={admin} />);
    await custom();
    expect(form()).toHaveAttribute("data-slide-in");
    await userEvent.click(segments().getByRole("link", { name: "Year" }));
    expect(screen.queryByRole("form")).toBeNull();
    await custom();
    expect(form()).toHaveAttribute("data-slide-in");
  });

  it("isn't when the page opens with it: the skeleton has shown the fields", () => {
    renderAt("/?timeframe=custom&from=2025-01-01&to=2025-01-31", <Picker viewer={admin} />);
    expect(form()).not.toHaveAttribute("data-slide-in");
  });

  it("isn't there again with Apply, also when the fields are used at once", async () => {
    renderAt("/?timeframe=last-30-days", <Picker viewer={admin} />);
    await custom();
    fireEvent.change(screen.getByLabelText("From"), { target: { value: "2025-01-01" } });
    fireEvent.change(screen.getByLabelText("To"), { target: { value: "2025-01-31" } });
    await userEvent.click(screen.getByRole("button", { name: "Apply" }));
    expect(address()).toHaveTextContent("from=2025-01-01");
    expect(form()).not.toHaveAttribute("data-slide-in");
  });

  it("is over once the fields are in: another width would start it again", async () => {
    renderAt("/?timeframe=last-30-days", <Picker viewer={admin} />);
    await custom();
    // jsdom has no AnimationEvent, so React listens for the prefixed name.
    fireEvent(form(), new Event("webkitAnimationEnd", { bubbles: true }));
    expect(form()).not.toHaveAttribute("data-slide-in");
  });

  it("isn't there without motion", async () => {
    setMotion({ enter: "0ms" });
    renderAt("/?timeframe=last-30-days", <Picker viewer={admin} />);
    await custom();
    expect(form()).not.toHaveAttribute("data-slide-in");
  });
});
