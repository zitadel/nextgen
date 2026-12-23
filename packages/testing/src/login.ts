import type { Locator, Page } from "@playwright/test";

/**
 * Helpers that drive the `<zitadel-login>` widget through complete auth
 * ceremonies, built on the widget's documented automation hooks
 * (`zitadel-field-*` / `zitadel-input-*` on fields, `zitadel-action-*` on
 * actions — see packages/components/README.md).
 *
 * They branch only on widget-observable state (which fields and actions it
 * renders), because the project's settings and the login's own options decide
 * what that is; they never assert app state. Callers navigate to the widget
 * first and assert their own signed-in surface afterwards. A step no ceremony
 * covers, such as a second factor, is driven via `loginAction` / `loginField`.
 */

export interface LoginActionOptions {
  /**
   * Accessible-name fallback for templates that do not emit the documented
   * `data-testid` hooks: adds role-based button/link candidates.
   */
  name?: RegExp;
}

export interface LoginFieldOptions {
  /** Label fallback for templates that do not emit the documented hooks. */
  label?: RegExp;
}

/**
 * One optional registration field, filled only when the sign-up asks for it.
 * The value's type picks the control: a boolean drives a checkbox
 * (`zl-checkbox`), a string first tries a select (`zl-select`) and falls
 * back to filling a text-like input.
 */
export interface ProfileEntry {
  /** Normalised field hook token, e.g. `givenName`. */
  field: string;
  value: string | boolean;
  /** Label fallback for text-like inputs on templates without hooks. */
  label?: RegExp;
}

export interface LoginCredentials {
  email: string;
  password: string;
}

export interface RegistrationDetails {
  email: string;
  /** Extra fields the user schema asks for at sign-up, filled if rendered. */
  profile?: ProfileEntry[];
}

export interface PasswordRegistrationDetails extends RegistrationDetails {
  password: string;
}

/**
 * A union locator resolves in DOM order across the whole page, so every
 * candidate built from a broad selector — accessible names, labels, the
 * generic `data-action` attribute — is scoped to the `<zitadel-login>`
 * host; otherwise a same-named control in the app's own chrome (header
 * nav, footer forms) could win the union. The host element exists no
 * matter what the tenant's template renders, so these fallbacks keep
 * working for custom templates that emit no automation hooks — the case
 * they exist for. The `zitadel-*` testid hooks and the `zl-button` atom
 * are namespaced and stay page-global.
 */
function widgetRoot(page: Page): Locator {
  return page.locator("zitadel-login");
}

/**
 * Escape a value for use inside a double-quoted CSS attribute selector,
 * per the CSSOM "serialize a string" rules: NUL becomes U+FFFD, control
 * characters become hex code-point escapes, quote and backslash are
 * backslash-escaped. C1 controls (U+0080–U+009F) are escaped too — CSSOM
 * itself leaves them literal, but the escaped form is equivalent and
 * survives stricter-than-spec selector parsers. Any action name yields a
 * parseable selector.
 */
function cssAttributeValue(value: string): string {
  let out = "";
  for (const ch of value) {
    const code = ch.codePointAt(0) ?? 0;
    if (code === 0) {
      out += "�";
    } else if (code <= 0x1f || (code >= 0x7f && code <= 0x9f)) {
      out += `\\${code.toString(16)} `;
    } else if (ch === '"' || ch === "\\") {
      out += `\\${ch}`;
    } else {
      out += ch;
    }
  }
  return out;
}

/**
 * Locator for one of the login's actions by its name (`submit`, `passkey`,
 * `register`, …). Matches every hook shape the default template emits — host
 * testid, native shadow button/link testids, and the raw
 * `action`/`data-action` attributes.
 */
export function loginAction(page: Page, action: string, options: LoginActionOptions = {}): Locator {
  // Escaped before it goes into the attribute selectors, so that an exotic
  // name a caller passes cannot break the whole union's parsing.
  const attributeSafe = cssAttributeValue(action);
  let candidates = page
    .getByTestId(`zitadel-action-${action}`)
    .or(page.getByTestId(`zitadel-action-${action}-button`))
    .or(page.getByTestId(`zitadel-action-${action}-link`))
    .or(page.locator(`zl-button[action="${attributeSafe}"]`))
    .or(widgetRoot(page).locator(`[data-action="${attributeSafe}"]`));
  if (options.name) {
    candidates = candidates
      .or(widgetRoot(page).getByRole("button", { name: options.name }))
      .or(widgetRoot(page).getByRole("link", { name: options.name }));
  }
  return candidates.first();
}

/**
 * Locator for a login field's input by its name (`email`, `password`, a
 * user-schema property name).
 */
export function loginField(page: Page, field: string, options: LoginFieldOptions = {}): Locator {
  let candidates = page
    .getByTestId(`zitadel-input-${field}`)
    .or(page.getByTestId(`zitadel-field-${field}`).locator("input"));
  if (options.label) {
    // By role, not `getByLabel`: a label lookup also matches other controls
    // named after the field, such as the password field's "Show password"
    // toggle. Every field this fills is a text input.
    candidates = candidates.or(widgetRoot(page).getByRole("textbox", { name: options.label }));
  }
  return candidates.first();
}

