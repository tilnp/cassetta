import { readBootstrap } from "../../bootstrap";
import { Card } from "../../components/ui";

const REPOSITORY = "https://github.com/tilnp/cassetta";

// InfoCard is Settings › Info, for every viewer (docs/design.md, Settings; owner, 2026-12-15: the footer's version
// moved here): the app's name and version, what it is, its source and its license (ADR-0031).
export function InfoCard() {
  const { version } = readBootstrap();
  return (
    <Card title="Info" headingId="settings-info" geometry="settings-info">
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
        <dd>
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
    </Card>
  );
}
