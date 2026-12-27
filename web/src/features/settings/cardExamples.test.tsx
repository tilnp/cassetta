import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { settings } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { server } from "../../test/server";
import { RewindCardsCard } from "./RewindCardsCard";
import { CARD_NAMES } from "./rewindCards";

const EXAMPLE = "Example with made-up numbers";
const BREAKDOWN = CARD_NAMES.breakdown;

const help = (card: string) => screen.getByRole("button", { name: `Help: ${card}` });

// examples are the cards of Rewind that are in the page.
const examples = () => document.querySelectorAll("[data-collage], [data-card]");

// requests records what the page asks the server for from now on.
function requests() {
  const asked: string[] = [];
  const record = ({ request }: { request: Request }) => asked.push(request.url);
  server.events.on("request:start", record);
  onTestFinished(() => {
    server.events.removeListener("request:start", record);
  });
  return asked;
}

describe("the examples of Rewind's cards", () => {
  it.each(Object.values(CARD_NAMES))(
    "has the one of %s in the page only while its help is open",
    async (card) => {
      const asked = requests();
      renderAt("/settings/rewind", <RewindCardsCard settings={settings()} />, "admin");
      expect(examples()).toHaveLength(0);

      await userEvent.click(help(card));
      const dialog = within(screen.getByRole("dialog", { name: card }));
      const example = within(dialog.getByRole("figure", { name: EXAMPLE }));
      // The card is the row's; the breakdown is there as each period has it.
      const titles = example.getAllByRole("region").map((r) => within(r).getByRole("heading"));
      expect(titles.map((t) => t.textContent)).toEqual(
        card === BREAKDOWN ? ["Plays by day", "Plays by month", "Plays by year"] : [card],
      );
      const ids = [...document.querySelectorAll("[id]")].map((el) => el.id);
      expect(new Set(ids).size).toBe(ids.length);
      expect(document.querySelector("dialog img")).toBeNull();

      await userEvent.click(dialog.getByRole("button", { name: "Close" }));
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(examples()).toHaveLength(0);
      expect(help(card)).toHaveFocus();
      expect(asked).toEqual([]);
    },
  );

  // No switch of the guest access changes it, so the row's status doesn't say it.
  it("says that only the admin sees which track a milestone was", async () => {
    renderAt("/settings/rewind", <RewindCardsCard settings={settings()} />, "admin");
    await userEvent.click(help("Your milestones"));
    expect(screen.getByRole("dialog")).toHaveTextContent("Only you see which track it was.");
  });

  it("can't be opened while the settings load", () => {
    renderAt("/settings/rewind", <RewindCardsCard />, "admin");
    // The card is put in anew when they are there, which would close an open help.
    const buttons = screen.getAllByRole("button", { name: /^Help: / });
    expect(buttons).toHaveLength(Object.keys(CARD_NAMES).length);
    for (const button of buttons) expect(button).toBeDisabled();
  });
});
