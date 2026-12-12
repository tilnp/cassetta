import { ApiError } from "./errors";
import { fieldErrors } from "./problems";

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
