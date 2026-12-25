import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";

import {
  problem,
  useRestore,
  useSession,
  useSettings,
  useSetup,
  useSyncs,
} from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";

const DATA = "/settings/data";

// jsdom downloads nothing: what the page would open is recorded.
function recordDownloads() {
  const opened: string[] = [];
  vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (
    this: HTMLAnchorElement,
  ) {
    opened.push(`${this.getAttribute("href") ?? ""} ${String(this.hasAttribute("download"))}`);
  });
  return opened;
}

const button = () => screen.findByRole("button", { name: "Download a backup" });

describe("BackupSection (Settings › Data)", () => {
  beforeEach(() => {
    useSession("admin");
    useSetup(true);
    useSettings();
    useSyncs();
    useRestore();
  });
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("asks whether a backup can be made, then lets the browser download it", async () => {
    const opened = recordDownloads();
    server.use(http.head("/api/backup", () => new HttpResponse(null, { status: 200 })));
    renderAt(DATA);
    await userEvent.click(await button());
    expect(await screen.findByText(/The download has started/)).toBeInTheDocument();
    expect(opened).toEqual(["/api/backup true"]);
  });

  it.each([
    ["another download runs", problem(409), "Another backup is being downloaded."],
    ["the server fails", problem(503), "Something went wrong."],
    ["the server can't be reached", HttpResponse.error(), "Can't reach Cassetta."],
  ])("says why there is none: %s", async (_, response, text) => {
    const opened = recordDownloads();
    server.use(http.head("/api/backup", () => response));
    renderAt(DATA);
    await userEvent.click(await button());
    expect(await screen.findByRole("alert")).toHaveTextContent(text);
    expect(opened).toEqual([]);
  });

  it("names the setup when there is nothing to back up yet", async () => {
    useSetup(false);
    recordDownloads();
    server.use(http.head("/api/backup", () => problem(409)));
    renderAt(DATA);
    await userEvent.click(await button());
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Cassetta has no ListenBrainz account yet.",
    );
  });

  it("leads to the sign-in when the session has ended", async () => {
    const opened = recordDownloads();
    server.use(
      http.head("/api/backup", () => {
        useSession("guest");
        return problem(401);
      }),
    );
    renderAt(DATA);
    await userEvent.click(await button());
    expect(await screen.findByRole("region", { name: "Sign in" })).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.queryByRole("button", { name: "Download a backup" })).toBeNull();
    });
    expect(opened).toEqual([]);
  });
});
