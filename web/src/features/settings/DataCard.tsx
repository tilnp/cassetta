import { Link } from "react-router";

import { Card } from "../../components/ui";

// DataCard gathers what brings data in and out: the export import now, backup and restore in M9.
export function DataCard() {
  return (
    <Card title="Data" headingId="settings-data" id="data">
      <p className="text-muted mb-3 text-sm">
        Add your listening history from a ListenBrainz export (the zip from ListenBrainz's
        settings).
      </p>
      <Link to="/import" className="text-accent underline underline-offset-2">
        Import a ListenBrainz export
      </Link>
    </Card>
  );
}
