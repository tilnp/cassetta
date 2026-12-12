// The data the server puts into the shell for the first render (internal/api/spa.go): JSON in
// <script type="application/json" id="cassetta-bootstrap">, never an inline script (ADR-0020).
export interface Bootstrap {
  version: string;
}

export function readBootstrap(doc: Document = document): Bootstrap {
  const text = doc.getElementById("cassetta-bootstrap")?.textContent;
  if (text) {
    try {
      const v = JSON.parse(text) as Partial<Bootstrap>;
      if (typeof v.version === "string") return { version: v.version };
    } catch {
      // A broken element is no reason not to render: fall through to the default.
    }
  }
  return { version: "dev" };
}
