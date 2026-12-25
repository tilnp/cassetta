import { Card } from "../../components/ui";
import { BackupSection } from "../backup/BackupSection";
import { ImportSection } from "../import/ImportSection";

// DataCard gathers what brings data in and out: the export import, in place (owner, PR #11: the import is a section
// of the settings, not a page of its own), and the backup.
export function DataCard() {
  return (
    <Card title="Data" headingId="settings-data" id="data">
      <div className="flex flex-col gap-6">
        <ImportSection />
        <BackupSection />
      </div>
    </Card>
  );
}
