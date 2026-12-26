import { render, screen } from "@testing-library/react";

import { Collage, CollageSkeleton, layoutFor, RewindCard, type Room } from "./Collage";

describe("layoutFor", () => {
  it.each([
    [87.5, 4], // 1920 px
    [72, 4], // 1280 px
    [56, 4],
    [55, 2],
    [44, 2], // 768 px
    [22.375, 2], // 390 px
    [20.5, 2], // 360 px
    [18, 1], // 320 px
  ])("%s rem has %s columns", (width, columns) => {
    expect(layoutFor(width).columns).toBe(columns);
  });
});

describe("Collage", () => {
  it("shows the cards there are, main first, each told its room", () => {
    const rooms: Record<string, Room> = {};
    const card = (name: string) => (room: Room) => {
      rooms[name] = room;
      return <RewindCard title={name}>{name} content</RewindCard>;
    };
    render(<Collage cards={{ session: card("Session"), main: card("Main"), duo: card("Duo") }} />);
    const regions = screen.getAllByRole("region");
    expect(regions).toHaveLength(3);
    expect(regions[0]).toHaveAccessibleName("Main");
    expect(rooms["Main"]).toEqual({ width: 2, height: 2, wide: true });
    expect(rooms["Duo"]).toEqual({ width: 2, height: 1, wide: true });
  });
});

describe("CollageSkeleton", () => {
  it("has the main card's place and a few others, without any words", () => {
    const { container } = render(<CollageSkeleton />);
    expect(container.querySelector("[data-card='main']")).toBeInTheDocument();
    expect(container.querySelectorAll("[data-skeleton='rewind-card']")).toHaveLength(5);
    expect(container.textContent).toBe("");
  });
});
