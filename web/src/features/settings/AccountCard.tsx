import { genericFailure } from "../../api/messages";
import { useIsAdmin, useLogout } from "../../api/session";
import { Button, Card } from "../../components/ui";
import { askFirst } from "../../unsaved/ask";

// A failed sign-out must say so: the admin may walk away from a shared computer believing it worked (review finding 3).
function signOutFailure(error: unknown, admin: boolean): string {
  const text = genericFailure(error, admin);
  return `Couldn't sign out: ${text.charAt(0).toLowerCase()}${text.slice(1)}`;
}

// AccountCard is where the admin signs out (docs/design.md: signing in and out lives only in Settings). Signing out
// leaves the viewer on this page, now the guest's. A new password that was typed but not saved is asked about first (ADR-0005).
export function AccountCard() {
  const logout = useLogout();
  const admin = useIsAdmin();
  return (
    <Card title="Account" headingId="settings-signout" id="account">
      <p className="text-muted mb-3 text-sm">You're signed in as the admin.</p>
      <div className="flex flex-col items-start gap-2">
        <Button
          disabled={logout.isPending}
          onClick={() => {
            askFirst(() => {
              logout.mutate();
            });
          }}
        >
          Sign out
        </Button>
        {logout.isError && (
          <p role="alert" className="text-danger text-sm">
            {signOutFailure(logout.error, admin)}
          </p>
        )}
      </div>
    </Card>
  );
}
