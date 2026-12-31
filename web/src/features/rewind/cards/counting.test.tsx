import { render } from "@testing-library/react";

import { frames, setMotion } from "../../../test/motion";
import { EXAMPLE } from "../../settings/exampleRewind";
import { Binge, Diversity, OnRepeat, Session } from "./Facts";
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

it.each<[CardId, string[], string]>([
  ["onRepeat", ["41"], "41 plays"],
  ["session", ["6", "4"], "6 h 4 min"],
  ["binge", ["38"], "38 plays"],
  ["duo", ["124"], "124 plays"],
  ["diversity", ["43"], "43%"],
])("counts the numbers of %s, and its words stand still", (id, numbers, figure) => {
  expect(show(id)).toEqual(numbers);
  expect(document.querySelector("p[data-figure]")).toHaveTextContent(figure);
});

it("counts no share that isn't exact, and says one play in the singular", () => {
  setMotion({ count: "900ms" });
  frames();
  const { rerender } = render(<Diversity diversity={{ share: 0.004, top: 10, playedOnce: 3 }} />);
  const figure = () => document.querySelector("p[data-figure]")?.textContent;
  expect(figure()).toBe("under 1%");
  expect(counting()).toEqual([]);
  const { binge, onRepeat, session } = EXAMPLE;
  if (!binge || !onRepeat || !session) throw new Error("the example lacks a card");
  rerender(<Binge binge={{ ...binge, plays: 1 }} />);
  expect(figure()).toBe("1 play");
  rerender(<OnRepeat onRepeat={{ ...onRepeat, plays: 1234 }} />);
  expect(figure()).toBe("1,234 plays");
  rerender(<Session session={{ ...session, seconds: 0 }} />);
  expect(figure()).toBe("0 min");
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
