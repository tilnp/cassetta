import { useId, useState, type SubmitEvent } from "react";
import { useNavigate } from "react-router";

import { useQueryClient } from "@tanstack/react-query";

import { ApiError, NetworkError, call } from "../../api/errors";
import { useApi } from "../../api/hooks";
import { setupKey } from "../../api/setup";
import type { useLogin } from "../../api/session";
import { FormMessage, TextField } from "../../components/form";
import { Button } from "../../components/ui";

function failureText(error: unknown): string {
  if (error instanceof NetworkError)
    return "Can't reach Cassetta. Check your connection and try again.";
  if (!(error instanceof ApiError)) return "Something went wrong.";
  switch (error.status) {
    case 401:
      return "Wrong password.";
    case 429:
      return error.retryAfter === undefined
        ? "Too many sign-in attempts. Try again later."
        : `Too many sign-in attempts. Try again in ${String(error.retryAfter)} seconds.`;
    case 503:
      return "Cassetta is busy. Try again in a moment.";
  }
  // The visitor isn't signed in yet, so a guest: no request id (ADR-0012 amendment 2026-12-13).
  return "Something went wrong.";
}

// SignInForm is the admin's sign-in (docs/design.md, Sign in): on /login and on Settings › Sign in. On success it goes
// to next (a path of this app, safeNext), or to setup while setup isn't done. The caller owns the login mutation, so
// it can tell a fresh sign-in from an admin who was already signed in; onSubmit tells it when one starts.
export function SignInForm({
  login,
  next,
  onSubmit,
  className = "",
}: {
  login: ReturnType<typeof useLogin>;
  next: string;
  onSubmit?: () => void;
  className?: string;
}) {
  const api = useApi();
  const client = useQueryClient();
  const navigate = useNavigate();
  const [password, setPassword] = useState("");
  const errorId = useId();
  const wrong = login.error instanceof ApiError && login.error.status === 401;

  function submit(e: SubmitEvent<HTMLFormElement>) {
    e.preventDefault();
    onSubmit?.();
    login.mutate(password, {
      onSuccess: () => {
        // Setup comes first: Settings stays open before it (to sign out), so the gate alone wouldn't lead there. If
        // the status can't be read, the page that asked for the sign-in shows, and the gate decides from there.
        void client
          .query({ queryKey: setupKey, queryFn: () => call(api.GET("/api/setup")) })
          .then(
            (status) => (status.complete ? next : "/setup"),
            () => next,
          )
          .then((to) => navigate(to, { replace: true }));
      },
      onError: () => {
        setPassword("");
      },
    });
  }

  return (
    <form onSubmit={submit} className={`flex flex-col gap-4 ${className}`}>
      <p className="text-muted text-sm">
        Sign in as the admin to import, sync and change settings.
      </p>
      <TextField
        label="Password"
        type="password"
        name="password"
        autoComplete="current-password"
        required
        value={password}
        aria-invalid={wrong ? true : undefined}
        aria-describedby={login.isError ? errorId : undefined}
        onChange={(e) => {
          setPassword(e.target.value);
        }}
      />
      {login.isError && <FormMessage id={errorId}>{failureText(login.error)}</FormMessage>}
      <Button type="submit" variant="primary" disabled={login.isPending}>
        {login.isPending ? "Signing in…" : "Sign in"}
      </Button>
    </form>
  );
}
