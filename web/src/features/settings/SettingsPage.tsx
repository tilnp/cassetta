import { useEffect } from "react";
import { Link, useLocation } from "react-router";

import type { Schemas } from "../../api/client";
import { useSession } from "../../api/session";
import { useSettings } from "../../api/settings";
import { Page } from "../../components/Page";
import { Card, Skeleton } from "../../components/ui";
import { ErrorView, QueryView } from "../../components/ViewState";
import { AccountCard } from "./AccountCard";
import { AppearanceCard } from "./AppearanceCard";
import { DataCard } from "./DataCard";
import { GuestAccessCard } from "./GuestAccessCard";
import { SectionIndex, type Section } from "./SectionIndex";
import { SyncCard } from "./SyncCard";
import { TimezoneCard } from "./TimezoneCard";

type Settings = Schemas["Settings"];

// The admin's sections in page order; a guest has Appearance alone, so no index.
const adminSections: readonly Section[] = [
  { id: "appearance", label: "Appearance" },
  { id: "listenbrainz", label: "ListenBrainz account" },
  { id: "timezone", label: "Timezone" },
  { id: "guest-access", label: "Guest access" },
  { id: "sync", label: "Sync" },
  { id: "data", label: "Data" },
  { id: "account", label: "Account" },
];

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

// One stack of its own, so the skeleton (inside QueryView's busy region) and the loaded sections space alike.
function AdminSections({ settings }: { settings?: Settings }) {
  return (
    <div className="flex flex-col gap-4">
      <LbAccountSection settings={settings} />
      <TimezoneCard settings={settings} />
      <GuestAccessCard settings={settings} />
      {/* Last: its list of runs is as long as the history, known only once loaded. */}
      <SyncCard settings={settings} />
    </div>
  );
}

// useScrollToNamed brings the section the address names (/settings#data) into view: the router doesn't, and the
// browser's own jump happens before the page renders. Again once the settings load, since the loaded sections can be
// taller than their skeletons.
function useScrollToNamed(loaded: boolean) {
  const { hash } = useLocation();
  useEffect(() => {
    if (!hash) return;
    const el = document.getElementById(hash.slice(1));
    if (el && "scrollIntoView" in el) el.scrollIntoView();
  }, [hash, loaded]);
}

// The admin's sections load the settings; Data and Account don't need them, so they stay usable when that fails.
function AdminSettings() {
  const settings = useSettings();
  useScrollToNamed(settings.isSuccess);
  return (
    <>
      <QueryView query={settings} label="the settings" skeleton={<AdminSections />}>
        {(s) => <AdminSections settings={s} />}
      </QueryView>
      <DataCard />
      <AccountCard />
    </>
  );
}

// SettingsPage is for everyone (docs/design.md): a guest gets their display preference and a way to sign in, and
// never asks for the admin's settings; the admin gets every section.
export function SettingsPage() {
  const session = useSession();
  const { pathname, search, hash } = useLocation();
  const here = pathname + search + hash; // signing in comes back here, an import's job and the section kept
  const admin = session.data?.role === "admin";
  return (
    <Page title="Settings">
      <div className="lg:grid lg:grid-cols-[11rem_minmax(0,48rem)] lg:gap-10">
        {admin && <SectionIndex sections={adminSections} />}
        <div className={`flex flex-col gap-4 ${admin ? "" : "max-w-3xl lg:col-span-2"}`}>
          <AppearanceCard />
          {session.isPending ? (
            <p role="status" className="text-muted">
              Checking your session…
            </p>
          ) : session.isError ? (
            <ErrorView error={session.error} onRetry={() => void session.refetch()} />
          ) : session.data.role === "admin" ? (
            <AdminSettings />
          ) : (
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
      </div>
    </Page>
  );
}
