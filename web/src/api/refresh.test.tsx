import { onlineManager, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { act, render, screen } from "@testing-library/react";
import { http, HttpResponse } from "msw";

import { importJob, syncRun } from "../test/handlers";
import { renderAt, resetTab, showTab } from "../test/render";
import { server } from "../test/server";
import { NetworkError } from "./errors";
import { useImportJob } from "./imports";
import { createQueryClient } from "./query";
import { overviewRefresh } from "./refresh";
import { useSyncs } from "./syncs";

// A finished import or sync refetches the statistics, also when it ended before the first poll saw it running.
function StatsProbe() {
  const q = useQuery({
    queryKey: ["stats", "probe"],
    queryFn: () => fetch("/probe").then((r) => r.text()),
  });
  return <p>stats: {q.data}</p>;
}

function counter() {
  let n = 0;
  server.use(http.get("/probe", () => HttpResponse.text(String(++n))));
}

describe("statistics refresh", () => {
  it("follows an import that had already ended", async () => {
    counter();
    server.use(http.get("/api/imports/7", () => HttpResponse.json(importJob({ status: "ok" }))));
    function Import() {
      useImportJob(7, 10);
      return <StatsProbe />;
    }
    renderAt("/", <Import />);
    expect(await screen.findByText("stats: 2")).toBeInTheDocument();
  });

  it("follows a sync that ended between two polls, not the runs already ended", async () => {
    counter();
    let runs = [syncRun({ id: 1 })];
    server.use(http.get("/api/syncs", () => HttpResponse.json({ syncs: runs })));
    function Syncs() {
      const q = useSyncs(10);
      return (
        <>
          <StatsProbe />
          <button type="button" onClick={() => void q.refetch()}>
            refetch
          </button>
        </>
      );
    }
    renderAt("/", <Syncs />);
    expect(await screen.findByText("stats: 1")).toBeInTheDocument();
    runs = [syncRun({ id: 2 }), syncRun({ id: 1 })];
    screen.getByRole("button", { name: "refetch" }).click();
    expect(await screen.findByText("stats: 2")).toBeInTheDocument();
  });
});

// Question 47 (owner, 2026-12-20): the overview is asked again when the tab becomes visible and every 15 minutes while it
// is, never while it is hidden.
describe("the overview's refresh", () => {
  let asked: number;
  let reachable: boolean;
  const minutes = (n: number) => act(() => vi.advanceTimersByTimeAsync(n * 60_000));

  function Probe() {
    const q = useQuery({
      queryKey: ["stats", "probe"],
      queryFn: () => {
        asked++;
        return reachable ? Promise.resolve(asked) : Promise.reject(new NetworkError());
      },
      ...overviewRefresh,
    });
    return <p>asked: {q.data}</p>;
  }

  beforeEach(async () => {
    asked = 0;
    reachable = true;
    vi.useFakeTimers({ shouldAdvanceTime: true });
    render(
      <QueryClientProvider client={createQueryClient()}>
        <Probe />
      </QueryClientProvider>,
    );
    await screen.findByText("asked: 1");
  });
  afterEach(() => {
    vi.useRealTimers();
    onlineManager.setOnline(true);
    resetTab();
  });

  it("comes every 15 minutes while the tab is visible", async () => {
    await minutes(14);
    expect(asked).toBe(1);
    await minutes(1);
    expect(asked).toBe(2);
    await minutes(15);
    expect(asked).toBe(3);
  });

  it("comes at once when the tab becomes visible, however short it was hidden", async () => {
    showTab(false);
    expect(asked).toBe(1);
    showTab(true);
    expect(await screen.findByText("asked: 2")).toBeInTheDocument();
  });

  it("never comes while the tab is hidden, not on a reconnect either", async () => {
    showTab(false);
    await minutes(60);
    onlineManager.setOnline(false);
    onlineManager.setOnline(true);
    await minutes(1);
    expect(asked).toBe(1);
  });

  it("doesn't come on a reconnect in a hidden tab when the connection had gone while it was visible", async () => {
    onlineManager.setOnline(false);
    reachable = false;
    await minutes(15);
    const tried = asked;
    showTab(false);
    reachable = true;
    onlineManager.setOnline(true);
    await minutes(1);
    expect(asked).toBe(tried);
  });

  it("comes on a reconnect while the tab is visible", async () => {
    await minutes(5);
    onlineManager.setOnline(false);
    onlineManager.setOnline(true);
    expect(await screen.findByText("asked: 2")).toBeInTheDocument();
  });
});
