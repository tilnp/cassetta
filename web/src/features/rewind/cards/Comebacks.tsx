import type { Schemas } from "../../../api/client";
import { RewindCard, type Room } from "../Collage";
import { dateText } from "../dates";
import { fits } from "../fit";
import { Line, Lines } from "./parts";

// away is how long it was, and since when and until when as far as there is room beside the cover: a date is whole or not there.
function away({ months, last, back }: Schemas["RewindComeback"], room: Room): string {
  const after = `After ${String(months)} months`;
  const [from, to] = [dateText(last), dateText(back)];
  const until = [after, to && `back ${to}`];
  const all = [after, from && `last heard ${from}`, to && `back ${to}`];
  return (
    [all, until]
      .map((parts) => parts.filter(Boolean).join(" · "))
      .find((said) => fits(said, 0.75, room.inner - 2.625)) ?? after
  );
}

// Comebacks are the artists heard again after half a year or more (ADR-0033), the longest gap first.
export function Comebacks({
  comebacks,
  room,
}: {
  comebacks: Schemas["RewindComeback"][];
  room: Room;
}) {
  return (
    <RewindCard title={comebacks.length === 1 ? "Comeback" : "Comebacks"}>
      <Lines>
        {comebacks.map((c) => (
          <Line key={c.artist.id} of={c.artist} sub={away(c, room)} />
        ))}
      </Lines>
    </RewindCard>
  );
}
