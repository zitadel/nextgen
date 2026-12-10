/**
 * The custom Liquid tags of the login templates, apart from the validator in
 * `template.ts` so a renderer can read their names without loading LiquidJS or
 * the validator.
 */

/** The `{% mandatory_gates %}` runtime safety-net tag every template must emit. */
export const MANDATORY_GATES_TAG = "mandatory_gates";

/**
 * The `{% atom %}` tag, which draws one `<zl-*>` atom from a step's data
 * (`tag: "zl-consent", from: consent.props`) instead of the template writing each
 * attribute.
 */
export const ATOM_TAG = "atom";

/** The atoms `{% atom %}` can draw. A test in `@zitadel/components` keeps it complete. */
export const ATOM_NAMES: readonly string[] = [
  "zl-account",
  "zl-alert",
  "zl-avatar",
  "zl-button",
  "zl-card",
  "zl-checkbox",
  "zl-consent",
  "zl-field",
  "zl-icon",
  "zl-page-shell",
  "zl-passkey",
  "zl-pill",
  "zl-select",
  "zl-sso-providers",
];

/**
 * Custom Liquid tags the login orchestrator registers beyond the standard
 * set. Validators must register them (as no-ops) or parsing valid templates
 * fails; `@zitadel/components` registers the real implementations.
 */
export const TEMPLATE_TAGS = [MANDATORY_GATES_TAG, ATOM_TAG] as const;
