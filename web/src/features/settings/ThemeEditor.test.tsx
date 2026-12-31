import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import { problem, useSession, useSetup, useStoredThemes } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";
import { DEFAULT_LIGHT } from "../../theme/builtin";
import type { ColorName } from "../../theme/colors";
import { MAX_OWN, type OwnTheme } from "../../theme/own";
import { chooseHere, readAgain, saveHere, themesHere } from "../../theme/page";

// The editor of one's own themes (docs/design.md, Settings; ADR-0035), for a guest and for the admin.
const sunset: OwnTheme = {
  id: "00112233aabbccdd",
  name: "Sunset",
  colors: {
    background: "#101010",
    surface: "#202020",
    border: "#303030",
    text: "#f0f0f0",
    mutedText: "#b0b0b0",
    accent: "#ff9050",
  },
};
const pageColor = () => document.documentElement.style.getPropertyValue("--color-bg");
const button = (name: string) => screen.getByRole("button", { name });
const dialog = () => screen.getByRole("dialog");
const sample = (token: string) =>
  screen
    .getByRole("img", { name: "Sample of the theme" })
    .style.getPropertyValue(`--color-${token}`);
const hex = () => within(dialog()).getByLabelText<HTMLInputElement>("Hex code");
const choose = (label: string) =>
  userEvent.click(within(dialog()).getByRole("radio", { name: label }));

async function setColor(label: string, value: string) {
  await choose(label);
  fireEvent.change(hex(), { target: { value } });
}

async function open(name: string) {
  await waitFor(() => {
    expect(button("New theme").matches(":disabled") && name === "New theme").toBe(false);
    expect(button(name)).toBeInTheDocument();
  });
  await userEvent.click(button(name));
  return dialog();
}

beforeEach(() => {
  localStorage.clear();
  readAgain();
  useSetup(true);
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  localStorage.clear();
  readAgain();
});

