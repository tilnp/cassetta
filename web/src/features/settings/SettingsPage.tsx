import type { Schemas } from "../../api/client";
import { useSettings } from "../../api/settings";
import { Page } from "../../components/Page";
import { Card, Skeleton } from "../../components/ui";
import { QueryView } from "../../components/ViewState";
import { GuestTimeframesCard } from "./GuestTimeframesCard";
import { SyncCard } from "./SyncCard";
import { TimezoneCard } from "./TimezoneCard";

type Settings = Schemas["Settings"];

// Each section renders in a loading mode (no settings yet) with the same layout, so the skeleton is the page itself
// (ADR-0005).
function AccountSection({ settings }: { settings?: Settings | undefined }) {
  return (
    <Card title="ListenBrainz account" headingId="settings-account" geometry="settings-account">
      <dl className="flex flex-col gap-1">
        <dt className="text-muted text-sm">Username</dt>
        <dd className="h-6 font-medium">
          {settings ? (settings.lbUsername ?? "Not set") : <Skeleton className="h-6 w-40" />}
        </dd>
      </dl>
      <p className="text-muted mt-3 text-sm">Changing the account comes in a later version.</p>
    </Card>
  );
}

function Sections({ settings }: { settings?: Settings }) {
  return (
    <div className="grid gap-4 lg:grid-cols-2">
      <AccountSection settings={settings} />
      <TimezoneCard settings={settings} />
      <GuestTimeframesCard settings={settings} />
      <SyncCard settings={settings} />
    </div>
  );
}

export function SettingsPage() {
  const settings = useSettings();
  return (
    <Page title="Settings">
      <QueryView query={settings} label="the settings" skeleton={<Sections />}>
        {(s) => <Sections settings={s} />}
      </QueryView>
    </Page>
  );
}
