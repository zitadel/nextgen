/**
 * LiquidJS engine factory for the `<zitadel-login>` orchestrator.
 *
 * Configures the engine per the security pipeline in
 * `docs/design/flowengine/template-security.md` and registers the
 * `| t` filter and `{% mandatory_gates %}` tag from
 * `docs/design/branding/templates.md`.
 *
 * Hard rules:
 *
 * - `{{ }}` output is HTML-escaped (LiquidJS default since v10).
 * - The `| raw` filter is overridden to a no-op string passthrough that still
 *   escapes (Layer 1 of the security pipeline).
 * - Partials are loaded from an in-memory map; no filesystem access.
 */
import type { Liquid } from "liquidjs";

import { MANDATORY_GATES_TAG } from "@zitadel/config/template-tags";
import type {
  CreateFlow201Step,
  CreateFlow201StepConsentScopesItem,
  CreateFlow201StepFieldsItem,
} from "@zitadel/api/generated/model";
import type { FlowError } from "./template-context.js";
import type { Locale } from "./locales/en.js";
import {
  CUSTOM_IDENTIFIER_SUFFIX,
  REQUESTING_CLIENT_SUFFIX,
  type Translations,
} from "./locales/index.js";
import { hookName } from "../internal/hook-name.js";
import { upperFirst, usableLanguage } from "../internal/text-case.js";
import { consentChoices } from "./consent-choices.js";
import { mandatoryGatesMarkerComment } from "./mandatory-gates.js";
import defaultTemplate from "./templates/default.liquid";

const TEMPLATE_NAMES = {
  default: "default",
} as const;

export type CreateLiquidOptions = {
  /**
   * The dictionary the text filters read, or a promise of it: the engine then
   * loads LiquidJS while the dictionary is still loading.
   */
  locale: Locale | Promise<Locale>;
  /**
   * The language tag the page renders in, for plural forms and case mapping.
   * The host's default when absent or malformed.
   */
  language?: string;
  /**
   * Additional in-memory templates merged on top of the bundled defaults.
   * Useful for tests and for tenant-supplied `branding.liquid_template`
   * (registered under {@link TEMPLATE_NAMES.default}).
   */
  templates?: Record<string, string>;
};

/**
 * Maps catalog `error.*` keys with no `_<rule>` suffix (so
 * {@link localiseFlowErrorKeys} can't derive the field from the key itself)
 * to their field name — the credential errors with bespoke catalog copy
 * (`error.email_exists`, `error.invalid_credentials`, …). Rule-suffixed keys
 * (`error.<field>_<rule>`) derive their field from the key. Consumed only by
 * {@link localiseFlowErrorKeys}, which stamps the resolved `field` onto the
 * error; the template filters (`fieldError` / `formLevelError`) then route by
 * that `field`, and an error whose field the step omits is downgraded to a
 * fieldless banner message.
 */
const fieldErrorKeys: Record<string, string> = {
  "error.email_required": "email",
  "error.email_invalid": "email",
  "error.email_exists": "email",
  "error.password_required": "password",
  "error.password_incorrect": "password",
  "error.invalid_credentials": "password",
};

/**
 * Creates the engine. LiquidJS loads here, with a dynamic import, so it stays
 * out of the bundle of a page until a widget renders.
 *
 * @param options - The locale and any extra templates.
 * @returns The configured engine.
 */