/** Click a login action (auto-waits like any locator click). */
export async function clickLoginAction(
  page: Page,
  action: string,
  options?: LoginActionOptions,
): Promise<void> {
  await loginAction(page, action, options).click();
}

/** Fill a login field (auto-waits like any locator fill). */
export async function fillLoginField(
  page: Page,
  field: string,
  value: string,
  options?: LoginFieldOptions,
): Promise<void> {
  await loginField(page, field, options).fill(value);
}

/**
 * Sign in with email and password from the login's first screen. Handles both
 * the default split shape (identifier → password) and a login that asks for
 * both on one screen (`steps="one"`).
 */
export async function loginWithPassword(
  page: Page,
  { email, password }: LoginCredentials,
): Promise<void> {
  await emailField(page).fill(email);
  const password_ = passwordField(page);
  if (!(await password_.isVisible().catch(() => false))) {
    await loginAction(page, "submit").click();
  }
  await password_.fill(password);
  await loginAction(page, "submit").click();
}

/**
 * Sign in with a passkey. With `email`, fills the identifier and takes the
 * step's passkey action; without, taps the entry step's passkey action
 * directly (discoverable-credential one-tap, e.g. a login with
 * `first="passkey"`). Pair with `enableVirtualPasskey` / the `passkey` fixture in
 * headless runs — the ceremony completes automatically once the widget
 * issues the WebAuthn challenge.
 */
export async function loginWithPasskey(
  page: Page,
  options: { email?: string } = {},
): Promise<void> {
  if (options.email !== undefined) {
    await emailField(page).fill(options.email);
  }
  await loginAction(page, "passkey").click();
}

/**
 * Register a new user with a password: go to the sign-up, fill in what it
 * asks for, continue on the password path, and submit the password. Ends when
 * the final submit is clicked — assert your app's signed-in surface
 * afterwards. What the login shows after that (e.g. the offer of a passkey,
 * `offerPasskey`) needs caller-side handling after this returns.
 */
export async function registerWithPassword(
  page: Page,
  { email, password, profile }: PasswordRegistrationDetails,
): Promise<void> {
  await advanceToRegistration(page, email, profile);
  // Continue with password unless the login asks for it on the same screen.
  const password_ = passwordField(page);
  if (!(await password_.isVisible().catch(() => false))) {
    await loginAction(page, "submit").click();
  }
  await password_.fill(password);
  await loginAction(page, "submit").click();
}

/**
 * Register a new user with a passkey: go to the sign-up, fill in what it asks
 * for, and take its `passkey_register` action. Requires an authenticator (see
 * `loginWithPasskey`). The ceremony completes the registration.
 */
export async function registerWithPasskey(
  page: Page,
  { email, profile }: RegistrationDetails,
): Promise<void> {
  await advanceToRegistration(page, email, profile);
  await loginAction(page, "passkey_register").click();
}

function emailField(page: Page): Locator {
  return loginField(page, "email", { label: /email/i });
}

function passwordField(page: Page): Locator {
  return loginField(page, "password", { label: /password/i });
}

/**
 * Take the sign-in's link to the sign-up, unless the page opened on the
 * sign-up already, and fill in what it asks for. An unknown email does not
 * lead there by itself: the login never tells whether somebody has an account.
 *
 * The sign-up's own link back to the sign-in is what tells it from the other
 * screens, in any language. Waiting for it also keeps the optional fields from
 * being looked for on the screen that is about to go.
 */
async function advanceToRegistration(
  page: Page,
  email: string,
  profile: ProfileEntry[] | undefined,
): Promise<void> {
  const register = loginAction(page, "register");
  const registrationStep = loginAction(page, "sign_in");
  await register.or(registrationStep).first().waitFor({ state: "visible", timeout: 30_000 });
  if (await register.isVisible().catch(() => false)) {
    await register.click();
    await registrationStep.waitFor({ state: "visible", timeout: 30_000 });
  }
  await emailField(page).fill(email);
  for (const entry of profile ?? []) {
    await fillProfileEntry(page, entry);
  }
}

/**
 * Fill one registration field with the verb its control needs: booleans
 * check the `zl-checkbox` native input, strings prefer the `zl-select`
 * native select (option matched by value, falling back to label) and
 * otherwise fill a text-like input. The select/checkbox natives carry the
 * name-first testids the atoms document (`zitadel-select-*`,
 * `zitadel-checkbox-*`); templates without those hooks drive such fields
 * via their own locators.
 */
async function fillProfileEntry(page: Page, entry: ProfileEntry): Promise<void> {
  if (typeof entry.value === "boolean") {
    const checkbox = page.getByTestId(`zitadel-checkbox-${entry.field}`).first();
    if (await checkbox.isVisible().catch(() => false)) {
      await checkbox.setChecked(entry.value);
    }
    return;
  }
  const select = page.getByTestId(`zitadel-select-${entry.field}`).first();
  if (await select.isVisible().catch(() => false)) {
    await select.selectOption(entry.value);
    return;
  }
  await fillIfVisible(loginField(page, entry.field, { label: entry.label }), entry.value);
}

async function fillIfVisible(field: Locator, value: string): Promise<void> {
  if (await field.isVisible().catch(() => false)) {
    await field.fill(value);
  }
}
