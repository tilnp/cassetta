import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";

import {
  conflict,
  noRestore,
  problem,
  problemURI,
  restore,
  useRestore,
  useSession,
  useSettings,
  useSetup,
  useSyncs,
} from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";

const DATA = "/settings/data";
const zip = () =>
  new File(["PK\u0003\u0004 fake"], "cassetta-backup.zip", { type: "application/zip" });

async function open() {
  await userEvent.click(await screen.findByRole("button", { name: "Restore a backup…" }));
  return screen.getByRole("dialog", { name: "Restore a backup" });
}

const replace = (dialog: HTMLElement) =>
  within(dialog).getByRole("button", { name: "Replace everything" });

async function submit(dialog: HTMLElement) {
  await userEvent.upload(within(dialog).getByLabelText("Backup (.zip)"), zip());
  await userEvent.type(within(dialog).getByLabelText(/Type “replace”/), "replace");
  await userEvent.click(replace(dialog));
}

// The dialog would hide it, and its focus goes to the progress.
async function showsProgress() {
  const text = await screen.findByText("100 of 400 listens");
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).toBeNull();
  });
  expect(document.activeElement).not.toBe(document.body);
  expect(document.activeElement).toContainElement(text);
}

describe("RestoreSection (Settings › Data)", () => {
  beforeEach(() => {
    useSession("admin");
    useSetup(true);
    useSettings();
    useSyncs();
    useRestore();
  });

  it("says what is lost, offers a backup first, and asks for the file and the word", async () => {
    renderAt(DATA);
    const dialog = await open();
    expect(dialog).toHaveTextContent(/replaces everything/i);
    expect(within(dialog).getByRole("button", { name: "Download a backup" })).toBeInTheDocument();
    expect(replace(dialog)).toBeDisabled();
    const word = within(dialog).getByLabelText(/Type “replace”/);
    await userEvent.type(word, "replace");
    expect(replace(dialog)).toBeDisabled(); // no file yet
    await userEvent.upload(within(dialog).getByLabelText("Backup (.zip)"), zip());
    expect(replace(dialog)).toBeEnabled();
    for (const wrong of ["replac", "restore"]) {
      await userEvent.clear(word);
      await userEvent.type(word, wrong);
      expect(replace(dialog)).toBeDisabled();
    }
  });

  it("uploads the backup with the confirmation and closes", async () => {
    let asked = "";
    let csrf: string | null = null;
    server.use(
      http.post("/api/restore", ({ request }) => {
        asked = new URL(request.url).search;
        csrf = request.headers.get("X-Cassetta-CSRF");
        useRestore(restore());
        return HttpResponse.json(restore(), { status: 202 });
      }),
    );
    renderAt(DATA);
    await submit(await open());
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(asked).toBe("?confirmReplace=true");
    expect(csrf).toBe("1");
  });

  it("moves the focus to the progress: the button that opened the dialog is disabled", async () => {
    server.use(
      http.post("/api/restore", () => {
        useRestore(restore());
        return HttpResponse.json(restore(), { status: 202 });
      }),
    );
    renderAt(DATA);
    await submit(await open());
    const bar = await screen.findByRole("progressbar", { name: "Restore progress" });
    expect(document.activeElement).not.toBe(document.body);
    expect(document.activeElement).toContainElement(bar);
  });

  it("returns the focus also in a browser that doesn't focus a clicked button (Safari)", async () => {
    renderAt(DATA);
    const opener = await screen.findByRole("button", { name: "Restore a backup…" });
    fireEvent.click(opener);
    expect(opener).not.toHaveFocus();
    await userEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(opener).toHaveFocus();
  });

  it("shows a restore that started although its answer was lost", async () => {
    server.use(
      http.post("/api/restore", () => {
        useRestore(restore({ listens: 100 }));
        return HttpResponse.error();
      }),
    );
    renderAt(DATA);
    await submit(await open());
    await showsProgress();
  });

  it("shows a restore that started just as its upload was canceled", async () => {
    server.use(
      http.post("/api/restore", async () => {
        useRestore(restore({ listens: 100 }));
        await delay("infinite");
      }),
    );
    renderAt(DATA);
    const dialog = await open();
    await submit(dialog);
    await userEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));
    await showsProgress();
  });

  it("isn't misled by an answer from before the restore started", async () => {
    let late: () => void = () => undefined;
    server.use(
      http.get(
        "/api/restore",
        async () => {
          await new Promise<void>((r) => (late = r));
          return HttpResponse.json(noRestore);
        },
        { once: true },
      ),
      http.post("/api/restore", () => {
        useRestore(restore({ listens: 100 }));
        return HttpResponse.json(restore({ listens: 100 }), { status: 202 });
      }),
    );
    renderAt(DATA);
    await submit(await open());
    await screen.findByText("100 of 400 listens");
    late();
    await delay(100);
    expect(screen.getByText("100 of 400 listens")).toBeInTheDocument();
  });

  it("closes without uploading", async () => {
    renderAt(DATA);
    const dialog = await open();
    await userEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getByRole("button", { name: "Restore a backup…" })).toHaveFocus();
  });

  it("asks again before another user's backup replaces the account", async () => {
    const asked: string[] = [];
    server.use(
      http.post("/api/restore", ({ request }) => {
        const { search } = new URL(request.url);
        asked.push(search);
        if (search.includes("confirmUsernameMismatch"))
          return HttpResponse.json(restore(), { status: 202 });
        return problem(
          400,
          {},
          {
            type: problemURI("username-mismatch"),
            errors: [{ path: "confirmUsernameMismatch", rule: "usernameMismatch" }],
          },
        );
      }),
    );
    renderAt(DATA);
    const dialog = await open();
    await submit(dialog);
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "This backup is of another ListenBrainz user",
    );
    await userEvent.click(within(dialog).getByRole("button", { name: "Replace the account too" }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(asked).toEqual([
      "?confirmReplace=true",
      "?confirmReplace=true&confirmUsernameMismatch=true",
    ]);
  });

  const refused = (rule: string) => problem(400, {}, { errors: [{ path: "", rule }] });
  it.each([
    [refused("zip"), "This isn't a zip archive."],
    [refused("archive"), "The zip is damaged, truncated or unsupported."],
    [refused("backup"), "This zip isn't a backup of Cassetta, or it is damaged."],
    [refused("read"), "The upload broke off."],
    [
      problem(
        400,
        {},
        { type: problemURI("backup-too-new"), errors: [{ path: "", rule: "version" }] },
      ),
      "This backup was made by a newer version of Cassetta.",
    ],
    [conflict("not-enough-space"), "The disk has too little free space"],
    [conflict("job-running"), "Another upload or job is running."],
    [conflict("account-changed"), "The ListenBrainz account changed during the upload."],
    [problem(413), "The file is over 1 GiB, the upload limit."],
    [problem(415), "This isn't a zip archive."],
    [problem(429, { "Retry-After": "600" }), "Too many uploads. Try again in 10 minutes."],
    [problem(500), "req-500"],
    [HttpResponse.error(), "Can't reach Cassetta."],
  ])("explains a refused restore (%#)", async (response, text) => {
    server.use(http.post("/api/restore", () => response));
    renderAt(DATA);
    const dialog = await open();
    await submit(dialog);
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(text);
    expect(replace(dialog)).toBeEnabled();
  });
});
