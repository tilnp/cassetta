import { useState, type SubmitEvent } from "react";
import { Navigate, useNavigate, useSearchParams } from "react-router";

import { useQueryClient } from "@tanstack/react-query";

import { ApiError, NetworkError, call } from "../../api/errors";
import { useApi } from "../../api/hooks";
import { setupKey } from "../../api/setup";
import { useLogin, useSession } from "../../api/session";
import { FormMessage, TextField } from "../../components/form";
import { Page } from "../../components/Page";
import { Button } from "../../components/ui";
import { safeNext } from "./next";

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
      return "Too many sign-ins are being checked. Try again in a moment.";
  }
  // The visitor isn't signed in yet, so a guest: no request id (ADR-0012 amendment 2026-12-13).
  return "Something went wrong.";
}

export function LoginPage() {
  const session = useSession();
  const login = useLogin();
  const api = useApi();
  const client = useQueryClient();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const [password, setPassword] = useState("");
  const next = safeNext(params.get("next"));

  if (session.data?.role === "admin" && !login.isSuccess) return <Navigate to="/" replace />;

  function submit(e: SubmitEvent<HTMLFormElement>) {
    e.preventDefault();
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
    <Page title="Sign in" narrow>
      <form
        onSubmit={submit}
        className="border-border bg-surface flex flex-col gap-4 rounded-lg border p-5 sm:p-6"
      >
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
          onChange={(e) => {
            setPassword(e.target.value);
          }}
        />
        {login.isError && <FormMessage>{failureText(login.error)}</FormMessage>}
        <Button type="submit" variant="primary" disabled={login.isPending}>
          {login.isPending ? "Signing in…" : "Sign in"}
        </Button>
      </form>
    </Page>
  );
}
