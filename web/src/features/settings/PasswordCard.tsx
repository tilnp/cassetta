import { useRef, useState, type SubmitEvent } from "react";

import { ApiError, NetworkError } from "../../api/errors";
import { genericFailure } from "../../api/messages";
import { fieldErrors } from "../../api/problems";
import { useChangePassword, useIsAdmin } from "../../api/session";
import { useSetupStatus } from "../../api/setup";
import { FormMessage, TextField } from "../../components/form";
import { Button, Card } from "../../components/ui";
import { useFocusOnError } from "../../components/useFocusOnError";
import { NewPasswordFields } from "../auth/NewPasswordFields";
import { AddressWarning } from "../setup/AddressWarning";
import { useChoices } from "./useChoices";

// unanswered: Cassetta's answer got lost, on the way here or behind a reverse proxy, whose own error isn't a problem of ours (ADR-0025).
const unanswered = (error: unknown) =>
  error instanceof NetworkError ||
  (error instanceof ApiError && error.status >= 500 && !error.problem);

// failureText is what no field is to blame for.
function failureText(error: unknown, admin: boolean): string {
  if (unanswered(error))
    return "No answer from Cassetta, so the password may be changed or not. Check your connection and try again.";
  if (error instanceof ApiError) {
    switch (error.status) {
      case 401: // stays only if the browser has a newer session (endSessionOn401)
        return "Your session was replaced meanwhile, so this changed nothing. Try again.";
      case 429:
        return error.retryAfter === undefined
          ? "Too many wrong passwords. Try again later."
          : `Too many wrong passwords. Try again in ${String(error.retryAfter)} seconds.`;
      case 503:
        return "Cassetta is busy, and nothing was changed. Try again in a moment.";
    }
  }
  return genericFailure(error, admin);
}

const EMPTY = { password: "", repeat: "" };

// PasswordCard is where the admin changes the password (ADR-0015). A wrong current one is a 400 at its field, so the page stays. It needs no
// settings, so it works when they fail.
export function PasswordCard() {
  const change = useChangePassword();
  const admin = useIsAdmin();
  const setup = useSetupStatus().data;
  const [current, setCurrent] = useState("");
  // The new one is unsaved until it is changed. The current one isn't: a password manager fills it in by itself.
  const { values, choose, saving } = useChoices(EMPTY, change.isPending);
  const { password, repeat } = values;
  const [differs, setDiffers] = useState(false);
  const form = useRef<HTMLFormElement>(null);

  const errors = fieldErrors(change.error);
  const wrong = errors.has("/currentPassword");
  const refused = errors.get("/newPassword");
  const failed = change.isError && !wrong && !refused;
  useFocusOnError(
    form,
    wrong ? "current" : refused ? "password" : differs ? "repeat" : undefined,
    change.error,
  );

  function submit(e: SubmitEvent<HTMLFormElement>) {
    e.preventDefault();
    change.reset();
    setDiffers(password !== repeat);
    if (password !== repeat) return;
    const saved = saving();
    change.mutate(
      { currentPassword: current, newPassword: password },
      {
        onSuccess: () => {
          setCurrent("");
          saved();
        },
      },
    );
  }

  return (
    <Card title="Change the password" headingId="settings-password" id="password">
      <form ref={form} onSubmit={submit} className="flex max-w-md flex-col gap-4">
        {setup && (
          <AddressWarning secureCookies={setup.secureCookies} readable="the passwords" signedIn />
        )}
        <TextField
          label="Current password"
          type="password"
          name="current"
          autoComplete="current-password"
          required
          value={current}
          error={wrong ? "Wrong password." : undefined}
          onChange={(e) => {
            setCurrent(e.target.value);
          }}
        />
        <NewPasswordFields
          password={password}
          repeat={repeat}
          rule={refused}
          differs={differs}
          onPassword={(password) => {
            choose({ password });
          }}
          onRepeat={(repeat) => {
            choose({ repeat });
          }}
        />
        <p className="text-muted text-sm">
          It signs out every other device. Forgotten it? Run{" "}
          <code className="whitespace-nowrap">cassetta set-password</code> on the server.
        </p>
        <Button type="submit" className="self-start" disabled={change.isPending}>
          {change.isPending ? "Saving…" : "Change the password"}
        </Button>
        <div className="min-h-5 text-sm" aria-live="polite">
          {change.isSuccess && !current && !password && !repeat && (
            <span role="status">Password changed. All other devices are signed out.</span>
          )}
        </div>
        {failed && <FormMessage>{failureText(change.error, admin)}</FormMessage>}
      </form>
    </Card>
  );
}
