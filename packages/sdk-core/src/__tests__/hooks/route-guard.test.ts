import { describe, expect, it } from "vitest";

import {
  hasPendingSignIn,
  rereadsHeldAnswer,
  signedInVerdict,
  signedOutVerdict,
} from "../../session.js";

describe("hasPendingSignIn()", () => {
  it.each([
    ["auth_request in a query", ["auth_request=1"], true],
    ["flow in a later query", ["a=1", "flow=abc"], true],
    ["no pending parameter", ["a=1", "b=2"], false],
    ["no query", [], false],
  ])("answers %s", (_name, queries, expected) => {
    expect(hasPendingSignIn(...queries.map((query) => new URLSearchParams(query)))).toBe(expected);
  });
});

describe("signedInVerdict()", () => {
  it.each([
    ["a signed-in user", { status: "authenticated", error: null }, "open"],
    ["a signed-in user whose refresh failed", { status: "authenticated", error: {} }, "open"],
    ["a signed-out visitor", { status: "unauthenticated", error: null }, "sign_in"],
    ["a signed-out visitor whose read failed", { status: "unauthenticated", error: {} }, "unknown"],
    ["no answer yet", { status: "loading", error: null }, "unknown"],
    ["a failed first read", { status: "error", error: {} }, "unknown"],
  ])("decides %s", (_name, snapshot, expected) => {
    expect(signedInVerdict(snapshot as Parameters<typeof signedInVerdict>[0])).toBe(expected);
  });
});

describe("signedOutVerdict()", () => {
  it.each([
    ["a signed-in user", { status: "authenticated", error: null }, "leave"],
    ["a signed-in user whose refresh failed", { status: "authenticated", error: {} }, "open"],
    ["a signed-out visitor", { status: "unauthenticated", error: null }, "open"],
    ["a failed first read", { status: "error", error: {} }, "open"],
  ])("decides %s", (_name, snapshot, expected) => {
    expect(signedOutVerdict(snapshot as Parameters<typeof signedOutVerdict>[0])).toBe(expected);
  });
});

describe("rereadsHeldAnswer()", () => {
  it.each([
    ["signedIn", "unauthenticated", false, true],
    ["signedIn", "unauthenticated", true, false],
    ["signedIn", "authenticated", false, false],
    ["signedOut", "authenticated", true, true],
    ["signedOut", "unauthenticated", false, true],
    ["signedOut", "unauthenticated", true, false],
  ] as const)(
    "%s guard with a held %s answer, signed out before %s: %s",
    (guard, status, before, expected) => {
      expect(rereadsHeldAnswer(guard, status, before)).toBe(expected);
    },
  );
});
