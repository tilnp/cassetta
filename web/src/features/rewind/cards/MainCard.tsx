import type { Schemas } from "../../../api/client";
import { formatCount } from "../../../format";
import { RewindCard } from "../Collage";

export function MainCard({ main, title }: { main: Schemas["RewindMain"]; title: string }) {
  return (
    <RewindCard title={title}>
      <p>{formatCount(main.plays)} plays</p>
    </RewindCard>
  );
}
