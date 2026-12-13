import { useState, type SubmitEvent } from "react";
import { Navigate, useNavigate, useSearchParams } from "react-router";

import { ApiError, NetworkError } from "../../api/errors";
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
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const [password, setPassword] = useState("");
  const next = safeNext(params.get("next"));

  if (session.data?.role === "admin" && !login.isSuccess) return <Navigate to="/" replace />;

  function submit(e: SubmitEvent<HTMLFormElement>) {
    e.preventDefault();
    login.mutate(password, {
      onSuccess: () => {
        void navigate(next, { replace: true });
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
