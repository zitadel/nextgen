import { describe, expect, it } from "vitest";

import { SIGN_IN_WORDINGS } from "@/cli/core/error-support/sign-in";
import type { Advice } from "@/cli/core/error-support/wording";
import { SignInError } from "@/lib/sign-in";

const login = [{ id: "login" }];

const rows = [
  {
    reason: "sign-in-no-config-dir",
    error: new SignInError("There is no config directory to keep the sign-in in", {
      code: "E_VALIDATION",
      reason: "sign-in-no-config-dir",
    }),
    hint: "Set XDG_CONFIG_HOME to a directory you own, then sign in again.",
    next: undefined,
  },
  {
    reason: "sign-in-authorization-failed",
    error: new SignInError("Sign-in failed: access_denied", {
      code: "E_AUTH",
      reason: "sign-in-authorization-failed",
      details: { error: "access_denied" },
    }),
    hint: undefined,
    next: login,
  },
  {
    reason: "sign-in-token-exchange-failed",
    error: new SignInError("Sign-in failed: invalid_grant", {
      code: "E_AUTH",
      reason: "sign-in-token-exchange-failed",
      details: { error: "invalid_grant" },
    }),
    hint: undefined,
    next: login,
  },
  {
    reason: "sign-in-ended",
    error: new SignInError("Your sign-in at https://zitadel.example ended", {
      code: "E_AUTH",
      reason: "sign-in-ended",
    }),
    hint: "Sign in again.",
    next: login,
  },
  {
    reason: "sign-in-timed-out",
    error: new SignInError("Nobody signed in at the browser in time", {
      code: "E_AUTH",
      reason: "sign-in-timed-out",
    }),
    hint: "Run `zitadel login` again, and open the link before --timeout passes.",
    next: login,
  },
  {
    reason: "sign-in-oauth-unsupported",
    error: new SignInError("https://zitadel.example does not sign people in with OAuth", {
      code: "E_NOT_IMPLEMENTED",
      reason: "sign-in-oauth-unsupported",
    }),
    hint: "The server needs oauth.enabled and its platform project. Use a project secret or a personal access token there instead.",
    next: undefined,
  },
];

/**
 * The advice the table gives a reason.
 *
 * @param error - The sign-in failure.
 * @returns The advice for its reason.
 */
function adviceOf(error: SignInError): Advice {
  return SIGN_IN_WORDINGS[error.reason];
}

describe("the CLI's advice on each sign-in reason", () => {
  it.each(rows)("words the $reason reason with its hint", ({ error, hint }) => {
    expect(adviceOf(error).hint).toBe(hint);
  });

  it.each(rows)("suggests the next command for the $reason reason", ({ error, next }) => {
    expect(adviceOf(error).next).toEqual(next);
  });

  it.each([
    "sign-in-issuer-mismatch",
    "sign-in-refresh-failed",
    "sign-in-unreachable",
    "sign-in-metadata-unusable",
    "sign-in-no-pkce",
    "sign-in-discovery-failed",
    "sign-in-no-access-token",
  ] as const)("gives no advice for %s", (reason) => {
    expect(SIGN_IN_WORDINGS[reason]).toEqual({});
  });

  it("leaves no {name} placeholder in any hint", () => {
    const hints = rows.map(({ hint }) => {
      return hint ?? "";
    });

    expect(hints.filter((hint) => /\{[\w-]+\}/.test(hint))).toEqual([]);
  });
});
