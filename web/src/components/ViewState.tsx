import type { UseQueryResult } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { Link, useLocation } from "react-router";

import { viewStateOf } from "../api/errors";
import { Button } from "./ui";

// The eight view states of ADR-0005. Loading renders the view's own skeleton; success its content; the others are
// these shared components, so no view leaves one out.

export function IdleState({ children }: { children: ReactNode }) {
  return <p className="text-muted">{children}</p>;
}

export function EmptyState({
  title,
  children,
  action,
}: {
  title: string;
  children?: ReactNode;
  action?: ReactNode;
}) {
  return (
    <div className="border-border flex flex-col items-start gap-2 rounded-lg border border-dashed p-6">
      <h2 className="text-lg font-semibold">{title}</h2>
      {children && <div className="text-muted">{children}</div>}
      {action}
    </div>
  );
}

function Alert({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div
      role="alert"
      className="border-border bg-surface flex flex-col items-start gap-2 rounded-lg border p-4"
    >
      <p className="font-semibold">{title}</p>
      {children}
    </div>
  );
}

function SignInLink() {
  const { pathname, search } = useLocation();
  const next = encodeURIComponent(pathname + search);
  return (
    <Link to={`/login?next=${next}`} className="text-accent underline underline-offset-2">
      Sign in
    </Link>
  );
}

export function ErrorView({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  const state = viewStateOf(error);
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
        <Alert title="Can't reach Cassetta">
          <p className="text-muted">Check your connection; the server may be restarting.</p>
          {retry}
        </Alert>
      );
    case "busy":
      return (
        <Alert title="Another job is running">
          <p className="text-muted">
            An import, a sync or a timezone change is running. Try again when it ends.
          </p>
          {retry}
        </Alert>
      );
    case "error":
      if (state.status === 429) {
        return (
          <Alert title="Too many requests">
            <p className="text-muted">
              {state.retryAfter === undefined
                ? "Try again later."
                : `Try again in ${String(state.retryAfter)} seconds.`}
            </p>
          </Alert>
        );
      }
      return (
        <Alert title="Something went wrong">
          {state.requestId && (
            <p className="text-muted text-sm">
              Request id: <code className="font-mono">{state.requestId}</code>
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
}

// QueryView renders a query in the state it is in: the skeleton (busy, announced), the error view with a retry, the
// empty state, or the content.
export function QueryView<T>({
  query,
  label,
  skeleton,
  children,
  isEmpty,
  empty,
}: QueryViewProps<T>) {
  if (query.isPending) {
    return (
      <div aria-busy="true">
        <span role="status" className="sr-only">
          Loading {label}
        </span>
        {skeleton}
      </div>
    );
  }
  if (query.isError) {
    return <ErrorView error={query.error} onRetry={() => void query.refetch()} />;
  }
  if (isEmpty?.(query.data) && empty !== undefined) return <>{empty}</>;
  return <>{children(query.data)}</>;
}
