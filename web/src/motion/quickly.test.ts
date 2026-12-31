import { renderHook } from "@testing-library/react";

import { setMotion } from "../test/motion";
import { useQuickly } from "./quickly";

it("is whether the step before was a moment ago", () => {
  setMotion({ quick: "1000ms" });
  let ms = 0;
  vi.spyOn(performance, "now").mockImplementation(() => ms);
  const { result, rerender } = renderHook(({ key }) => useQuickly(key), {
    initialProps: { key: "2025" },
  });
  const at = (time: number, key: string) => {
    ms = time;
    rerender({ key });
    return result.current;
  };
  expect(result.current).toBe(false);
  expect(at(500, "2024")).toBe(true);
  expect(at(5000, "2024")).toBe(true); // read again: nothing changes for what is there
  expect(at(6000, "2023")).toBe(false);
  expect(at(6999, "2022")).toBe(true);
  expect(at(7999, "2021")).toBe(false);
});
