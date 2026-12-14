import { render } from "@testing-library/react";

import * as icons from "./icons";

// docs/design.md: Cassetta's own icons, decorative next to a text label, drawn in the text color with square caps.
describe("icons", () => {
  const all = Object.entries(icons);

  it("include the set the shell and settings use", () => {
    expect(all.map(([name]) => name).sort()).toEqual([
      "AlertIcon",
      "BarsIcon",
      "CassetteIcon",
      "ChevronLeftIcon",
      "ChevronRightIcon",
      "CloseIcon",
      "HalfDiscIcon",
      "MoonIcon",
      "SlidersIcon",
      "SunIcon",
      "TrayInIcon",
    ]);
  });

  for (const [name, Icon] of all) {
    it(`${name} is a hidden, unfocusable SVG in currentColor with square caps`, () => {
      const { container } = render(<Icon />);
      const svg = container.querySelector("svg");
      expect(svg).not.toBeNull();
      expect(svg).toHaveAttribute("aria-hidden", "true");
      expect(svg).toHaveAttribute("focusable", "false");
      expect(svg).toHaveAttribute("stroke", "currentColor");
      expect(svg).toHaveAttribute("stroke-linecap", "square");
      expect(svg).toHaveAttribute("viewBox", "0 0 24 24");
      expect(svg?.querySelectorAll("path, rect, circle").length).toBeGreaterThan(0);
    });
  }

  it("take a size", () => {
    const { container } = render(<icons.BarsIcon size={16} />);
    expect(container.querySelector("svg")).toHaveAttribute("width", "16");
  });
});
