// The binders of the Zitadel login. Each one reads a step's data and returns
// the attributes its atom is drawn with. The generic {% atom %} tag in
// lib/liquid/tags/atom knows nothing of them. This file and atom-tag.ts are
// the only places the two meet.
import type { CreateFlow201Step } from "@zitadel/api/generated/model";

import { escapeAttribute, nonBlank, text } from "../lib/liquid/tags/atom/index.js";
import type { AtomAttributes, AtomBinder, AtomScope } from "../lib/liquid/tags/atom/index.js";
import { consentChoiceAttributes } from "./consent-choices.js";
import type { Locale } from "./locales/en.js";

// The base scope, plus the dictionary of the engine the binder runs in.
export type ZitadelAtomScope = AtomScope & { readonly locale: Locale };

export type ZitadelBinder = AtomBinder<ZitadelAtomScope>;

// Translates a text key, like `{{ key | t }}`.
function translate(scope: ZitadelAtomScope, key: unknown): string {
  return text(scope.filter("t", key));
}

// Escapes text for slot content with the engine's own `escape` filter, the
// one `{{ value }}` uses, so the markup matches what the templates wrote.
function escapeSlot(scope: ZitadelAtomScope, value: string): string {
  return text(scope.filter("escape", value));
}

// ---------------------------------------------------------------- consent

// The summary of what an OAuth client asks for, from the step's `consent`.
const bindConsent: ZitadelBinder = (source, scope) => {
  const consent = (source ?? {}) as NonNullable<CreateFlow201Step["consent"]>;
  const client = consent.client;

  let loopbackWarning: string | undefined;
  if (client?.loopback) {
    loopbackWarning = translate(scope, "consent.loopback_warning");
  }

  return {
    attributes: {
      "data-testid": "zitadel-consent",
      client: client?.name,
      "document-host": nonBlank(client?.document_host),
      "redirect-host": client?.redirect_host,
      "loopback-warning": loopbackWarning,
      resource: nonBlank(consent.resource),
      ...consentChoiceAttributes(consent.scopes, scope.locale),
      "client-label": translate(scope, "consent.client"),
      "document-label": translate(scope, "consent.document"),
      "redirect-label": translate(scope, "consent.redirect"),
      "resource-label": translate(scope, "consent.resource"),
      "scopes-label": translate(scope, "consent.scopes"),
      "no-scopes-label": translate(scope, "consent.no_scopes"),
    },
  };
};

// ----------------------------------------------------------------- fields

type Field = {
  name?: string;
  type?: string;
  text_key?: string;
  value?: unknown;
  autocomplete?: string;
  read_only?: boolean;
  required?: boolean;
  validation?: { const?: unknown; enum?: unknown };
};

// What every field atom has: its name, test hook, label and inline error.
function fieldAttributes(field: Field, scope: ZitadelAtomScope): AtomAttributes {
  const name = text(field.name);
  const error = text(scope.filter("fieldError", name, scope.variable("errors")));

  return {
    name,
    "data-testid": `zitadel-field-${text(scope.filter("testid", name))}`,
    label: translate(scope, field.text_key),
    invalid: error !== "",
    error: nonBlank(error),
  };
}

// The hint under a field: its help text, or a hint from its rules.
function fieldHelp(field: Field, scope: ZitadelAtomScope): string | undefined {
  const help = text(scope.filter("fieldHelp", field.text_key));
  const hint = text(scope.filter("fieldRuleHint", help, field));
  if (hint === "") {
    return undefined;
  }
  return `<span slot="help">${escapeSlot(scope, hint)}</span>`;
}

// The "forgot password" link of a password field, when the step offers recovery.
function forgotPassword(field: Field, scope: ZitadelAtomScope): AtomAttributes {
  const recover = scope.variable("recover") as { name?: string; text_key?: string } | undefined;
  if (!recover || field.type !== "password") {
    return {};
  }
  return {
    "forgot-password-href": "#",
    "forgot-password-action": recover.name,
    "forgot-password-label": translate(scope, recover.text_key),
  };
}

// A text box: any field that is not a checkbox or a select.
const bindField: ZitadelBinder = (source, scope) => {
  const field = (source ?? {}) as Field;
  const placeholder = text(scope.filter("fieldPlaceholder", field.text_key));

  return {
    attributes: {
      ...fieldAttributes(field, scope),
      type: field.type,
      value: text(field.value),
      autocomplete: field.autocomplete,
      readonly: field.read_only === true,
      required: field.required === true,
      placeholder: nonBlank(placeholder),
      ...forgotPassword(field, scope),
    },
    children: fieldHelp(field, scope),
  };
};

// A checkbox. It is required when the only valid value is true.
const bindCheckbox: ZitadelBinder = (source, scope) => {
  const field = (source ?? {}) as Field;

  return {
    attributes: {
      ...fieldAttributes(field, scope),
      value: "true",
      checked: Boolean(field.value),
      required: field.validation?.const === true,
    },
  };
};

// A select: a field with a closed set of values.
const bindSelect: ZitadelBinder = (source, scope) => {
  const field = (source ?? {}) as Field;
  const placeholder = text(scope.filter("fieldPlaceholder", field.text_key));
  const options = scope.filter("selectOptions", field.validation?.enum);

  return {
    attributes: {
      ...fieldAttributes(field, scope),
      value: text(field.value),
      options: JSON.stringify(options),
      required: field.required === true,
      placeholder: nonBlank(placeholder),
    },
  };
};

// ---------------------------------------------------------------- actions

type Action = { name?: string; kind?: string; text_key?: string; primary?: boolean };

function stepActions(scope: ZitadelAtomScope): Action[] {
  const actions = scope.variable("actions");
  if (Array.isArray(actions)) {
    return actions;
  }
  return [];
}

