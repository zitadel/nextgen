import { describe, expect, it } from "vitest";

import { SIGNUP_WINDOW_MS, signedUpJustNow, signupAttribution } from "./attribution";
import type { Caller } from "./ports";

describe("a sign-up's source, as the browser sends it", () => {
  it("keeps the entry and the campaign parameters", () => {
    expect(
      signupAttribution({
        attribution: {
          via: "cli",
          utm_source: "newsletter",
          utm_medium: "email",
          utm_campaign: "launch",
        },
      }),
    ).toEqual({
      via: "cli",
      utm_source: "newsletter",
      utm_medium: "email",
      utm_campaign: "launch",
    });
  });

  it.each([
    ["an email", "ada@example.com"],
    ["more than 100 characters", "x".repeat(101)],
    ["a control character", "news\nletter"],
    ["nothing but spaces", "   "],
    ["no string", 42],
  ])("leaves out a parameter holding %s", (_, value) => {
    expect(signupAttribution({ attribution: { via: "console", utm_source: value } })).toEqual({
      via: "console",
    });
  });

  it.each([
    ["no body", undefined],
    ["no attribution", {}],
    ["an entry it does not know", { attribution: { via: "fax", utm_source: "newsletter" } }],
    ["an attribution that is no object", { attribution: "cli" }],
  ])("is none for %s", (_, body) => {
    expect(signupAttribution(body)).toBeUndefined();
  });
});

describe("someone signing up just now", () => {
  const now = Date.parse("2026-11-06T12:00:00Z");
  const person = (created_at: string): Caller => ({
    user_id: "user_1",
    email: "ada@example.com",
    created_at,
  });
  const ago = (ms: number) => person(new Date(now - ms).toISOString());

  it.each([
    ["younger than the window", 30_000],
    ["a few seconds ahead of the functions' clock", -5_000],
  ])("is a person whose account is %s", (_, madeMsAgo) => {
    expect(signedUpJustNow(ago(madeMsAgo), now)).toBe(true);
  });

  it.each([
    ["is as old as the window", ago(SIGNUP_WINDOW_MS)],
    ["is made in the future", ago(-2 * 60_000)],
    ["has no readable time", person("soon")],
  ])("is not a person whose account %s", (_, caller) => {
    expect(signedUpJustNow(caller, now)).toBe(false);
  });
});
