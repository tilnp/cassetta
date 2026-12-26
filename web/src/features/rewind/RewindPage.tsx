import { Navigate, useParams } from "react-router";

import { useRewindPeriods } from "../../api/rewind";
import { useViewer } from "../../api/viewer";
import { RewindIcon } from "../../components/icons";
import { Page } from "../../components/Page";
import { EmptyState, QueryView } from "../../components/ViewState";
import { NotFoundPage } from "../errors/NotFoundPage";
import { landing, parsePeriod, periodTitle, type Period } from "./periods";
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

function Rewind({ period }: { period: Period }) {
  const periods = useRewindPeriods();
  const viewer = useViewer();
  const title = periodTitle(period);
  return (
    <Page
      title={title}
      documentTitle={`${title} · Rewind`}
      header={
        <RewindHeader
          period={period}
          offers={periods.data?.kinds}
          kinds={viewer.data?.rewind.map((r) => r.kind) ?? []}
        />
      }
    />
  );
}

// RewindPage is a period's Rewind (/rewind/2025, /rewind/2025-03, /rewind/2025-W14, /rewind/all).
export function RewindPage() {
  const { period: address = "" } = useParams();
  const period = parsePeriod(address);
  if (!period) return <NotFoundPage />;
  return <Rewind period={period} />;
}
