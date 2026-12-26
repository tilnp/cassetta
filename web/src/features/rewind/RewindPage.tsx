import { Navigate, useParams } from "react-router";

import { useRewind, useRewindPeriods } from "../../api/rewind";
import { useViewer } from "../../api/viewer";
import { RewindIcon } from "../../components/icons";
import { Page } from "../../components/Page";
import { EmptyState, ErrorView, QueryView } from "../../components/ViewState";
import { NotFoundPage } from "../errors/NotFoundPage";
import { cardsOf } from "./cards";
import { UpdatedAt } from "./cards/parts";
import { Collage, CollageSkeleton } from "./Collage";
import { heard, landing, parsePeriod, periodTitle, status, type Period } from "./periods";
import { RewindHeader } from "./RewindHeader";

// RewindLanding is /rewind: it leads to the newest available period of the first kind the viewer may open (ADR-0033).
export function RewindLanding() {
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

// NoRewind is what a guest sees at Rewind's addresses while no kind of it is open to guests.
function NoRewind() {
  return (
    <EmptyState title="Rewind isn't available" icon={<RewindIcon size={24} />}>
      The owner hasn't made it public.
    </EmptyState>
  );
}

// Content is what is under the header: the period's cards, or the state it is in.
function Content({
  periods,
  rewind,
}: {
  periods: ReturnType<typeof useRewindPeriods>;
  rewind: ReturnType<typeof useRewind>;
}) {
  if (periods.isLoadingError) {
    return <ErrorView error={periods.error} onRetry={() => void periods.refetch()} />;
  }
  return (
    <QueryView query={rewind} label="Rewind" skeleton={<CollageSkeleton />}>
      {(data) => (
        <UpdatedAt value={rewind.dataUpdatedAt}>
          <Collage cards={cardsOf(data)} />
        </UpdatedAt>
      )}
    </QueryView>
  );
}

function Rewind({ period }: { period: Period }) {
  const periods = useRewindPeriods();
  const viewer = useViewer();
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
      <Content periods={periods} rewind={rewind} />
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
