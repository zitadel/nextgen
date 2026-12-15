import { describe, expect, it } from "vitest";

import type { Advice } from "@/cli/core/error-support/wording";
import { IDP_WORDINGS } from "@/cli/core/error-support/idp";
import { IdpError } from "@/lib/idp";

const rows = [
  {
    reason: "idp-setting-invalid",
    error: new IdpError("--slug: is too long", {
      code: "E_VALIDATION",
      reason: "idp-setting-invalid",
      details: { flag: "--slug" },
    }),
    hint: "Fix {flag} and run the command again.",
  },
  {
    reason: "idp-setting-needs-custom",
    error: new IdpError("--issuer only applies to a custom connection", {
      code: "E_VALIDATION",
      reason: "idp-setting-needs-custom",
      details: { flags: ["--issuer"], provider: "--provider" },
    }),
    hint: "Add {provider} custom, or remove {remainder}.",
    values: { provider: "--provider", remainder: "it" },
  },
  {
    reason: "idp-provider-unknown",
    error: new IdpError("Unknown provider okta", {
      code: "E_VALIDATION",
      reason: "idp-provider-unknown",
      details: { known: ["google", "custom"] },
    }),
    hint: "Use one of {known}.",
    values: { known: "google, custom" },
  },
  {
    reason: "idp-custom-incomplete",
    error: new IdpError("A custom connection needs --slug", {
      code: "E_VALIDATION",
      reason: "idp-custom-incomplete",
      details: { missing: ["--slug"], example: "--provider custom ..." },
    }),
    hint: "Describe the connection, e.g. {example}",
  },
];

/**
 * The advice the table gives a refusal, with a wording that is a function
 * worked out from the refusal itself.
 *
 * @param error - The refusal.
 * @returns The advice for its reason.
 */
function adviceOf(error: IdpError): Advice {
  const wording = IDP_WORDINGS[error.reason];
  return typeof wording === "function" ? wording(error) : wording;
}

describe("the CLI's advice on each identity-provider reason", () => {
  it.each(rows)("words the $reason reason with its hint", ({ error, hint }) => {
    expect(adviceOf(error)).toMatchObject({ hint });
  });

  it.each(rows)("gives the $reason reason its filled values", ({ error, values }) => {
    expect(adviceOf(error).values).toEqual(values);
  });

  it.each(rows)("fills every {name} in the $reason hint from its facts", ({ error }) => {
    const advice = adviceOf(error);
    const names = [...(advice.hint ?? "").matchAll(/\{([\w-]+)\}/g)].map((match) => {
      return match[1] ?? "";
    });
    const known = new Set([...Object.keys(error.details), ...Object.keys(advice.values ?? {})]);

    expect(names.filter((name) => !known.has(name))).toEqual([]);
  });

  it("says it for one flag and them for more", () => {
    const error = new IdpError("--issuer, --scopes only applies to a custom connection", {
      code: "E_VALIDATION",
      reason: "idp-setting-needs-custom",
      details: { flags: ["--issuer", "--scopes"], provider: "--provider" },
    });

    expect(adviceOf(error).values).toEqual({ provider: "--provider", remainder: "them" });
  });
});