describe("a guest's theme editor", () => {
  beforeEach(() => {
    useSession("guest");
  });

  it("starts from the chosen theme, shows the changes in the sample alone, and saves them", async () => {
    chooseHere("moss");
    renderAt("/settings/appearance");
    await open("New theme");
    expect(dialog()).toHaveTextContent("Kept in this browser only.");
    expect(sample("bg")).toBe("#0e140c");
    await setColor("Background", "#101820");
    expect(sample("bg")).toBe("#101820");
    expect(pageColor()).toBe("#0e140c");

    await userEvent.type(within(dialog()).getByLabelText("Name"), "  Harbor ");
    await userEvent.click(button("Save theme"));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(themesHere().own.map((t) => [t.name, t.colors.background])).toEqual([
      ["Harbor", "#101820"],
    ]);
    expect(pageColor()).toBe("#101820");
    expect(screen.getByRole("radio", { name: "Harbor" })).toBeChecked();
    expect(button("New theme")).toHaveFocus();
  });

  it("starts from the default colors with Automatic", async () => {
    renderAt("/settings/appearance");
    await open("New theme");
    expect(sample("bg")).toBe(DEFAULT_LIGHT.colors.background);
  });

  it("changes each of the six colors with its sliders", async () => {
    saveHere(sunset);
    renderAt("/settings/appearance");
    await open("Edit Sunset");
    const colors: [string, ColorName, string][] = [
      ["Background", "background", "bg"],
      ["Surface", "surface", "surface"],
      ["Border", "border", "border"],
      ["Text", "text", "fg"],
      ["Muted text", "mutedText", "muted"],
      ["Accent", "accent", "accent"],
    ];
    for (const [label, name, token] of colors) {
      await choose(label);
      expect(hex()).toHaveValue(sunset.colors[name]);
      fireEvent.change(screen.getByRole("slider", { name: "Saturation" }), {
        target: { value: "100" },
      });
      fireEvent.change(screen.getByRole("slider", { name: "Hue" }), { target: { value: "240" } });
      fireEvent.change(screen.getByRole("slider", { name: "Lightness" }), {
        target: { value: "50" },
      });
      expect(hex(), label).toHaveValue("#0000ff");
      expect(sample(token), label).toBe("#0000ff");
    }
  });

  // A gray has no hue, black and white no saturation either: the sliders keep what they were set to.
  it("keeps the hue on the way through gray and black", async () => {
    renderAt("/settings/appearance");
    await open("New theme");
    await setColor("Accent", "#0000ff");
    const slide = (name: string, value: string) =>
      fireEvent.change(screen.getByRole("slider", { name }), { target: { value } });
    slide("Saturation", "0");
    slide("Lightness", "0");
    expect(hex()).toHaveValue("#000000");
    expect(screen.getByRole("slider", { name: "Hue" })).toHaveValue("240");
    slide("Lightness", "50");
    slide("Saturation", "100");
    expect(hex()).toHaveValue("#0000ff");
    expect(screen.getByRole("slider", { name: "Hue" })).toHaveAttribute("aria-valuetext", "240°");
  });

  it("takes a typed code with or without #, in upper case too, and refuses anything else", async () => {
    renderAt("/settings/appearance");
    await open("New theme");
    await userEvent.type(within(dialog()).getByLabelText("Name"), "Harbor");
    await setColor("Border", " AABBCC ");
    expect(sample("border")).toBe("#aabbcc");
    for (const bad of ["red", "#fff", "url(x)", "#aabbccdd", ""]) {
      fireEvent.change(hex(), { target: { value: bad } });
      expect(hex(), bad).toHaveAccessibleDescription(/^Six digits from 0 to f after a #/);
      expect(sample("border")).toBe("#aabbcc");
      await userEvent.click(button("Save theme"));
      expect(hex()).toHaveFocus();
    }
    expect(themesHere().own).toEqual([]);
    await choose("Accent"); // leaves what was no color behind
    await userEvent.click(button("Save theme"));
    expect(themesHere().own).toHaveLength(1);
  });

  it("warns of text that is hard to read, with its contrast, and saves it all the same", async () => {
    saveHere(sunset);
    renderAt("/settings/appearance");
    await open("Edit Sunset");
    await setColor("Muted text", "#808080");
    expect(
      within(dialog()).getByText(
        "Muted text on a row under the pointer is hard to read: 3.6 : 1. 4.5 : 1 or more reads well.",
      ),
    ).toBeInTheDocument();
    await userEvent.click(button("Save theme"));
    expect(themesHere().own[0]?.colors.mutedText).toBe("#808080");
  });

  it("doesn't save text that can't be read, and leads to its color", async () => {
    saveHere(sunset);
    renderAt("/settings/appearance");
    await open("Edit Sunset");
    await setColor("Text", "#404040");
    expect(hex()).toHaveAccessibleDescription(
      /^Text on the surface can't be read: 1\.5 : 1\. It needs at least 3 : 1/,
    );
    await choose("Background");
    expect(within(dialog()).getByRole("status")).toHaveTextContent(
      "Text on the surface can't be read",
    );
    await userEvent.click(button("Save theme"));
    expect(within(dialog()).getByRole("radio", { name: "Text" })).toBeChecked();
    await waitFor(() => {
      expect(hex()).toHaveFocus();
    });
    expect(themesHere().own).toEqual([sunset]);
    expect(pageColor()).toBe("#101010");
  });

  it.each([
    ["", "Give the theme a name."],
    ["   ", "Give the theme a name."],
    ["x".repeat(41), "At most 40 characters."],
    [`Sun${String.fromCodePoint(0x200b)}set`, "The name has a character that can't be seen."],
  ])("refuses the name %j", async (name, error) => {
    renderAt("/settings/appearance");
    await open("New theme");
    const field = within(dialog()).getByLabelText("Name");
    fireEvent.change(field, { target: { value: name } });
    expect(field).not.toHaveAccessibleDescription(); // not before a try
    await userEvent.click(button("Save theme"));
    expect(field).toHaveAccessibleDescription(error);
    expect(field).toHaveFocus();
    expect(themesHere().own).toEqual([]);
  });

  it("goes back to where it started with Reset, and leaves everything as it was with Cancel", async () => {
    saveHere(sunset);
    renderAt("/settings/appearance");
    await open("Edit Sunset");
    expect(button("Reset")).toBeDisabled();
    fireEvent.change(within(dialog()).getByLabelText("Name"), { target: { value: "Dusk" } });
    await setColor("Accent", "#ffffff");
    fireEvent.change(hex(), { target: { value: "nonsense" } });
    await userEvent.click(button("Reset"));
    expect(within(dialog()).getByLabelText("Name")).toHaveValue("Sunset");
    expect(hex()).toHaveValue("#ff9050");
    expect(sample("accent")).toBe("#ff9050");
    expect(button("Reset")).toBeDisabled();

    await setColor("Accent", "#ffffff");
    await userEvent.click(button("Cancel"));
    await userEvent.click(button("Discard changes"));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(themesHere().own).toEqual([sunset]);
    expect(button("Edit Sunset")).toHaveFocus();
  });

  it("deletes a theme after asking; the chosen one leaves Automatic", async () => {
    saveHere(sunset);
    renderAt("/settings/appearance");
    await open("Delete Sunset");
    expect(dialog()).toHaveTextContent(
      "It is your current theme, so the page goes back to Automatic (system).",
    );
    await userEvent.click(button("Cancel"));
    expect(themesHere().own).toEqual([sunset]);
    await open("Delete Sunset");
    await userEvent.click(button("Delete theme"));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(screen.queryByRole("radio", { name: "Sunset" })).toBeNull();
    expect(screen.getByRole("radio", { name: "Automatic (system)" })).toBeChecked();
    expect(pageColor()).toBe("");
    expect(button("New theme")).toHaveFocus();
  });

  it("makes no theme more than it keeps", async () => {
    const id = (n: number) => n.toString(16).padStart(16, "0");
    for (let n = 1; n < MAX_OWN; n++)
      saveHere({ ...sunset, id: id(n), name: `Theme ${String(n)}` });
    renderAt("/settings/appearance");
    await open("New theme");
    await userEvent.type(within(dialog()).getByLabelText("Name"), "One more");
    saveHere({ ...sunset, id: id(99), name: "Another tab's" });
    await userEvent.click(button("Save theme"));
    expect(await within(dialog()).findByRole("alert")).toHaveTextContent(
      "There are 20 themes of your own",
    );
    await userEvent.click(button("Cancel"));
    await userEvent.click(button("Discard changes"));
    expect(button("New theme")).toBeDisabled();
    expect(
      screen.getByText(/^There are 20 themes of your own, as many as there can be\./),
    ).toBeInTheDocument();
  });
});

describe("the focus after a dialog", () => {
  it("is on the chosen theme when what opened it can't have it, since there are as many as there can be", async () => {
    useSession("guest");
    for (let i = 1; i < MAX_OWN; i++)
      saveHere({ ...sunset, id: i.toString(16).padStart(16, "0"), name: `Theme ${String(i)}` });
    renderAt("/settings/appearance");
    await open("New theme");
    await userEvent.type(within(dialog()).getByLabelText("Name"), "Harbor");
    await userEvent.click(button("Save theme"));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(button("New theme")).toBeDisabled();
    expect(screen.getByRole("radio", { name: "Harbor" })).toHaveFocus();
  });

  it("is on New theme when the theme it was for is gone, also when that was elsewhere", async () => {
    useSession("admin");
    const { stored } = useStoredThemes({ active: "moss", own: [sunset] });
    renderAt("/settings/appearance");
    await open("Delete Sunset");
    stored.own = [];
    await userEvent.click(button("Delete theme"));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(screen.queryByRole("radio", { name: "Sunset" })).toBeNull();
    });
    expect(button("New theme")).toHaveFocus();
  });
});

