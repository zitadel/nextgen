import { describe, expect, it } from "vitest";

import { fail } from "../fail.js";

describe("fail", () => {
  it("throws the error it is given", () => {
    const error = new Error("refused");

    expect(() => fail(error)).toThrow(error);
  });

  it("is not called when the left side of ?? has a value", () => {
    expect("kept" ?? fail(new Error("unused"))).toBe("kept");
  });
});
