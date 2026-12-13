import { ApiError, NetworkError } from "./errors";
import { genericFailure } from "./messages";

const failed = new ApiError(
  500,
  { type: "about:blank", title: "t", status: 500, requestId: "req-7" },
  undefined,
);

describe("genericFailure", () => {
  it("gives the admin the request id that finds the log line", () => {
    expect(genericFailure(failed, true)).toBe("Something went wrong (request id req-7).");
  });
  it("gives a guest the generic message alone", () => {
    expect(genericFailure(failed, false)).toBe("Something went wrong. Try again.");
  });
  it("says when the server can't be reached, for everyone", () => {
    for (const admin of [true, false])
      expect(genericFailure(new NetworkError(), admin)).toBe(
        "Can't reach Cassetta. Check your connection and try again.",
      );
  });
});
