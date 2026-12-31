import { Page } from "../../components/Page";
import { Button } from "../../components/ui";

// CrashPage is what is left when the app's own code fails while it draws a page (ADR-0005). It has no detail of the error, which is in the browser's console, and
// both ways out load the app anew: what is in memory may be what failed.
export function CrashPage() {
  return (
    <main className="px-4 py-6">
      <Page title="Something went wrong" narrow>
        <div className="flex flex-col items-center gap-4 text-center">
          <p className="text-muted text-sm">Cassetta couldn&apos;t show this page.</p>
          <Button
            variant="primary"
            onClick={() => {
              window.location.reload();
            }}
          >
            Reload the page
          </Button>
          <a href="/" className="text-accent font-medium underline underline-offset-2">
            Go to the overview
          </a>
        </div>
      </Page>
    </main>
  );
}
