import { onlineManager, QueryClientProvider, useMutation, useQuery } from "@tanstack/react-query";
import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { QueryView } from "../components/ViewState";
import { NetworkError } from "./errors";
import { createQueryClient } from "./query";

// Without a connection TanStack Query would hold a request back until the browser says it is online again: a view would
// load forever, and a full sync would start minutes after its click. A server on this machine or in the local
// network may answer all the same.
describe("while the browser says it is offline", () => {
  let reachable: boolean;
  const answer = () =>
    reachable ? Promise.resolve("answered") : Promise.reject(new NetworkError());

  function Probe() {
    const query = useQuery({ queryKey: ["probe"], queryFn: answer });
    const save = useMutation({ mutationFn: answer });
    return (
      <>
        <QueryView query={query} label="Loading" skeleton={<p>skeleton</p>}>
          {(data) => <p>view: {data}</p>}
        </QueryView>
        <button
          type="button"
          onClick={() => {
            save.mutate();
          }}
        >
          Save
        </button>
        <p>save: {save.status}</p>
      </>
    );
  }

  function renderProbe() {
    render(
      <QueryClientProvider client={createQueryClient({ queries: { retry: false } })}>
        <Probe />
      </QueryClientProvider>,
    );
  }

  beforeEach(() => {
    reachable = false;
    onlineManager.setOnline(false);
  });
  afterEach(() => {
    onlineManager.setOnline(true);
  });

  it("a view says Cassetta can't be reached, and loads on the reconnect", async () => {
    renderProbe();
    expect(await screen.findByRole("alert")).toHaveTextContent("Can't reach Cassetta");
    reachable = true;
    act(() => {
      onlineManager.setOnline(true);
    });
    expect(await screen.findByText("view: answered")).toBeInTheDocument();
  });

  it("a form fails at once and isn't sent later", async () => {
    renderProbe();
    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("save: error")).toBeInTheDocument();
  });

  it("a server that answers all the same is used", async () => {
    reachable = true;
    renderProbe();
    expect(await screen.findByText("view: answered")).toBeInTheDocument();
  });
});
