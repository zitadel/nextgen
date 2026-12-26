import { getDefaultHumanUserSchema, SETUP_USE_CASES } from "@zitadel/config/defaults";
import { describe, expect, it } from "vitest";

import { de } from "./orchestrator/locales/de.js";
import { en } from "./orchestrator/locales/en.js";
import { it as italian } from "./orchestrator/locales/it.js";
import { builtinLocales } from "./locales.js";

describe("built-in locale dictionaries", () => {
  it("keeps translated locale keys aligned with English", () => {
    const englishKeys = Object.keys(en).sort();

    expect(Object.keys(de).sort()).toEqual(englishKeys);
    expect(Object.keys(italian).sort()).toEqual(englishKeys);
  });

  // The schema's identifier may be an employee number rather than an email.
  // The variants show only for such an identifier; the other keys show on
  // steps that cannot tell what it is.
  it.each(Object.entries(builtinLocales))(
    "names no email where the identifier may be another field (%s)",
    (_, locale) => {
      for (const key of [
        "identifier.description.custom_identifier",
        "passkey-first.action.email_fallback",
        "notice.user_already_exists",
        "error.sign_in_refused",
        "error.password_incorrect",
        "error.passkey_invalid",
      ]) {
        expect(locale[key], key).toBeDefined();
        expect(locale[key], key).not.toMatch(/mail/i);
      }
    },
  );

  // A field without words shows its own name in English, in every language.
  // `sign-in-driver.spec.ts` checks the words of the screens themselves.
  it.each(Object.entries(builtinLocales))(
    "names every field of the schemas a new project starts with (%s)",
    (_, locale) => {
      for (const useCase of SETUP_USE_CASES) {
        const { properties = {} } = getDefaultHumanUserSchema({ useCase });
        for (const name of Object.keys(properties)) {
          expect(locale, useCase).toHaveProperty([`register.field.${name}`]);
        }
      }
    },
  );

  it.each(Object.entries(builtinLocales))("words a provider's button (%s)", (_, locale) => {
    // `<zl-sso-providers>` puts the provider's name in the place of `{name}`. A
    // translation without it would render the same label for every provider.
    expect(locale["sso.continue_with"]).toContain("{name}");
    expect(locale["sso.divider"]).toBeTruthy();
    expect(locale["sso.redirect.title"]).toBeTruthy();
  });
});
