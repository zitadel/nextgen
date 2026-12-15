import type { SignInError, SignInReason } from "@/lib/sign-in/errors";

import type { Wordings } from "./wording";

/**
 * What the CLI says of each reason `lib/sign-in` states, keyed by reason.
 */
export const SIGN_IN_WORDINGS = {
  "sign-in-no-config-dir": {
    hint: "Set XDG_CONFIG_HOME to a directory you own, then sign in again.",
  },
  "sign-in-issuer-mismatch": {},
  "sign-in-authorization-failed": {
    next: [{ id: "login" }],
  },
  "sign-in-token-exchange-failed": {
    next: [{ id: "login" }],
  },
  "sign-in-ended": {
    hint: "Sign in again.",
    next: [{ id: "login" }],
  },
  "sign-in-refresh-failed": {},
  "sign-in-timed-out": {
    hint: "Run `zitadel login` again, and open the link before --timeout passes.",
    next: [{ id: "login" }],
  },
  "sign-in-unreachable": {},
  "sign-in-oauth-unsupported": {
    hint: "The server needs oauth.enabled and its platform project. Use a project secret or a personal access token there instead.",
  },
  "sign-in-metadata-unusable": {},
  "sign-in-no-pkce": {},
  "sign-in-discovery-failed": {},
  "sign-in-no-access-token": {},
} as const satisfies Wordings<SignInReason, SignInError>;
