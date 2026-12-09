// Computes the props of every atom the login draws, once, before the template
// renders. A template writes `{% atom tag: "zl-field", from: f.props %}` and the
// tag writes what the props hold. The props are plain strings and booleans:
// the library escapes them, so nothing here does.
import type { Liquid } from "liquidjs";

import type {
  CreateFlow201StepActionsItem,
  CreateFlow201StepConsent,
  CreateFlow201StepFieldsItem,
  CreateFlow201StepIdentifier,
} from "@zitadel/api/generated/model";

import { nonBlank, text } from "../lib/liquid/tags/atom/index.js";
import { consentChoiceAttributes } from "./consent-choices.js";
import type { Locale } from "./locales/en.js";
import type { FlowError, FlowMessage, LiquidContext } from "./template-context.js";

// One atom's props. A key is the attribute name with `_` for `-`.
type Props = Record<string, string | boolean | undefined>;

// A value of the context with the props of the atom that draws it.
type WithProps<T> = T & {
  props: Props;
};

export type PreparedContext = Omit<
  LiquidContext,
  "fields" | "actions" | "identifier" | "consent" | "challenge" | "messages" | "errors"
> & {
  fields: readonly WithProps<CreateFlow201StepFieldsItem>[];
  actions: readonly WithProps<CreateFlow201StepActionsItem>[];
  identifier: WithProps<CreateFlow201StepIdentifier> | null;
  consent: WithProps<CreateFlow201StepConsent> | null;
  challenge: WithProps<PasskeyChallenge> | null;
  messages: readonly WithProps<FlowMessage>[];
  errors: readonly WithProps<FlowError>[];
  sso_props: Props;
};

type Env = {
  readonly engine: Liquid;
  readonly context: LiquidContext;
  readonly locale: Locale;
};

// Only the parts of a field the props read.
type Field = {
  name?: string;
  type?: string;
  text_key?: string;
  value?: unknown;
  autocomplete?: string;
  read_only?: boolean;
  required?: boolean;
  validation?: {
    const?: unknown;
    enum?: unknown;
    min_length?: number;
  };
};

// Only the parts of an action the props read.
type Action = {
  name?: string;
  kind?: string;
  text_key?: string;
  primary?: boolean;
};

type PasskeyChallenge = {
  method?: string;
  challenge_id?: string;
  options?: {
    user?: unknown;
  };
};

type FilterHandler = (this: unknown, ...args: unknown[]) => unknown;

// Runs a filter of the engine as a render does, with the context as the
// template's variables. The `t` filter reads `client` through `getSync`, so a
// path reads the same value it would at render time.
function runFilter(
  engine: Liquid,
  context: LiquidContext,
  name: string,
  ...args: unknown[]
): unknown {
  const filter = engine.filters[name];
  let handler: FilterHandler | undefined;
  if (typeof filter === "function") {
    handler = filter as FilterHandler;
  } else {
    handler = filter?.handler as FilterHandler | undefined;
  }
  const scope = {
    getSync: (path: string[]) =>
      path.reduce<unknown>(
        (value, key) => (value as Record<string, unknown> | undefined)?.[key],
        context,
      ),
  };
  return handler?.call(
    {
      context: scope,
    },
    ...args,
  );
}

function filterText(env: Env, name: string, ...args: unknown[]): string {
  return text(runFilter(env.engine, env.context, name, ...args));
}

// Translates a text key, like `{{ key | t }}`.
function translate(env: Env, key: unknown): string {
  return filterText(env, "t", key);
}

// The value with the props of its atom, or null when there is no value.
function withProps<T extends object>(
  value: T | null,
  build: (value: T) => Props,
): WithProps<T> | null {
  if (!value) {
    return null;
  }
  return {
    ...value,
    props: build(value),
  };
}

// What every field atom has: its name, test hook, label and inline error.
function fieldAttributes(field: Field, env: Env): Props {
  const name = text(field.name);
  const error = filterText(env, "fieldError", name, env.context.errors);

  return {
    name,
    data_testid: `zitadel-field-${filterText(env, "testid", name)}`,
    label: translate(env, field.text_key),
    invalid: error !== "",
    error: nonBlank(error),
  };
}

