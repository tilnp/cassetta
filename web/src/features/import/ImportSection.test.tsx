import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { useLocation } from "react-router";

import {
  conflict,
  importJob,
  problem,
  sessionEnded,
  useRestore,
  useSession,
  useSettings,
  useSetup,
  useSyncs,
  useTotals,
} from "../../test/handlers";
import { AppRoutes } from "../../AppRoutes";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";
import { press, shortcutsAre } from "../../test/shortcuts";

const zip = () =>
  new File(["PK\u0003\u0004 fake"], "listenbrainz_listener.zip", { type: "application/zip" });

async function choose(file: File = zip()) {
  await userEvent.upload(await screen.findByLabelText("ListenBrainz export (.zip)"), file);
}

async function upload(file?: File) {
  await choose(file);
  await userEvent.click(screen.getByRole("button", { name: "Import" }));
}

// Where shows the router's address, so a test sees where the import put it.
function Where() {
  const { pathname, search, hash } = useLocation();
  return <output aria-label="address">{pathname + search + hash}</output>;
}

const DATA = "/settings/data";

describe("ImportSection (Settings › Data)", () => {
  beforeEach(() => {
    useSession("admin");
    useSetup(true);
    useSettings();
    useSyncs();
    useRestore();
  });

  it("is the settings' Data page, its index marking Data", async () => {
    renderAt(DATA);
    expect(screen.getByRole("heading", { level: 1, name: "Settings" })).toBeInTheDocument();
    const data = await screen.findByRole("region", { name: "Data" });
    expect(within(data).getByLabelText("ListenBrainz export (.zip)")).toBeInTheDocument();
    expect(within(data).getByRole("button", { name: "Import" })).toBeInTheDocument();
    const index = screen.getByRole("navigation", { name: "Settings sections" });
    await waitFor(() => {
      expect(within(index).getByRole("link", { name: "Data" })).toHaveAttribute(
        "aria-current",
        "page",
      );
    });
    expect(within(index).getAllByRole("link", { current: "page" })).toHaveLength(1);
  });

  it("waits for a file", async () => {
    renderAt(DATA);
    expect(await screen.findByRole("button", { name: "Import" })).toBeDisabled();
    await choose();
    expect(screen.getByRole("button", { name: "Import" })).toBeEnabled();
  });

  it("refuses a file over 1 GiB before uploading it", async () => {
    renderAt(DATA);
    const big = zip();
    Object.defineProperty(big, "size", { value: 2 ** 30 + 1 });
    await upload(big);
    expect(screen.getByRole("alert")).toHaveTextContent(
      "The file is over 1 GiB, the upload limit.",
    );
  });

  it("uploads the zip, follows the import and shows its report", async () => {
    let type: string | null = null;
    let csrf: string | null = null;
    let polls = 0;
    server.use(
      http.post("/api/imports", ({ request }) => {
        type = request.headers.get("Content-Type");
        csrf = request.headers.get("X-Cassetta-CSRF");
        return HttpResponse.json(importJob(), {
          status: 202,
          headers: { Location: "/api/imports/7" },
        });
      }),
      http.get("/api/imports/7", () => {
        polls++;
        if (polls < 2)
          return HttpResponse.json(importJob({ status: "running", total: 3, listens: 1 }));
        return HttpResponse.json(
          importJob({
            status: "ok",
            total: 3,
            listens: 3,
            inserted: 2,
            duplicates: 0,
            rejected: { ...importJob().rejected, missingMsid: 1 },
            finishedAt: "2026-12-12T10:01:00Z",
          }),
        );
      }),
    );
    renderAt(
      DATA,
      <>
        <AppRoutes />
        <Where />
      </>,
    );
    await upload();
    await waitFor(() => {
      expect(screen.getByRole("status", { name: "address" }).textContent).toBe(
        "/settings/data?job=7",
      );
    });
    const report = await screen.findByRole(
      "region",
      { name: "Import finished" },
      { timeout: 3000 },
    );
    expect(within(report).getByText("2")).toBeInTheDocument();
    expect(report).toHaveTextContent("New listens2");
    expect(report).toHaveTextContent("Already stored0");
    expect(report).toHaveTextContent("No recording MSID1");
    expect(within(report).getByRole("link", { name: "See the overview" })).toHaveAttribute(
      "href",
      "/",
    );
    expect(type).toBe("application/zip");
    expect(csrf).toBe("1");
  });

  it("shows how far a running import is", async () => {
    server.use(
      http.get("/api/imports/7", () =>
        HttpResponse.json(importJob({ status: "running", total: 400, listens: 100 })),
      ),
    );
    renderAt("/settings/data?job=7");
    const bar = await screen.findByRole("progressbar", { name: "Import progress" });
    expect(bar).toHaveAttribute("aria-valuenow", "25");
    expect(screen.getByText("100 of 400 listens")).toBeInTheDocument();
  });

  it("explains a failed import", async () => {
    server.use(
      http.get("/api/imports/7", () =>
        HttpResponse.json(
          importJob({
            status: "failed",
            error: "tooManyMalformed",
            finishedAt: "2026-12-12T10:01:00Z",
          }),
        ),
      ),
    );
    renderAt("/settings/data?job=7");
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "More than 1,000 lines are malformed; nothing was imported.",
    );
  });

  it("says an import id that doesn't exist is not found", async () => {
    server.use(http.get("/api/imports/99", () => problem(404)));
    renderAt("/settings/data?job=99");
    expect(await screen.findByRole("alert")).toHaveTextContent("Not found");
  });

  it.each([
    [problem(400, {}, { errors: [{ path: "", rule: "zip" }] }), "This isn't a zip archive."],
    [
      problem(400, {}, { errors: [{ path: "", rule: "archive" }] }),
      "The zip is damaged, truncated or unsupported.",
    ],
    [
      problem(400, {}, { errors: [{ path: "", rule: "export" }] }),
      "This zip isn't a ListenBrainz export",
    ],
    [problem(400, {}, { errors: [{ path: "", rule: "read" }] }), "The upload broke off."],
    [problem(413), "The file is over 1 GiB, the upload limit."],
    [problem(415), "This isn't a zip archive."],
    [conflict("job-running"), "Another upload or job is running. Try again when it ends."],
    [conflict("setup-required"), "Cassetta has no ListenBrainz account yet."],
    [
      conflict("account-changed"),
      "The ListenBrainz account changed during the upload. Upload the export again.",
    ],
    [problem(409), "Something went wrong"],
    [problem(429, { "Retry-After": "600" }), "Too many uploads. Try again in 10 minutes."],
    [problem(500), "req-500"],
  ])("explains a refused upload (%#)", async (response, text) => {
    server.use(http.post("/api/imports", () => response));
    renderAt(DATA);
    await upload();
    expect(await screen.findByRole("alert")).toHaveTextContent(text);
  });

  it("links to the setup when it isn't done", async () => {
    server.use(http.post("/api/imports", () => conflict("setup-required")));
    renderAt(DATA);
    await upload();
    const alert = within(await screen.findByRole("alert"));
    expect(alert.getByRole("link", { name: "Finish the setup" })).toHaveAttribute("href", "/setup");
  });

  // The upload is no query or mutation (XMLHttpRequest), so its 401 needs the same handling as theirs.
  it("goes to Sign in, to come back, when the session has ended (401)", async () => {
    server.use(http.post("/api/imports", () => sessionEnded()));
    const { client } = renderAt(
      DATA,
      <>
        <AppRoutes />
        <Where />
      </>,
    );
    await choose();
    client.setQueryData(["stats", "probe"], "the admin's");
    await userEvent.click(screen.getByRole("button", { name: "Import" }));
    const tab = await screen.findByRole("region", { name: "Sign in" });
    expect(within(tab).getByLabelText("Password")).toBeInTheDocument();
    expect(screen.getByRole("status", { name: "address" }).textContent).toBe(
      "/settings/sign-in?next=%2Fsettings%2Fdata",
    );
    expect(screen.queryByText(/Something went wrong/)).toBeNull();
    expect(client.getQueryData(["stats", "probe"])).toBeUndefined();
  });

  it("asks before importing another user's export, then imports it", async () => {
    const urls: string[] = [];
    server.use(
      http.post("/api/imports", ({ request }) => {
        urls.push(new URL(request.url).search);
        if (urls.length === 1)
          return problem(
            400,
            {},
            {
              type: "https://github.com/tilnp/cassetta/blob/main/docs/api/problems.md#username-mismatch",
              errors: [{ path: "confirmUsernameMismatch", rule: "usernameMismatch" }],
            },
          );
        return HttpResponse.json(importJob(), { status: 202 });
      }),
      http.get("/api/imports/7", () => HttpResponse.json(importJob({ status: "running" }))),
    );
    renderAt(DATA);
    await upload();
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "This export is of another ListenBrainz user than the account's.",
    );
    await userEvent.click(screen.getByRole("button", { name: "Import it anyway" }));
    expect(await screen.findByText(/Reading the export/)).toBeInTheDocument();
    expect(urls).toEqual(["", "?confirmUsernameMismatch=true"]);
  });
});

