import { QueryClientProvider } from "@tanstack/react-query";
import { act, render } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import type { ReactNode } from "react";
import { MemoryRouter } from "react-router";

import type { Schemas } from "../api/client";
import { sessionKey } from "../api/session";
import { settingsKey, useSettings } from "../api/settings";
import { settings } from "./handlers";
import { testQueryClient } from "./render";
import { server } from "./server";

type Settings = Schemas["Settings"];

// renderStored shows a settings card as on its page: with the settings on the server, which were read before and are read again after a save.
// store changes them on the server, as a save does; elsewhere does so for another tab or device, and the page reads them again.
export function renderStored(
  card: (settings: Settings | undefined) => ReactNode,
  over: Partial<Settings> = {},
) {
  let stored = settings(over);
  server.use(http.get("/api/settings", () => HttpResponse.json(stored)));
  const client = testQueryClient();
  client.setQueryData(sessionKey, { role: "admin" });
  client.setQueryData(settingsKey, stored);
  function Page() {
    return card(useSettings().data);
  }
  render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={["/settings"]}>
        <Page />
      </MemoryRouter>
    </QueryClientProvider>,
  );
  const store = (change: Partial<Settings>) => {
    stored = { ...stored, ...change };
  };
  return {
    store,
    elsewhere: async (change: Partial<Settings>) => {
      store(change);
      await act(() => client.invalidateQueries({ queryKey: settingsKey }));
    },
  };
}
