/**
 * The words an atom shows that a template need not write.
 *
 * Some atoms take a dozen labels as attributes (`<zl-consent>` names each row
 * of its summary) so they also work outside `<zitadel-login>`, with English
 * defaults. Inside the login, each label the template leaves out comes from
 * the login's locale instead, so a template writes the data and the choices
 * and not the dictionary. A label the template writes is kept.
 */
import type { Locale } from "./locales/en.js";

/** For each atom, the label attributes filled from the locale, and their keys. */
export const ATOM_LABEL_KEYS: Readonly<Record<string, Readonly<Record<string, string>>>> = {
  "zl-consent": {
    "client-label": "consent.client",
    "document-label": "consent.document",
    "redirect-label": "consent.redirect",
    "resource-label": "consent.resource",
    "scopes-label": "consent.scopes",
    "no-scopes-label": "consent.no_scopes",
  },
  "zl-passkey": {
    "pending-label": "passkey.pending.status",
    "cancel-label": "action.cancel",
  },
  "zl-sso-providers": {
    "label-format": "sso.continue_with",
  },
};

/**
 * Gives every atom in `scope` the labels it lacks, from the locale. A key the
 * locale does not have leaves the atom's own default.
 */
export function fillAtomLabels(scope: ParentNode, locale: Locale): void {
  for (const [tag, labels] of Object.entries(ATOM_LABEL_KEYS)) {
    for (const el of scope.querySelectorAll(tag)) {
      for (const [attribute, key] of Object.entries(labels)) {
        const words = locale[key];
        if (words !== undefined && !el.hasAttribute(attribute)) {
          el.setAttribute(attribute, words);
        }
      }
    }
  }
}
