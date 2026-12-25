import { useState, type SubmitEvent } from "react";

import type { Schemas } from "../../api/client";
import { genericFailure } from "../../api/messages";
import { useIsAdmin } from "../../api/session";
import { useSaveCoverArt } from "../../api/settings";
import { CheckboxField, FormMessage } from "../../components/form";
import { Button, Card } from "../../components/ui";

// CoverArtCard is Settings › Cover art (docs/design.md, Settings): whether covers are fetched and shown (ADR-0022), and
// what the Cover Art Archive learns by it.
export function CoverArtCard({ settings }: { settings?: Schemas["Settings"] | undefined }) {
  const [enabled, setEnabled] = useState(settings?.coverArt.enabled ?? true);
  // "Saved" describes the choice only until it changes, during the save or after it (as in ScheduleForm).
  const [changed, setChanged] = useState(false);
  const save = useSaveCoverArt();
  const admin = useIsAdmin();

  function submit(e: SubmitEvent<HTMLFormElement>) {
    e.preventDefault();
    setChanged(false);
    save.mutate({ enabled });
  }

  return (
    <Card title="Cover art" headingId="settings-cover-art" geometry="settings-cover-art">
      <p className="text-muted mb-3 text-sm">
        Album covers in the top lists, for you and for guests. They come from the Cover Art Archive:
        when a cover is first shown, this server asks the archive for it by the album's MusicBrainz
        release ID, with Cassetta's name and version, and keeps a copy. Your and your guests'
        browsers never contact the archive.
      </p>
      <p className="text-muted mb-3 text-sm">
        Switched off, nothing is sent to the archive, and the lists show initials.
      </p>
      <form onSubmit={submit} className="flex flex-col gap-3" aria-label="Cover art">
        <div className="flex flex-wrap items-end gap-4">
          <CheckboxField
            label="Show covers"
            className="min-h-9"
            checked={enabled}
            disabled={!settings}
            onChange={(e) => {
              setChanged(true);
              setEnabled(e.target.checked);
            }}
          />
          <Button type="submit" disabled={!settings || save.isPending}>
            Save cover art
          </Button>
        </div>
        <div className="min-h-5 text-sm" aria-live="polite">
          {save.isSuccess && !changed && <span role="status">Cover art saved.</span>}
        </div>
        {save.isError && <FormMessage>{genericFailure(save.error, admin)}</FormMessage>}
      </form>
    </Card>
  );
}
