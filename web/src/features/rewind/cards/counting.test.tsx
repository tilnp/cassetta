import { render } from "@testing-library/react";

import { frames, setMotion } from "../../../test/motion";
import { EXAMPLE } from "../../settings/exampleRewind";
import { cardsOf } from "./index";
import type { CardId } from "../pack";

// docs/design.md (Motion): Rewind's large figures count up, nothing else does.
const WIDE = { width: 2, height: 2, wide: true, inner: 34.875 };
const SMALL = { width: 1, height: 1, wide: false, inner: 14 };

const counting = () =>
  [...document.querySelectorAll("[data-counting]")].map((e) => e.firstChild?.textContent);

function show(id: CardId, room = WIDE) {
  setMotion({ count: "900ms" });
  frames();
  render(<>{cardsOf(EXAMPLE, null)[id]?.(room)}</>);
  return counting();
}

it("counts the main card's six numbers, not their changes", () => {
  const { main } = EXAMPLE;
  expect(show("main")).toHaveLength(6);
  expect(counting()).toContain(main.plays.toLocaleString("en"));
  for (const change of document.querySelectorAll("[data-change]"))
    expect(change.querySelector("[data-counting]")).toBeNull();
});

it("counts the three new discoveries, not the artists' plays", () => {
  const d = EXAMPLE.discoveries;
  expect(show("discoveries")).toEqual(
    [d?.artists, d?.releases, d?.tracks].map((n) => n?.toLocaleString("en")),
  );
});

it.each([
  ["wide", WIDE],
  ["small", SMALL],
])("counts the longest streak, not the days' plays: %s", (_, room) => {
  expect(show("topDays", room)).toEqual([String(EXAMPLE.topDays?.streak.days)]);
});

it.each<CardId>([
  "topArtists",
  "topReleases",
  "topTracks",
  "coverWall",
  "breakdown",
  "clock",
  "weekdays",
  "comebacks",
  "climbers",
  "deepDives",
  "loyal",
  "milestones",
  "artistMilestones",
  "releaseMilestones",
  "trackMilestones",
  "bookends",
])("counts nothing in %s", (id) => {
  expect(show(id)).toEqual([]);
  expect(document.body.textContent).not.toBe("");
});
