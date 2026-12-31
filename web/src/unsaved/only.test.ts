// The page's code, without its tests (ADR-0005).
const files = Object.entries(
  import.meta.glob<string>(["../**/*.{ts,tsx}", "!../**/*.test.*", "!../test/**"], {
    query: "?raw",
    import: "default",
    eager: true,
  }),
);
const code = files.map(
  ([path, text]) => [path.replace("../", ""), text.replace(/^\s*\/\/.*$/gm, "")] as const,
);
const having = (pattern: RegExp) =>
  code.filter(([, text]) => pattern.test(text)).map(([path]) => path);

it("reads the page's code", () => {
  expect(files.length).toBeGreaterThan(80);
});

// The router knows one blocker at a time, and a second question about the same change would be one too many.
it("has one place that holds a navigation back, or the tab", () => {
  expect(having(/useBlocker\(/)).toEqual(["./UnsavedGuard.tsx"]);
  expect(having(/beforeunload/)).toEqual(["./UnsavedGuard.tsx"]);
});

// The guard takes what replaces the address for the app's own doing, and doesn't ask. A redirect that added an entry would ask, or hang behind the question.
it("replaces the address in every redirect", () => {
  const redirects = code.flatMap(([path, text]) =>
    [...text.matchAll(/<Navigate\b[\s\S]*?\/>/g)].map(([element]) => [path, element] as const),
  );
  expect(redirects.length).toBeGreaterThan(8);
  expect(redirects.filter(([, element]) => !/\breplace\b/.test(element))).toEqual([]);
});

it("adds an entry in code only for what somebody chose", () => {
  const calls = code.flatMap(([path, text]) =>
    [...text.matchAll(/\bnavigate\((?:[^()]|\([^()]*\))*\)/g)].map(
      ([call]) => [path, call] as const,
    ),
  );
  expect(calls.length).toBeGreaterThan(8);
  expect(calls.filter(([, call]) => !call.includes("replace: true")).map(([path]) => path)).toEqual(
    [
      "features/home/HomePage.tsx", // a period chosen in the picker
      "features/home/TimeframePicker.tsx", // a custom range
      "features/home/TimeframePicker.tsx", // a shortcut
      "features/home/TopModal.tsx", // closing it goes back
      "features/rewind/RewindHeader.tsx", // a shortcut
    ],
  );
});

// Entries that the router didn't make can't be held back.
it("has no link that jumps on its page, besides the skip link, which only moves the focus", () => {
  expect(having(/href=\{?["'`]#/)).toEqual(["components/AppShell.tsx"]);
  expect(having(/history\.(pushState|go|back|forward)|location\.hash\s*=/)).toEqual([]);
});
