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
      "ChevronDownIcon",
      "ChevronLeftIcon",
      "ChevronRightIcon",
      "CloseIcon",
      "HalfDiscIcon",
      "HelpIcon",
      "InfoIcon",
      "MoonIcon",
      "RewindIcon",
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

  // In rem, so an icon grows with the root on large screens (docs/design.md, Scale on large screens): 16 px is 1 rem.
  it("take a size, in rem", () => {
    const { container } = render(<icons.BarsIcon size={16} />);
    const svg = container.querySelector("svg");
    expect(svg?.style.width).toBe("1rem");
    expect(svg?.style.height).toBe("1rem");
    expect(container.querySelector("svg[width], svg[height]")).toBeNull();
  });
});
