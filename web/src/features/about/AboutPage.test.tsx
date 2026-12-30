import { screen, waitFor, within } from "@testing-library/react";
import { http } from "msw";
import { useLocation } from "react-router";

import { AppRoutes } from "../../AppRoutes";
import { problem, useSession, useSetup, useSyncs } from "../../test/handlers";
import { setRoot } from "../../test/releaseNotes";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";

function Where() {
  const { pathname, search, hash } = useLocation();
  return <output aria-label="address">{pathname + search + hash}</output>;
}

function renderWithAddress(path: string) {
  return renderAt(
    path,
    <>
      <AppRoutes />
      <Where />
    </>,
  );
}

const address = () => screen.getByRole("status", { name: "address" }).textContent;

// docs/design.md (About): the app's name, version, a description, the repository and the license, for every viewer.
describe("AboutPage", () => {
  beforeEach(() => {
    useSetup(true);
    useSyncs();
  });
  afterEach(() => {
    setRoot({});
  });

  it.each(["admin", "guest"] as const)("tells the %s about the app", async (role) => {
    useSession(role);
    setRoot({ server: "1.4.2" });
    renderAt("/about");
    expect(await screen.findByRole("heading", { level: 1, name: "About" })).toBeInTheDocument();
    const info = screen.getByRole("region", { name: "Info" });
    expect(within(info).getByText("Cassetta")).toBeInTheDocument();
    expect(within(info).getByText("1.4.2")).toBeInTheDocument();
    expect(within(info).getByText(/listening statistics/i)).toBeInTheDocument();
    const repo = within(info).getByRole("link", { name: /github\.com\/tilnp\/cassetta/ });
    expect(repo).toHaveAttribute("href", "https://github.com/tilnp/cassetta");
    expect(repo).toHaveAttribute("rel", "noopener noreferrer");
    const license = within(info).getByRole("link", { name: "MIT" });
    expect(license).toHaveAttribute("href", "https://github.com/tilnp/cassetta/blob/main/LICENSE");
    expect(license).toHaveAttribute("rel", "noopener noreferrer");
    expect(document.title).toBe("About · Cassetta");
  });

  it.each(["admin", "guest"] as const)("tells the %s what is new in the version", async (role) => {
    useSession(role);
    const blocks = [{ list: [{ text: ["A thing."] }] }];
    setRoot({ server: "1.4.2", notes: { version: "1.4.2", blocks } });
    renderAt("/about");
    const section = await screen.findByRole("region", { name: "New in 1.4.2" });
    expect(within(section).getByRole("listitem")).toHaveTextContent("A thing.");
  });

  it("has only the app's card in a development build", () => {
    renderAt("/about");
    expect(within(screen.getByRole("main")).getAllByRole("region")).toHaveLength(1);
  });

  it("says dev without a version from the server", () => {
    useSession("guest");
    renderAt("/about");
    expect(within(screen.getByRole("region", { name: "Info" })).getByText("dev")).toBeVisible();
  });

  // Everything on it is in the page already: it waits for no answer, and shows while the server fails.
  it("shows without an answer from the server", () => {
    server.use(http.get("/api/*", () => new Promise<never>(() => undefined)));
    renderAt("/about");
    expect(screen.getByRole("region", { name: "Info" })).toBeInTheDocument();
  });

  it("shows while the server fails, and never asks for the settings", async () => {
    const asked: string[] = [];
    server.use(
      http.get("/api/*", ({ request }) => {
        asked.push(new URL(request.url).pathname);
        return problem(503);
      }),
    );
    renderAt("/about");
    await waitFor(() => {
      expect(asked).toContain("/api/session");
    });
    expect(screen.getByRole("region", { name: "Info" })).toBeInTheDocument();
    expect(asked).not.toContain("/api/settings");
  });

  // Where it was until 0.6.
  it.each(["admin", "guest"] as const)("is where Settings › Info leads the %s", async (role) => {
    useSession(role);
    renderWithAddress("/settings/info");
    expect(await screen.findByRole("heading", { level: 1, name: "About" })).toBeInTheDocument();
    expect(address()).toBe("/about");
  });

  // As Settings is: an admin who can't finish the setup can still say which version they have.
  it.each(["/about", "/about/", "/settings/info"])(
    "opens before the setup is done, at %s",
    async (path) => {
      useSession("admin");
      useSetup(false);
      const { client } = renderWithAddress(path);
      await waitFor(() => {
        expect(client.isFetching()).toBe(0);
      });
      expect(screen.getByRole("heading", { level: 1, name: "About" })).toBeInTheDocument();
      expect(address()).toMatch(/^\/about\/?$/);
    },
  );
});
