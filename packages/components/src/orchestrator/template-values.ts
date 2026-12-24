/**
 * The finished values a login template reads beside the step's own data.
 *
 * The step's wire data carries keys (`text_key`) and raw rules
 * (`validation.enum`, `validation.min_length`); writing an element from them
 * took a chain of filters per attribute. This module works those values out
 * once, with the engine's own filters, and puts them next to the data they
 * come from: `f.label`, `f.error`, `a.loading`.
 *
 * It adds values and never decides how the step looks. Which atom draws a
 * field, which action is the primary button, whether the account shows an
 * avatar: the template still writes all of that, so a template someone
 * ejected shows every attribute it renders. Every value is the output of a
 * filter that still exists, so a template can keep using the filters.
 */
import type {
  CreateFlow201StepActionsItem,
  CreateFlow201StepChallenge,
  CreateFlow201StepConsent,
  CreateFlow201StepFieldsItem,
} from "@zitadel/api/generated/model";
import type { Liquid } from "liquidjs";

import type { ConsentChoice } from "../atoms/zl-consent.js";
import type { FlowError, FlowMessage, LiquidContext } from "./template-context.js";

/** A field, with the words and the state its atom shows. */
export type TemplateField = CreateFlow201StepFieldsItem & {
  /** The label, translated. */
  label: string;
  /** The placeholder, translated, or `""`. */
  placeholder: string;
  /** The hint under the field: its help text, or the rule it must meet. `""` when none. */
  help: string;
  /** The error to show on the field, translated, or `""`. */
  error: string;
  /** The `data-testid` of the field's atom. */
  testid: string;
  /** A select's choices, from `validation.enum`. Empty for any other field. */
  options: { value: string; label: string }[];
};

/** An action, with the words and the state its control shows. */
export type TemplateAction = CreateFlow201StepActionsItem & {
  /** The label, translated. */
  label: string;
  /** The `data-testid` of the action's control. */
  testid: string;
  /**
   * The action's control is the one a submit in flight started: the action
   * the submit was sent with, or the primary action when the submit names
   * none.
   */
  loading: boolean;
};

/** A notice, with its text translated. */
export type TemplateMessage = FlowMessage & { text: string };

/** An error, with its heading and text translated. */
export type TemplateError = FlowError & {
  /** The heading over a form-level error, or `""`. */
  heading: string;
  /** The text of the error. */
  text: string;
};

/** A passkey challenge, with the ceremony `<zl-passkey>` runs. */
export type TemplateChallenge = CreateFlow201StepChallenge & {
  /** `register` when the challenge creates a passkey, else `authenticate`. */
  ceremony: "authenticate" | "register";
  /** The method the proof is submitted with. */
  submit_method: string;
};

/** The consent step's ask, with the scopes as the visitor's choices. */
export type TemplateConsent = CreateFlow201StepConsent & { choices: ConsentChoice[] };

/** What a template renders from: the step's data with its finished values. */
export type TemplateContext = Omit<
  LiquidContext,
  "fields" | "actions" | "messages" | "errors" | "challenge" | "consent"
> & {
  fields: readonly TemplateField[];
  actions: readonly TemplateAction[];
  messages: readonly TemplateMessage[];
  errors: readonly TemplateError[];
  challenge: TemplateChallenge | null;
  consent: TemplateConsent | null;
};

type FilterHandler = (this: unknown, ...args: unknown[]) => unknown;

/**
 * Runs a filter of the engine as a render would, with the context as the
 * template's variables: `t` reads the client's name through the scope.
 */
function runFilter(
  engine: Liquid,
  context: LiquidContext,
  name: string,
  ...args: unknown[]
): unknown {
  const filter = engine.filters[name];
  const handler = (typeof filter === "function" ? filter : filter?.handler) as
    | FilterHandler
    | undefined;
  if (!handler) {
    throw new Error(`[zitadel-login] the engine has no "${name}" filter`);
  }
  const scope = {
    getSync: (path: string[]) =>
      path.reduce<unknown>(
        (value, key) => (value as Record<string, unknown> | undefined)?.[key],
        context,
      ),
  };
  return handler.call({ context: scope }, ...args);
}

function text(value: unknown): string {
  if (value === undefined || value === null) {
    return "";
  }
  return String(value);
}

/**
 * Adds the finished values to a render context.
 *
 * @param engine - The engine whose filters work the values out.
 * @param context - The step's render context.
 * @returns The context a template renders from.
 */
export function withTemplateValues(engine: Liquid, context: LiquidContext): TemplateContext {
  // A host or a test may hand over a context without the lists a step leaves
  // empty; read those as empty rather than fail the render.
  const filter = (name: string, ...args: unknown[]): string =>
    text(runFilter(engine, context, name, ...args));
  const translate = (key: unknown): string => filter("t", key);

  const fields = (context.fields ?? []).map((field): TemplateField => {
    const options = runFilter(engine, context, "selectOptions", field.validation?.enum);
    return {
      ...field,
      label: translate(field.text_key),
      placeholder: filter("fieldPlaceholder", field.text_key),
      help: filter("fieldRuleHint", filter("fieldHelp", field.text_key), field),
      error: filter("fieldError", field.name, context.errors),
      testid: `zitadel-field-${filter("testid", field.name)}`,
      options: options as TemplateField["options"],
    };
  });

  const pending = context.pending_action ?? "";
  const actions = (context.actions ?? []).map(
    (action): TemplateAction => ({
      ...action,
      label: translate(action.text_key),
      testid: `zitadel-action-${action.name}`,
      loading:
        context.loading && (pending === action.name || (pending === "" && action.primary === true)),
    }),
  );

  const messages = (context.messages ?? []).map(
    (message): TemplateMessage => ({ ...message, text: translate(message.text_key) }),
  );

  const errors = (context.errors ?? []).map((error): TemplateError => {
    const heading = filter("alertHeading", error.text_key);
    const body = filter("alertBody", error.text_key);
    let words = text(error.message);
    if (body !== "") {
      words = translate(body);
    } else if (error.text_key) {
      words = translate(error.text_key);
    }
    return { ...error, heading: heading === "" ? "" : translate(heading), text: words };
  });

  let challenge: TemplateChallenge | null = null;
  if (context.challenge) {
    const registers =
      context.challenge.method === "passkey_register" || Boolean(context.challenge.options?.user);
    challenge = {
      ...context.challenge,
      ceremony: registers ? "register" : "authenticate",
      submit_method: registers ? "passkey_register" : text(context.challenge.method),
    };
  }

  let consent: TemplateConsent | null = null;
  if (context.consent) {
    consent = {
      ...context.consent,
      choices: runFilter(
        engine,
        context,
        "consentChoices",
        context.consent.scopes,
      ) as ConsentChoice[],
    };
  }

  return { ...context, fields, actions, messages, errors, challenge, consent };
}
