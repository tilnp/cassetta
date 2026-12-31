import { act, renderHook } from "@testing-library/react";

import { unsavedNow } from "../../unsaved/state";
import { useChoices } from "./useChoices";

interface Fields {
  heatmap: boolean;
  back: string;
}

function show(stored: Fields) {
  return renderHook(({ stored, pending }) => useChoices(stored, pending), {
    initialProps: { stored, pending: false },
  });
}

const on = { heatmap: true, back: "12" };
const off = { ...on, heatmap: false };

describe("useChoices", () => {
  // It would hide what another device stores later, and the next save would bring the old value back.
  it("has no choice left at what is stored once a save has failed", () => {
    const { result, rerender } = show(on);
    act(() => {
      result.current.choose({ heatmap: false });
    });
    act(() => {
      result.current.saving();
    });
    rerender({ stored: on, pending: true });
    act(() => {
      result.current.choose({ heatmap: true });
    });
    rerender({ stored: on, pending: false }); // failed: nothing was stored
    expect(result.current.values).toEqual(on);
    rerender({ stored: off, pending: false });
    expect(result.current.values).toEqual(off);
  });

  it("has no choice left once another device stores the same", () => {
    const { result, rerender } = show(on);
    act(() => {
      result.current.choose({ heatmap: false });
    });
    rerender({ stored: off, pending: false });
    expect(result.current.values).toEqual(off);
    rerender({ stored: on, pending: false });
    expect(result.current.values).toEqual(on);
  });

  it("keeps a choice made during a save that is stored", () => {
    const { result, rerender } = show(on);
    act(() => {
      result.current.choose({ heatmap: false, back: "012" });
    });
    let saved: () => void = () => undefined;
    act(() => {
      saved = result.current.saving();
    });
    rerender({ stored: on, pending: true });
    act(() => {
      result.current.choose({ heatmap: true }); // as it is stored until the save is done
    });
    rerender({ stored: off, pending: false });
    act(() => {
      saved();
    });
    // The number was sent as it is, so it shows as it was stored.
    expect(result.current.values).toEqual(on);
    expect(result.current.changed).toBe(true);
  });
});

// What leaving the page would lose (ADR-0005).
describe("what useChoices says is unsaved", () => {
  const save = (result: ReturnType<typeof show>["result"]) => {
    let saved: () => void = () => undefined;
    act(() => {
      saved = result.current.saving();
    });
    return () => {
      act(saved);
    };
  };
  const choose = (result: ReturnType<typeof show>["result"], change: Partial<Fields>) => {
    act(() => {
      result.current.choose(change);
    });
  };

  it("is a change, until it is changed back or stored elsewhere, and nothing once the form is gone", () => {
    expect(unsavedNow()).toBeUndefined();
    const { result, rerender, unmount } = show(on);
    expect(unsavedNow()).toBe("nothing");
    choose(result, { heatmap: false });
    expect(unsavedNow()).toBe("changed");
    choose(result, { heatmap: true });
    expect(unsavedNow()).toBe("nothing");
    choose(result, { heatmap: false });
    rerender({ stored: off, pending: false });
    expect(unsavedNow()).toBe("nothing");
    choose(result, { heatmap: true });
    expect(unsavedNow()).toBe("changed");
    unmount();
    expect(unsavedNow()).toBeUndefined();
  });

  it("is on its way during a save, and nothing after it, also when the server writes it another way", () => {
    const { result, rerender } = show(on);
    choose(result, { back: "012" });
    const saved = save(result);
    rerender({ stored: on, pending: true });
    expect(unsavedNow()).toBe("saving");
    saved();
    expect(unsavedNow()).toBe("nothing");
    rerender({ stored: on, pending: false });
    expect(unsavedNow()).toBe("nothing");
  });

  it("is a change again when the save fails", () => {
    const { result, rerender } = show(on);
    choose(result, { heatmap: false });
    save(result);
    rerender({ stored: on, pending: true });
    rerender({ stored: on, pending: false });
    expect(unsavedNow()).toBe("changed");
  });

  it("is a later change during a save, also one back to what is stored until then", () => {
    const { result, rerender } = show(on);
    choose(result, { heatmap: false });
    const saved = save(result);
    rerender({ stored: on, pending: true });
    choose(result, { back: "5" });
    expect(unsavedNow()).toBe("changed-since");
    choose(result, { back: "12", heatmap: true });
    expect(unsavedNow()).toBe("changed-since");
    choose(result, { heatmap: false });
    expect(unsavedNow()).toBe("saving"); // as it was sent
    choose(result, { heatmap: true });
    saved();
    rerender({ stored: off, pending: false });
    expect(unsavedNow()).toBe("changed");
  });
});
