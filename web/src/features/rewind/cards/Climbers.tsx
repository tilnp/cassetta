import type { Schemas } from "../../../api/client";
import { RewindCard, type Room } from "../Collage";
import { Line, Lines } from "./parts";

type Move = Schemas["RewindMove"];

// Change is how an artist's rank in the top ten changed: up, down, new to the period, or out of the ten.
function Change({ was, now, out }: Move & { out: boolean }) {
  if (out) return <span className="text-muted">Out</span>;
  if (was === 0) return <span className="text-accent font-medium">New</span>;
  const up = now < was;
  return (
    <span className={up ? "font-medium" : "text-muted"}>
      <span aria-hidden="true">{up ? "▲" : "▼"} </span>
      <span className="sr-only">{up ? "Up " : "Down "}</span>
      {Math.abs(now - was)}
    </span>
  );
}

// columnsFor are the moves a card has room for: side by side those in the ten and those that left it, or one list that ends with
// some that left.
export function columnsFor(climbers: Schemas["RewindClimbers"], room: Room): Move[][] {
  const { in: inside, out } = climbers;
  const rows = room.height > 1 ? 7 : 3;
  if (room.wide) {
    if (inside.length === 0) return [out.slice(0, rows)];
    const second = out.length > 0 ? out : inside.slice(rows);
    return [inside.slice(0, rows), second.slice(0, rows)].filter((c) => c.length > 0);
  }
  const left = Math.max(Math.min(out.length, Math.floor(rows / 3)), rows - inside.length);
  return [[...inside.slice(0, rows - left), ...out.slice(0, left)]];
}

// Climbers are the changes in the ten most played artists against the period before.
export function Climbers({ climbers, room }: { climbers: Schemas["RewindClimbers"]; room: Room }) {
  const left = new Set(climbers.out);
  return (
    <RewindCard title="Climbers and fallers">
      <div className="flex min-h-0 flex-1 gap-6">
        {columnsFor(climbers, room).map((moves) => (
          <div key={moves[0]?.artist.id} className="flex min-w-0 flex-1 flex-col">
            <Lines>
              {moves.map((m) => (
                <Line
                  key={m.artist.id}
                  of={m.artist}
                  sub={left.has(m) ? `Was number ${String(m.was)}` : `Number ${String(m.now)}`}
                  value={<Change {...m} out={left.has(m)} />}
                />
              ))}
            </Lines>
          </div>
        ))}
      </div>
    </RewindCard>
  );
}
