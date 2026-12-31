/**
 * Minimal English locale dictionary.
 *
 * The `| t` filter looks up `text_key` strings here. Missing keys fall through
 * to the raw key.
 *
 * The login makes its text keys from the names of its steps (`sign-in-driver.ts`):
 *   - Step titles:       `<step>.title`
 *   - Step descriptions: `<step>.description`, or `<step>.description.sso`
 *     when the step offers sign-in providers and `.providers` when it offers
 *     nothing else (both fall back to the plain key).
 *     The client asks for `<step>.description.custom_identifier` instead when
 *     the identifier the step collects is not an email (`stepTexts`, liquid.ts)
 *   - Field labels:      `<step>.field.<field>`
 *   - Action labels:     `<step>.action.<action>`
 */
export const en: Record<string, string> = {
  // ═══════════════════════════════════════════════════════════════════════════
  // Step: identifier (email entry — first screen)
  // ═══════════════════════════════════════════════════════════════════════════
  "identifier.title": "Sign in",
  "identifier.description": "Enter your email to continue",
  // When the sign-in answers an OAuth client's authorization request: the
  // application the visitor signs in to. The page fills in `{client}`.
  "identifier.description.client": "to continue to {client}",
  "identifier.description.providers": "Choose how you want to continue",
  // When the schema's identifier is not an email (`x-identifier: employee_number`),
  // so the sentence cannot name it: the field's own label does.
  "identifier.description.custom_identifier": "Enter your details to continue",
  "identifier.field.email": "Email",
  "identifier.field.email.placeholder": "you@example.com",
  "identifier.field.password": "Password",
  "identifier.action.submit": "Sign in",
  "identifier.action.continue": "Continue",
  "identifier.action.passkey": "Sign in with a passkey",
  "identifier.action.register.lead": "Don't have an account? ",
  "identifier.action.register.link": "Sign up",

  // ═══════════════════════════════════════════════════════════════════════════
  // Step: register-password (password entry — registration path)
  // ═══════════════════════════════════════════════════════════════════════════
  "register-password.title": "Create your password",
  "register-password.description": "Choose a secure password for your account",
  "register-password.field.password": "Password",
  "register-password.action.submit": "Sign up",
  "register-password.action.back": "Back",

  // ═══════════════════════════════════════════════════════════════════════════
  // Step: passkey-enroll (mandatory passkey ceremony — passkey-only path)
  // ═══════════════════════════════════════════════════════════════════════════
  "passkey-enroll.title": "Set up your passkey",
  "passkey-enroll.description": "Use Face ID, Touch ID, or your device PIN to create a passkey.",
  "passkey-enroll.action.passkey_register": "Set up passkey",

  // ═══════════════════════════════════════════════════════════════════════════
  // Step: done (terminal — signed-in confirmation)
  // ═══════════════════════════════════════════════════════════════════════════
  "done.title": "You're signed in",
  "done.description": "",

  // ═══════════════════════════════════════════════════════════════════════════
  // Step: consent (inserted by the server before it answers an OAuth client
  // that is not the project's own). `{client}` is the client's name, which the
  // page fills in whatever a template passes to the title. A scope's line
  // is `consent.scope.<scope>`, and its group's name `consent.group.<group>`;
  // without one the scope or the group itself is shown. Each API defines its
  // own scopes, so their lines come from the app that asks for consent to it
  // (its `locales`), not from here.
  // ═══════════════════════════════════════════════════════════════════════════
  "consent.title": "Authorize {client}",
  "consent.description":
    "This app is asking to act for you. Check who is asking before you allow it.",
  "consent.client": "App",
  "consent.document": "Name published by",
  "consent.redirect": "Returns you to",
  "consent.loopback_warning":
    "This goes to a program on your device. Any program on it can use this app's name, so allow it only if you started this sign-in yourself.",
  "consent.resource": "Asks for access to",
  "consent.scopes": "Permissions",
  "consent.no_scopes": "Nothing beyond signing you in.",
  "consent.access.read": "View",
  "consent.access.change": "Create and change",
  "consent.access.delete": "Delete",
  "consent.count": "{granted} of {requested}",
  "consent.details": "Show details",
  "consent.required": "Tick at least one permission to allow, or deny.",
  "consent.offline_hint": "Untick it to sign in again each time access runs out.",
  "consent.scope.offline_access": "Stay connected until your session ends",
  "consent.action.accept": "Allow",
  "consent.action.deny": "Deny",
  // The server refused an allow that grants none of the API's scopes; the
  // consent step stays.
  "error.consent_scopes_invalid":
    "The app needs at least one of the permissions it asks for. Choose one, or deny.",
  // The page was opened for an OAuth request that has ended or belongs to
  // another browser.
  "error.auth_request_invalid":
    "This sign-in request has expired or was opened in another browser. Go back to the app and start again.",

  // --- Steps: password and register ---
  "password.title": "Sign in",
  "password.description": "Enter your password",
  "password.description.sso": "Enter your password or continue with your sign-in provider",
  "password.field.password": "Password",
  "password.action.signin": "Sign in",
  "password.action.passkey": "Sign in with a passkey",
  "password.action.back": "Back",

  "register.title": "Create your account",
  "register.description": "Enter your details to get started",
  "register.description.client": "to continue to {client}",
  "register.description.providers": "Choose how you want to continue",
  "register.field.email": "Email",
  "register.field.email.placeholder": "you@example.com",
  "register.field.password": "Password",
  "register.field.givenName": "Given name",
  "register.field.familyName": "Family name",
  "register.field.companyName": "Company name",
  // Native <input type="date"> localizes its own display format to the user's
  // locale and submits ISO YYYY-MM-DD — no placeholder/help format hint needed.
  "register.field.dateOfBirth": "Date of birth",
  "register.field.country": "Country",
  "register.field.country.placeholder": "Select your country",
  "register.field.terms": "I agree to the terms of service",
  "register.action.password": "Continue with password",
  "register.action.passkey": "Continue with a passkey",
  "register.action.submit": "Sign up",
  "register.action.sign_in.lead": "Already have an account? ",
  "register.action.sign_in.link": "Sign in",

  // --- Step: passkey-first (first step where a passkey is offered first) ---
  "passkey-first.title": "Sign in",
  "passkey-first.description": "Use your passkey to continue",
  "passkey-first.action.passkey": "Continue with passkey",
  // Leads to the identifier step. Neutral: this step collects no identifier,
  // so nothing here says whether it is an email.
  "passkey-first.action.email_fallback": "Sign in another way",

  // --- Step: passkey (a passkey of a person who is known: second factor, or to confirm it is them) ---
  "passkey.title": "Continue with a passkey",
  "passkey.description": "Use your passkey to continue",
  "passkey.action.passkey": "Use a passkey",

  // --- Step: register-passkey (after the password at sign-up) ---
  "register-passkey.title": "Set up a passkey",
  "register-passkey.description": "Sign in faster next time with a passkey on this device",
  "register-passkey.action.passkey_register": "Create a passkey",
  "register-passkey.action.skip": "Skip for now",

  // --- Shared actions ---
  "submit.continue": "Continue",
  "submit.signin": "Sign in",
  "action.forgot_password": "Forgot password?",
  // The password toggle's name, the same in both states: `aria-pressed`
  // carries whether the password is shown.
  "action.show_password": "Show password",
  "action.cancel": "Cancel",
  // For a step with no `<step>.action.back` of its own (`backFallback`,
  // liquid.ts).
  "action.back": "Back",
  // Beside the account a step signs in to (`step.identifier`): goes back to
  // the step that collects the identifier.
  "action.use_another_account": "Use another account",
  "action.back_to_sign_in": "Back to sign in",

  // --- SSO ---
  "sso.redirect.title": "Redirecting to your provider…",
  // `{name}` is replaced with the provider's own name by <zl-sso-providers>,
  // so one key covers every vendor the project enables.
  "sso.continue_with": "Continue with {name}",
  "sso.divider": "or",

  // ═══════════════════════════════════════════════════════════════════════════
  // Step: register-sso (the provider returned someone new — collect the rest)
  // ═══════════════════════════════════════════════════════════════════════════
  "register-sso.title": "Finish creating your account",
  "register-sso.description": "We need a little more to set you up",
  "register-sso.field.email": "Email",
  "register-sso.action.submit": "Create account",

  // ═══════════════════════════════════════════════════════════════════════════
  // Step: sso-conflict (that email already has an account here)
  // ═══════════════════════════════════════════════════════════════════════════
  "sso-conflict.title": "You already have an account",
  "sso-conflict.description": "Sign in the way you usually do to continue",
  "sso-conflict.field.password": "Password",
  "sso-conflict.action.submit": "Sign in",
  "sso-conflict.action.passkey": "Use a passkey",
  "sso-again.title": "Confirm that it's you",
  "sso-again.description": "Sign in with your provider again to continue",

  // --- Passkey ceremony ---
  "passkey.pending.status": "Waiting for your passkey…",

  // --- Passkey errors ---
  // Covers both user dismissal and any close the browser reports as
  // NotAllowedError — it fires for login and registration ceremonies alike.
  "error.passkey_cancelled": "Passkey authentication failed.",
  "error.passkey_timeout": "The passkey request timed out. Please try again.",
  // Neutral: the identifier may not be an email, and the account may have no
  // password.
  "error.passkey_setup_failed": "Passkey registration did not complete. Please try again.",
  "error.passkey_unsupported": "This device does not support passkeys",
  "error.passkey_failed": "Something went wrong. Please try again.",
  "error.passkey_invalid": "This passkey could not be verified. Please try again.",
  "error.sso_creation_disabled":
    "There is no account for this sign-in, and new accounts cannot be created with this provider.",
  "error.restart_required": "Your sign-in could not be continued. Please start again.",
  "error.sign_in_cookie_missing":
    "Your sign-in could not continue because this browser did not send its sign-in cookie. Reload the page, or open the sign-in page in its own tab. If this keeps happening, allow cookies for this site.",
  "error.sso_user_schema_mismatch":
    "This account can't sign in with this provider. Please try another way to sign in, or contact your administrator.",
  "error.sso_account_mismatch":
    "You chose a different account at your sign-in provider. Sign in again with the account you used before.",
  "error.sso_verified_unique_value_changed":
    "Your sign-in provider confirmed this value, so it can't be changed here.",
  "error.sso_user_cannot_be_created":
    "We can't create your account with this sign-in method. Please contact support.",
  "error.user_already_exists": "An account with these details already exists.",
  "error.sign_up_closed": "New accounts can't be created here. Sign in if you already have one.",
  "error.unmet_authentication_requirements":
    "More verification is needed to continue. Use another method, or use a passkey with its PIN or biometric check.",
  // The sign-up check before a password account is created, and its limits.
  "error.signup_check_failed": "We couldn't create your account. Please try again.",
  "error.signup_rate_limited": "Too many attempts. Please wait a minute and try again.",
  "error.signup_secure_connection":
    "Creating an account needs a secure connection. Open this page with https://.",

  // --- Notices: why the login moved from sign-up to sign-in by itself ---
  // Shows on the password step, whose `step.identifier` says nothing of the
  // identifier's type, so it names none: the account chip below shows it.
  "notice.user_already_exists":
    "An account with these details already exists. Sign in to continue.",

  // --- Field / form errors ---
  "error.email_required": "Please enter an email address",
  "error.email_invalid": "Please enter a valid email",
  "error.password_required": "Please enter a password",
  // Only where the server has said who the person is. Otherwise the page can't
  // tell a wrong password from an unknown login name (`sign_in_refused`).
  "error.password_incorrect": "Wrong password.",
  "error.sign_in_refused": "These details don't match an account. Please try again.",
  "error.password_history_depth": "You used this password before. Please choose another one.",
  "error.required": "This field is required.",

  // --- Generic field-rule fallbacks ({0} = field label) ---
  // Used by `localiseErrorKeys` (liquid.ts) when no field-specific
  // entry exists for a server-emitted `error.<field>_<rule>` key.
  "error.field_required": "{0} is required.",
  "error.field_format": "Please enter a valid {0}.",
  "error.field_min_length": "{0} is too short.",
  "error.field_max_length": "{0} is too long.",
  "error.field_min_length_value": "{0} must be at least {1} characters.",
  "error.field_min_length_value.one": "{0} must be at least {1} character.",
  "error.field_max_length_value": "{0} must be at most {1} characters.",
  "error.field_max_length_value.one": "{0} must be at most {1} character.",
  "error.field_invalid": "Please check {0}.",

  // --- Field hints from validation rules ({0} = the rule's bound) ---
  // Shown under a field before anything is typed, by `fieldRuleHint`
  // (liquid.ts), when the field has no `.help` text of its own.
  "hint.field_min_length": "At least {0} characters.",
  "hint.field_min_length.one": "At least {0} character.",
  "hint.field_max_length": "At most {0} characters.",
  "hint.field_max_length.one": "At most {0} character.",

  // --- Sign-in form-level alert ---
  "error.sign_in_server.title": "We couldn't complete your sign in.",
  "error.sign_in_server.body": "Please try again in a few minutes",
  "error.sso_cancelled.title": "Sign-in cancelled",
  "error.sso_cancelled.body":
    "You cancelled signing in with the provider, or it declined the request. You can try again or use another method.",
  "error.sso_failed.title": "Sign-in failed",
  "error.sso_failed.body": "The sign-in could not be completed. Please try again.",
  "error.more_info": "More information",
};

export type Locale = Record<string, string>;
