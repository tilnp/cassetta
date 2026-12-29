import { act, renderHook } from "@testing-library/react";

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
