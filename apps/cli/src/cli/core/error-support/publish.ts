import type { PublishError, PublishReason } from "@/lib/publish/errors";
import type { Suggestion } from "@/lib/suggestion";
import { UserSchema } from "@/lib/zitadel";

import type { Wordings } from "./wording";

/**
 * The variable-set command a refusal suggests, for one variable.
 *
 * @param name - The variable to publish.
 * @param secret - Whether it is published as a secret.
 * @param preview - Whether it is published to the preview kind.
 * @returns The suggested command.
 */
function setVariable(name: string, secret: boolean, preview: boolean): Suggestion {
  return { id: "variable:set", args: { name }, flags: { secret, preview } };
}

/**
 * A detail the refusal carries as text, or nothing when it does not.
 *
 * @param value - The detail as the error holds it.
 * @returns The text, or an empty string.
 */
function textOf(value: unknown): string {
  return typeof value === "string" ? value : "";
}

/**
 * Whether a detail the refusal carries is set.
 *
 * @param value - The detail as the error holds it.
 * @returns Whether it is `true`.
 */
function isTrue(value: unknown): boolean {
  return value === true;
}

/**
 * A rule finding a validation refusal lists, as its details keep it.
 *
 * @param value - One listed issue.
 * @returns Whether it carries the rule and message the advice reads.
 */
function isFinding(value: unknown): value is { rule: string; message: string } {
  return (
    typeof value === "object" &&
    value !== null &&
    "rule" in value &&
    typeof value.rule === "string" &&
    "message" in value &&
    typeof value.message === "string"
  );
}

/**
 * The issues a validation refusal lists, as the rule and message of each.
 *
 * @param error - The refusal.
 * @returns Every issue that carries a rule and a message.
 */
function findingsOf(error: PublishError): readonly { rule: string; message: string }[] {
  const issues: unknown = error.details.issues;
  if (!Array.isArray(issues)) {
    return [];
  }

  return issues.flatMap((issue: unknown) => {
    return isFinding(issue) ? [issue] : [];
  });
}

/** The command a literal secret is fixed with, which names the variable to make. */
const NAME_AS_SECRET = [
  { id: "variable:set", args: { name: "NAME" }, flags: { secret: true } },
] as const;

/** What the CLI says of each reason a publish is refused before anything is sent. */
export const PUBLISH_WORDINGS = {
  "publish-release-body-invalid": {},
  "publish-client-secret-missing": (error) => {
    return {
      hint: "Publish it as a secret with the command below, then deploy again.",
      next: [setVariable(textOf(error.details.variable), true, isTrue(error.adviceFacts.preview))],
    };
  },
  "publish-client-secret-not-secret": (error) => {
    return {
      hint: "A client secret must be a secret variable: publish it with the command below.",
      next: [setVariable(textOf(error.details.variable), true, isTrue(error.adviceFacts.preview))],
    };
  },
  "publish-credentials-share-variable": {
    hint: "Give each its own variable: a plain one for the client id, a secret one for the client secret.",
  },
  "publish-connection-variable-missing": (error) => {
    return {
      hint: "Publish it with the command below, then deploy again.",
      next: [
        setVariable(
          textOf(error.details.variable),
          textOf(error.details.field) === "client_secret",
          isTrue(error.adviceFacts.preview),
        ),
      ],
    };
  },
  "publish-connection-variable-wrong-kind": (error) => {
    const wantsSecret = textOf(error.details.field) === "client_secret";
    const hint = wantsSecret
      ? "The client secret must be a secret variable: publish it with the command below."
      : "The client id must be a plain variable the engine can read back: publish it with the command below, without --secret.";

    return {
      hint,
      next: [
        setVariable(textOf(error.details.variable), wantsSecret, isTrue(error.adviceFacts.preview)),
      ],
    };
  },
  "publish-validation-failed": (error) => {
    const findings = findingsOf(error);
    const literalSecret = findings.some((finding) => {
      return finding.rule === "connection/literal-secret";
    });
    const refusedKey = findings.some((finding) => {
      return UserSchema.refusesKey(finding);
    });
    const fix = literalSecret
      ? 'Publish a secret with the command below and reference it as "${{ NAME }}".'
      : "Fix the files named above and rerun; no changes were made.";
    const hint = refusedKey
      ? `${fix} A key a newer Zitadel server added needs a CLI as new as the server.`
      : fix;

    return literalSecret ? { hint, next: NAME_AS_SECRET } : { hint };
  },
} as const satisfies Wordings<PublishReason, PublishError>;
