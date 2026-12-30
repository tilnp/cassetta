import { act, cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { useSession, useSetup } from "../../test/handlers";
import { renderAt } from "../../test/render";
import { AUTOMATIC } from "../../theme/builtin";
import type { OwnTheme } from "../../theme/own";
import { chooseHere, readAgain, saveHere } from "../../theme/page";
import { CHOICE_KEY, SCHEME_KEY } from "../../theme/stored";

// Settings › Appearance for a guest (docs/design.md, Settings; ADR-0035): their theme is their browser's.
const sunset: OwnTheme = {
  id: "00112233aabbccdd",
  name: "Sunset",
  colors: {
    background: "#101010",
    surface: "#202020",
    border: "#303030",
    text: "#f0f0f0",
    mutedText: "#b0b0b0",
    accent: "#ff9050",
  },
};
const root = document.documentElement;
const background = () => root.style.getPropertyValue("--color-bg");

beforeEach(() => {
  localStorage.clear();
  readAgain();
  useSetup(true);
  useSession("guest");
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  localStorage.clear();
  readAgain();
});

const themes = () => screen.findByRole("radiogroup", { name: "Theme" });

describe("a guest's themes", () => {
  it("lists Automatic, the built-in themes and one's own, in one group", async () => {
    saveHere(sunset);
    chooseHere(AUTOMATIC);
    renderAt("/settings/appearance");
    const radios = within(await themes()).getAllByRole("radio");
    expect(radios.map((r) => r.closest("label")?.textContent)).toEqual([
      "Automatic (system)",
      "Default light",
      "Default dark",
      "Midnight",
      "Violet",
      "Moss",
      "Rose",
      "Graphite",
      "Sand",
      "Mint",
      "High contrast light",
      "High contrast dark",
      "Sunset",
    ]);
    expect(radios[0]).toBeChecked();
    expect(new Set(radios.map((r) => r.getAttribute("name"))).size).toBe(1);
    expect(screen.queryByRole("radio", { name: /^(System|Light|Dark)$/ })).toBeNull(); // the switch of 0.6
  });

  it("changes the page at once, keeps the choice, and hands back to the system", async () => {
    renderAt("/settings/appearance");
    const group = within(await themes());
    await userEvent.click(group.getByRole("radio", { name: "Default dark" }));
    expect(root).toHaveAttribute("data-scheme", "dark");
    expect(localStorage.getItem(CHOICE_KEY)).toBe("default-dark");
    await userEvent.click(group.getByRole("radio", { name: "Moss" }));
    expect(group.getByRole("radio", { name: "Moss" })).toBeChecked();
    expect(background()).toBe("#0e140c");
    await userEvent.click(group.getByRole("radio", { name: "Automatic (system)" }));
    expect(root).not.toHaveAttribute("data-scheme");
    expect(localStorage.getItem(CHOICE_KEY)).toBe(AUTOMATIC);
  });

  it("takes the arrow keys", async () => {
    renderAt("/settings/appearance");
    const group = within(await themes());
    group.getByRole("radio", { name: "Automatic (system)" }).focus();
    const light = group.getByRole("radio", { name: "Default light" });
    await userEvent.keyboard("{ArrowDown}");
    expect(light).toBeChecked();
    expect(light).toHaveFocus();
    expect(root).toHaveAttribute("data-scheme", "light");
  });

  it("shows the choice made before there were themes", async () => {
    localStorage.setItem(SCHEME_KEY, "light");
    readAgain();
    renderAt("/settings/appearance");
    expect(within(await themes()).getByRole("radio", { name: "Default light" })).toBeChecked();
  });

  it("follows a choice made in another tab", async () => {
    renderAt("/settings/appearance");
    const group = within(await themes());
    localStorage.setItem(CHOICE_KEY, "moss");
    act(readAgain);
    await waitFor(() => {
      expect(group.getByRole("radio", { name: "Moss" })).toBeChecked();
    });
  });

  it("says that they are kept in this browser only, or not at all", async () => {
    renderAt("/settings/appearance");
    const group = within(await themes());
    expect(screen.getByText(/are kept in this browser only\.$/)).toBeInTheDocument();
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new DOMException("refused");
    });
    await userEvent.click(group.getByRole("radio", { name: "Moss" }));
    expect(group.getByRole("radio", { name: "Moss" })).toBeChecked();
    expect(background()).toBe("#0e140c");
    expect(screen.getByText(/last until you leave the page\.$/)).toBeInTheDocument();
  });
});
