import { Link } from "react-router";

import { Page } from "../../components/Page";

export function NotFoundPage() {
  return (
    <Page title="Page not found">
      <p className="text-muted">There is no page at this address.</p>
      <p>
        <Link to="/" className="text-accent underline underline-offset-2">
          Go to the overview
        </Link>
      </p>
    </Page>
  );
}
