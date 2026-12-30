import { act, renderHook } from "@testing-library/react";

import { AUTOMATIC } from "./builtin";
import type { Colors } from "./colors";
import { MAX_OWN, type OwnTheme } from "./own";
import {
  chooseHere,
  deleteHere,
  followThemes,
  readAgain,
  saveHere,
  setAdminLook,
  themesHere,
  useThemesHere,
} from "./page";
import { ADMIN_KEY, CHOICE_KEY, OWN_KEY } from "./stored";

const root = document.documentElement;
const background = () => root.style.getPropertyValue("--color-bg");
const colors: Colors = {
  background: "#101010",
  surface: "#202020",
  border: "#303030",
  text: "#f0f0f0",
  mutedText: "#b0b0b0",
  accent: "#80c0ff",
};
const own = (n: number): OwnTheme => ({
  id: n.toString(16).padStart(16, "0"),
  name: `Theme ${String(n)}`,
  colors,
});
const stored = (key: string) => JSON.parse(localStorage.getItem(key) ?? "null") as unknown;

afterEach(() => {
  vi.restoreAllMocks();
  localStorage.clear();
  readAgain();
});

describe("the themes of this browser", () => {
  it("draws the page with a choice, stores it and tells who shows it", () => {
    const { result } = renderHook(() => useThemesHere());
    expect(result.current).toMatchObject({ choice: AUTOMATIC, own: [], kept: true });
    act(() => {
      chooseHere("moss");
    });
    expect(result.current.choice).toBe("moss");
    expect(localStorage.getItem(CHOICE_KEY)).toBe("moss");
    expect(background()).toBe("#0e140c");
  });

  it("saves a theme and chooses it, changes it in its place, and deletes it for Automatic", () => {
    expect([saveHere(own(1)), saveHere(own(2))]).toEqual([true, true]);
    expect(stored(OWN_KEY)).toEqual([own(1), own(2)]);
    expect(localStorage.getItem(CHOICE_KEY)).toBe(own(2).id);
    expect(background()).toBe("#101010");

    const changed = { ...own(1), name: "Dusk", colors: { ...colors, background: "#000000" } };
    saveHere(changed);
    expect(themesHere().own).toEqual([changed, own(2)]);
    expect(background()).toBe("#000000");

    deleteHere(own(2).id); // not the chosen one
    expect(themesHere()).toMatchObject({ choice: changed.id, own: [changed] });
    deleteHere(changed.id);
    expect(themesHere()).toMatchObject({ choice: AUTOMATIC, own: [] });
    expect(background()).toBe("");
    expect([stored(OWN_KEY), localStorage.getItem(CHOICE_KEY)]).toEqual([[], AUTOMATIC]);
  });

  it("takes no theme more than it keeps, but still changes one", () => {
    for (let n = 1; n <= MAX_OWN; n++) expect(saveHere(own(n))).toBe(true);
    expect(saveHere(own(99))).toBe(false);
    expect(themesHere()).toMatchObject({ choice: own(MAX_OWN).id });
    expect(themesHere().own).toHaveLength(MAX_OWN);
    expect(saveHere({ ...own(1), name: "Dusk" })).toBe(true);
  });

  it("loses no theme another tab has stored in the meantime", () => {
    saveHere(own(1));
    localStorage.setItem(OWN_KEY, JSON.stringify([own(1), own(2)]));
    saveHere(own(3));
    expect(stored(OWN_KEY)).toEqual([own(1), own(2), own(3)]);
  });

  it("draws the admin's look over the choice, and the choice again without it", () => {
    chooseHere("moss");
    setAdminLook("sand");
    expect(background()).toBe("#fbf8e6");
    expect(stored(ADMIN_KEY)).toBe("sand");
    setAdminLook(colors);
    expect(background()).toBe("#101010");
    setAdminLook(undefined);
    expect(background()).toBe("#0e140c");
    expect(localStorage.getItem(ADMIN_KEY)).toBeNull();
  });

  it("follows another tab and a page that comes back, until it stops", () => {
    const stop = followThemes();
    localStorage.setItem(CHOICE_KEY, "moss");
    dispatchEvent(new StorageEvent("storage", { key: "another" }));
    expect(background()).toBe("");
    dispatchEvent(new StorageEvent("storage", { key: CHOICE_KEY }));
    expect(background()).toBe("#0e140c");

    localStorage.setItem(CHOICE_KEY, "midnight");
    dispatchEvent(new PageTransitionEvent("pageshow", { persisted: false }));
    expect(background()).toBe("#0e140c");
    dispatchEvent(new PageTransitionEvent("pageshow", { persisted: true }));
    expect(background()).toBe("#0a0f1a");

    localStorage.clear();
    dispatchEvent(new StorageEvent("storage", { key: null })); // another tab cleared it all
    expect(background()).toBe("");
    stop();
    localStorage.setItem(CHOICE_KEY, "moss");
    dispatchEvent(new StorageEvent("storage", { key: CHOICE_KEY }));
    expect(background()).toBe("");
  });

  it("works without storage until the page is left, and says so", () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new DOMException("refused");
    });
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new DOMException("refused");
    });
    saveHere(own(1));
    saveHere(own(2));
    chooseHere("moss");
    expect(themesHere()).toMatchObject({ choice: "moss", own: [own(1), own(2)], kept: false });
    expect(background()).toBe("#0e140c");
  });
});
