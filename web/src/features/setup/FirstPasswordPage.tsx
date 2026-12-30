import { useRef, useState, type SubmitEvent } from "react";

import { ApiError, NetworkError } from "../../api/errors";
import { fieldErrors } from "../../api/problems";
import { useSetFirstPassword } from "../../api/setup";
import { FormMessage, TextField } from "../../components/form";
import { Page } from "../../components/Page";
import { Button } from "../../components/ui";
import { useFocusOnError } from "../../components/useFocusOnError";
import { NewPasswordFields } from "../auth/NewPasswordFields";
import { AddressWarning } from "./AddressWarning";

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
  const refused = fieldErrors(set.error).get("/password");
  // A 409: somebody else has set it, and the page is on its way to the sign-in.
  const failed = set.isError && !wrongCode && !refused && status !== 409;

  useFocusOnError(
    form,
    wrongCode ? "code" : refused ? "password" : differs ? "repeat" : undefined,
    set.error,
  );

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
        <AddressWarning secureCookies={secureCookies} readable="the code and the password" />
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
        <NewPasswordFields
          password={password}
          repeat={repeat}
          rule={refused}
          differs={differs}
          onPassword={setPassword}
          onRepeat={setRepeat}
        />
        {failed && <FormMessage>{failureText(set.error)}</FormMessage>}
        <Button type="submit" variant="primary" disabled={set.isPending}>
          {set.isPending ? "Saving…" : "Set the password"}
        </Button>
      </form>
    </Page>
  );
}