describe("a theme's file", () => {
  const { name, colors } = sunset;
  const good = { format: "cassetta-theme", version: 1, name, colors };
  const take = async (content: string) => {
    await waitFor(() => {
      expect(button("Import theme")).toBeEnabled();
    });
    const field = document.querySelector<HTMLInputElement>('input[type="file"]');
    if (!field) throw new Error("no file field");
    await userEvent.upload(field, new File([content], "x.json", { type: "application/json" }));
  };

  it("fills the editor and nothing else; it is saved like any other theme", async () => {
    useSession("guest");
    renderAt("/settings/appearance");
    await screen.findByRole("button", { name: "Import theme" });
    await take(JSON.stringify(good));
    const editor = await screen.findByRole("dialog", { name: "Import theme" });
    expect(within(editor).getByLabelText("Name")).toHaveValue("Sunset");
    expect(sample("bg")).toBe("#101010");
    expect(themesHere().own).toEqual([]);
    expect(pageColor()).toBe("");
    expect(button("Reset")).toBeDisabled();
    // It is stored nowhere yet (ADR-0005).
    fireEvent.mouseDown(editor);
    fireEvent.click(editor);
    expect(editor).toBeVisible();
    await userEvent.click(button("Cancel"));
    await userEvent.click(button("Stay"));
    expect(editor).toBeVisible();
    await userEvent.click(button("Cancel"));
    await userEvent.click(button("Discard changes"));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(button("Import theme")).toHaveFocus();
    expect(themesHere().own).toEqual([]);

    await take(JSON.stringify(good)); // the same file again
    await screen.findByRole("dialog");
    await userEvent.click(button("Save theme"));
    expect(themesHere().own.map((t) => [t.name, t.colors])).toEqual([[name, colors]]);
  });

  it("goes to the server when the admin saves it", async () => {
    useSession("admin");
    const { stored, requests } = useStoredThemes();
    renderAt("/settings/appearance");
    await screen.findByRole("button", { name: "Import theme" });
    await take(JSON.stringify(good));
    await screen.findByRole("dialog");
    expect(requests).toEqual(["GET /api/settings/themes"]);
    await userEvent.click(button("Save theme"));
    await waitFor(() => {
      expect(stored.own).toEqual([{ id: "aaaaaaaaaaaaaaa1", name, colors }]);
    });
  });

  it("says that it couldn't be saved also when the editor was to be closed meanwhile", async () => {
    useSession("admin");
    useStoredThemes();
    let answer: () => void = () => undefined;
    server.use(
      http.post("/api/settings/themes", async () => {
        await new Promise<void>((r) => (answer = r));
        return problem(503);
      }),
    );
    renderAt("/settings/appearance");
    await screen.findByRole("button", { name: "Import theme" });
    await take(JSON.stringify(good));
    await screen.findByRole("dialog");
    await userEvent.click(button("Save theme"));
    await userEvent.click(button("Cancel"));
    answer();
    expect(await screen.findByText("Saving didn't work. Your changes aren't saved.")).toBeVisible();
  });

  it("with text that can't be read isn't saved either", async () => {
    useSession("guest");
    renderAt("/settings/appearance");
    await screen.findByRole("button", { name: "Import theme" });
    await take(JSON.stringify({ ...good, colors: { ...colors, text: colors.background } }));
    await screen.findByRole("dialog");
    await userEvent.click(button("Save theme"));
    expect(themesHere().own).toEqual([]);
    expect(within(dialog()).getByRole("radio", { name: "Text" })).toBeChecked();
  });

  it.each([
    ["body{}", "This isn't a theme exported by Cassetta, or it is damaged."],
    [
      JSON.stringify({ ...good, version: 2 }),
      "This theme was exported by a newer version of Cassetta.",
    ],
    [JSON.stringify({ ...good, name: "" }), "The theme's name isn't one that Cassetta takes"],
    [
      JSON.stringify({ ...good, colors: { ...colors, accent: "url(//evil.example)" } }),
      "The file doesn't hold exactly a theme's six colors",
    ],
    ["x".repeat(9000), "The file is over 8 KiB, more than a theme needs."],
  ])("that isn't a theme is refused without a word of it: %.40s", async (content, error) => {
    useSession("guest");
    renderAt("/settings/appearance");
    await screen.findByRole("button", { name: "Import theme" });
    await take(content);
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(error);
    expect(alert).not.toHaveTextContent("evil");
    expect(screen.queryByRole("dialog")).toBeNull();
    await take(JSON.stringify(good));
    await screen.findByRole("dialog");
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("is what Export gives, under the theme's name", async () => {
    useSession("guest");
    saveHere(sunset);
    const files: Blob[] = [];
    vi.stubGlobal(
      "URL",
      class extends URL {
        static override createObjectURL = (b: Blob) => (files.push(b), "blob:theme");
        static override revokeObjectURL = () => undefined;
      },
    );
    const names: string[] = [];
    vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      names.push(this.download);
    });
    renderAt("/settings/appearance");
    await userEvent.click(await screen.findByRole("button", { name: "Export Sunset" }));
    expect(names).toEqual(["cassetta-theme-Sunset.json"]);
    expect(JSON.parse((await files[0]?.text()) ?? "")).toEqual(good);
    vi.unstubAllGlobals();
  });
});

