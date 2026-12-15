import { CUSTOM_PROVIDER } from "@zitadel/config/idp";

import type { IdpError, IdpReason } from "@/lib/idp/errors";

import type { Wordings } from "./wording";

/**
 * The flags a refusal lists, so its wording can count them.
 *
 * @param error - The refusal, with the flags it names.
 * @returns The flags the refusal lists, none when it lists none.
 */
function flagsOf(error: IdpError): readonly unknown[] {
  const flags = error.details.flags;
  return Array.isArray(flags) ? flags : [];
}

/**
 * What the CLI says of each reason `lib/idp` states, keyed by reason.
 *
 * @remarks
 * A setting that accompanies a catalog provider reads "it" for one flag and
 * "them" for more, so its wording counts the flags.
 */
export const IDP_WORDINGS = {
  "idp-setting-invalid": {
    hint: "Fix {flag} and run the command again.",
  },
  "idp-setting-needs-custom": (error) => {
    return {
      hint: `Add {provider} ${CUSTOM_PROVIDER}, or remove {remainder}.`,
      values: {
        provider: String(error.details.provider),
        remainder:
          new Intl.PluralRules("en").select(flagsOf(error).length) === "one" ? "it" : "them",
      },
    };
  },
  "idp-provider-unknown": (error) => {
    const known = Array.isArray(error.details.known) ? error.details.known : [];
    return {
      hint: "Use one of {known}.",
      values: { known: known.join(", ") },
    };
  },
  "idp-custom-incomplete": {
    hint: "Describe the connection, e.g. {example}",
  },
} as const satisfies Wordings<IdpReason, IdpError>;
