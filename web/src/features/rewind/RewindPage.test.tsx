import { screen, waitFor } from "@testing-library/react";
import { useLocation } from "react-router";

import { AppRoutes } from "../../AppRoutes";
import { problem, useRewindPeriods, useSession, useSetup, useViewer } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";
import { http } from "msw";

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

describe("a period's address", () => {
  it.each(["2025-13", "2025-03-14", "nonsense"])("%s is no page", async (wrong) => {
    open(`/rewind/${wrong}`);
    expect(await screen.findByRole("heading", { level: 1, name: "Page not found" })).toBeVisible();
  });
});