export async function createLiquidEngine(options: CreateLiquidOptions): Promise<Liquid> {
  const [{ Liquid }, locale] = await Promise.all([import("liquidjs"), options.locale]);
  const language = usableLanguage(options.language);

  const templates: Record<string, string> = {
    [TEMPLATE_NAMES.default]: defaultTemplate,
    ...(options.templates ?? {}),
  };

  const engine = new Liquid({
    templates,
    cache: true,
    jsTruthy: true,
    relativeReference: false,
    strictFilters: false,
    strictVariables: false,
    outputEscape: "escape",
  });

  // Layer 1.5 — drop the `| raw` filter. We return a plain string instead of
  // the engine's "safe" marker, so the configured `outputEscape: "escape"`
  // still applies. Templates that historically used `| raw` therefore no
  // longer bypass auto-escaping.
  engine.registerFilter("raw", (value: unknown) => stringify(value));

  // The i18n filter. Looks up `text_key` in the active locale dictionary.
  // Extra args become positional `{n}` substitutions:
  //
  //   {{ "password.title" | t: identity.display_name }}
  //   -> "Welcome back, Alice"
  //
  // A key that misses the dictionary AND both fallbacks renders as the raw
  // key (graceful degradation) — with a warn-once console signal so template
  // authors see the miss instead of shipping `action.recover` to users.
  const warnedMissingKeys = new Set<string>();
  engine.registerFilter(
    "t",
    function tFilter(this: { context?: RenderScope }, key: unknown, ...args: unknown[]) {
      const requested = stringify(key);
      // A step that offers providers asks for `<step>.description.sso` (see
      // `buildStep`). Only the steps whose plain text would mislead have one:
      // every other step, and any locale written before the key existed, shows
      // the plain description, which is also the key to add when both miss.
      const lookupKey = locale[requested] === undefined ? plainDescription(requested) : requested;
      let template =
        locale[lookupKey] ??
        injectedKeyFallback(locale, lookupKey) ??
        fieldLabelFallback(lookupKey, language) ??
        consentScopeFallback(lookupKey);
      if (template === undefined) {
        template = lookupKey;
        if (lookupKey !== "" && !warnedMissingKeys.has(lookupKey)) {
          warnedMissingKeys.add(lookupKey);
          console.warn(`[zitadel-login] missing text key "${lookupKey}" — rendering the raw key`);
        }
      }
      return nameClient(interpolate(template, args.map(stringify)), this.context);
    },
  );

  /**
   * The lines of a consent step's scopes, worded: each entry's `text_key`
   * through the locale, or the scope itself where the locale has no line for
   * it. Piped through `| json` into `<zl-consent>`'s `scopes` attribute.
   */
  engine.registerFilter("consentScopes", (scopes: unknown) => {
    if (!Array.isArray(scopes)) return [];
    return scopes
      .map((scope) => {
        const { name, text_key: key } = (scope ??
          {}) as Partial<CreateFlow201StepConsentScopesItem>;
        const lookupKey = stringify(key);
        return locale[lookupKey] ?? consentScopeFallback(lookupKey) ?? stringify(name);
      })
      .filter((line) => line !== "");
  });

  /**
   * The consent step's scopes as the visitor's choices, worded
   * (`consentChoices`). Piped through `| json` into `<zl-consent>`'s
   * `choices` attribute.
   */
  engine.registerFilter("consentChoices", (scopes: unknown) => consentChoices(scopes, locale));

  /** Resolves `{text_key}.placeholder` — empty when undefined (not the raw key). */
  engine.registerFilter("fieldPlaceholder", (textKey: unknown) => {
    const lookupKey = `${stringify(textKey)}.placeholder`;
    return locale[lookupKey] ?? "";
  });

  /** Resolves `{text_key}.help` — empty when undefined. */
  engine.registerFilter("fieldHelp", (textKey: unknown) => {
    const lookupKey = `${stringify(textKey)}.help`;
    return locale[lookupKey] ?? "";
  });

  /**
   * A field's help text, or, when it has none, a hint from the rules its
   * validation declares: the minimum and maximum length of a password the user
   * chooses. The server sets them from the project's password policy only where
   * a password is chosen, so a sign-in step never shows them. Without the hint
   * the rules surface only as an error after the first submit (#251, #993).
   *
   * It filters the help text rather than the field so an ejected template that
   * uses it degrades on an older runtime: without `strictFilters` an unknown
   * filter passes its input through, which is the help text, not the field.
   */
  engine.registerFilter("fieldRuleHint", (help: unknown, field: unknown) => {
    const text = stringify(help);
    if (text !== "") return text;
    const { type, validation } = (field ?? {}) as Partial<CreateFlow201StepFieldsItem>;
    if (type !== "password") return "";
    const bounds: [string, number | undefined][] = [
      ["hint.field_min_length", validation?.min_length],
      ["hint.field_max_length", validation?.max_length],
    ];
    return bounds
      .flatMap(([key, bound]) => {
        if (bound === undefined || bound <= 0) return [];
        const template = pluralTemplate(locale, key, bound, language);
        // An app hides a hint by setting its text to "", so that adds no part.
        return template ? [interpolate(template, [String(bound)])] : [];
      })
      .join(" ");
  });

  /**
   * Builds `<zl-select>` options from a field's closed `validation.enum`. The
   * wire only carries the allowed values (strings), so the label defaults to the
   * value — author the enum with display-ready text. Piped through `| json` into
   * the element's `options` attribute.
   */
  engine.registerFilter("selectOptions", (values: unknown) => {
    if (!Array.isArray(values)) return [];
    return values.map((value) => {
      const v = stringify(value);
      return { value: v, label: v };
    });
  });

  /** Resolves `{text_key}.title` for form-level `<zl-alert heading>`. */
  engine.registerFilter("alertHeading", (textKey: unknown) => {
    const lookupKey = `${stringify(textKey)}.title`;
    return locale[lookupKey] ?? "";
  });

  /** Resolves `{text_key}.body` for form-level `<zl-alert>` message slot. */
  engine.registerFilter("alertBody", (textKey: unknown) => {
    const lookupKey = `${stringify(textKey)}.body`;
    return locale[lookupKey] ?? "";
  });

  /** Localized inline error for `fieldName`, or empty when none applies. */
  engine.registerFilter("fieldError", (fieldName: unknown, errors: unknown) => {
    const name = stringify(fieldName);
    if (!Array.isArray(errors)) return "";
    for (const item of errors) {
      const err = item as FlowError;
      if (err.field !== name) continue;
      // A catalog key localises through the active dictionary; a pre-localised
      // generic field error (no catalog entry) carries its `message` verbatim.
      return err.text_key ? (locale[err.text_key] ?? err.text_key) : (err.message ?? "");
    }
    return "";
  });

  /**
   * Automation-hook token for a field name: strips the
   * `x-auth-methods#` credential prefix so testids stay method-named
   * (`zitadel-field-password`), while the `name` attribute keeps the
   * raw wire key. See hookName for the contract.
   */
  engine.registerFilter("testid", (fieldName: unknown) => hookName(stringify(fieldName)));

  /**
   * True when the error should render as `<zl-alert>`, not on a field. A
   * field-scoped error (`field` set by {@link localiseFlowErrorKeys} when the
   * step renders that field) routes inline instead; everything else — engine
   * errors, and orphaned field errors already downgraded to a fieldless
   * message — falls to the banner.
   */
  engine.registerFilter("formLevelError", (err: unknown) => {
    return !(err as FlowError)?.field;
  });

  // `{% mandatory_gates %}` — emits a unique marker comment that the
  // orchestrator post-processes via `patchMandatoryGates`. The tag name is
  // owned by @zitadel/config so the authoring validator registers the same
  // dialect this engine renders.
  engine.registerTag(MANDATORY_GATES_TAG, {
    parse() {
      // No body, no args — nothing to consume.
    },
    render() {
      return mandatoryGatesMarkerComment;
    },
  });

  return engine;
}

