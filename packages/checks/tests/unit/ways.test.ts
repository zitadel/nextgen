import { describe, expect, it } from "vitest";

import { connectionOf, howOf, wayThrough } from "../../src/ways";

describe("the way in through a connection", () => {
  it("goes by the slug, unless that word already means something else", () => {
    expect(wayThrough("google")).toBe("google");
    for (const slug of ["password", "passkey", "new", "everyone"]) {
      expect(wayThrough(slug)).toBe(`connection:${slug}`);
    }
  });

  it("leads back to the slug", () => {
    for (const slug of ["google", "password", "new"]) {
      expect(connectionOf(wayThrough(slug))).toBe(slug);
    }
    expect(connectionOf("password")).toBeUndefined();
  });

  it("reads as what it is", () => {
    expect([howOf("password"), howOf("google"), howOf(wayThrough("password"))]).toEqual([
      "with a password",
      "with google",
      "with the password connection",
    ]);
  });
});
