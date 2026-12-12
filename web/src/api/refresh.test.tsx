import { useQuery } from "@tanstack/react-query";
import { screen } from "@testing-library/react";
import { http, HttpResponse } from "msw";

import { importJob, syncRun } from "../test/handlers";
import { renderAt } from "../test/render";
import { server } from "../test/server";
import { useImportJob } from "./imports";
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
