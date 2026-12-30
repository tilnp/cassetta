// setRoot puts the page's two JSON elements into the document, as the server (the running version) and the build (the notes) write
// them, instead of those there; one that isn't given is absent. A string is written as it is.
export function setRoot({ server, notes }: { server?: string; notes?: unknown }): void {
  const put = (id: string, value: unknown) => {
    document.getElementById(id)?.remove();
    if (value === undefined) return;
    const element = document.createElement("script");
    element.type = "application/json";
    element.id = id;
    element.textContent = typeof value === "string" ? value : JSON.stringify(value);
    document.head.append(element);
  };
  put("cassetta-bootstrap", server === undefined ? undefined : { version: server });
  put("cassetta-release-notes", notes);
}
