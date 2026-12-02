import type { CreateFlow201StepConsentScopesItem } from "@zitadel/api/generated/model";

import type { ConsentChoice } from "../atoms/zl-consent.js";
import type { Locale } from "./locales/en.js";

/** The field an accept of the consent step names the granted scopes in. */
export const CONSENT_SCOPES_FIELD = "scopes";

/**
 * The consent step's scopes as `<zl-consent>`'s `choices`, worded: a scope's
 * line is its `text_key` through the locale, and its group the resource's
 * `consent.resource.<resource>`. A scope with no line in the locale shows
 * itself, as the token will carry it; a resource with none shows its name
 * with spaces for underscores. An API defines its own scopes, so no
 * dictionary can list them all.
 */
export function consentChoices(scopes: unknown, locale: Locale): ConsentChoice[] {
  if (!Array.isArray(scopes)) return [];
  return scopes.flatMap((entry: unknown): ConsentChoice[] => {
    const scope = (entry ?? {}) as Partial<CreateFlow201StepConsentScopesItem>;
    if (typeof scope.name !== "string" || scope.name === "") return [];
    const resource = typeof scope.resource === "string" ? scope.resource : "";
    return [
      {
        name: scope.name,
        label: (scope.text_key && locale[scope.text_key]) || scope.name,
        group: resource,
        group_label: locale[`consent.resource.${resource}`] ?? resource.replaceAll("_", " "),
        access: scope.access ?? "change",
        selected: scope.selected === true,
      },
    ];
  });
}

/** The `<zl-consent>` attributes that make it the visitor's choice. */
export function consentChoiceAttributes(scopes: unknown, locale: Locale): Record<string, string> {
  return {
    name: CONSENT_SCOPES_FIELD,
    choices: JSON.stringify(consentChoices(scopes, locale)),
    "presets-label": locale["consent.presets"] ?? "Choose",
    "read-only-label": locale["consent.preset.read_only"] ?? "Read only",
    "everything-label": locale["consent.preset.everything"] ?? "Everything requested",
    "offline-hint": locale["consent.offline_hint"] ?? "",
  };
}
