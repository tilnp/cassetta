import { safeNext } from "./next";

describe("safeNext", () => {
  it("keeps a path of this app", () => {
    expect(safeNext("/settings")).toBe("/settings");
    expect(safeNext("/import?x=1")).toBe("/import?x=1");
    expect(safeNext("/settings#sync")).toBe("/settings#sync");
  });

  it("goes home for anything that could leave the app", () => {
    for (const v of [
      null,
      "",
      "settings",
      "//evil.example",
      "/\\evil.example",
      "https://evil.example",
    ]) {
      expect(safeNext(v)).toBe("/");
    }
  });

  // Review finding 4: browsers drop tabs and newlines when they parse a URL, so "/\t/evil.example" is
  // "//evil.example", another origin.
  it("goes home for a path that only parses as another origin", () => {
    for (const v of [
      "/\t/evil.example",
      "/\n/evil.example",
      "/\r\n/evil.example",
      "\t//evil.example",
    ]) {
      expect(safeNext(v)).toBe("/");
    }
  });

  // Security review: dot segments can leave a protocol-relative path ("/.//evil.example" parses to the path
  // "//evil.example"); safeNext refuses it itself rather than rely on the router's normalisation.
  it("goes home for a path that resolves to a protocol-relative one", () => {
    for (const v of [
      "/.//evil.example",
      "/..//evil.example",
      "/%2e//evil.example",
      "/./\\evil.example",
    ]) {
      expect(safeNext(v)).toBe("/");
    }
  });

  // Signing in at /login?next=/login would lead back to the form: every spelling the router takes for /login.
  it("goes home for the sign-in page itself", () => {
    for (const v of [
      "/login",
      "/login/",
      "/Login",
      "/%6Cogin",
      "/x/../login",
      "/login?next=%2Fsettings",
    ]) {
      expect(safeNext(v), v).toBe("/");
    }
    expect(safeNext("/loginx")).toBe("/loginx");
    expect(safeNext("/settings/sign-in")).toBe("/settings/sign-in");
  });
});