// Only the control that started a submit shows progress. While a primary
// action is submitting without a name, the primary button shows it.
function isLoading(action: Action, scope: ZitadelAtomScope): boolean {
  if (!scope.variable("loading")) {
    return false;
  }
  const pending = text(scope.variable("pending_action"));
  if (action.primary && pending === "") {
    return true;
  }
  return pending === action.name;
}

// A button, from an action. The primary action submits, any other one is a
// plain button.
const bindButton: ZitadelBinder = (source, scope) => {
  const action = (source ?? {}) as Action;
  const name = text(action.name);

  let hierarchy = "secondary";
  let type = "button";
  if (action.primary) {
    hierarchy = "primary";
    type = "submit";
  }

  return {
    attributes: {
      hierarchy,
      size: "medium",
      type,
      block: true,
      action: name,
      "data-testid": `zitadel-action-${name}`,
      label: translate(scope, action.text_key),
      loading: isLoading(action, scope),
    },
  };
};

// -------------------------------------------------------------- account

// The chip for the account the step signs in to, from the `identifier`.
//
// The step's `back` action returns to the step that collected the identifier,
// unless the step has its own way out to sign-in. The avatar is left off where
// the password field asks for a new password, because no account exists yet.
const bindAccount: ZitadelBinder = (source, scope) => {
  const identifier = (source ?? {}) as { value?: string };
  const actions = stepActions(scope);
  const back = actions.find((action) => action.kind === "back");
  const signIn = actions.find((action) => action.name === "sign_in");

  const fields = scope.variable("fields");
  let password: Field | undefined;
  if (Array.isArray(fields)) {
    password = fields.find((field: Field) => field.type === "password");
  }

  const attributes: AtomAttributes = {
    "data-testid": "zitadel-account",
    identifier: identifier.value,
    avatar: password?.autocomplete !== "new-password",
  };
  if (back && !signIn) {
    attributes.action = back.name;
    attributes.label = translate(scope, "action.use_another_account");
  }
  return { attributes };
};

// ----------------------------------------------------------------- alerts

type Notice = {
  level?: string;
  text_key?: string;
  message?: string;
  detail?: string;
  uri?: string;
};

// A message the step shows above its form, such as "you moved to sign-up".
function bindMessage(notice: Notice, scope: ZitadelAtomScope) {
  return {
    attributes: { severity: notice.level, "data-zl-step-message": true },
    children: escapeSlot(scope, translate(scope, notice.text_key)),
  };
}

// The words of an error: its own body text, else its key, else its message.
function errorWords(notice: Notice, scope: ZitadelAtomScope): string {
  const body = text(scope.filter("alertBody", notice.text_key));
  if (body !== "") {
    return translate(scope, body);
  }
  if (notice.text_key) {
    return translate(scope, notice.text_key);
  }
  return text(notice.message);
}

// An error above the actions. A provider's error may bring its own detail and
// a link to read more.
function bindError(notice: Notice, scope: ZitadelAtomScope) {
  let heading: string | undefined;
  const headingKey = text(scope.filter("alertHeading", notice.text_key));
  if (headingKey !== "") {
    heading = translate(scope, headingKey);
  }

  let children = escapeSlot(scope, errorWords(notice, scope));
  if (notice.detail) {
    children += `<span slot="detail">${escapeSlot(scope, notice.detail)}</span>`;
  }
  if (notice.uri) {
    const href = escapeAttribute(notice.uri);
    const label = escapeSlot(scope, translate(scope, "error.more_info"));
    children += `<a slot="link" href="${href}" target="_blank" rel="noopener noreferrer">${label}</a>`;
  }

  return {
    attributes: { "data-zl-step-error": true, heading },
    children,
  };
}

// A step message has a `level`, an error does not.
const bindAlert: ZitadelBinder = (source, scope) => {
  const notice = (source ?? {}) as Notice;
  if (notice.level !== undefined) {
    return bindMessage(notice, scope);
  }
  return bindError(notice, scope);
};

// -------------------------------------------------------------- providers

// The identity providers the step offers, from `sso_providers`.
const bindSsoProviders: ZitadelBinder = (source, scope) => {
  return {
    attributes: {
      "data-testid": "zitadel-sso-providers",
      providers: JSON.stringify(source ?? []),
      "label-format": translate(scope, "sso.continue_with"),
      disabled: Boolean(scope.variable("loading")),
    },
  };
};

// ---------------------------------------------------------------- passkey

// The passkey ceremony, from the step's `challenge`. It registers a passkey
// when the challenge says so, or when its options name a user.
const bindPasskey: ZitadelBinder = (source, scope) => {
  const challenge = (source ?? {}) as {
    method?: string;
    challenge_id?: string;
    options?: { user?: unknown };
  };

  let ceremony = "authenticate";
  let method = challenge.method;
  if (challenge.method === "passkey_register" || challenge.options?.user) {
    ceremony = "register";
    method = "passkey_register";
  }

  return {
    attributes: {
      ceremony,
      method,
      "challenge-id": challenge.challenge_id,
      options: JSON.stringify(challenge.options ?? null),
      "pending-label": translate(scope, "passkey.pending.status"),
      "cancel-label": translate(scope, "action.cancel"),
    },
  };
};

// The binder of each atom the login draws, by tag.
export const ZITADEL_BINDERS: Readonly<Record<string, ZitadelBinder>> = {
  "zl-consent": bindConsent,
  "zl-field": bindField,
  "zl-checkbox": bindCheckbox,
  "zl-select": bindSelect,
  "zl-button": bindButton,
  "zl-account": bindAccount,
  "zl-alert": bindAlert,
  "zl-sso-providers": bindSsoProviders,
  "zl-passkey": bindPasskey,
};
