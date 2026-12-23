import { ApiError } from "./errors";
import { fieldErrors, problemType } from "./problems";

const p = (errors: unknown) => ({
  type: "about:blank",
  title: "t",
  status: 400,
  requestId: "r",
  errors,
});

describe("fieldErrors", () => {
  it("lists each field's first rule", () => {
    const err = new ApiError(
      400,
      p([
        { path: "/a", rule: "required" },
        { path: "/a", rule: "x" },
        { path: "b", rule: "enum" },
      ]),
      undefined,
    );
    expect([...fieldErrors(err)]).toEqual([
      ["/a", "required"],
      ["b", "enum"],
    ]);
  });
  it("is empty for another status, no list or malformed entries", () => {
    expect(fieldErrors(new ApiError(409, p([{ path: "/a", rule: "r" }]), undefined)).size).toBe(0);
    expect(fieldErrors(new ApiError(400, p("nope"), undefined)).size).toBe(0);
    expect(
      fieldErrors(new ApiError(400, p([null, 3, { path: 1, rule: "r" }]), undefined)).size,
    ).toBe(0);
    expect(fieldErrors(new Error("x")).size).toBe(0);
  });
});

describe("problemType", () => {
  const of = (type: string) => problemType(new ApiError(409, { ...p([]), type }, undefined));

  it("is the name of a type listed in docs/api/problems.md", () => {
    expect(of("https://github.com/tilnp/cassetta/blob/main/docs/api/problems.md#job-running")).toBe(
      "job-running",
    );
  });

  it("is undefined for a generic problem, another page's type, or no problem at all", () => {
    expect(of("about:blank")).toBeUndefined();
    expect(of("https://example.org/problems#job-running")).toBeUndefined();
    expect(problemType(new ApiError(409, undefined, undefined))).toBeUndefined();
    expect(problemType(new Error("no answer"))).toBeUndefined();
  });
});
