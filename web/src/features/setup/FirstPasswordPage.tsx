import { useEffect, useRef, useState, type SubmitEvent } from "react";

import { ApiError, NetworkError } from "../../api/errors";
import { fieldErrors } from "../../api/problems";
import { useSetFirstPassword } from "../../api/setup";
import { FormMessage, TextField } from "../../components/form";
import { AlertIcon } from "../../components/icons";
import { Page } from "../../components/Page";
import { Button } from "../../components/ui";
import { addressKind } from "./plainHTTP";

function passwordError(rule: string | undefined): string | undefined {
  switch (rule) {
    case undefined:
      return undefined;
    case "required":
    case "minLength":
      return "At least 15 characters.";
    case "maxLength":
      return "At most 1,024 characters.";
    default:
      return "It has a character that can't be used. Try another password.";
  }
}

// failureText is what no field is to blame for. The visitor is a guest, so it has no request id (ADR-0012 amendment 2026-12-13).
function failureText(error: unknown): string {
  if (error instanceof NetworkError)
    return "Can't reach Cassetta. Check your connection and try again.";
  if (error instanceof ApiError && error.status === 429)
    return error.retryAfter === undefined
      ? "Too many wrong codes. Try again later."
      : `Too many wrong codes. Try again in ${String(error.retryAfter)} seconds.`;
  if (error instanceof ApiError && error.status === 503)
    return "Cassetta is busy. Try again in a moment.";
  return "Something went wrong. Try again.";
}

const statusOf = (error: unknown) => (error instanceof ApiError ? error.status : undefined);

// FirstPasswordPage is the first step of the setup (ADR-0015): the code from the log proves whose installation this is. Every visitor gets it
// until a password is set.
export function FirstPasswordPage({ secureCookies }: { secureCookies: boolean }) {
  const set = useSetFirstPassword();
  const [code, setCode] = useState("");
  const [password, setPassword] = useState("");
  const [repeat, setRepeat] = useState("");
  const [differs, setDiffers] = useState(false);
  const form = useRef<HTMLFormElement>(null);

  const status = statusOf(set.error);
  const wrongCode =
    status === 401 ? "Wrong code. After a restart, Cassetta logs a new one." : undefined;
  const refused = passwordError(fieldErrors(set.error).get("/password"));
  const mismatch = differs ? "The two passwords differ." : undefined;
  // A 409: somebody else has set it, and the page is on its way to the sign-in.
  const failed = set.isError && !wrongCode && !refused && status !== 409;

  // The first field to correct gets the focus, once its error is there to be read out with it.
  const wrongField = wrongCode ? "code" : refused ? "password" : mismatch ? "repeat" : undefined;
  useEffect(() => {
    const field = wrongField && form.current?.elements.namedItem(wrongField);
    if (field instanceof HTMLInputElement) field.focus();
  }, [wrongField, set.error]);

  function submit(e: SubmitEvent<HTMLFormElement>) {
    e.preventDefault();
    set.reset();
    setDiffers(password !== repeat);
    if (password !== repeat) return;
    set.mutate({ code, password });
  }

  return (
    <Page title="Set up Cassetta" narrow>
      <form
        ref={form}
        onSubmit={submit}
        className="border-border bg-surface flex flex-col gap-4 rounded-lg border p-5 sm:p-6"
      >
        <p className="text-muted text-sm">
          This Cassetta is new. Enter the setup code from its log and choose the admin&apos;s
          password. In Docker, <code>docker logs cassetta</code> shows the log.
        </p>
        <AddressWarning secureCookies={secureCookies} />
        <TextField
          label="Setup code"
          name="code"
          autoComplete="off"
          autoCapitalize="characters"
          spellCheck={false}
          required
          value={code}
          error={wrongCode}
          onChange={(e) => {
            setCode(e.target.value);
          }}
        />
        <TextField
          label="New password"
          type="password"
          name="password"
          autoComplete="new-password"
          required
          value={password}
          error={refused}
          hint="15 to 1,024 characters."
          onChange={(e) => {
            setPassword(e.target.value);
          }}
        />
        <TextField
          label="Repeat the password"
          type="password"
          name="repeat"
          autoComplete="new-password"
          required
          value={repeat}
          error={mismatch}
          onChange={(e) => {
            setRepeat(e.target.value);
          }}
        />
        {failed && <FormMessage>{failureText(set.error)}</FormMessage>}
        <Button type="submit" variant="primary" disabled={set.isPending}>
          {set.isPending ? "Saving…" : "Set the password"}
        </Button>
      </form>
    </Page>
  );
}

// AddressWarning is above the fields, so that it is read before anything is typed into them.
function AddressWarning({ secureCookies }: { secureCookies: boolean }) {
  const kind = addressKind(window.location, secureCookies);
  if (kind === "ok") return null;
  if (kind === "localhost")
    return (
      <p className="text-muted text-sm">
        At this address it works in Chrome and Firefox, but not in Safari.
      </p>
    );
  return (
    <div className="border-warning flex gap-2 rounded-md border p-3 text-sm">
      <AlertIcon size={16} className="text-warning mt-0.5 shrink-0" />
      <p>
        <strong>This page isn&apos;t encrypted.</strong> Others on the network can read the code and
        the password, and your browser won&apos;t stay signed in. Open Cassetta at its https address
        instead.
      </p>
    </div>
  );
}
