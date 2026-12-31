import { readBootstrap } from "../../bootstrap";
import { Button, Card } from "../../components/ui";
import { openList } from "../../shortcuts/actions";

const REPOSITORY = "https://github.com/tilnp/cassetta";

// InfoCard is the app's name and version, what it is, its source and its license (ADR-0031), and the way to its keyboard shortcuts (ADR-0036).
export function InfoCard() {
  const { version } = readBootstrap();
  return (
    <Card title="Info" headingId="about-info" geometry="about-info">
      <p className="text-muted mb-4 text-sm">
        Self-hosted listening statistics for one ListenBrainz user: it imports a ListenBrainz
        export, syncs new listens, and shows the overview and Rewind for any period.
      </p>
      <dl className="grid grid-cols-[max-content_minmax(0,1fr)] gap-x-6 gap-y-2 text-sm">
        <dt className="text-muted">Name</dt>
        <dd className="font-medium">Cassetta</dd>
        <dt className="text-muted">Version</dt>
        <dd className="font-medium">{version}</dd>
        <dt className="text-muted">Source code</dt>
        <dd className="wrap-anywhere">
          <a
            href={REPOSITORY}
            target="_blank"
            rel="noopener noreferrer"
            className="text-accent underline underline-offset-2"
          >
            github.com/tilnp/cassetta
          </a>
        </dd>
        <dt className="text-muted">License</dt>
        <dd>
          <a
            href={`${REPOSITORY}/blob/main/LICENSE`}
            target="_blank"
            rel="noopener noreferrer"
            className="text-accent underline underline-offset-2"
          >
            MIT
          </a>
        </dd>
      </dl>
      <Button
        className="mt-4"
        onClick={(e) => {
          openList(e.currentTarget);
        }}
      >
        Keyboard shortcuts
      </Button>
    </Card>
  );
}
