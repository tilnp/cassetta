import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http } from "msw";

import { problem, useSession, useSettings, useSyncs } from "../test/handlers";
import { renderAt } from "../test/render";
import { server } from "../test/server";
import { unsavedNow } from "./state";

const STORED_ZONE = "Europe/Ljubljana";
const tick = (name: string) => () => userEvent.click(screen.getByRole("checkbox", { name }));

// other chooses another zone, or the stored one again.
async function other() {
  const zone = screen.getByRole<HTMLSelectElement>("combobox", { name: "Timezone" });
  await userEvent.selectOptions(zone, zone.value === "Asia/Tokyo" ? STORED_ZONE : "Asia/Tokyo");
}

// Every form of the settings with a button to save: its page, a change and the way back, the button, and what the server answers.
const FORMS = [
  ["schedule", tick("Sync on a schedule"), "Save schedule", "sync-schedule"],
  ["guest-access", tick("Activity heatmap"), "Save guest access", "guest-access"],
  ["rewind", tick("Top artists"), "Save cards", "rewind-cards"],
  ["cover-art", tick("Show covers"), "Save cover art", "cover-art"],
  ["timezone", other, "Change timezone", "timezone"],
] as const;

describe.each(FORMS)("the form of Settings › %s", (page, change, button, endpoint) => {
  beforeEach(() => {
    useSession("admin");
    useSettings();
    useSyncs();
  });
  const open = async () => {
    renderAt(`/settings/${page}`);
    const save = () => screen.getByRole("button", { name: button });
    await waitFor(() => {
      expect(save()).toBeEnabled();
    });
    expect(unsavedNow()).toBe("nothing");
    return save();
  };

  it("says what is unsaved: a change, but not one that was taken back", async () => {
    await open();
    await change();
    expect(unsavedNow()).toBe("changed");
    await change();
    expect(unsavedNow()).toBe("nothing");
  });

  it("says that a save runs, and that it failed", async () => {
    let answer: () => void = () => undefined;
    const held = new Promise<void>((r) => {
      answer = r;
    });
    server.use(
      http.put(`/api/settings/${endpoint}`, async () => {
        await held;
        return problem(503);
      }),
    );
    const save = await open();
    await change();
    await userEvent.click(save);
    await waitFor(() => {
      expect(unsavedNow()).toBe("saving");
    });
    answer();
    await screen.findByRole("alert");
    expect(unsavedNow()).toBe("changed");
  });
});

it("a form is only on its page: the others have nothing to lose", async () => {
  useSession("admin");
  useSettings();
  useSyncs();
  renderAt("/settings/cover-art");
  await waitFor(() => {
    expect(screen.getByRole("checkbox", { name: "Show covers" })).toBeEnabled();
  });
  const index = within(screen.getByRole("navigation", { name: "Settings sections" }));
  await userEvent.click(index.getByRole("link", { name: "Sync" }));
  expect(unsavedNow()).toBeUndefined();
});
