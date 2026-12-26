import type { Schemas } from "../../api/client";
import { RewindIcon } from "../../components/icons";
import { ButtonLink } from "../../components/ui";
import { EmptyState } from "../../components/ViewState";
import {
  landing,
  nearest,
  parsePeriod,
  periodTitle,
  upcomingText,
  type Offer,
  type Period,
} from "./periods";

const icon = <RewindIcon size={24} />;

function To({ address }: { address: string }) {
  const period = parsePeriod(address);
  return <ButtonLink to={`/rewind/${address}`}>{period && periodTitle(period)}</ButtonLink>;
}

// NoRewind is what a guest sees at Rewind's addresses while no kind of it is open to guests.
export function NoRewind() {
  return (
    <EmptyState title="Rewind isn't available" icon={icon}>
      The owner hasn't made it public.
    </EmptyState>
  );
}

// Refused is what a guest gets for a period they may not open, the same whatever the reason and whether or not anything was heard in
// it (ADR-0034).
export function Refused({ offers }: { offers: Offer[] }) {
  const to = landing(offers);
  return (
    <EmptyState
      title="This Rewind isn't available"
      icon={icon}
      action={to !== null && <To address={to} />}
    >
      The owner hasn't made it public, or it isn't there yet.
    </EmptyState>
  );
}

// Upcoming says when the running period opens (ADR-0033), and nothing of what was heard in it.
export function Upcoming({
  upcoming,
  offer,
}: {
  upcoming: Schemas["RewindUpcoming"];
  offer: Offer;
}) {
  return (
    <EmptyState title={upcomingText(upcoming)} icon={icon} action={<To address={offer.to} />} />
  );
}

// Silent is a period without listens, with the nearest ones that have some.
export function Silent({ period, offer }: { period: Period; offer: Offer }) {
  const { earlier, later } = nearest(period.address, offer);
  const title = periodTitle(period);
  return (
    <EmptyState
      title={`No listens in ${period.kind === "week" ? title.toLowerCase() : title}`}
      icon={icon}
      action={
        (earlier ?? later) && (
          <div className="flex flex-wrap gap-2">
            {earlier && <To address={earlier} />}
            {later && <To address={later} />}
          </div>
        )
      }
    />
  );
}
