// @vitest-environment node
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";

// The generated types must match the spec (ADR-0004): this regenerates them with the command of `npm run gen:api`,
// printed instead of written, and compares, so `make check` fails when src/api/schema.d.ts is stale.
describe("src/api/schema.d.ts", () => {
  it("is generated from the current docs/api/openapi.yaml", () => {
    const generated = execFileSync("npx", ["openapi-typescript", "../docs/api/openapi.yaml"], {
      encoding: "utf8",
      stdio: ["ignore", "pipe", "ignore"],
    });
    expect(readFileSync("src/api/schema.d.ts", "utf8")).toBe(generated);
  }, 30_000);
});
