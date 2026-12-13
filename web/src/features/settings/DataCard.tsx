import { Card } from "../../components/ui";
import { ImportSection } from "../import/ImportSection";

// DataCard gathers what brings data in and out: the export import, in place (owner, PR #11: the import is a section
// of the settings, not a page of its own); backup and restore join it in M9.
export function DataCard() {
  return (
    <Card title="Data" headingId="settings-data" id="data">
      <ImportSection />
    </Card>
  );
}