describe("the admin's theme editor", () => {
  beforeEach(() => {
    useSession("admin");
  });

  it("makes, changes and deletes a theme on the server", async () => {
    const { stored, requests } = useStoredThemes({ active: "moss" });
    renderAt("/settings/appearance");
    await open("New theme");
    expect(dialog()).not.toHaveTextContent("browser only");
    await setColor("Background", "#101820");
    await userEvent.type(within(dialog()).getByLabelText("Name"), "Harbor");
    expect(pageColor()).toBe("#0e140c");
    await userEvent.click(button("Save theme"));
    expect(await screen.findByRole("radio", { name: "Harbor" })).toBeChecked();
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(pageColor()).toBe("#101820");

    await open("Edit Harbor");
    fireEvent.change(within(dialog()).getByLabelText("Name"), { target: { value: "Pier" } });
    await userEvent.click(button("Save theme"));
    expect(await screen.findByRole("radio", { name: "Pier" })).toBeChecked();
    expect(stored.own.map((t) => t.name)).toEqual(["Pier"]);

    await open("Delete Pier");
    await userEvent.click(button("Delete theme"));
    await waitFor(() => {
      expect(screen.queryByRole("radio", { name: "Pier" })).toBeNull();
    });
    expect(stored).toEqual({ active: "automatic", own: [] });
    const id = "aaaaaaaaaaaaaaa1";
    expect(requests).toEqual([
      "GET /api/settings/themes",
      "POST /api/settings/themes",
      `PUT /api/settings/themes/${id}`,
      `DELETE /api/settings/themes/${id}`,
    ]);
    expect(localStorage.getItem("cassetta.themes")).toBeNull();
  });

  it("keeps the editor open when it can't be saved, says why, and saves on the next try", async () => {
    useStoredThemes({ active: sunset.id, own: [sunset] });
    let answers = [
      problem(503),
      problem(400, {}, { errors: [{ path: "/name", rule: "pattern" }] }),
      problem(400, {}, { errors: [{ path: "", rule: "maxItems" }] }),
      HttpResponse.error(),
    ];
    server.use(
      http.post("/api/settings/themes", () => {
        const [next, ...rest] = answers;
        answers = rest;
        return next;
      }),
    );
    renderAt("/settings/appearance");
    await open("New theme");
    await userEvent.type(within(dialog()).getByLabelText("Name"), "Harbor");
    await userEvent.click(button("Save theme"));
    expect(await within(dialog()).findByRole("alert")).toHaveTextContent("request id req-503");
    await userEvent.click(button("Save theme"));
    await waitFor(() => {
      expect(within(dialog()).getByLabelText("Name")).toHaveAccessibleDescription(/can't be seen/);
    });
    await userEvent.click(button("Save theme"));
    expect(
      await within(dialog()).findByText(/There are 20 themes of your own/),
    ).toBeInTheDocument();
    await userEvent.click(button("Save theme"));
    expect(await within(dialog()).findByText(/Can't reach Cassetta/)).toBeInTheDocument();
    await userEvent.click(button("Save theme"));
    expect(await screen.findByRole("radio", { name: "Harbor" })).toBeChecked();
  });

  it.each([
    ["saved", "Edit Sunset", "Save theme", http.put],
    ["deleted", "Delete Sunset", "Delete theme", http.delete],
  ])(
    "leaves another editor open when a theme is %s at last, after its dialog was closed",
    async (_, opener, confirm, method) => {
      useStoredThemes({ active: "moss", own: [sunset] });
      let answer: () => void = () => undefined;
      server.use(
        method("/api/settings/themes/:id", async () => {
          await new Promise<void>((r) => (answer = r));
          return HttpResponse.json({ active: "rose", own: [] });
        }),
      );
      renderAt("/settings/appearance");
      await open(opener);
      await userEvent.click(button(confirm));
      await userEvent.click(button("Cancel"));
      await open("New theme");
      await userEvent.type(within(dialog()).getByLabelText("Name"), "Harbor");
      answer();
      await waitFor(() => {
        expect(document.documentElement.style.getPropertyValue("--color-bg")).toBe("#1b0f14");
      });
      expect(within(dialog()).getByLabelText("Name")).toHaveValue("Harbor");
    },
  );

  it("says that a theme was deleted elsewhere, and asks for the list again", async () => {
    const { stored } = useStoredThemes({ active: "moss", own: [sunset] });
    renderAt("/settings/appearance");
    await open("Edit Sunset");
    stored.own = [];
    await setColor("Accent", "#ffffff");
    await userEvent.click(button("Save theme"));
    expect(await within(dialog()).findByRole("alert")).toHaveTextContent("deleted in the meantime");
    await userEvent.click(button("Cancel"));
    await userEvent.click(button("Discard changes"));
    await waitFor(() => {
      expect(screen.queryByRole("radio", { name: "Sunset" })).toBeNull();
    });
  });

  it("takes a theme that is gone already as deleted, and says any other failure", async () => {
    const { stored } = useStoredThemes({ active: "moss", own: [sunset] });
    renderAt("/settings/appearance");
    await open("Delete Sunset");
    expect(dialog()).not.toHaveTextContent("current theme");
    server.use(http.delete("/api/settings/themes/:id", () => problem(500), { once: true }));
    await userEvent.click(button("Delete theme"));
    expect(await within(dialog()).findByRole("alert")).toHaveTextContent("request id req-500");
    stored.own = [];
    await userEvent.click(button("Delete theme"));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(screen.queryByRole("radio", { name: "Sunset" })).toBeNull();
    });
  });
});

// ADR-0005: closing the editor with changes asks as leaving a page does.
describe.each(["guest", "admin"] as const)("closing the editor, for the %s", (role) => {
  const editor = () => screen.queryByRole("dialog", { name: "Edit Sunset" });
  const question = () => screen.queryByRole("dialog", { name: "Discard unsaved changes?" });
  const name = () => screen.getByLabelText<HTMLInputElement>("Name");
  const esc = () => {
    const [top] = screen.getAllByRole("dialog").reverse();
    if (top) fireEvent(top, new Event("cancel", { cancelable: true }));
  };
  const clickIn = (dialog: HTMLElement | null, label: string) => {
    if (!dialog) throw new Error("no dialog");
    return userEvent.click(within(dialog).getByRole("button", { name: label }));
  };

  beforeEach(() => {
    useSession(role);
    if (role === "admin") useStoredThemes({ active: sunset.id, own: [sunset] });
    else saveHere(sunset);
  });

  async function edit() {
    const page = renderAt("/about");
    await act(() => page.router.navigate("/settings/appearance"));
    await open("Edit Sunset");
    return page;
  }

  const CLOSES: [string, () => unknown][] = [
    ["Esc", esc],
    ["the cross", () => clickIn(editor(), "Close")],
    ["Cancel", () => clickIn(editor(), "Cancel")],
  ];

  it.each(CLOSES)("%s closes it at once without changes, also after Reset", async (_, close) => {
    await edit();
    await userEvent.type(name(), "!");
    await userEvent.click(button("Reset"));
    await close();
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(button("Edit Sunset")).toHaveFocus();
  });

  it.each(CLOSES)("%s asks with a change; Stay keeps it, Discard closes it", async (_, close) => {
    await edit();
    await userEvent.type(name(), "!");
    await close();
    expect(question()).toBeVisible();
    expect(screen.getByRole("button", { name: "Stay" })).toHaveFocus();
    await clickIn(question(), "Stay");
    expect(question()).toBeNull();
    expect(editor()).toBeVisible();
    expect(name()).toHaveValue("Sunset!");
    expect(name()).toHaveFocus();
    await close();
    await clickIn(question(), "Discard changes");
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(button("Edit Sunset")).toHaveFocus();
    expect(screen.getByRole("radio", { name: "Sunset" })).toBeInTheDocument();
  });

  it("Esc on the question goes back to the editor", async () => {
    await edit();
    await userEvent.type(name(), "!");
    esc();
    esc();
    expect(question()).toBeNull();
    expect(editor()).toBeVisible();
  });

  it("a color that is only half typed counts", async () => {
    await edit();
    fireEvent.change(hex(), { target: { value: "#12" } });
    esc();
    expect(question()).toBeVisible();
  });

  it("a click beside it does nothing with a change, as before", async () => {
    await edit();
    await userEvent.type(name(), "!");
    const dialog = editor();
    if (!dialog) throw new Error("no editor");
    fireEvent.mouseDown(dialog);
    fireEvent.click(dialog);
    expect(question()).toBeNull();
    expect(editor()).toBeVisible();
  });

  it("Back asks once, and leaves the page with Discard", async () => {
    const { router } = await edit();
    await userEvent.type(name(), "!");
    await act(() => router.navigate(-1));
    expect(question()).toBeVisible();
    expect(screen.getAllByRole("dialog")).toHaveLength(2);
    await clickIn(question(), "Discard changes");
    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/about");
    });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("Back leaves at once without changes", async () => {
    const { router } = await edit();
    await act(() => router.navigate(-1));
    expect(router.state.location.pathname).toBe("/about");
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

describe("leaving the editor while it saves", () => {
  let end: (answer: Response) => void;
  beforeEach(() => {
    useSession("admin");
    useStoredThemes({ active: sunset.id, own: [sunset] });
  });

  async function saving() {
    const page = renderAt("/about");
    await act(() => page.router.navigate("/settings/appearance"));
    await open("Edit Sunset");
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "Dusk" } });
    server.use(
      http.put("/api/settings/themes/:id", () => new Promise<Response>((r) => (end = r)) as never),
    );
    await userEvent.click(button("Save theme"));
    return page;
  }
  const saved = () => Response.json({ active: sunset.id, own: [{ ...sunset, name: "Dusk" }] });

  it("goes on with Back once it is saved", async () => {
    const { router } = await saving();
    await act(() => router.navigate(-1));
    expect(await screen.findByRole("dialog", { name: "Leave before it is saved?" })).toBeVisible();
    end(saved());
    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/about");
    });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("closes once it is saved, without a question when that is quick", async () => {
    await saving();
    await userEvent.click(button("Cancel"));
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
    end(saved());
    expect(await screen.findByRole("radio", { name: "Dusk" })).toBeChecked();
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(button("Edit Dusk")).toHaveFocus();
  });

  it("says that it failed, and Stay shows why", async () => {
    await saving();
    await userEvent.click(button("Cancel"));
    end(problem(503) as never);
    expect(await screen.findByText("Saving didn't work. Your changes aren't saved.")).toBeVisible();
    await userEvent.click(button("Stay"));
    expect(within(dialog()).getByRole("alert")).toHaveTextContent("request id req-503");
    expect(screen.getByLabelText("Name")).toHaveValue("Dusk");
  });

  it.each([
    ["at once", 0],
    ["after the dialog has opened", 400],
  ])("gives the focus back to the field with Stay when it fails %s", async (_, ms) => {
    await saving();
    const field = screen.getByLabelText("Name");
    act(() => {
      end(problem(503) as never);
    });
    await within(dialog()).findByRole("alert");
    server.use(
      http.put("/api/settings/themes/:id", () => new Promise<Response>((r) => (end = r)) as never),
    );
    await userEvent.type(field, "{Enter}");
    field.blur(); // as a browser does with what is inert
    fireEvent(dialog(), new Event("cancel", { cancelable: true }));
    await act(() => new Promise((r) => setTimeout(r, ms)));
    end(problem(503) as never);
    await screen.findByText("Saving didn't work. Your changes aren't saved.");
    await userEvent.click(button("Stay"));
    expect(field).toHaveFocus();
  });

  // What is changed meanwhile would go with the dialog, which closes once it is saved.
  it("lets nothing be changed meanwhile, and gives the focus back if it fails", async () => {
    server.use(
      http.put("/api/settings/themes/:id", () => new Promise<Response>((r) => (end = r)) as never),
    );
    renderAt("/settings/appearance");
    await open("Edit Sunset");
    await userEvent.type(screen.getByLabelText("Name"), "!{Enter}");
    expect(screen.getByLabelText("Name").closest("[inert]")).not.toBeNull();
    expect(button("Cancel").closest("[inert]")).toBeNull();
    screen.getByLabelText("Name").blur(); // as a browser does with what is inert
    end(problem(503) as never);
    await within(dialog()).findByRole("alert");
    expect(screen.getByLabelText("Name").closest("[inert]")).toBeNull();
    expect(screen.getByLabelText("Name")).toHaveFocus();
  });
});
