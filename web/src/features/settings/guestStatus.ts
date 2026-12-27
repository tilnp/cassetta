import type { Schemas } from "../../api/client";
import { KIND_NAMES } from "./rewindCards";

type Period = Schemas["RewindCardPeriod"];
type Guests = Period["guests"];

// Status is what guests get of a card, and whether a switch of the guest access hides it, or a part of it.
export interface Status {
  text: string;
  switched: boolean;
}

// The switches of the guest access that keep a card from guests in a period they may open.
const SWITCHES: Partial<Record<Guests, string>> = {
  "single-days-off": "Single days is off",
  "listening-habits-off": "Listening habits is off",
  "months-closed": "Month is off",
  "years-closed": "Year is off",
};

// What guests who get a card miss of it.
const PARTS: Partial<Record<Guests, string>> = {
  "exact-dates": ", without exact dates (Single days is off)",
  "closed-weeks": ", the week only if it is open to guests or still running (Single days is off)",
  "half-the-covers": ", at most 9 covers (Show more is off)",
};

const and = new Intl.ListFormat("en-GB", { type: "conjunction" });
const names = (periods: readonly Period[]) => and.format(periods.map((p) => KIND_NAMES[p.kind]));

// guestStatus says it from what the server answers for each period (ADR-0034), not by rules of its own. A period that isn't open to guests isn't
// named; one that is open but lacks the card is, with the switch that is off.
export function guestStatus(periods: readonly Period[]): Status {
  if (periods.every((p) => p.guests === "never"))
    return { text: "Never shown to guests", switched: false };
  const shown = periods.filter((p) => p.guests === "shown" || PARTS[p.guests]);
  const part = shown.map((p) => PARTS[p.guests]).find((t) => t !== undefined) ?? "";
  const reasons = [...new Set(periods.map((p) => p.guests))].filter((g) => SWITCHES[g]);
  const without = reasons.map(
    (g) => `. Not in ${names(periods.filter((p) => p.guests === g))}, ${SWITCHES[g] ?? ""}`,
  );
  if (shown.length > 0) {
    return {
      text: `Guests: ${names(shown)}${part}${without.join("")}`,
      switched: part !== "" || reasons.length > 0,
    };
  }
  const why =
    reasons.length === 0
      ? ", none of its periods is open to them"
      : reasons.length === 1
        ? `, ${SWITCHES[reasons[0] ?? "never"] ?? ""}`
        : without.join("");
  return { text: `Guests: not shown${why}`, switched: true };
}
