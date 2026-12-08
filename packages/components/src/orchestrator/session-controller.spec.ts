import { describe, expect, it } from "vitest";

import { shownUserLeft } from "./session-controller.js";

describe("shownUserLeft", () => {
  it.each([
    ["the session ended", "user_alice", "", true],
    ["someone else signed in", "user_alice", "user_bob", true],
    ["the same user is still signed in", "user_alice", "user_alice", false],
    ["the tab showed nobody and nobody is signed in", "", "", false],
    ["the tab showed nobody and someone signed in", "", "user_bob", false],
  ])("answers %s", (_, shown, now, expected) => {
    expect(shownUserLeft(shown, now)).toBe(expected);
  });
});
