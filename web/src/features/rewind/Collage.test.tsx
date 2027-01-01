import { render, screen } from "@testing-library/react";

import { Count } from "../../motion/Count";
import { frames, setMotion } from "../../test/motion";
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
    expect(rooms["Main"]).toEqual({ width: 2, height: 2, wide: true, inner: 34.875 });
    expect(rooms["Duo"]).toEqual({ width: 2, height: 1, wide: true, inner: 34.875 });
  });
});

describe("the cards' entrance", () => {
  const cards = {
    main: () => <RewindCard title="Main">m</RewindCard>,
    duo: () => <RewindCard title="Duo">d</RewindCard>,
    session: () => <RewindCard title="Session">s</RewindCard>,
  };
  const places = (container: HTMLElement) =>
    [...container.querySelectorAll<HTMLElement>("[data-card]")].map((c) =>
      c.style.getPropertyValue("--card"),
    );

  beforeEach(() => {
    setMotion({ enter: "180ms" });
  });

  it("is over at once without motion, so none comes in later, when the system allows it again", () => {
    setMotion({ enter: "0ms" });
    const { container } = render(<Collage cards={cards} />);
    expect(container.querySelector("[data-entrance]")).toHaveAttribute("data-entrance", "done");
  });

  it("is over when motion is switched off meanwhile", () => {
    const { run, asked } = frames();
    const { container } = render(<Collage cards={cards} />);
    const grid = container.querySelector("[data-entrance]");
    run(0);
    expect(grid).toHaveAttribute("data-entrance", "in");
    setMotion({ enter: "0ms" });
    run(16);
    expect(grid).toHaveAttribute("data-entrance", "done");
    expect(asked()).toBe(0);
  });

  it("is one after another, in the order they are read", () => {
    const { container } = render(<Collage cards={cards} />);
    expect(container.querySelector("[data-entrance]")).toBeInTheDocument();
    expect(places(container)).toEqual(["0", "1", "2"]);
  });

  it("is over with the last card's, so one that changes its place later doesn't come in again", () => {
    setMotion({ "card-step": "30ms" });
    const { run, asked } = frames();
    const { container } = render(<Collage cards={cards} />);
    const grid = container.querySelector("[data-entrance]");
    run(0);
    run(239);
    expect(grid).toHaveAttribute("data-entrance", "in");
    run(240); // the third card's 60 ms, and its 180 ms
    expect(grid).toHaveAttribute("data-entrance", "done");
    expect(asked()).toBe(0);
  });

  it("takes the numbers with it: each starts with its card, none after the last is in", () => {
    setMotion({ count: "900ms", "card-step": "30ms" });
    const { run } = frames();
    const withNumber = (n: number) => () => (
      <RewindCard title={String(n)}>
        <Count value={n} />
      </RewindCard>
    );
    const some = { main: withNumber(1000), duo: withNumber(2000), session: withNumber(3000) };
    const { container, rerender } = render(<Collage cards={some} />);
    const shown = () =>
      [...container.querySelectorAll("[data-count]")].map((e) => e.getAttribute("data-count"));
    run(0);
    run(30);
    expect(shown().map((n) => n !== "0")).toEqual([true, false, false]);
    run(60);
    expect(shown().map((n) => n !== "0")).toEqual([true, true, false]);
    run(900);
    expect(shown()).toHaveLength(2);
    expect(container.querySelector("[data-entrance]")).toHaveAttribute("data-entrance", "done");
    rerender(<Collage cards={{ ...some, binge: withNumber(4000) }} />);
    expect(shown()).toHaveLength(2);
    run(960);
    expect(shown()).toEqual([]);
  });

  it("isn't the skeleton's", () => {
    const { container } = render(<CollageSkeleton />);
    expect(container.querySelector("[data-entrance]")).toBeNull();
    expect(new Set(places(container))).toEqual(new Set([""]));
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
