import { createEvent, fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { HelpButton } from "./HelpButton";

// A form around the button, as on the settings page: help neither submits it nor lies in it.
function show() {
  const submitted = vi.fn();
  render(
    <form onSubmit={submitted} aria-label="Settings">
      <HelpButton about="Single days">Plays per day.</HelpButton>
    </form>,
  );
  return { submitted, button: screen.getByRole("button", { name: "Help: Single days" }) };
}
const dialog = () => screen.queryByRole("dialog", { name: "Single days" });

describe("HelpButton", () => {
  it("opens a modal that explains what the button is beside, outside the form", async () => {
    const { submitted, button } = show();
    expect(button).toHaveAttribute("aria-haspopup", "dialog");
    expect(dialog()).toBeNull();
    await userEvent.click(button);
    expect(dialog()).toHaveTextContent("Plays per day.");
    expect(screen.getByRole("form")).not.toContainElement(dialog());
    expect(submitted).not.toHaveBeenCalled();
  });

  it("closes with its button and gives the focus back", async () => {
    const { submitted, button } = show();
    await userEvent.click(button);
    await userEvent.click(
      within(screen.getByRole("dialog")).getByRole("button", { name: "Close" }),
    );
    expect(dialog()).toBeNull();
    expect(button).toHaveFocus();
    expect(submitted).not.toHaveBeenCalled();
  });

  it.each(["{Enter}", " "])("opens with the key %j; Esc closes it", async (key) => {
    const { submitted, button } = show();
    await userEvent.tab();
    expect(button).toHaveFocus();
    await userEvent.keyboard(key);
    const open = screen.getByRole("dialog");
    // The browser turns Esc into the dialog's cancel; jsdom doesn't.
    const cancel = createEvent("cancel", open, { cancelable: true });
    fireEvent(open, cancel);
    expect(dialog()).toBeNull();
    expect(button).toHaveFocus();
    expect(submitted).not.toHaveBeenCalled();
  });
});
