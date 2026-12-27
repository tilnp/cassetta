import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { settings } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { RewindCardsCard } from "./RewindCardsCard";

const EXAMPLE = "Example with made-up numbers";

const help = (card: string) => screen.getByRole("button", { name: `Help: ${card}` });

// examples are the cards of Rewind that are in the page.
const examples = () => document.querySelectorAll("[data-collage], [data-card]");

describe("the examples of Rewind's cards", () => {
  it.each(["Plays by day, month or year", "Listening clock", "Weekdays", "Top days"])(
    "has the one of %s in the page only while its help is open",
    async (card) => {
      renderAt("/settings/rewind", <RewindCardsCard settings={settings()} />, "admin");
      expect(examples()).toHaveLength(0);
      await userEvent.click(help(card));
      const dialog = within(screen.getByRole("dialog", { name: card }));
      expect(dialog.getByRole("figure", { name: EXAMPLE })).toBeVisible();
      expect(examples()).not.toHaveLength(0);
      await userEvent.click(dialog.getByRole("button", { name: "Close" }));
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(examples()).toHaveLength(0);
      expect(help(card)).toHaveFocus();
    },
  );

  it("can't be opened while the settings load", () => {
    renderAt("/settings/rewind", <RewindCardsCard />, "admin");
    // The card is put in anew when they are there, which would close an open help.
    const buttons = screen.getAllByRole("button", { name: /^Help: / });
    for (const button of buttons) expect(button).toBeDisabled();
  });
});
