import {
  createContext,
  useContext,
  useEffect,
  useRef,
  useState,
  type ComponentPropsWithoutRef,
} from "react";

import { formatCount } from "../format";
import { count } from "./counting";
import { motionMs, moves } from "./timing";

// Entrance is where in a row of things that come in one after another this is (Rewind's cards): a number starts with its card. null: the row
// is in already, and what is added to it later is there at once.
export const Entrance = createContext<number | null>(0);

const DECIMALS = [0, 1].map(
  (n) => new Intl.NumberFormat("en", { minimumFractionDigits: n, maximumFractionDigits: n }),
);

// between is a number on its way to the one that is written as text: with as many decimals, and never above it.
function between(n: number, text: string): string {
  const decimals = /\.\d$/.test(text) ? 1 : 0;
  const unit = 10 ** decimals;
  return (DECIMALS[decimals] as Intl.NumberFormat).format(Math.floor(n * unit) / unit);
}

// Count is a number that counts up from 0 when it first appears (docs/design.md, Motion): not when it is read again, and not under reduced
// motion. Its text is the final one from the start, for everyone who doesn't look: a screen reader, a copy, the browser's search. It
// also takes the place, so nothing ever moves. What a reader sees meanwhile is drawn over it by the stylesheet ([data-count]).
export function Count({
  value,
  text = formatCount(value),
  as: As = "span",
  beforeWord = false,
  className = "",
  ...props
}: {
  value: number;
  text?: string;
  as?: "span" | "dd";
  beforeWord?: boolean; // a word follows on the line: the number stays next to it while it has fewer digits
} & Omit<ComponentPropsWithoutRef<"span">, "children">) {
  const place = useContext(Entrance);
  const [first] = useState({ place, moves: place !== null && moves("count") });
  const [counts, setCounts] = useState(first.moves);
  // Another number, or the same one in another unit, is there at once.
  const [seen, setSeen] = useState(text);
  if (seen !== text) {
    setSeen(text);
    setCounts(false);
  }
  const drawn = useRef<HTMLSpanElement>(null);
  const from = useRef({ value, text });
  useEffect(() => {
    if (!counts) return;
    return count({
      value: from.current.value,
      delay: (first.place ?? 0) * motionMs("card-step"),
      draw: (n) => drawn.current?.setAttribute("data-count", between(n, from.current.text)),
      end: () => {
        setCounts(false);
      },
    });
  }, [counts, first]);
  return (
    <As
      {...props}
      data-counting={counts || undefined}
      className={`relative ${As === "span" ? "inline-block" : ""} ${className}`}
    >
      {text}
      {counts && (
        <span
          ref={drawn}
          aria-hidden="true"
          data-count={between(0, text)}
          className={beforeWord ? "right-0" : "left-0"}
        />
      )}
    </As>
  );
}

// Part of a figure: a number, which counts, or words, which don't.
export type Part = number | string;

// partsText is what a figure says.
export function partsText(parts: readonly Part[]): string {
  return parts.map((p) => (typeof p === "number" ? formatCount(p) : p)).join("");
}

// Counts is a figure of numbers and words, "17 h 4 min": the words stand still.
export function Counts({ parts }: { parts: readonly Part[] }) {
  return parts.map((p, i) =>
    typeof p === "number" ? <Count key={i} value={p} beforeWord={i < parts.length - 1} /> : p,
  );
}
