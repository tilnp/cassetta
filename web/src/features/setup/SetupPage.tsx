import { useEffect, useRef, useState, type SubmitEvent } from "react";
import { Navigate, useNavigate } from "react-router";

import { useRestore } from "../../api/backup";
import { ApiError } from "../../api/errors";
import { fieldErrors } from "../../api/problems";
import { useIsAdmin } from "../../api/session";
import { useRunSetup, useSetupStatus, useUnanswered } from "../../api/setup";
import { FormMessage, TextField } from "../../components/form";
import { Page } from "../../components/Page";
import { Button, Card } from "../../components/ui";
import { ErrorView } from "../../components/ViewState";
import { RestoreForm } from "../backup/RestoreForm";
import { RestoreStatus } from "../backup/RestoreStatus";

function usernameError(rule: string | undefined): string | undefined {
  switch (rule) {
    case undefined:
      return undefined;
    case "required":
    case "minLength":
      return "Enter your ListenBrainz username.";
    case "maxLength":
      return "At most 64 characters.";
    default:
      return "Not a ListenBrainz username: no spaces at either end, no control characters.";
  }
}

// SetupPage names the account (ADR-0015), or restores a backup that names it (ADR-0019). focusFirst: the step before it, whose button had
// the focus, is gone, so the first field gets it.
export function SetupPage({ focusFirst = false }: { focusFirst?: boolean }) {
  const status = useSetupStatus();
  const unanswered = useUnanswered(status);
  const run = useRunSetup();
  const navigate = useNavigate();
  const [name, setName] = useState("");

  const form = useRef<HTMLFormElement>(null);
  useEffect(() => {
    const first = focusFirst && form.current?.elements.namedItem("lbUsername");
    if (first instanceof HTMLInputElement) first.focus();
  }, [focusFirst]);

  const progress = useRef<HTMLDivElement>(null);
  const showProgress = () => progress.current?.focus(); // the form, which has the focus, goes
  const restoring = useRestore().data?.status === "running";

  if (status.data?.complete && !run.isPending) return <Navigate to="/" replace />;

  function submit(e: SubmitEvent<HTMLFormElement>) {
    e.preventDefault();
    run.mutate(name, {
      onSuccess: () => {
        void navigate("/", { replace: true });
      },
      onError: (err) => {
        if (err instanceof ApiError && err.status === 409) void navigate("/", { replace: true });
      },
    });
  }

  const fieldError = usernameError(fieldErrors(run.error).get("/lbUsername"));
  const otherError =
    run.isError && !fieldError && !(run.error instanceof ApiError && run.error.status === 409);

  return (
    <Page title="Set up Cassetta" narrow>
      {!restoring && (
        <form
          ref={form}
          onSubmit={submit}
          className="border-border bg-surface flex flex-col gap-4 rounded-lg border p-5 sm:p-6"
        >
          <p className="text-muted text-sm">
            Name the ListenBrainz account whose listens Cassetta shows. Then import its export or
            sync from ListenBrainz.
          </p>
          <TextField
            label="ListenBrainz username"
            name="lbUsername"
            autoComplete="off"
            spellCheck={false}
            required
            maxLength={64}
            value={name}
            error={fieldError}
            hint="As on listenbrainz.org, for example in your profile's address."
            onChange={(e) => {
              setName(e.target.value);
            }}
          />
          {otherError && (
            <FormMessage>
              <ErrorText error={run.error} />
            </FormMessage>
          )}
          <Button type="submit" variant="primary" disabled={run.isPending}>
            {run.isPending ? "Saving…" : "Save and continue"}
          </Button>
        </form>
      )}
      <Card title="Restore a backup" headingId="setup-restore">
        <div className="flex flex-col gap-4">
          <p className="text-muted text-sm">
            Moving from another server, or back to an earlier version? Upload its backup instead: it
            brings the account, the listens and the settings.
          </p>
          <div ref={progress} tabIndex={-1}>
            <RestoreStatus />
          </div>
          {!restoring && <RestoreForm replacing={false} onStarted={showProgress} />}
        </div>
      </Card>
      {unanswered && <ErrorView error={unanswered} onRetry={() => void status.refetch()} />}
    </Page>
  );
}

function ErrorText({ error }: { error: unknown }) {
  const admin = useIsAdmin();
  const id = admin && error instanceof ApiError ? error.problem?.requestId : undefined;
  return (
    <>{id ? `Something went wrong (request id ${id}).` : "Something went wrong. Try again."}</>
  );
}
