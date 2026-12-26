import { useIsAdmin } from "../../api/session";
import { BarsIcon } from "../../components/icons";
import { ButtonLink } from "../../components/ui";
import { EmptyState } from "../../components/ViewState";

// NoListens is the overview and Rewind before the first listen: the admin's next steps, nothing yet for a guest.
export function NoListens() {
  const admin = useIsAdmin();
  return (
    <EmptyState
      title="No listens yet"
      icon={<BarsIcon size={24} />}
      action={
        admin && (
          <div className="flex flex-wrap gap-2">
            <ButtonLink to="/settings/data" variant="primary">
              Import an export
            </ButtonLink>
            <ButtonLink to="/settings/sync">Sync from ListenBrainz</ButtonLink>
          </div>
        )
      }
    >
      {admin
        ? "Import your ListenBrainz export, or sync your listens from ListenBrainz."
        : "There is nothing to show yet."}
    </EmptyState>
  );
}
