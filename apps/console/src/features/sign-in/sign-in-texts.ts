import { consentTexts } from "@/features/sign-in/consent-texts";

/**
 * The steps whose card says only what it is: on the console's own sign-in a
 * line under "Sign in" or "Create account" repeats the heading. An empty text
 * draws no line.
 */
const NO_DESCRIPTION = {
  "identifier.description": "",
  "password.description": "",
  "register.description": "",
};

/**
 * What the console's sign-in hands the widget as `locales`, over the widget's
 * own texts: the consent step's words for the Zitadel API's scopes
 * ({@link consentTexts}) and the cards' headings without a line under them.
 * German already titles the sign-up card "Konto erstellen".
 */
export const signInTexts = {
  en: { ...consentTexts.en, ...NO_DESCRIPTION, "register.title": "Create account" },
  de: { ...consentTexts.de, ...NO_DESCRIPTION },
  it: { ...consentTexts.it, ...NO_DESCRIPTION, "register.title": "Crea account" },
};