// The hint under a field: its help text, or a hint from its rules.
function fieldHelp(field: Field, env: Env): string | undefined {
  const help = filterText(env, "fieldHelp", field.text_key);
  const hint = filterText(env, "fieldRuleHint", help, field);
  if (hint === "") {
    return undefined;
  }
  return hint;
}

// The "forgot password" link of a password field, when the step offers recovery.
function forgotPassword(field: Field, env: Env): Props {
  const recover = env.context.actions.find((action) => action.name === "recover");
  if (!recover || field.type !== "password") {
    return {};
  }
  return {
    forgot_password_href: "#",
    forgot_password_action: recover.name,
    forgot_password_label: translate(env, recover.text_key),
  };
}

// A text box: any field that is not a checkbox or a select.
function textFieldProps(field: Field, env: Env): Props {
  const placeholder = filterText(env, "fieldPlaceholder", field.text_key);
  const props: Props = {
    ...fieldAttributes(field, env),
    type: field.type,
    value: text(field.value),
    autocomplete: field.autocomplete,
    readonly: field.read_only === true,
    required: field.required === true,
    placeholder: nonBlank(placeholder),
    ...forgotPassword(field, env),
  };
  const help = fieldHelp(field, env);
  if (help !== undefined) {
    props.slot_help = help;
  }
  return props;
}

// A checkbox. It is required when the only valid value is true.
function checkboxProps(field: Field, env: Env): Props {
  return {
    ...fieldAttributes(field, env),
    value: "true",
    checked: Boolean(field.value),
    required: field.validation?.const === true,
  };
}

// A select: a field with a closed set of values.
function selectProps(field: Field, env: Env): Props {
  const placeholder = filterText(env, "fieldPlaceholder", field.text_key);
  const options = runFilter(env.engine, env.context, "selectOptions", field.validation?.enum);

  return {
    ...fieldAttributes(field, env),
    value: text(field.value),
    options: JSON.stringify(options),
    required: field.required === true,
    placeholder: nonBlank(placeholder),
  };
}

function fieldProps(field: Field, env: Env): Props {
  if (field.type === "checkbox") {
    return checkboxProps(field, env);
  }
  if (field.type === "select") {
    return selectProps(field, env);
  }
  return textFieldProps(field, env);
}

// Only the control that started a submit shows progress. While a primary
// action is submitting without a name, the primary button shows it.
function isLoading(action: Action, env: Env): boolean {
  if (!env.context.loading) {
    return false;
  }
  const pending = text(env.context.pending_action);
  if (action.primary && pending === "") {
    return true;
  }
  return pending === action.name;
}

// A button, from an action. The primary action submits, any other one is a
// plain button.
function buttonProps(action: Action, env: Env): Props {
  const name = text(action.name);

  let hierarchy = "secondary";
  let type = "button";
  if (action.primary) {
    hierarchy = "primary";
    type = "submit";
  }

  return {
    hierarchy,
    size: "medium",
    type,
    block: true,
    action: name,
    data_testid: `zitadel-action-${name}`,
    label: translate(env, action.text_key),
    loading: isLoading(action, env),
  };
}

// The chip for the account the step signs in to, from the identifier.
//
// The step's `back` action returns to the step that collected the identifier,
// unless the step has its own way out to sign-in. The avatar is left off where
// the password field asks for a new password, because no account exists yet.
function identifierProps(identifier: CreateFlow201StepIdentifier, env: Env): Props {
  const actions: readonly Action[] = env.context.actions;
  const back = actions.find((action) => action.kind === "back");
  const signIn = actions.find((action) => action.name === "sign_in");

  const fields: readonly Field[] = env.context.fields;
  const password = fields.find((field) => field.type === "password");

  const props: Props = {
    data_testid: "zitadel-account",
    identifier: identifier.value,
    avatar: password?.autocomplete !== "new-password",
  };
  if (back && !signIn) {
    props.action = back.name;
    props.label = translate(env, "action.use_another_account");
  }
  return props;
}

// The consent props that are words, and the text key each one reads.
const CONSENT_CHOICE_WORDS = {
  view_label: "consent.access.read",
  edit_label: "consent.access.change",
  delete_label: "consent.access.delete",
  count_label: "consent.count",
  details_label: "consent.details",
  offline_hint: "consent.offline_hint",
  required_label: "consent.required",
};

