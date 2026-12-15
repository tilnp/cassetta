import type { ReactNode } from "react";
import { Link, Navigate, useLocation, useParams } from "react-router";

import type { Schemas } from "../../api/client";
import { useSession } from "../../api/session";
import { useSettings } from "../../api/settings";
import { Page } from "../../components/Page";
import { Card, Skeleton } from "../../components/ui";
import { ErrorView, QueryView } from "../../components/ViewState";
import { NotFoundPage } from "../errors/NotFoundPage";
import { AccountCard } from "./AccountCard";
import { AppearanceCard } from "./AppearanceCard";
import { DataCard } from "./DataCard";
import { GuestAccessCard } from "./GuestAccessCard";
import { ScheduleCard } from "./ScheduleForm";
import { SectionIndex, type Section } from "./SectionIndex";
import { SyncCard } from "./SyncCard";
import { TimezoneCard } from "./TimezoneCard";

type Settings = Schemas["Settings"];

// The admin's pages in index order (docs/design.md, Settings); /settings opens the first.
const SECTIONS: readonly Section[] = [
  { id: "appearance", label: "Appearance" },
  { id: "timezone", label: "Timezone" },
  { id: "guest-access", label: "Guest access" },
  { id: "sync", label: "Sync" },
  { id: "schedule", label: "Schedule" },
  { id: "data", label: "Data" },
  { id: "account", label: "Account" },
];

// OLD maps the section ids of the one-page settings (/settings#sync) to their pages.
const OLD: Record<string, string> = {
  appearance: "appearance",
  listenbrainz: "account",
  timezone: "timezone",
  "guest-access": "guest-access",
  sync: "sync",
  data: "data",
  account: "account",
};

// Each section renders in a loading mode (no settings yet) with the same layout, so the skeleton is the page itself
// (ADR-0005).
function LbAccountSection({ settings }: { settings?: Settings | undefined }) {
  return (
    <Card
      title="ListenBrainz account"
      headingId="settings-account"
      geometry="settings-account"
      id="listenbrainz"
    >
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

// WithSettings is a page's part that needs the admin's settings: its skeleton while they load, the error with Retry
// when they fail.
function WithSettings({ render }: { render: (settings?: Settings) => ReactNode }) {
  const settings = useSettings();
  return (
    <QueryView query={settings} label="the settings" skeleton={render()}>
      {(s) => render(s)}
    </QueryView>
  );
}

// PAGES are the admin's pages' contents. Account's sign-out doesn't need the settings, so it stays usable when they
// fail.
const PAGES: Record<string, () => ReactNode> = {
  appearance: () => <AppearanceCard />,
  timezone: () => <WithSettings render={(s) => <TimezoneCard settings={s} />} />,
  "guest-access": () => <WithSettings render={(s) => <GuestAccessCard settings={s} />} />,
  sync: () => <WithSettings render={(s) => <SyncCard settings={s} />} />,
  schedule: () => <WithSettings render={(s) => <ScheduleCard settings={s} />} />,
  data: () => <DataCard />,
  account: () => (
    <>
      <WithSettings render={(s) => <LbAccountSection settings={s} />} />
      <AccountCard />
    </>
  ),
};

// GuestSettings is a guest's one settings page, at every settings address: their display preference and a way to
// sign in that comes back to the address (a section, an import's job).
function GuestSettings({ children }: { children?: ReactNode }) {
  const { pathname, search, hash } = useLocation();
  const here = pathname + search + hash;
  return (
    <Page title="Settings">
      <div className="flex max-w-3xl flex-col gap-4">
        <AppearanceCard />
        {children ?? (
          <p className="text-muted text-sm">
            Are you the owner?{" "}
            <Link
              to={`/login?next=${encodeURIComponent(here)}`}
              className="text-accent underline underline-offset-2"
            >
              Sign in
            </Link>
          </p>
        )}
      </div>
    </Page>
  );
}

// SettingsPage is for everyone (docs/design.md, Settings): the admin gets a page per section with the index at the
// left; a guest gets one page (Appearance and Sign in) at every settings address, and never asks for the admin's
// settings. /settings opens the first section, or the one an old link names (/settings#sync).
export function SettingsPage() {
  const session = useSession();
  const { section } = useParams();
  const { search, hash } = useLocation();
  const page = SECTIONS.find(({ id }) => id === section);
  if (section !== undefined && !page) return <NotFoundPage />;
  if (session.isPending) {
    return (
      <GuestSettings>
        <p role="status" className="text-muted">
          Checking your session…
        </p>
      </GuestSettings>
    );
  }
  if (session.isError) {
    return (
      <GuestSettings>
        <ErrorView error={session.error} onRetry={() => void session.refetch()} />
      </GuestSettings>
    );
  }
  if (session.data.role !== "admin") return <GuestSettings />;
  if (!page) {
    const to = OLD[hash.slice(1)] ?? SECTIONS[0]?.id ?? "appearance";
    return <Navigate to={{ pathname: `/settings/${to}`, search }} replace />;
  }
  return (
    <Page title="Settings" documentTitle={`${page.label} · Settings`}>
      <div className="lg:grid lg:grid-cols-[11rem_minmax(0,48rem)] lg:gap-10">
        <SectionIndex sections={SECTIONS} current={page.id} />
        <div className="flex flex-col gap-4">{PAGES[page.id]?.()}</div>
      </div>
    </Page>
  );
}