/**
 * Fallbacks for text keys the flow engine derives from tenant-chosen step
 * names (`<step>.action.back` for the injected back action — see
 * `internal/domain/flow_state_machine.go` `buildStep`). Step names are open,
 * so no dictionary can enumerate them; a missing step-specific key falls back
 * to its generic entry instead of leaking the raw key into the UI.
 */
const INJECTED_KEY_FALLBACKS: ReadonlyArray<{ suffix: string; fallback: string }> = [
  { suffix: ".action.back", fallback: "action.back" },
];

function injectedKeyFallback(locale: Locale, key: string): string | undefined {
  for (const { suffix, fallback } of INJECTED_KEY_FALLBACKS) {
    if (key.endsWith(suffix)) return locale[fallback];
  }
  return undefined;
}

/** A description's key without the `.sso` a step that offers providers asks for. */
function plainDescription(key: string): string {
  return key.endsWith(".description.sso") ? key.slice(0, -".sso".length) : key;
}

type StepTexts = NonNullable<CreateFlow201Step["texts"]>;

/**
 * A step's texts as the template renders them: its description is replaced by
 * the first of these variants that applies and that the texts have.
 *
 * 1. `<step>.description.client`, in a flow that answers an OAuth client's
 *    authorization request (`forClient`): which application the visitor signs
 *    in to. The texts decide which steps say it, so a step a provider's
 *    sign-in lands on keeps its own description. An app that sets the variant
 *    to `""` opts out of it, in every language (`Translations.isHidden`).
 * 2. `<step>.description.custom_identifier`, on a step that collects an
 *    identifier other than an email address (a schema whose `x-identifier` is
 *    `employee_number`, say): the plain sentence may name the email, as in
 *    "Enter your email to continue" above an "Employee number" field.
 *
 * Either one replaces the `.sso` description too. A provider sentence may name
 * the email as well, and leaving the providers out of the subtitle is the
 * smaller loss, as they show on the step anyway.
 */
