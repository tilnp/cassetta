import { act, render, screen } from "@testing-library/react";

import { partsText } from "../format";
import { frames, setMotion } from "../test/motion";
import { resetTab, showTab } from "../test/render";
import { Count, Counts, Entrance } from "./Count";

const shown = () =>
  [...document.querySelectorAll("[data-count]")].map((e) => e.getAttribute("data-count"));

afterEach(resetTab);

describe("without motion", () => {
  it("is only its text", () => {
    render(<Count value={1234} data-testid="n" />);
    expect(screen.getByTestId("n").innerHTML).toBe("1,234");
    expect(screen.getByTestId("n")).not.toHaveAttribute("data-counting");
  });
});

describe("with motion", () => {
  beforeEach(() => {
    setMotion({ count: "900ms", "card-step": "30ms" });
  });

  it("has its final text all the time, and what counts only for the eye", () => {
    const { run } = frames();
    render(
      <button type="button">
        <Count value={1234} /> plays
      </button>,
    );
    const button = screen.getByRole("button", { name: "1,234 plays" });
    const seen: (string | null)[] = [];
    for (const ms of [0, 100, 300, 600, 899]) {
      run(ms);
      seen.push(...shown());
      expect(button).toHaveAccessibleName("1,234 plays");
      expect(button.textContent).toBe("1,234 plays");
      expect(document.querySelector("[data-count]")).toHaveAttribute("aria-hidden", "true");
    }
    expect(seen).toEqual(["0", "367", "868", "1,188", "1,233"]);
    run(900);
    expect(button.innerHTML).toMatch(/>1,234<\/span> plays$/);
    expect(shown()).toEqual([]);
  });

  it("keeps the decimals its text has", () => {
    const { run } = frames();
    render(<Count value={37.2849} text="37.3" />);
    expect(shown()).toEqual(["0.0"]);
    run(0);
    run(450);
    expect(shown()).toEqual(["32.6"]);
  });

  it("counts whole numbers for a whole text", () => {
    const { run } = frames();
    render(<Count value={4000.9} text="4,000" />);
    run(0);
    run(899.99);
    expect(shown()).toEqual(["4,000"]);
  });

  it("is at a new value at once, and doesn't start again", () => {
    const { asked, run } = frames();
    const { rerender } = render(<Count value={100} data-testid="n" />);
    run(0);
    run(300);
    rerender(<Count value={100} data-testid="n" />); // read again, the same
    expect(shown()).toHaveLength(1);
    rerender(<Count value={101} data-testid="n" />);
    expect(screen.getByTestId("n").innerHTML).toBe("101");
    expect(asked()).toBe(0);
    rerender(<Count value={100} data-testid="n" />);
    expect(shown()).toEqual([]);
  });

  it("leaves no frame behind when it goes", () => {
    const { asked, run } = frames();
    const { unmount } = render(<Count value={100} />);
    run(0);
    unmount();
    expect(asked()).toBe(0);
  });

  it("starts with its place in the row, and not after the row is in", () => {
    const { run } = frames();
    render(
      <>
        <Entrance value={10}>
          <Count value={1000} />
        </Entrance>
        <Entrance value={null}>
          <Count value={2000} />
        </Entrance>
      </>,
    );
    run(0);
    run(300);
    expect(shown()).toEqual(["0"]);
    run(750);
    expect(shown()).toEqual(["875"]);
  });

  it("is there at once in a hidden tab, and stays when that shows", () => {
    showTab(false);
    render(<Count value={100} />);
    expect(shown()).toEqual([]);
    act(() => {
      showTab(true);
    });
    expect(shown()).toEqual([]);
  });

  it("counts the numbers of a figure, not its words", () => {
    frames();
    const parts = [17, " h ", 4, " min"];
    render(
      <p>
        <Counts parts={parts} />
      </p>,
    );
    expect(partsText(parts)).toBe("17 h 4 min");
    expect(screen.getByText(/h/).textContent).toBe("17 h 4 min");
    expect(shown()).toEqual(["0", "0"]);
  });
});
