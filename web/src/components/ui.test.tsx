import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";

import { ApiError } from "../api/errors";
import { renderAt } from "../test/render";
import { BarsIcon } from "./icons";
import { Button, ButtonLink } from "./ui";
import { EmptyState, ErrorView } from "./ViewState";

describe("components (docs/design.md)", () => {
  it("a button is type=button unless told otherwise", () => {
    render(<Button variant="danger">Remove</Button>);
    expect(screen.getByRole("button", { name: "Remove" })).toHaveAttribute("type", "button");
  });

  it("a link styled as a button stays a link", () => {
    render(
      <MemoryRouter>
        <ButtonLink to="/import" variant="primary">
          Import an export
        </ButtonLink>
      </MemoryRouter>,
    );
    expect(screen.getByRole("link", { name: "Import an export" })).toHaveAttribute(
      "href",
      "/import",
    );
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("an empty state's icon is decorative", () => {
    render(<EmptyState title="Nothing to show yet" icon={<BarsIcon />} />);
    const heading = screen.getByRole("heading", { name: "Nothing to show yet" });
    expect(heading.parentElement?.querySelector("svg")).toHaveAttribute("aria-hidden", "true");
  });

  it("an error shows its request id as code, so it can be copied whole", () => {
    const error = new ApiError(
      500,
      { type: "about:blank", title: "Internal Server Error", status: 500, requestId: "req-7" },
      undefined,
    );
    renderAt("/", <ErrorView error={error} />, "admin");
    const code = screen.getByText("req-7");
    expect(code.tagName).toBe("CODE");
  });
});
