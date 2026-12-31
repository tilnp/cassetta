import { Navigate, useParams } from "react-router";

import { ApiError } from "../../api/errors";
import { useRewind, useRewindPeriods } from "../../api/rewind";
import { useIsAdmin } from "../../api/session";
import { useViewer } from "../../api/viewer";
import { Page } from "../../components/Page";
import { ErrorView, QueryView } from "../../components/ViewState";
import { useQuickly } from "../../motion/quickly";
import { NoListens } from "../home/NoListens";
import { NotFoundPage } from "../errors/NotFoundPage";
import { cardsOf } from "./cards";
import { UpdatedAt } from "./cards/parts";
import { Collage, CollageSkeleton } from "./Collage";
import { heard, landing, parsePeriod, periodTitle, status, type Period } from "./periods";
import { RewindHeader } from "./RewindHeader";
import { NoRewind, Refused, Silent, Upcoming } from "./states";

// RewindLanding is /rewind: it leads to the newest available period of the first kind the viewer may open (ADR-0033).
export function RewindLanding() {
  useViewer(); // a change of what the viewer may open drops the answer below without a word: this has it asked for again
  const periods = useRewindPeriods();
  const address = periods.data ? landing(periods.data.kinds) : null;
  if (address !== null) return <Navigate to={`/rewind/${address}`} replace />;
  return (
    <Page title="Rewind">
      <QueryView query={periods} label="Rewind" skeleton={null}>
        {() => <NoRewind />}
      </QueryView>
    </Page>
  );
}

const refused = (error: unknown) => error instanceof ApiError && error.status === 403;

// Content is what is under the header: the period's cards, or the state it is in.
function Content({
  period,
  periods,
  rewind,
  today,
  quickly,
}: {
  period: Period;
  periods: ReturnType<typeof useRewindPeriods>;
  rewind: ReturnType<typeof useRewind>;
  today: string | null;
  quickly: boolean;
}) {
  const admin = useIsAdmin();
  if (periods.isLoadingError) {
    return <ErrorView error={periods.error} onRetry={() => void periods.refetch()} />;
  }
  if (periods.data) {
    const offers = periods.data.kinds;
    if (offers.length === 0) return <NoRewind />;
    const offer = offers.find((o) => o.kind === period.kind);
    // What the server refuses is the same whatever the reason (ADR-0034): a kind that is off, too far back, not there yet.
    if (!offer || refused(rewind.error)) return <Refused offers={offers} />;
    if (offer.upcoming?.address === period.address) {
      return <Upcoming upcoming={offer.upcoming} offer={offer} />;
    }
    if (status(period, offers) === "closed" && !admin) return <Refused offers={offers} />;
    // Only all time tells that nothing was ever heard: a guest's other offers leave out what they may not open.
    if (offers.find((o) => o.kind === "all-time")?.heard.length === 0) return <NoListens />;
    if (!heard(period.address, offer) || rewind.data?.main.plays === 0) {
      return <Silent period={period} offer={offer} />;
    }
  }
  return (
    <QueryView query={rewind} label="Rewind" skeleton={<CollageSkeleton />}>
      {(data) => (
        <UpdatedAt value={rewind.dataUpdatedAt}>
          {/* Another period's cards come in anew, unless it was opened in quick steps; the same period's stay when it is read again. */}
          <Collage key={period.address} cards={cardsOf(data, today)} entrance={!quickly} />
        </UpdatedAt>
      )}
    </QueryView>
  );
}

function Rewind({ period }: { period: Period }) {
  const periods = useRewindPeriods();
  const viewer = useViewer();
  const quickly = useQuickly(period.address);
  const offers = periods.data?.kinds;
  const offer = offers?.find((o) => o.kind === period.kind);
  const open = offers !== undefined && status(period, offers) === "open";
  const rewind = useRewind(period.address, {
    enabled: open && offer !== undefined && heard(period.address, offer),
  });
  const title = periodTitle(period);
  return (
    <Page
      title={title}
      documentTitle={`${title} · Rewind`}
      header={
        <RewindHeader
          period={period}
          offers={offers}
          kinds={viewer.data?.rewind.map((r) => r.kind) ?? []}
          until={rewind.data?.period.until ?? null}
        />
      }
    >
      <Content
        period={period}
        periods={periods}
        rewind={rewind}
        today={viewer.data?.today ?? null}
        quickly={quickly}
      />
    </Page>
  );
}

// RewindPage is a period's Rewind (/rewind/2025, /rewind/2025-03, /rewind/2025-W14, /rewind/all).
export function RewindPage() {
  const { period: address = "" } = useParams();
  const period = parsePeriod(address);
  if (!period) return <NotFoundPage />;
  return <Rewind period={period} />;
}
