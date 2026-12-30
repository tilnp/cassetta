import { render, screen } from "@testing-library/react";

import { useSession, useSetup } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { AddressWarning } from "./AddressWarning";

// jsdom's address is http://localhost:3000, where nothing leaves the computer.
it("at localhost, a line about Safari stands in for the warning", async () => {
  expect(window.location.hostname).toBe("localhost");
  useSession("guest");
  useSetup(false, { passwordNeeded: true, secureCookies: true });
  renderAt("/setup");
  await screen.findByLabelText("Setup code");
  expect(screen.getByText(/works in Chrome and Firefox, but not in Safari/)).toBeInTheDocument();
  expect(screen.queryByText(/encrypted/)).toBeNull();
});

// Who is signed in has a browser that keeps the cookie: nothing to say.
it("at localhost, says nothing to who is signed in", () => {
  const { container } = render(<AddressWarning secureCookies readable="the passwords" signedIn />);
  expect(container).toBeEmptyDOMElement();
});
