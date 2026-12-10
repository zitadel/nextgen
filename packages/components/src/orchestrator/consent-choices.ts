import type { CreateFlow201StepConsentScopesItem } from "@zitadel/api/generated/model";

import type { ConsentChoice } from "../atoms/zl-consent.js";
import type { Locale } from "./locales/en.js";

/** The field an accept of the consent step names the granted scopes in. */
export const CONSENT_SCOPES_FIELD = "scopes";

/**
 * The consent step's scopes as `<zl-consent>`'s `choices`, worded: a scope's
 * line is its `text_key` through the locale, and its group's name
 * `consent.group.<group>`. The words come from the app that asks for
 * consent, through `locales`: each API defines its own scopes, so the
 * component ships none. A scope with no line shows the API's own
 * `description` of it, or else itself, as the token will carry it; a group with no name shows itself with spaces for
 * underscores.
 */
export function consentChoices(scopes: unknown, locale: Locale): ConsentChoice[] {
  if (!Array.isArray(scopes)) return [];
  return scopes.flatMap((entry: unknown): ConsentChoice[] => {
    const scope = (entry ?? {}) as Partial<CreateFlow201StepConsentScopesItem>;
    if (typeof scope.name !== "string" || scope.name === "") return [];
    const group = typeof scope.group === "string" ? scope.group : "";
    return [
      {
        name: scope.name,
        label:
          (scope.text_key && locale[scope.text_key]) ||
          (typeof scope.description === "string" && scope.description) ||
          scope.name,
        group,
        group_label: locale[`consent.group.${group}`] ?? group.replaceAll("_", " "),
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
    "view-label": locale["consent.access.read"] ?? "View",
    "edit-label": locale["consent.access.change"] ?? "Create and change",
    "delete-label": locale["consent.access.delete"] ?? "Delete",
    "count-label": locale["consent.count"] ?? "{granted} of {requested}",
    "details-label": locale["consent.details"] ?? "Show details",
    "offline-hint": locale["consent.offline_hint"] ?? "",
    "required-label":
      locale["consent.required"] ?? "Tick at least one permission to allow, or deny.",
  };
}

/** The attributes of {@link consentChoiceAttributes} that are the step's own, not words. */
export const CONSENT_CHOICE_DATA_ATTRIBUTES = ["name", "choices"] as const;
