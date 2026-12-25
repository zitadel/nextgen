import { describe, expect, it } from "vitest";

import { isAboutThisTry, saysClosed } from "../../../src/app/words";

describe("saysClosed", () => {
  it.each([
    "Sign-up is closed",
    "Password registration is disabled.",
    "We take no new accounts right now.",
    "We are not currently accepting new members.",
    "Registrations aren't open yet.",
    "You can no longer create an account here.",
    "An administrator has to approve your account first.",
    "This shop is invite-only.",
    "You need an invitation to join.",
    "Join the waiting list",
    "Welcome!\nNo sign-ups at the moment",
  ])("knows a page that lets nobody new in: %s", (text) => {
    expect(saysClosed(text)).toBe(true);
  });

  it.each([
    "",
    "Loading…",
    "Something went wrong. Try again later.",
    "Not found",
    "Create your account",
    "JavaScript is disabled. Turn it on to use this page.",
    "Sign-up is unavailable. Try again later.",
    "Sign up for our newsletter. Closed on Sundays.",
    "Invite a friend and get a voucher.",
    "Sign up\nOur support is closed",
  ])("does not take a page for closed that does not say so: %s", (text) => {
    expect(saysClosed(text)).toBe(false);
  });
});

describe("isAboutThisTry", () => {
  it("tells a refusal of what was typed from one of the person", () => {
    expect(isAboutThisTry("That name is already taken.")).toBe(true);
    expect(isAboutThisTry("Too many attempts. Try again in a minute.")).toBe(true);
    expect(isAboutThisTry("You need an invitation. Try again once you have one.")).toBe(false);
    expect(isAboutThisTry("That email or password is not right.")).toBe(false);
  });
});
