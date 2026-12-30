import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import {
  problem,
  sessionEnded,
  useRewindPeriods,
  useSession,
  useSettings,
  useSetup,
  useStoredThemes,
} from "../test/handlers";
import { renderAt, resetTab, showTab } from "../test/render";
import { server } from "../test/server";
import { chooseHere, readAgain, saveHere } from "../theme/page";
import { ADMIN_KEY, CHOICE_KEY } from "../theme/stored";
import { themesKey } from "./themes";

// The admin's themes (ADR-0035): on every page, whatever this browser had chosen, and gone with the session.
const MOSS = "#0e140c";
const SAND = "#fbf8e6";
const background = () => document.documentElement.style.getPropertyValue("--color-bg");
const drawn = (want: string) =>
  waitFor(() => {
    expect(background()).toBe(want);
  });
const copy = () => localStorage.getItem(ADMIN_KEY);
const colors = {
  background: "#101010",
  surface: "#202020",
  border: "#303030",
  text: "#f0f0f0",
  mutedText: "#b0b0b0",
  accent: "#ff9050",
};
const sunset = { id: "00112233aabbccdd", name: "Sunset", colors };
// themes is the list once it is loaded; before, it is its own skeleton.
async function themes() {
  await waitFor(() => {
    expect(screen.getByRole("radio", { name: "Automatic (system)" })).toBeEnabled();
  });
  return screen.getByRole("radiogroup", { name: "Theme" });
}

beforeEach(() => {
  localStorage.clear();
  readAgain();
  useSetup(true);
  useSettings();
  useRewindPeriods();
  useSession("admin");
});
afterEach(() => {
  cleanup();
  resetTab();
  localStorage.clear();
  readAgain();
});

