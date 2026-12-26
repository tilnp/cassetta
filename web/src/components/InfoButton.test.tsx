import { act, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { InfoButton } from "./InfoButton";

const show = () => {
  render(
    <>
      <InfoButton label="About this">Something to know.</InfoButton>
      <button type="button">Beside it</button>
    </>,
  );
  return screen.getByRole("button", { name: "About this" });
};
const text = () => screen.queryByText("Something to know.");

describe("InfoButton", () => {
  it("opens and closes with a click, and is announced", async () => {
    const button = show();
    expect(button).toHaveAttribute("aria-expanded", "false");
    expect(text()).toBeNull();
    await userEvent.click(button);
    expect(button).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByRole("status")).toHaveTextContent("Something to know.");
    await userEvent.click(button);
    expect(button).toHaveAttribute("aria-expanded", "false");
    expect(text()).toBeNull();
  });

  it("opens with the keyboard; Esc closes it and keeps the focus", async () => {
    const button = show();
    await userEvent.tab();
    expect(button).toHaveFocus();
    expect(text()).toBeNull();
    await userEvent.keyboard("{Enter}");
    expect(text()).toBeVisible();
    await userEvent.keyboard("{Escape}");
    expect(text()).toBeNull();
    expect(button).toHaveFocus();
    await userEvent.keyboard(" ");
    expect(text()).toBeVisible();
    await userEvent.tab();
    expect(text()).toBeNull();
  });

  it("shows while a mouse is on it or on its text; a click keeps it open", async () => {
    const user = userEvent.setup(); // one mouse, which leaves where it was
    const button = show();
    await user.hover(button);
    expect(text()).toBeVisible();
    // user-event doesn't say where the mouse goes; the browsers do (rewind.spec.ts).
    fireEvent.pointerOut(button, { relatedTarget: screen.getByText("Something to know.") });
    expect(text()).toBeVisible();
    await user.hover(screen.getByRole("button", { name: "Beside it" }));
    expect(text()).toBeNull();
    await user.click(button);
    await user.hover(screen.getByRole("button", { name: "Beside it" }));
    expect(text()).toBeVisible();
    await user.click(document.body);
    expect(text()).toBeNull();
  });

  it("closes with Esc while only the mouse is on it", async () => {
    await userEvent.hover(show());
    await userEvent.keyboard("{Escape}");
    expect(text()).toBeNull();
  });

  it("opens with one tap: a finger that arrives isn't a mouse that hovers", async () => {
    const button = show();
    fireEvent.pointerEnter(button, { pointerType: "touch" });
    expect(text()).toBeNull();
    await userEvent.pointer({ keys: "[TouchA]", target: button });
    expect(text()).toBeVisible();
    await userEvent.pointer({ keys: "[TouchA]", target: button });
    expect(text()).toBeNull();
  });

  // A press on what can't have the focus gives it to the nearest element around it that can: the page's <main> (AppShell).
  it("stays open for a tap on its text", async () => {
    render(
      <main tabIndex={-1}>
        <InfoButton label="About this">Something to know.</InfoButton>
      </main>,
    );
    const user = userEvent.setup();
    await user.pointer({ keys: "[TouchA]", target: screen.getByRole("button") });
    await user.pointer({ keys: "[TouchA]", target: screen.getByText("Something to know.") });
    expect(text()).toBeVisible();
    await user.pointer({ keys: "[TouchA]", target: screen.getByRole("main") });
    expect(text()).toBeNull();
  });

  it("closes with its button after a press on its text, where a press gives a button no focus (Safari)", () => {
    render(
      <main tabIndex={-1}>
        <InfoButton label="About this">Something to know.</InfoButton>
      </main>,
    );
    const press = (on: Element) => {
      fireEvent.pointerDown(on);
      act(() => {
        on.parentElement?.closest<HTMLElement>("[tabindex]")?.focus();
      });
      fireEvent.click(on);
    };
    const button = screen.getByRole("button");
    press(button);
    press(screen.getByText("Something to know."));
    expect(text()).toBeVisible();
    press(button);
    expect(text()).toBeNull();
  });
});
