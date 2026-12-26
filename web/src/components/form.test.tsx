import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { CheckboxField } from "./form";
import { HelpButton } from "./HelpButton";

describe("CheckboxField", () => {
  const show = () => {
    render(
      <CheckboxField
        label="Single days"
        hint="Plays per day."
        help={<HelpButton about="Single days">An explanation.</HelpButton>}
      />,
    );
    return screen.getByRole("checkbox", { name: "Single days" });
  };

  it("keeps its name and its description with a help button", () => {
    const box = show();
    expect(box).toHaveAccessibleName("Single days");
    expect(box).toHaveAccessibleDescription("Plays per day.");
  });

  it("isn't checked by a press on the help button", async () => {
    const box = show();
    await userEvent.click(screen.getByRole("button", { name: "Help: Single days" }));
    expect(screen.getByRole("dialog", { name: "Single days" })).toHaveTextContent(
      "An explanation.",
    );
    expect(box).not.toBeChecked();
  });
});