describe("the admin's theme", () => {
  it("is every page's, over what this browser had chosen, and kept for the next first paint", async () => {
    chooseHere("moss");
    useStoredThemes({ active: "sand" });
    renderAt("/settings/info");
    await drawn(SAND);
    expect(copy()).toBe('"sand"');
    expect(localStorage.getItem(CHOICE_KEY)).toBe("moss"); // for the guest this browser may be again
  });

  it("can be one of their own, whose colors alone are kept here", async () => {
    useStoredThemes({ active: sunset.id, own: [sunset] });
    renderAt("/settings/info");
    await drawn("#101010");
    expect(JSON.parse(copy() ?? "")).toEqual(colors);
  });

  it("is this browser's own choice until they choose one for the first time", async () => {
    chooseHere("moss");
    const { requests } = useStoredThemes();
    renderAt("/settings/appearance");
    expect(within(await themes()).getByRole("radio", { name: "Moss" })).toBeChecked();
    await waitFor(() => {
      expect(requests).toEqual(["GET /api/settings/themes"]); // nothing is stored by itself
    });
    expect(background()).toBe(MOSS);
    expect(copy()).toBeNull();
  });

  it("is named when it is one that a guest made in this browser, and a new one starts from its colors", async () => {
    saveHere({ ...sunset, name: "Harbor" });
    useStoredThemes();
    renderAt("/settings/appearance");
    const group = within(await themes());
    expect(group.getAllByRole("radio").filter((r) => (r as HTMLInputElement).checked)).toEqual([]);
    expect(group.queryByRole("radio", { name: "Harbor" })).toBeNull(); // it isn't theirs to edit or delete here
    expect(screen.getByText(/Harbor/)).toHaveTextContent(
      "This page has the colors of Harbor, a theme that was made in this browser without signing in, until you choose one.",
    );
    expect(background()).toBe("#101010");
    await userEvent.click(screen.getByRole("button", { name: "New theme" }));
    const editor = within(screen.getByRole("dialog"));
    expect(editor.getByLabelText("Hex code")).toHaveValue("#101010");
    await userEvent.click(editor.getByRole("button", { name: "Cancel" }));

    await userEvent.click(group.getByRole("radio", { name: "Moss" }));
    await drawn(MOSS);
    expect(screen.queryByText(/Harbor/)).toBeNull();
  });

  it("is chosen on the server, and drawn once it is stored", async () => {
    const { stored, requests } = useStoredThemes({ own: [sunset] });
    renderAt("/settings/appearance");
    const group = within(await themes());
    await userEvent.click(await group.findByRole("radio", { name: "Sunset" }));
    await drawn("#101010");
    expect(stored.active).toBe(sunset.id);
    expect(requests).toEqual(["GET /api/settings/themes", "PUT /api/settings/theme"]);
    expect(localStorage.getItem(CHOICE_KEY)).toBeNull();
    expect(screen.queryByText(/in this browser only/)).toBeNull();
  });

  it("is picked at the click, before the answer, and the last of two counts", async () => {
    const { stored, requests } = useStoredThemes({ active: "sand" });
    renderAt("/settings/appearance");
    const group = within(await themes());
    const radio = (name: string) => group.getByRole("radio", { name });
    fireEvent.click(radio("Moss"));
    expect(radio("Moss")).toBeChecked();
    fireEvent.click(radio("Rose"));
    const seen = new Set<string>();
    await waitFor(() => {
      seen.add(group.getAllByRole<HTMLInputElement>("radio").find((r) => r.checked)?.value ?? "");
      expect(requests).toHaveLength(3);
    });
    await drawn("#1b0f14");
    expect(radio("Rose")).toBeChecked();
    expect([...seen]).toEqual(["rose"]);
    expect(stored.active).toBe("rose");
  });

  it("stays as it was when it can't be stored, and says so", async () => {
    useStoredThemes({ active: "moss" });
    server.use(http.put("/api/settings/theme", () => problem(503)));
    renderAt("/settings/appearance");
    await drawn(MOSS);
    const group = within(await themes());
    await userEvent.click(group.getByRole("radio", { name: "Sand" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(/request id req-503/);
    expect(group.getByRole("radio", { name: "Moss" })).toBeChecked();
    expect(background()).toBe(MOSS);

    server.resetHandlers();
    useSession("admin");
    useStoredThemes({ active: "moss" });
    await userEvent.click(group.getByRole("radio", { name: "Sand" }));
    await drawn(SAND);
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("says when the one that is chosen was deleted elsewhere, and takes it off the list", async () => {
    const { stored } = useStoredThemes({ active: "moss", own: [sunset] });
    renderAt("/settings/appearance");
    const group = within(await themes());
    stored.own = [];
    await userEvent.click(group.getByRole("radio", { name: "Sunset" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "This theme was deleted in the meantime, in another tab or on another device.",
    );
    await waitFor(() => {
      expect(group.queryByRole("radio", { name: "Sunset" })).toBeNull();
    });
    expect(group.getByRole("radio", { name: "Moss" })).toBeChecked();
  });

  it("shows an error with a retry when the themes can't be read, and leaves the page as it is", async () => {
    localStorage.setItem(ADMIN_KEY, '"moss"');
    readAgain();
    server.use(http.get("/api/settings/themes", () => problem(500)));
    renderAt("/settings/appearance");
    expect(await screen.findByRole("alert")).toHaveTextContent("Something went wrong");
    expect(background()).toBe(MOSS);
    useStoredThemes({ active: "sand" });
    await userEvent.click(screen.getByRole("button", { name: "Try again" }));
    await drawn(SAND);
  });

  it("goes with the session: signed out, and ended on the server", async () => {
    chooseHere("moss");
    useStoredThemes({ active: "sand" });
    server.use(
      http.delete("/api/session", () => {
        useSession("guest");
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const { unmount } = renderAt("/settings/account");
    await drawn(SAND);
    await userEvent.click(await screen.findByRole("button", { name: "Sign out" }));
    await drawn(MOSS);
    expect(copy()).toBeNull();
    unmount();

    useSession("admin");
    renderAt("/settings/appearance");
    await drawn(SAND);
    server.use(http.put("/api/settings/theme", () => sessionEnded()));
    await userEvent.click(await screen.findByRole("radio", { name: "Rose" }));
    await drawn(MOSS);
    expect(copy()).toBeNull();
    expect(screen.getByRole("radio", { name: "Moss" })).toBeChecked();
  });

  it("comes with a sign-in", async () => {
    chooseHere("moss");
    const { requests } = useStoredThemes({ active: "sand" });
    useSession("guest");
    server.use(
      http.post("/api/session", () => {
        useSession("admin");
        return HttpResponse.json({ role: "admin" });
      }),
    );
    renderAt("/settings/sign-in");
    await userEvent.type(await screen.findByLabelText("Password"), "correct horse battery staple");
    expect(requests).toEqual([]);
    expect(background()).toBe(MOSS);
    await userEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await drawn(SAND);
  });

  it("follows a change on another device when the tab is looked at again, and a restore", async () => {
    const { stored } = useStoredThemes({ active: "sand" });
    const { client } = renderAt("/settings/info");
    await drawn(SAND);
    stored.active = "moss";
    showTab(false);
    showTab(true);
    await drawn(MOSS);
    stored.active = "sand";
    await act(() => client.resetQueries({ queryKey: themesKey })); // as useFollowRestore does
    await drawn(SAND);
  });

  it("is the server's again after another tab's change, also when the server says the same as before", async () => {
    useStoredThemes({ active: "moss" });
    renderAt("/settings/info");
    await drawn(MOSS);
    localStorage.setItem(ADMIN_KEY, '"sand"'); // another tab chose it; then another device chose Moss again
    act(readAgain); // what followThemes does then
    expect(background()).toBe(SAND);
    showTab(false);
    showTab(true);
    await drawn(MOSS);
    expect(copy()).toBe('"moss"');
  });

  it("is asked for again when a restore's reload was on its way as a change was answered", async () => {
    const { stored, requests } = useStoredThemes({ active: "sand" });
    const { client } = renderAt("/settings/appearance");
    const group = within(await themes());
    let answer: () => void = () => undefined;
    server.use(
      http.put("/api/settings/theme", async () => {
        await new Promise<void>((r) => (answer = r));
        return HttpResponse.json({ active: "moss", own: [] });
      }),
      http.get("/api/settings/themes", () => new Promise<never>(() => undefined), { once: true }),
    );
    await userEvent.click(group.getByRole("radio", { name: "Moss" }));
    stored.active = "rose"; // the restored one
    act(() => {
      void client.resetQueries({ queryKey: themesKey }); // as useFollowRestore does
    });
    await waitFor(() => {
      expect(screen.getByRole("radio", { name: "Moss" })).toBeDisabled();
    });
    answer();
    await drawn("#1b0f14");
    expect(await screen.findByRole("radio", { name: "Rose" })).toBeEnabled();
    expect(requests).toEqual(["GET /api/settings/themes", "GET /api/settings/themes"]);
  });
});

describe("a guest", () => {
  it("never asks for the admin's themes, and forgets the look an ended session left", async () => {
    localStorage.setItem(ADMIN_KEY, '"sand"');
    readAgain();
    expect(background()).toBe(SAND);
    const { requests } = useStoredThemes({ active: "sand" });
    useSession("guest");
    renderAt("/settings/appearance");
    await drawn("");
    expect(copy()).toBeNull();
    await userEvent.click(await screen.findByRole("radio", { name: "Moss" }));
    expect(background()).toBe(MOSS);
    showTab(false);
    showTab(true);
    expect(requests).toEqual([]);
  });
});