export function stepTexts(
  texts: StepTexts,
  fields: readonly CreateFlow201StepFieldsItem[],
  translations: Pick<Translations, "texts" | "isHidden">,
  forClient = false,
): StepTexts {
  const plain = plainDescription(texts.description_key ?? "");
  if (!plain.endsWith(".description")) return texts;
  const locale = translations.texts;

  const forApplication = `${plain}${REQUESTING_CLIENT_SUFFIX}`;
  if (forClient && locale[forApplication] && !translations.isHidden(forApplication)) {
    return { ...texts, description_key: forApplication };
  }
  const forCustomIdentifier = `${plain}${CUSTOM_IDENTIFIER_SUFFIX}`;
  if (collectsCustomIdentifier(fields) && locale[forCustomIdentifier] !== undefined) {
    return { ...texts, description_key: forCustomIdentifier };
  }
  return texts;
}

/**
 * The key a step's `notice` renders with. Like {@link stepTexts}, a step that
 * collects an identifier other than an email address asks for the
 * `notice.<reason>.custom_identifier` variant where the locale has one: the
 * register step a sign-in moved to sign-up says the email had no account, and
 * points at an email field it does not show.
 *
 * A step that does not collect the identifier, such as the password step a
 * sign-up moves to sign-in, cannot tell: `step.identifier` carries no type.
 * Its notices are worded for any identifier instead.
 */
export function stepNotice(
  notice: string,
  fields: readonly CreateFlow201StepFieldsItem[],
  locale: Locale,
): string {
  const variant = `${notice}${CUSTOM_IDENTIFIER_SUFFIX}`;
  return collectsCustomIdentifier(fields) && locale[variant] !== undefined ? variant : notice;
}

/**
 * Whether the step collects the user's identifier and it is not an email
 * address. The server marks the identifier field `autocomplete="username"`
 * whatever its type (`field.yaml`), so that token finds it.
 */
function collectsCustomIdentifier(fields: readonly CreateFlow201StepFieldsItem[]): boolean {
  const identifier = fields.find((field) =>
    (field.autocomplete ?? "").toLowerCase().split(/\s+/).includes("username"),
  );
  return identifier !== undefined && identifier.type !== "email";
}

