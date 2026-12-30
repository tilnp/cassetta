import { AlertIcon } from "../../components/icons";
import { addressKind } from "./plainHTTP";

// AddressWarning is above the fields of a form that takes a secret, so that it is read before anything is typed into them. readable is what others on the
// network could read. signedIn: this browser has a session, so it keeps the cookie and needs no word about browsers that don't.
export function AddressWarning({
  secureCookies,
  readable,
  signedIn = false,
}: {
  secureCookies: boolean;
  readable: string;
  signedIn?: boolean;
}) {
  const kind = addressKind(window.location, secureCookies);
  if (kind === "ok" || (kind === "localhost" && signedIn)) return null;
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
        <strong>This page isn&apos;t encrypted.</strong> Others on the network can read {readable},
        and your browser won&apos;t stay signed in. Open Cassetta at its https address instead.
      </p>
    </div>
  );
}
