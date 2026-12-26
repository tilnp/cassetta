import type { Schemas } from "../../../api/client";
import { RewindCard, type Room } from "../Collage";
import { dateText } from "../dates";
import { Line, Lines } from "./parts";

function away({ months, last, back }: Schemas["RewindComeback"], room: Room): string {
  const parts = [`After ${String(months)} months`];
  const [from, to] = [dateText(last), dateText(back)];
  if (room.wide && from) parts.push(`last heard ${from}`);
  if (room.width > 1 && to) parts.push(`back ${to}`);
  return parts.join(" · ");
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
