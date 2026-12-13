import { Link } from "react-router";

import { CassetteIcon } from "../../components/icons";
import { Page } from "../../components/Page";

export function NotFoundPage() {
  return (
    <Page title="Page not found">
      <div className="flex flex-col items-start gap-3">
        <CassetteIcon size={48} className="text-muted" />
        <p className="text-muted">There is no page at this address.</p>
        <Link to="/" className="text-accent font-medium underline underline-offset-2">
          Go to the overview
        </Link>
      </div>
    </Page>
  );
}
