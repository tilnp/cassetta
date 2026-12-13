import { TrayInIcon } from "../../components/icons";
import { ButtonLink, Card } from "../../components/ui";

// DataCard gathers what brings data in and out: the export import now, backup and restore in M9.
export function DataCard() {
  return (
    <Card title="Data" headingId="settings-data" id="data">
      <p className="text-muted mb-3 text-sm">
        Add your listening history from a ListenBrainz export (the zip from ListenBrainz's
        settings).
      </p>
      <ButtonLink to="/import">
        <TrayInIcon size={16} />
        Import a ListenBrainz export
      </ButtonLink>
    </Card>
  );
}
