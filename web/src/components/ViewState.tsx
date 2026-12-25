import type { UseQueryResult } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { Link, useLocation } from "react-router";

import { viewStateOf } from "../api/errors";
import { useIsAdmin } from "../api/session";
import { AlertIcon } from "./icons";
import { Button } from "./ui";

// The eight view states of ADR-0005. Loading renders the view's own skeleton; success its content; the others are
// these shared components, so no view leaves one out.

export function IdleState({ children }: { children: ReactNode }) {
  return <p className="text-muted">{children}</p>;
}

// EmptyState sits where the view's content would (docs/design.md): a dashed box, a decorative icon, what's missing
// and the next steps.
export function EmptyState({
  title,
  children,
  action,
  icon,
}: {
  title: string;
  children?: ReactNode;
  action?: ReactNode;
  icon?: ReactNode;
}) {
  return (
    <div className="border-control-border/60 flex flex-col items-start gap-2 rounded-lg border border-dashed p-6 sm:p-8">
      {icon && <span className="text-muted mb-1">{icon}</span>}
      <h2 className="text-[0.9375rem] leading-5 font-semibold">{title}</h2>
      {children && <div className="text-muted text-sm">{children}</div>}
      {action && <div className="mt-2">{action}</div>}
    </div>
  );
}

type Tone = "neutral" | "danger" | "warning";

const tones: Record<Tone, string> = {
  neutral: "border-l-control-border",
  danger: "border-l-danger",
  warning: "border-l-warning",
};

const iconTones: Record<Tone, string> = {
  neutral: "text-muted",
  danger: "text-danger",
  warning: "text-warning",
};

// Alert is a failure where the view would be: a surface box whose left edge and icon carry the tone.
function Alert({
  title,
  tone = "neutral",
  children,
}: {
  title: string;
  tone?: Tone;
  children?: ReactNode;
}) {
  return (
    <div
      role="alert"
      className={`border-border bg-surface flex gap-3 rounded-lg border border-l-4 p-4 ${tones[tone]}`}
    >
      <AlertIcon className={`mt-0.5 ${iconTones[tone]}`} />
      <div className="flex flex-col items-start gap-2">
        <p className="font-semibold">{title}</p>
        {children}
      </div>
    </div>
  );
}

function SignInLink() {
  const { pathname, search, hash } = useLocation();
  const next = encodeURIComponent(pathname + search + hash);
  return (
    <Link to={`/login?next=${next}`} className="text-accent underline underline-offset-2">
      Sign in
    </Link>
  );
}

export function ErrorView({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  const state = viewStateOf(error);
  const admin = useIsAdmin(); // only the admin sees the request id
  const retry = onRetry && <Button onClick={onRetry}>Try again</Button>;
  switch (state.kind) {
    case "unauthorized":
      return (
        <Alert title="Sign in to see this page">
          <SignInLink />
        </Alert>
      );
    case "not-found":
      return (
        <Alert title="Not found">
          <p className="text-muted">It doesn't exist, or it isn't shown to guests.</p>
        </Alert>
      );
    case "offline":
      return (
        <Alert title="Can't reach Cassetta" tone="warning">
          <p className="text-muted">Check your connection; the server may be restarting.</p>
          {retry}
        </Alert>
      );
    case "busy":
      return (
        <Alert title="Another job is running" tone="warning">
          <p className="text-muted">
            An import, a restore, a sync, a timezone change or the work after a start is running.
            Try again when it ends.
          </p>
          {retry}
        </Alert>
      );
    case "error":
      if (state.status === 429) {
        return (
          <Alert title="Too many requests" tone="warning">
            <p className="text-muted">
              {state.retryAfter === undefined
                ? "Try again later."
                : `Try again in ${String(state.retryAfter)} seconds.`}
            </p>
          </Alert>
        );
      }
      return (
        <Alert title="Something went wrong" tone="danger">
          {admin && state.requestId && (
            <p className="text-muted text-sm">
              Request id:{" "}
              <code className="bg-surface-2 text-fg rounded-sm px-1.5 py-0.5 font-mono text-xs select-all">
                {state.requestId}
              </code>
            </p>
          )}
          {retry}
        </Alert>
      );
  }
}

interface QueryViewProps<T> {
  query: UseQueryResult<T>;
  label: string;
  skeleton: ReactNode;
  children: (data: T) => ReactNode;
  isEmpty?: ((data: T) => boolean) | undefined;
  empty?: ReactNode;
  // busyClassName lays out the skeleton's wrapper (a list that fills its card).
  busyClassName?: string;
}

// QueryView renders a query in the state it is in: the skeleton (busy, announced), the error view with a retry, the
// empty state, or the content. The error shows only while there is nothing to show: when asking again in the background
// fails, the content stays.
export function QueryView<T>({
  query,
  label,
  skeleton,
  children,
  isEmpty,
  empty,
  busyClassName,
}: QueryViewProps<T>) {
  if (query.isPending) {
    return (
      <div aria-busy="true" className={busyClassName}>
        <span role="status" className="sr-only">
          Loading {label}
        </span>
        {skeleton}
      </div>
    );
  }
  if (query.isLoadingError) {
    return <ErrorView error={query.error} onRetry={() => void query.refetch()} />;
  }
  if (isEmpty?.(query.data) && empty !== undefined) return <>{empty}</>;
  return <>{children(query.data)}</>;
}