/**
 * Fallback for field-label keys (`<step>.field.<name>` — see
 * `FlowField.TextKey` in `internal/domain/flow_field_resolver.go`). Both
 * halves are tenant-chosen (step names and schema property names), so no
 * catalog can enumerate the keys; a miss renders a humanised property name
 * ("dateOfBirth" → "Date of birth") instead of leaking the raw key into the
 * form. Sub-keys like `.placeholder`/`.help` are excluded — they resolve
 * through their own filters, which stay empty on a miss.
 */
function fieldLabelFallback(key: string, language?: string): string | undefined {
  const marker = ".field.";
  // Last occurrence: step names are tenant-chosen and may themselves
  // contain ".field."; the property name always follows the final marker.
  const index = key.lastIndexOf(marker);
  if (index === -1) return undefined;
  const field = key.slice(index + marker.length);
  if (field === "" || field.includes(".")) return undefined;
  return upperFirst(humaniseFieldName(field, language), language);
}

/**
 * The template a count selects: its `.one` variant when the language's plural
 * rules call the count singular and the dictionary has one, else the key
 * itself. A dictionary without the variant keeps the plural wording.
 *
 * @param locale - The dictionary.
 * @param key - The text key.
 * @param count - The number the text names.
 * @param language - The language tag, or `undefined` for the host's default.
 * @returns The template, or `undefined` when the dictionary has no entry.
 */
function pluralTemplate(
  locale: Locale,
  key: string,
  count: number,
  language: string | undefined,
): string | undefined {
  const category = new Intl.PluralRules(language).select(count);
  return (category === "one" ? locale[`${key}.one`] : undefined) ?? locale[key];
}

/** What a render's scope lets a filter read. */
type RenderScope = { getSync?: (path: string[]) => unknown };

/** Where a text names the OAuth client the flow answers. */
const CLIENT_PLACEHOLDER = "{client}";

/**
 * Fills `{client}` in a text with the name of the client the flow answers:
 * the consent step's, else the flow's own. In a flow that answers no client
 * the placeholder stays as it is.
 *
 * The name is read from the render's context and not from an argument of the
 * template's, so a template that passes the visitor's name to every title
 * still shows who asks.
 */
function nameClient(text: string, scope: RenderScope | undefined): string {
  if (!text.includes(CLIENT_PLACEHOLDER)) return text;
  const read = (path: string[]) => scope?.getSync?.(path);
  const name = read(["consent", "client", "name"]) ?? read(["client", "name"]);
  // A function, so a `$` in the name is not read as a replacement pattern.
  return typeof name === "string" ? text.replaceAll(CLIENT_PLACEHOLDER, () => name) : text;
}

/** The prefix of a consent line's key: `consent.scope.<scope>`. */
const CONSENT_SCOPE_PREFIX = "consent.scope.";

/**
 * Fallback for the lines of the consent step (`consent.scope.<scope>`, see
 * `consentStep` in `internal/flowengine/auth_request.go`). An API defines its
 * own scopes, so no catalog can enumerate the keys; a miss renders the scope
 * as the token will carry it rather than the raw key.
 */
function consentScopeFallback(key: string): string | undefined {
  if (!key.startsWith(CONSENT_SCOPE_PREFIX)) return undefined;
  return key.slice(CONSENT_SCOPE_PREFIX.length) || undefined;
}

export type FlowErrorKeyContext = {
  locale: Locale;
  /** Step name, for `<step>.field.<name>` label lookups. */
  stepName: string;
  /** The language tag, for plural forms and case mapping. */
  language?: string;
  /**
   * Names of the fields the step renders. When provided, an inline-routed
   * key (see `fieldErrorKeys`) whose field is absent is downgraded to a
   * pre-localised banner message — its inline outlet doesn't exist, and
   * `formLevelError` would otherwise suppress the banner too, silently
   * hiding the error. Omit to skip the check (pure lookups).
   */
  fields?: readonly string[];
  /**
   * The validation each of the step's fields carries, by name. A length key
   * whose field carries its bound names it ("at least 12 characters") instead
   * of the generic "too short".
   */
  validations?: Readonly<Record<string, FieldValidation | undefined>>;
};

