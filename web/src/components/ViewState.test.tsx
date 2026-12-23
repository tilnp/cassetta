import { useQuery } from "@tanstack/react-query";
import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { ApiError, NetworkError } from "../api/errors";
import { failRefetch, renderAt } from "../test/render";
import { EmptyState, ErrorView, IdleState, QueryView } from "./ViewState";

const problem = (status: number) => ({
  type: "about:blank",
  title: "t",
  status,
  requestId: "req-42",
});

describe("ErrorView", () => {
  it("shows the admin an error with the request id and a retry action", async () => {
    const retry = vi.fn();
    renderAt(
      "/",
      <ErrorView error={new ApiError(500, problem(500), undefined)} onRetry={retry} />,
      "admin",
    );
    expect(screen.getByRole("alert")).toHaveTextContent("Something went wrong");
    expect(screen.getByRole("alert")).toHaveTextContent("Request id: req-42");
    await userEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(retry).toHaveBeenCalledOnce();
  });

  it("shows a guest the generic message alone, without the request id", () => {
    renderAt("/", <ErrorView error={new ApiError(500, problem(500), undefined)} />, "guest");
    expect(screen.getByRole("alert")).toHaveTextContent("Something went wrong");
    expect(screen.getByRole("alert")).not.toHaveTextContent("req-42");
    expect(screen.getByRole("alert")).not.toHaveTextContent("Request id");
  });

  it("leaves the request id out while the session isn't known", () => {
    renderAt("/", <ErrorView error={new ApiError(500, problem(500), undefined)} />);
    expect(screen.getByRole("alert")).not.toHaveTextContent("req-42");
  });

  it("shows when to try again after a 429", () => {
    renderAt("/", <ErrorView error={new ApiError(429, problem(429), 30)} />);
    expect(screen.getByText("Too many requests")).toBeInTheDocument();
    expect(screen.getByText("Try again in 30 seconds.")).toBeInTheDocument();
  });

  it("shows not-found without a retry", () => {
    renderAt(
      "/",
      <ErrorView error={new ApiError(404, problem(404), undefined)} onRetry={vi.fn()} />,
    );
    expect(screen.getByRole("alert")).toHaveTextContent("Not found");
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("shows unauthorized with a sign-in link back to the page", () => {
    renderAt(
      "/settings?job=3#data",
      <ErrorView error={new ApiError(401, problem(401), undefined)} />,
    );
    expect(screen.getByRole("alert")).toHaveTextContent("Sign in to see this page");
    expect(screen.getByRole("link", { name: "Sign in" })).toHaveAttribute(
      "href",
      "/login?next=%2Fsettings%3Fjob%3D3%23data",
    );
  });

  it("shows offline with a retry action", async () => {
    const retry = vi.fn();
    renderAt("/", <ErrorView error={new NetworkError()} onRetry={retry} />);
    expect(screen.getByRole("alert")).toHaveTextContent("Can't reach Cassetta");
    await userEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(retry).toHaveBeenCalledOnce();
  });

  it("shows busy with a retry action", () => {
    renderAt(
      "/",
      <ErrorView error={new ApiError(409, problem(409), undefined)} onRetry={vi.fn()} />,
    );
    expect(screen.getByRole("alert")).toHaveTextContent("Another job is running");
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });
});

describe("IdleState and EmptyState", () => {
  it("idle says what starts the view", () => {
    renderAt("/", <IdleState>Choose a file to start.</IdleState>);
    expect(screen.getByText("Choose a file to start.")).toBeInTheDocument();
  });
  it("empty shows its title, message and action", () => {
    renderAt(
      "/",
      <EmptyState title="No listens yet" action={<a href="/import">Import</a>}>
        Import an export.
      </EmptyState>,
    );
    expect(screen.getByRole("heading", { name: "No listens yet" })).toBeInTheDocument();
    expect(screen.getByText("Import an export.")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Import" })).toBeInTheDocument();
  });
});

function Harness({ fn, empty }: { fn: () => Promise<string[]>; empty?: boolean }) {
  const query = useQuery({ queryKey: ["harness"], queryFn: fn });
  return (
    <QueryView
      query={query}
      label="the list"
      skeleton={<p>skeleton</p>}
      isEmpty={empty ? (d) => d.length === 0 : undefined}
      empty={<EmptyState title="Nothing here" />}
    >
      {(data) => <p>items: {data.join(",")}</p>}
    </QueryView>
  );
}

describe("QueryView", () => {
  it("renders the skeleton, busy and announced, while loading", () => {
    renderAt("/", <Harness fn={() => new Promise(() => undefined)} />);
    expect(screen.getByText("skeleton")).toBeInTheDocument();
    expect(screen.getByRole("status")).toHaveTextContent("Loading the list");
    expect(screen.getByText("skeleton").closest("[aria-busy]")).toHaveAttribute(
      "aria-busy",
      "true",
    );
  });
  it("renders the data on success", async () => {
    renderAt("/", <Harness fn={() => Promise.resolve(["a", "b"])} />);
    expect(await screen.findByText("items: a,b")).toBeInTheDocument();
  });
  it("renders the empty state for empty data", async () => {
    renderAt("/", <Harness fn={() => Promise.resolve([])} empty />);
    expect(await screen.findByRole("heading", { name: "Nothing here" })).toBeInTheDocument();
  });
  it("renders the error state and retries", async () => {
    const fn = vi
      .fn<() => Promise<string[]>>()
      .mockRejectedValueOnce(new ApiError(503, problem(503), undefined))
      .mockResolvedValueOnce(["ok"]);
    renderAt("/", <Harness fn={fn} />, "admin");
    expect(await screen.findByRole("alert")).toHaveTextContent("req-42");
    await userEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByText("items: ok")).toBeInTheDocument();
  });
  it("keeps the data when asking again fails", async () => {
    const fn = vi
      .fn<() => Promise<string[]>>()
      .mockResolvedValueOnce(["a"])
      .mockRejectedValueOnce(new ApiError(503, problem(503), undefined));
    const { client } = renderAt("/", <Harness fn={fn} />);
    expect(await screen.findByText("items: a")).toBeInTheDocument();
    await failRefetch(client, ["harness"]);
    expect(screen.getByText("items: a")).toBeInTheDocument();
    expect(screen.queryByRole("alert")).toBeNull();
  });
});