// The summary of what an OAuth client asks for, from the step's consent.
function consentProps(consent: CreateFlow201StepConsent, env: Env): Props {
  const client = consent.client;

  const props: Props = {
    data_testid: "zitadel-consent",
    client: client?.name,
    document_host: nonBlank(client?.document_host),
    redirect_host: client?.redirect_host,
    resource: nonBlank(consent.resource),
    client_label: translate(env, "consent.client"),
    document_label: translate(env, "consent.document"),
    redirect_label: translate(env, "consent.redirect"),
    resource_label: translate(env, "consent.resource"),
    scopes_label: translate(env, "consent.scopes"),
    no_scopes_label: translate(env, "consent.no_scopes"),
  };
  if (client?.loopback) {
    props.loopback_warning = translate(env, "consent.loopback_warning");
  }
  for (const [name, value] of Object.entries(consentChoiceAttributes(consent.scopes, env.locale))) {
    props[name.replaceAll("-", "_")] = value;
  }
  // The words go through `t`, so a placeholder such as {client} is filled in.
  for (const [name, key] of Object.entries(CONSENT_CHOICE_WORDS)) {
    if (env.locale[key] !== undefined) {
      props[name] = translate(env, key);
    }
  }
  return props;
}

// The passkey ceremony, from the step's challenge. It registers a passkey
// when the challenge says so, or when its options name a user.
function passkeyProps(challenge: PasskeyChallenge, env: Env): Props {
  let ceremony = "authenticate";
  let method = challenge.method;
  if (challenge.method === "passkey_register" || challenge.options?.user) {
    ceremony = "register";
    method = "passkey_register";
  }

  return {
    ceremony,
    method,
    challenge_id: challenge.challenge_id,
    options: JSON.stringify(challenge.options ?? null),
    pending_label: translate(env, "passkey.pending.status"),
    cancel_label: translate(env, "action.cancel"),
  };
}

// The identity providers the step offers.
function ssoProps(env: Env): Props {
  return {
    data_testid: "zitadel-sso-providers",
    providers: JSON.stringify(env.context.sso_providers ?? []),
    label_format: translate(env, "sso.continue_with"),
    disabled: Boolean(env.context.loading),
  };
}

// The words of an error: its own body text, else its key, else its message.
function errorWords(notice: FlowError, env: Env): string {
  const body = filterText(env, "alertBody", notice.text_key);
  if (body !== "") {
    return translate(env, body);
  }
  if (notice.text_key) {
    return translate(env, notice.text_key);
  }
  return text(notice.message);
}

// The heading and words of an error. The heading is left off when the error
// has no title.
function errorProps(notice: FlowError, env: Env): Props {
  const props: Props = {
    words: errorWords(notice, env),
  };
  const headingKey = filterText(env, "alertHeading", notice.text_key);
  if (headingKey !== "") {
    props.heading = translate(env, headingKey);
  }
  return props;
}

// A message the step shows above its form, such as "you moved to sign-up".
function messageProps(notice: FlowMessage, env: Env): Props {
  return {
    severity: notice.level,
    data_zl_step_message: true,
    text: translate(env, notice.text_key),
  };
}

// Computes the props of every atom the login draws. The context is not
// changed: each object that gains props is copied.
export function prepareContext(
  engine: Liquid,
  context: LiquidContext,
  locale: Locale,
): PreparedContext {
  const env: Env = {
    engine,
    context,
    locale,
  };

  return {
    ...context,
    fields: context.fields.map((field) => ({
      ...field,
      props: fieldProps(field, env),
    })),
    actions: context.actions.map((action) => ({
      ...action,
      props: buttonProps(action, env),
    })),
    identifier: withProps(context.identifier, (identifier) => identifierProps(identifier, env)),
    consent: withProps(context.consent, (consent) => consentProps(consent, env)),
    challenge: withProps(context.challenge, (challenge) =>
      passkeyProps(challenge as PasskeyChallenge, env),
    ),
    messages: context.messages.map((notice) => ({
      ...notice,
      props: messageProps(notice, env),
    })),
    errors: context.errors.map((notice) => ({
      ...notice,
      props: errorProps(notice, env),
    })),
    sso_props: ssoProps(env),
  };
}
