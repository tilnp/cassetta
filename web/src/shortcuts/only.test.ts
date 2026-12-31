// The page's code, without its tests (ADR-0036).
const files = Object.entries(
  import.meta.glob<string>(["../**/*.{ts,tsx,css}", "!../**/*.test.*", "!../test/**"], {
    query: "?raw",
    import: "default",
    eager: true,
  }),
);
const having = (pattern: RegExp) =>
  files.filter(([, text]) => pattern.test(text)).map(([path]) => path.replace("../", ""));

it("reads the page's code", () => {
  expect(files.length).toBeGreaterThan(80);
});

// A second listener would have keys of its own that neither the list nor the switch knows.
it("has one key listener for the whole page, besides the Esc of the info buttons", () => {
  expect(
    having(/(document|window|globalThis|body)\.(addEventListener\(\s*["'`]key|onkey)/),
  ).toEqual(["components/InfoButton.tsx", "./Shortcuts.tsx"]);
});

// What scrolls sideways must keep the arrow keys while it has the focus. Settings has no shortcut on left and right, so its row of tabs does. Another such
// area where they are shortcuts needs a rule of its own (rules.ts), with tests, before it is added here.
it("has one area that scrolls sideways, where left and right are no shortcuts", () => {
  expect(having(/overflow-(x-)?(auto|scroll)|overflow(-x)?:[^;]*(auto|scroll)/)).toEqual([
    "features/settings/SectionIndex.tsx",
  ]);
});
