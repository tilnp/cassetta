import { Page } from "../../components/Page";
import { InfoCard } from "./InfoCard";
import { NewIn } from "./NewIn";

// AboutPage is for every viewer (docs/design.md, About). Everything on it came with the page itself, so it has no loading or
// error state. It never shows the ListenBrainz username: that is in Settings › Account, for the admin.
export function AboutPage() {
  return (
    <Page title="About">
      <div className="flex max-w-3xl flex-col gap-4">
        <InfoCard />
        <NewIn />
      </div>
    </Page>
  );
}
