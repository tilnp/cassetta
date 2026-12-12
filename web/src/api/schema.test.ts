// @vitest-environment node
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

// The generated types must match the spec (ADR-0004): this regenerates them the way `npm run gen:api` does and
// compares, so `make check` fails when src/api/schema.d.ts is stale.
describe("src/api/schema.d.ts", () => {
  it("is generated from the current docs/api/openapi.yaml", () => {
    const out = join(mkdtempSync(join(tmpdir(), "cassetta-schema-")), "schema.d.ts");
    execFileSync("npx", ["openapi-typescript", "../docs/api/openapi.yaml", "-o", out], {
      stdio: "ignore",
    });
    expect(readFileSync("src/api/schema.d.ts", "utf8")).toBe(readFileSync(out, "utf8"));
  }, 30_000);
});
