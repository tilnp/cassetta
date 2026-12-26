import { expect, it } from "vitest";

import type { Schemas } from "../../../api/client";
import { rewind } from "../../../test/handlers";
import { CARDS } from "../pack";
import { cardsOf } from "./index";

it("has a card for every part of an answer, and none for a part that is absent", () => {
  const full = Object.fromEntries(CARDS.map((id) => [id, {}])) as unknown as Schemas["Rewind"];
  full.period = rewind().period;
  const cards = cardsOf(full, null);
  for (const id of CARDS) expect(cards[id], id).toBeDefined();
  const few = cardsOf(rewind(), null);
  expect(CARDS.filter((id) => few[id])).toEqual(["main"]);
});
