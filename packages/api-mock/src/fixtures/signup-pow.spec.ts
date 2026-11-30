import { describe, expect, it } from "vitest";

import { signupProof, validSignupProof } from "./signup-pow.js";

describe("validSignupProof", () => {
  it("accepts the proof issued for the session token", () => {
    expect(validSignupProof(signupProof("tok-1"), "tok-1")).toBe(true);
  });

  // The mock never marks a proof consumed. It does not need to: the challenge is keyed by the
  // session token, which rotates on every step, so a proof cannot be replayed past its own step.
  it("refuses a proof issued for an earlier session token", () => {
    expect(validSignupProof(signupProof("tok-1"), "tok-2")).toBe(false);
  });

  it.each([
    ["is not JSON", "not json"],
    ["is missing", undefined],
    [
      "carries another derived key",
      JSON.stringify({ ...JSON.parse(signupProof("tok-1")), derived_key: "0".repeat(64) }),
    ],
  ])("refuses a proof that %s", (_title, proof) => {
    expect(validSignupProof(proof, "tok-1")).toBe(false);
  });
});
