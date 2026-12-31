import { useState, type ReactNode } from "react";
import { Navigate, useLocation, useParams, useSearchParams } from "react-router";

import type { Schemas } from "../../api/client";
import { useLogin, useSession } from "../../api/session";
import { useSettings } from "../../api/settings";
import { Page } from "../../components/Page";
import { Card, Skeleton } from "../../components/ui";
import { ErrorView, QueryView } from "../../components/ViewState";
import { safeNext } from "../auth/next";
import { SignInForm } from "../auth/SignInForm";
import { NotFoundPage } from "../errors/NotFoundPage";
import { AccountCard } from "./AccountCard";
import { AppearanceCard } from "./AppearanceCard";
import { CoverArtCard } from "./CoverArtCard";
import { DataCard } from "./DataCard";
import { GuestAccessCard } from "./GuestAccessCard";
import { PasswordCard } from "./PasswordCard";
import { RewindCardsCard } from "./RewindCardsCard";
import { ScheduleCard } from "./ScheduleForm";
import { SectionIndex, type Section } from "./SectionIndex";
import { ShortcutsCard } from "./ShortcutsCard";
import { SyncCard } from "./SyncCard";
import { TimezoneCard } from "./TimezoneCard";

type Settings = Schemas["Settings"];

// Each viewer's tabs in index order (docs/design.md, Settings; owner, 2026-12-15); /settings opens the first.
const ADMIN: readonly Section[] = [
  { id: "appearance", label: "Appearance" },
  { id: "account", label: "Account" },
  { id: "sync", label: "Sync" },
  { id: "schedule", label: "Schedule" },
  { id: "timezone", label: "Timezone" },
  { id: "guest-access", label: "Guest access" },
  { id: "rewind", label: "Rewind" },
  { id: "cover-art", label: "Cover art" },
  { id: "data", label: "Data" },
];
const GUEST: readonly Section[] = [
  { id: "appearance", label: "Appearance" },
  { id: "sign-in", label: "Sign in" },
];
const KNOWN = new Set([...ADMIN, ...GUEST].map(({ id }) => id));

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

// AppearanceTab is every viewer's.
function AppearanceTab() {
  return (
    <>
      <AppearanceCard />
      <ShortcutsCard />
    </>
  );
}

// PAGES are the admin's pages' contents. Account's password and sign-out don't need the settings, so they stay usable when
// those fail.
const PAGES: Record<string, () => ReactNode> = {
  appearance: () => <AppearanceTab />,
  timezone: () => <WithSettings render={(s) => <TimezoneCard settings={s} />} />,
  "guest-access": () => <WithSettings render={(s) => <GuestAccessCard settings={s} />} />,
  rewind: () => <WithSettings render={(s) => <RewindCardsCard settings={s} />} />,
  "cover-art": () => <WithSettings render={(s) => <CoverArtCard settings={s} />} />,
  sync: () => <WithSettings render={(s) => <SyncCard settings={s} />} />,
  schedule: () => <WithSettings render={(s) => <ScheduleCard settings={s} />} />,
  data: () => <DataCard />,
  account: () => (
    <>
      <WithSettings render={(s) => <LbAccountSection settings={s} />} />
      <PasswordCard />
      <AccountCard />
    </>
  ),
};

// SignIn is the page's sign-in, for the form: the login, and what to call when one starts.
interface SignIn {
  login: ReturnType<typeof useLogin>;
  onSubmit: () => void;
}

// SignInTab is a guest's Sign in (docs/design.md, Settings): the sign-in form, going back to ?next= (an admin-only
// address the guest opened) or to the settings. The page owns the login, so it keeps the tab until the form has led
// on.
function SignInTab({ login, onSubmit }: SignIn) {
  const [params] = useSearchParams();
  return (
    <Card title="Sign in" headingId="settings-sign-in" geometry="settings-sign-in">
      <SignInForm
        login={login}
        next={safeNext(params.get("next") ?? "/settings")}
        onSubmit={onSubmit}
      />
    </Card>
  );
}

// GUEST_PAGES are a guest's tabs' contents: nothing of the admin's, and no request for the admin's settings.
const GUEST_PAGES: Record<string, (signIn: SignIn) => ReactNode> = {
  appearance: () => <AppearanceTab />,
  "sign-in": (signIn) => <SignInTab {...signIn} />,
};

// Layout is the settings' two columns (docs/design.md, Settings): the tabs' index at the left from 1024 px (a row
// above the page on smaller screens), the current tab's page beside it.
function Layout({
  sections,
  page,
  children,
}: {
  sections: readonly Section[];
  page: Section;
  children: ReactNode;
}) {
  return (
    <Page title="Settings" documentTitle={`${page.label} · Settings`}>
      <div className="lg:grid lg:grid-cols-[11rem_minmax(0,48rem)] lg:gap-10">
        <SectionIndex sections={sections} current={page.id} />
        <div className="flex flex-col gap-4">{children}</div>
      </div>
    </Page>
  );
}

// SettingsPage is for everyone (docs/design.md, Settings): one tabbed layout, a page per tab, the admin's tabs or a
// guest's (Appearance, Sign in). /settings opens the first tab, or the one an old link names (/settings#sync). A guest
// at an admin-only address goes to Sign in, which comes back to it; the admin at Sign in goes where it would lead.
// Just signed in there, the admin stays on the tab until the form leads on (to ?next=, or to setup while it isn't
// done): one navigation, as on /login. Only at the address the form was sent at: once the form has led on, a
// later visit to Sign in, or a sign-in whose next is Sign in itself, leads the admin on.
export function SettingsPage() {
  const session = useSession();
  const login = useLogin();
  const { section } = useParams();
  const { pathname, search, hash, key } = useLocation();
  const [params] = useSearchParams();
  // The address the last sign-in was sent at, until the first navigation away from it. Not the one its success is rendered at:
  // the form may have led on by then. (Cleared while rendering, React's "adjusting state" pattern.)
  const [held, setHeld] = useState<string | null>(null);
  if (held !== null && held !== key) setHeld(null);
  if (section !== undefined && !KNOWN.has(section)) return <NotFoundPage />;
  // Only without an answer yet: a failed background check keeps the page and what was typed into it.
  if (session.isPending || session.isLoadingError) {
    return (
      <Page title="Settings">
        {session.isPending ? (
          <p role="status" className="text-muted">
            Checking your session…
          </p>
        ) : (
          <ErrorView error={session.error} onRetry={() => void session.refetch()} />
        )}
      </Page>
    );
  }
  const signingIn = section === "sign-in" && login.isSuccess && held === key;
  const admin = session.data.role === "admin" && !signingIn;
  const sections = admin ? ADMIN : GUEST;
  if (section === undefined) {
    const to = OLD[hash.slice(1)] ?? sections[0]?.id ?? "appearance";
    return <Navigate to={{ pathname: `/settings/${to}`, search }} replace />;
  }
  const page = sections.find(({ id }) => id === section);
  if (!page) {
    if (admin) return <Navigate to={safeNext(params.get("next") ?? "/settings")} replace />;
    return (
      <Navigate
        to={{
          pathname: "/settings/sign-in",
          search: `?next=${encodeURIComponent(pathname + search)}`,
        }}
        replace
      />
    );
  }
  return (
    <Layout sections={sections} page={page}>
      {admin
        ? PAGES[page.id]?.()
        : GUEST_PAGES[page.id]?.({
            login,
            onSubmit: () => {
              setHeld(key);
            },
          })}
    </Layout>
  );
}
