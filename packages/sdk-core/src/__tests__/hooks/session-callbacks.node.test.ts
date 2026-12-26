import { describe, expect, it } from "vitest";

import { onSignedIn, onSignedOut } from "../../session.js";

describe("onSignedIn() and onSignedOut()", () => {
  it("do nothing on a server", () => {
    const stops = [
      onSignedIn(() => {
        throw new Error("never called");
      }),
      onSignedOut(() => {
        throw new Error("never called");
      }),
    ];

    expect(() => {
      for (const stop of stops) {
        stop();
      }
    }).not.toThrow();
  });
});
