import { readBootstrap } from "./bootstrap";

function docWith(html: string): Document {
  return new DOMParser().parseFromString(`<!doctype html><head>${html}</head>`, "text/html");
}

describe("readBootstrap", () => {
  it("reads the server's bootstrap element", () => {
    const doc = docWith(
      `<script type="application/json" id="cassetta-bootstrap">{"version":"1.4.0"}</script>`,
    );
    expect(readBootstrap(doc)).toEqual({ version: "1.4.0" });
  });
  it("falls back to dev without the element or with a broken one", () => {
    expect(readBootstrap(docWith(""))).toEqual({ version: "dev" });
    const broken = docWith(`<script type="application/json" id="cassetta-bootstrap">{</script>`);
    expect(readBootstrap(broken)).toEqual({ version: "dev" });
  });
});
