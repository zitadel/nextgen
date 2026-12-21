import { describe, expect, it } from "vitest";

import { fail } from "../fail.js";

describe("fail", () => {
  it("throws the error it is given", () => {
    const error = new Error("refused");

    expect(() => fail(error)).toThrow(error);
  });
});