/** The validation a step field carries, as the API generates it. */
type FieldValidation = NonNullable<CreateFlow201StepFieldsItem["validation"]>;

/**
 * Rule-suffix fallbacks for the server's field-validation keys
 * (`error.<field>_<rule>` — see `FlowFieldValidationError.TextKey` in
 * `internal/domain/flow_field_resolver.go`). Field names come from the
 * tenant's user schema, so no catalog can enumerate the specific keys;
 * a miss resolves to the rule's generic entry, interpolated with the
 * field's label (`{0}`). The server spells the format rule `_invalid`
 * (the catalog's existing convention, e.g. `error.email_invalid`), so
 * that suffix takes the format wording; `_unknown_field` (a submitted
 * name that is not a step field) takes the catch-all.
 */
const FLOW_ERROR_RULE_FALLBACKS: ReadonlyArray<{
  suffix: string;
  generic: string;
  /**
   * For a length rule: the catalog entry that names the field's bound as
   * `{1}`, and where the bound sits in the field's validation.
   */
  withBound?: { key: string; bound: (validation: FieldValidation) => number | undefined };
}> = [
  { suffix: "_required", generic: "error.field_required" },
  {
    suffix: "_min_length",
    generic: "error.field_min_length",
    withBound: { key: "error.field_min_length_value", bound: (v) => v.min_length },
  },
  {
    suffix: "_max_length",
    generic: "error.field_max_length",
    withBound: { key: "error.field_max_length_value", bound: (v) => v.max_length },
  },
  { suffix: "_format", generic: "error.field_format" },
  { suffix: "_invalid", generic: "error.field_format" },
  { suffix: "_unknown_field", generic: "error.field_invalid" },
];

const FLOW_ERROR_CATCH_ALL_KEY = "error.field_invalid";

/**
 * Localises a `step.error` payload of `error.*` catalog keys —
 * field-validation violations and general engine failures (e.g.
 * `error.invalid_credentials`, `error.passkey_invalid`) alike.
 * Returns `null` unless EVERY `"; "`-joined segment is an `error.*` key
 * — the caller keeps any other payload verbatim.
 *
 * Keys the locale knows pass through as `text_key` entries: the template
 * localises them via `| t`, and `fieldErrorKeys` routes the known ones
 * inline to their field. Unknown keys with a recognised rule suffix are
 * pre-localised here from their generic {@link FLOW_ERROR_RULE_FALLBACKS}
 * entry; unknown keys without one pass through as `text_key` (matching
 * `| t`'s behaviour for non-validation keys such as
 * `error.sign_in_server`, which localises via `.title`/`.body`).
 */
export function localiseFlowErrorKeys(raw: string, ctx: FlowErrorKeyContext): FlowError[] | null {
  const segments = raw.split("; ");
  if (!segments.every((segment) => segment.startsWith("error."))) return null;
  // A malformed tag makes `Intl` throw, so the tag is checked once here.
  const scope = { ...ctx, language: usableLanguage(ctx.language) };
  return segments.map((key) => localiseFlowErrorKey(key, scope));
}

