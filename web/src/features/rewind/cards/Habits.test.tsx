import { render, screen } from "@testing-library/react";

import { Clock, Weekdays } from "./Habits";

const readout = () => document.querySelector("[data-readout]")?.textContent;
const ticks = () =>
  screen
    .getAllByRole("option")
    .map((o) => o.textContent)
    .filter(Boolean);

it("the listening clock has 24 hours from midnight and says the busiest", () => {
  render(<Clock clock={{ hours: Array.from({ length: 24 }, (_, h) => h), peak: 23 }} />);
  expect(screen.getByRole("region", { name: "Listening clock" })).toBeVisible();
  expect(screen.getAllByRole("option")).toHaveLength(24);
  expect(screen.getByRole("option", { name: "01:00 – 02:00: 1 play" })).toBeInTheDocument();
  expect(readout()).toBe("23:00 – 00:00 · 23 plays");
  expect(ticks()).toEqual(["00:00", "06:00", "12:00", "18:00"]);
});

it("the weekdays start on Monday and say the busiest", () => {
  render(<Weekdays weekdays={{ days: [1, 2, 3, 4, 50, 6, 7], peak: 4 }} />);
  expect(screen.getByRole("region", { name: "Weekdays" })).toBeVisible();
  expect(ticks()).toEqual(["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"]);
  expect(readout()).toBe("Friday · 50 plays");
});