describe("ImportSection: leaving during an upload (review finding 2)", () => {
  it("cancels the upload, so its end doesn't pull the admin back", async () => {
    useSession("admin");
    useSetup(true);
    useSettings();
    useSyncs();
    useTotals();
    let finish: (() => void) | undefined;
    let aborted = false;
    server.use(
      http.post("/api/imports", ({ request }) => {
        request.signal.addEventListener("abort", () => {
          aborted = true;
        });
        return new Promise<Response>((resolve) => {
          finish = () => {
            resolve(HttpResponse.json(importJob(), { status: 202 }));
          };
        });
      }),
    );
    renderAt(DATA);
    await upload();
    await screen.findByRole("progressbar", { name: "Upload progress" });
    await userEvent.click(screen.getByRole("link", { name: "Home" }));
    expect(await screen.findByRole("heading", { level: 1, name: "Overview" })).toBeInTheDocument();
    finish?.();
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.getByRole("heading", { level: 1, name: "Overview" })).toBeInTheDocument();
    expect(aborted).toBe(true);
  });

  // A link is pressed on purpose; a letter can be typed for another window.
  it("isn't what a keyboard shortcut does", async () => {
    useSession("admin");
    useSetup(true);
    useSettings();
    useSyncs();
    let aborted = false;
    server.use(
      http.post("/api/imports", ({ request }) => {
        request.signal.addEventListener("abort", () => {
          aborted = true;
        });
        return new Promise<Response>(() => undefined);
      }),
    );
    renderAt(DATA);
    await shortcutsAre("on");
    await upload();
    await screen.findByRole("progressbar", { name: "Upload progress" });
    for (const id of ["page.overview", "page.about", "settings.previous"] as const)
      expect(press(id, {}, document.body)).toBe(true);
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.getByRole("progressbar", { name: "Upload progress" })).toBeInTheDocument();
    expect(aborted).toBe(false);
    await userEvent.click(screen.getByRole("button", { name: "Cancel" }));
    await waitFor(() => {
      expect(press("page.about", {}, document.body)).toBe(false);
    });
  });
});