function localiseFlowErrorKey(key: string, ctx: FlowErrorKeyContext): FlowError {
  // An inline-routed key can only render on its field; when the step
  // doesn't carry that field, fall through to the pre-localised message
  // paths so the error surfaces as a banner instead of vanishing.
  const inlineField = renderedField(fieldErrorKeys[key], ctx.fields);
  const orphanedInline =
    inlineField !== undefined && ctx.fields !== undefined && !ctx.fields.includes(inlineField);
  if (!orphanedInline && ctx.locale[key] !== undefined) {
    // Catalog-known key. A field-mapped one (email/password) routes inline to
    // its field; an unmapped one (e.g. `error.sign_in_server`) stays
    // form-level, localising through its `.title`/`.body` sub-keys in the
    // alert filters.
    return inlineField !== undefined ? { field: inlineField, text_key: key } : { text_key: key };
  }
  for (const { suffix, generic, withBound } of FLOW_ERROR_RULE_FALLBACKS) {
    if (!key.endsWith(suffix)) continue;
    const field = key.slice("error.".length, key.length - suffix.length);
    if (field === "") break;
    const label = fieldLabel(ctx, field);
    // A length rule names the field's bound when the field carries a
    // positive one and the locale has the wording; otherwise the generic
    // sentence.
    const validation = ctx.validations?.[field];
    const bound = withBound && validation ? withBound.bound(validation) : undefined;
    const boundTemplate =
      withBound && typeof bound === "number" && bound > 0
        ? pluralTemplate(ctx.locale, withBound.key, bound, ctx.language)
        : undefined;
    const message = upperFirst(
      boundTemplate !== undefined && bound !== undefined
        ? interpolate(boundTemplate, [label, String(bound)])
        : interpolate(
            ctx.locale[generic] ?? ctx.locale[FLOW_ERROR_CATCH_ALL_KEY] ?? "Please check {0}.",
            [label],
          ),
      ctx.language,
    );
    // Route inline when the step renders this field (the inline outlet exists);
    // otherwise keep it a banner message so it can never silently vanish. A
    // fields-less pure lookup can't confirm the outlet, so it stays a banner.
    const rendered = ctx.fields !== undefined && ctx.fields.includes(field);
    return rendered ? { field, message } : { message };
  }
  // Orphaned inline key without a recognised rule suffix (e.g.
  // `error.email_exists`): surface its catalog copy as a banner message.
  if (orphanedInline && ctx.locale[key] !== undefined) {
    return { message: ctx.locale[key] };
  }
  return { text_key: key };
}

/**
 * The step field a {@link fieldErrorKeys} entry lands on. A sign-in method's
 * field is keyed by its schema pointer (`x-auth-methods#password`), so
 * `password` resolves to that when the step has no plain `password` field.
 */
function renderedField(
  mapped: string | undefined,
  fields: readonly string[] | undefined,
): string | undefined {
  if (mapped === undefined || fields === undefined || fields.includes(mapped)) return mapped;
  const pointer = `x-auth-methods#${mapped}`;
  return fields.includes(pointer) ? pointer : mapped;
}

/** `<step>.field.<name>` from the locale, else a humanised field name. */
function fieldLabel(ctx: FlowErrorKeyContext, field: string): string {
  const fromStep = ctx.locale[`${ctx.stepName}.field.${field}`];
  return fromStep ?? humaniseFieldName(field, ctx.language);
}

/**
 * `x-auth-methods#password` → "password", `givenName` → "given name",
 * `date_of_birth` → "date of birth".
 */
function humaniseFieldName(field: string, language?: string): string {
  const afterHash = field.includes("#") ? (field.split("#").pop() as string) : field;
  return afterHash
    .replace(/([a-z0-9])([A-Z])/g, "$1 $2")
    .replace(/[_.-]+/g, " ")
    .trim()
    .toLocaleLowerCase(language);
}

function stringify(value: unknown): string {
  if (value == null) return "";
  if (typeof value === "string") return value;
  if (typeof value === "number" || typeof value === "boolean") return String(value);
  try {
    return JSON.stringify(value);
  } catch {
    return String(value);
  }
}

/**
 * Positional `{n}` substitution shared by the `| t` filter and the
 * pre-localising fallback in {@link localiseFlowErrorKeys}, so both
 * produce byte-identical output for the same template and args.
 */
function interpolate(template: string, args: readonly string[]): string {
  if (args.length === 0) return template;
  return template.replace(/\{(\d+)\}/g, (match, index) => {
    const i = Number(index);
    return args[i] ?? match;
  });
}
