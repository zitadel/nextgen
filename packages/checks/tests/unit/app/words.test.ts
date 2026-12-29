import { describe, expect, it } from "vitest";

import { saysClosed, turnsAway } from "../../../src/app/words";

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
    "sign_up.closed",
    "error.sso_creation_disabled",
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
    "Your account is closed.",
    "We have no account with that address.",
  ])("does not take a page for closed that does not say so: %s", (text) => {
    expect(saysClosed(text)).toBe(false);
  });
});

describe("turnsAway", () => {
  it.each([
    "That email or password is not right.",
    "Invalid email or password. Please try again.",
    "Wrong credentials",
    "We have no account with that address.",
    "User not found",
    "We don't recognize that email address.",
    "Your account is disabled.",
    "Your account has been suspended. Contact support.",
    "Access denied",
    "You are not allowed to sign in here.",
    "You can no longer sign in with a password.",
    "Password sign-in is turned off.",
    "You need a second way to prove it is you.",
    "Set up a passkey to go on.",
    "Two-factor authentication is required.",
    "error.user_not_found",
    "error.invalid_credentials",
    "error.unmet_authentication_requirements",
    "sign_in.no_account",
    "sign_in.method_not_allowed",
    "sign_in.refused",
  ])("knows a sign-in that turns somebody away: %s", (text) => {
    expect(turnsAway(text, true)).toBe(true);
    expect(turnsAway(text, false)).toBe(false);
  });

  it.each([
    "Service unavailable.",
    "Something went wrong. Try again later.",
    "Too many attempts. Your account is locked for a minute.",
    "We could not sign you in.",
    "Sign-in didn't work.",
    "Could not create your account.",
    "Check your email to finish creating an account.",
    "We sent you a code. You need it to go on.",
    "That name is already taken.",
    "Enter a valid email address.",
    "Password must be at least 12 characters.",
    "Welcome",
    "",
  ])("shows nothing where a page does not say so: %s", (text) => {
    expect(turnsAway(text, true)).toBe(false);
    expect(turnsAway(text, false)).toBe(false);
  });

  it("takes a sign-up that is closed for a refusal, also while it asks to try again", () => {
    for (const text of [
      "Sign-up is closed",
      "Password registration is disabled.",
      "You need an invitation. Try again once you have one.",
    ]) {
      expect(turnsAway(text, false)).toBe(true);
      expect(turnsAway(text, true)).toBe(true);
    }
  });
});
