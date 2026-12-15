import { describe, expect, it } from "vitest";

import { PUBLISH_WORDINGS } from "@/cli/core/error-support/publish";
import type { Advice } from "@/cli/core/error-support/wording";
import { PublishError, type PublishReason } from "@/lib/publish/errors";

/**
 * The advice a publish refusal gets, with the folder the run acts on.
 *
 * @param error - The refusal.
 * @returns The advice its wording gives.
 */
function adviceFor(error: PublishError): Advice {
  const wording = PUBLISH_WORDINGS[error.reason];

  return typeof wording === "function" ? wording(error) : wording;
}

/**
 * A publish refusal for one reason, with the facts its wording is filled from.
 *
 * @param reason - Why it is refused.
 * @param details - The facts the refusal carries.
 * @param advice - The facts only the CLI's wording reads.
 * @returns The refusal.
 */
function refusal(
  reason: PublishReason,
  details: Record<string, unknown>,
  advice: Record<string, unknown> = {},
): PublishError {
  return new PublishError("refused", { code: "E_VALIDATION", reason, details, advice });
}

const SET_SECRET = {
  id: "variable:set",
  args: { name: "SHOP_SECRET" },
  flags: { secret: true, preview: false },
};

describe("PUBLISH_WORDINGS", () => {
  const cases = [
    {
      name: "a missing client secret, which the command publishes as a secret",
      error: refusal(
        "publish-client-secret-missing",
        { variable: "SHOP_SECRET", client: "web", file: "shop.json" },
        { preview: false },
      ),
      expected: {
        hint: "Publish it as a secret with the command below, then deploy again.",
        next: [SET_SECRET],
      },
    },
    {
      name: "a missing client secret in a preview, which the command publishes to the preview",
      error: refusal(
        "publish-client-secret-missing",
        { variable: "SHOP_SECRET", client: "web", file: "shop.json" },
        { preview: true },
      ),
      expected: {
        hint: "Publish it as a secret with the command below, then deploy again.",
        next: [{ ...SET_SECRET, flags: { secret: true, preview: true } }],
      },
    },
    {
      name: "a client secret that is not a secret",
      error: refusal(
        "publish-client-secret-not-secret",
        { variable: "SHOP_SECRET", client: "web", file: "shop.json", secret: false },
        { preview: false },
      ),
      expected: {
        hint: "A client secret must be a secret variable: publish it with the command below.",
        next: [SET_SECRET],
      },
    },
    {
      name: "a missing connection client secret",
      error: refusal(
        "publish-connection-variable-missing",
        { variable: "ACME_SECRET", field: "client_secret", file: "acme.json" },
        { preview: false },
      ),
      expected: {
        hint: "Publish it with the command below, then deploy again.",
        next: [
          {
            id: "variable:set",
            args: { name: "ACME_SECRET" },
            flags: { secret: true, preview: false },
          },
        ],
      },
    },
    {
      name: "a missing connection client id, which the command publishes as plain",
      error: refusal(
        "publish-connection-variable-missing",
        { variable: "ACME_ID", field: "client_id", file: "acme.json" },
        { preview: false },
      ),
      expected: {
        hint: "Publish it with the command below, then deploy again.",
        next: [
          {
            id: "variable:set",
            args: { name: "ACME_ID" },
            flags: { secret: false, preview: false },
          },
        ],
      },
    },
    {
      name: "a connection client secret held as a plain variable",
      error: refusal(
        "publish-connection-variable-wrong-kind",
        { variable: "ACME_SECRET", field: "client_secret", file: "acme.json", secret: false },
        { preview: false },
      ),
      expected: {
        hint: "The client secret must be a secret variable: publish it with the command below.",
        next: [
          {
            id: "variable:set",
            args: { name: "ACME_SECRET" },
            flags: { secret: true, preview: false },
          },
        ],
      },
    },
    {
      name: "a connection client id held as a secret variable",
      error: refusal(
        "publish-connection-variable-wrong-kind",
        { variable: "ACME_ID", field: "client_id", file: "acme.json", secret: true },
        { preview: false },
      ),
      expected: {
        hint: "The client id must be a plain variable the engine can read back: publish it with the command below, without --secret.",
        next: [
          {
            id: "variable:set",
            args: { name: "ACME_ID" },
            flags: { secret: false, preview: false },
          },
        ],
      },
    },
    {
      name: "a client id and secret that name one variable",
      error: refusal("publish-credentials-share-variable", {
        variable: "ACME",
        file: "acme.json",
      }),
      expected: {
        hint: "Give each its own variable: a plain one for the client id, a secret one for the client secret.",
      },
    },
    {
      name: "a literal client secret, which the command fixes by publishing a secret",
      error: refusal("publish-validation-failed", {
        issues: [
          { rule: "connection/literal-secret", path: "acme.json", message: "holds a value" },
        ],
      }),
      expected: {
        hint: 'Publish a secret with the command below and reference it as "${{ NAME }}".',
        next: [{ id: "variable:set", args: { name: "NAME" }, flags: { secret: true } }],
      },
    },
    {
      name: "a refusal of a file, which names the files to fix",
      error: refusal("publish-validation-failed", {
        issues: [{ rule: "flow/broken", path: "login.json", message: "is broken" }],
      }),
      expected: {
        hint: "Fix the files named above and rerun; no changes were made.",
      },
    },
    {
      name: "a refused key, which also names a newer server",
      error: refusal("publish-validation-failed", {
        issues: [
          {
            rule: "contract/schema",
            path: "human-user.json",
            message: "properties.firstName minimumLength is not an allowed key",
          },
        ],
      }),
      expected: {
        hint: "Fix the files named above and rerun; no changes were made. A key a newer Zitadel server added needs a CLI as new as the server.",
      },
    },
    {
      name: "a release body the API does not take, which has no advice",
      error: refusal("publish-release-body-invalid", { issues: [] }),
      expected: {},
    },
  ];

  it.each(cases)("advises on $name", ({ error, expected }) => {
    expect(adviceFor(error)).toEqual(expected);
  });

  it.each(cases)("leaves no placeholder unfilled in $name", ({ error }) => {
    expect(adviceFor(error).hint ?? "").not.toMatch(/\{[\w-]+\}/);
  });
});
