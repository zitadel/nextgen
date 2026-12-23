import { describe, expect, it } from "vitest";

import { signupProof, validSignupProof } from "./signup-pow.js";

describe("validSignupProof", () => {
  it("accepts the proof issued for the attempt", () => {
    expect(validSignupProof(signupProof("att_1"), "att_1")).toBe(true);
  });

  it("refuses a proof issued for another attempt", () => {
    expect(validSignupProof(signupProof("att_1"), "att_2")).toBe(false);
  });

  it.each([
    ["is not JSON", "not json"],
    ["is missing", undefined],
    [
      "carries another derived key",
      JSON.stringify({ ...JSON.parse(signupProof("att_1")), derived_key: "0".repeat(64) }),
    ],
  ])("refuses a proof that %s", (_title, proof) => {
    expect(validSignupProof(proof, "att_1")).toBe(false);
  });
});
