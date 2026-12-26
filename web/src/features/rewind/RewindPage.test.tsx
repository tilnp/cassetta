import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useLocation } from "react-router";

import { AppRoutes } from "../../AppRoutes";
import {
  problem,
  rewind,
  useRewind,
  useRewindPeriods,
  useSession,
  useSetup,
  useViewer,
} from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";
import { http, HttpResponse } from "msw";

function Where() {
  return <output aria-label="address">{useLocation().pathname}</output>;
}

function open(path: string) {
  return renderAt(
    path,
    <>
      <AppRoutes />
      <Where />
    </>,
  );
}

const address = () => screen.getByLabelText("address").textContent;

beforeEach(() => {
  useSession("admin");
  useSetup(true);
  useRewindPeriods();
  useRewind();
});

describe("the landing", () => {
  it("leads to the newest available year", async () => {
    open("/rewind");
    expect(await screen.findByRole("heading", { level: 1, name: "2025" })).toBeVisible();
    expect(address()).toBe("/rewind/2025");
    await waitFor(() => {
      expect(document.title).toBe("2025 · Rewind · Cassetta");
    });
  });

  it("leads a guest to the first kind that is open", async () => {
    useSession("guest");
    useRewindPeriods(["week", "all-time"]);
    open("/rewind");
    expect(await screen.findByRole("heading", { level: 1, name: "Week 49, 2026" })).toBeVisible();
    expect(address()).toBe("/rewind/2026-W49");
  });

  it("says so when nothing is open to guests", async () => {
    useSession("guest");
    useViewer({ rewind: [] });
    useRewindPeriods([]);
    open("/rewind");
    expect(await screen.findByRole("heading", { name: "Rewind isn't available" })).toBeVisible();
  });

  it("shows an error with a retry", async () => {
    server.use(http.get("/api/rewind", () => problem(500)));
    open("/rewind");
    expect(await screen.findByRole("alert")).toHaveTextContent("Something went wrong");
    expect(screen.getByRole("button", { name: "Try again" })).toBeVisible();
  });
});

describe("a period", () => {
  const never = () => new Promise<never>(() => undefined);
  const main = () => screen.findByRole("region", { name: "In numbers" });

  it("shows its cards", async () => {
    open("/rewind/2025");
    expect(await main()).toHaveTextContent("1,234");
    expect(screen.queryByText(/^Preview/)).toBeNull();
  });

  it.each(["/api/rewind", "/api/rewind/:period"])("loads as the collage (%s)", async (path) => {
    server.use(http.get(path, never));
    const { container } = open("/rewind/2025");
    expect(await screen.findByText("Loading Rewind")).toHaveAttribute("role", "status");
    expect(screen.getByRole("heading", { level: 1, name: "2025" })).toBeVisible();
    expect(container.querySelector("[data-card='main']")).toBeInTheDocument();
  });

  it.each(["/api/rewind", "/api/rewind/:period"])(
    "shows an error with a retry (%s)",
    async (path) => {
      server.use(http.get(path, () => problem(503)));
      open("/rewind/2025");
      expect(await screen.findByRole("alert")).toHaveTextContent("Something went wrong");
      server.resetHandlers();
      useSession("admin");
      useSetup(true);
      useRewindPeriods();
      useRewind();
      await userEvent.click(screen.getByRole("button", { name: "Try again" }));
      expect(await main()).toBeVisible();
    },
  );

  it("says when the server can't be reached", async () => {
    server.use(http.get("/api/rewind/:period", () => HttpResponse.error()));
    open("/rewind/2025");
    expect(await screen.findByRole("alert")).toHaveTextContent("Can't reach Cassetta");
  });

  it("says up to which day a year's preview runs", async () => {
    useRewindPeriods(undefined, {
      year: { to: "2026", preview: true, heard: ["2026"], upcoming: null },
    });
    useRewind({
      period: { ...rewind().period, address: "2026", preview: true, until: "2026-12-26" },
    });
    open("/rewind/2026");
    expect(await screen.findByText("Preview up to 26 Dec 2026, final on 1 January")).toBeVisible();
  });
});

describe("a period's address", () => {
  it.each(["2025-13", "2025-03-14", "nonsense"])("%s is no page", async (wrong) => {
    open(`/rewind/${wrong}`);
    expect(await screen.findByRole("heading", { level: 1, name: "Page not found" })).toBeVisible();
  });
});
