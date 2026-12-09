/**
 * The `{% atom %}` tag: draws one `<zl-*>` atom from the data of a step, so a
 * template names the atom and its source instead of copying every attribute.
 *
 * ```liquid
 * {% atom tag: "zl-consent", from: consent %}
 * {% atom tag: "zl-field", from: f, label: nil, data-testid: "my-field" %}
 * ```
 *
 * Each atom has a binder: the code that reads the source and returns the
 * atom's attributes. The template overrides one attribute by writing it after
 * `from:`. What a value means:
 *
 * - `nil` or `false` leaves the attribute off, so the atom keeps its default.
 *   Written after `from:`, it removes an attribute the binder set.
 * - `true` writes the bare attribute (`required`).
 * - A string, `""` included, writes the attribute with that value. `""` is how
 *   a template blanks a default on purpose.
 *
 * Every attribute must be one the atom's manifest lists, or `data-*`, `aria-*`,
 * `class` or `slot`: the same set the sanitiser lets through. Any other is
 * dropped.
 */
import type { Liquid } from "liquidjs";
import type { CreateFlow201Step } from "@zitadel/api/generated/model";

import { findManifest } from "../manifests.js";
import { consentChoiceAttributes } from "./consent-choices.js";
import type { Locale } from "./locales/en.js";

/** The name of the tag, as a template writes it. */
export const ATOM_TAG = "atom";

/** The tag's own keys, which are never attributes. */
const RESERVED_KEYS: readonly string[] = ["tag", "from"];

/** An attribute's value: see the rules in the file comment. */
export type AtomValue = string | boolean | null | undefined;

/** The attributes of an atom, by name. */
export type AtomAttributes = Record<string, AtomValue>;

/** What a binder returns: the attributes, and any content for the atom's slots. */
export type AtomBinding = {
  readonly attributes: AtomAttributes;
  /** Markup placed inside the atom. The binder escapes every value in it. */
  readonly children?: string;
};

/** What a binder can read besides its source. */
export type AtomScope = {
  /** The dictionary the engine renders in. */
  readonly locale: Locale;
  /** Runs one of the engine's filters, as `{{ value | name: args }}` would. */
  readonly filter: (name: string, ...args: unknown[]) => unknown;
  /** Reads a variable of the template, as `{{ name }}` would. */
  readonly variable: (name: string) => unknown;
};

type AtomBinder = (source: unknown, scope: AtomScope) => AtomBinding;

/** The consent summary, from the step's `consent`. */
const bindConsent: AtomBinder = (source, scope) => {
  const consent = (source ?? {}) as NonNullable<CreateFlow201Step["consent"]>;
  const client = consent.client;
  const t = (key: string): string => text(scope.filter("t", key));
  return {
    attributes: {
      "data-testid": "zitadel-consent",
      client: client?.name,
      "document-host": nonBlank(client?.document_host),
      "redirect-host": client?.redirect_host,
      "loopback-warning": client?.loopback ? t("consent.loopback_warning") : undefined,
      resource: nonBlank(consent.resource),
      ...consentChoiceAttributes(consent.scopes, scope.locale),
      "client-label": t("consent.client"),
      "document-label": t("consent.document"),
      "redirect-label": t("consent.redirect"),
      "resource-label": t("consent.resource"),
      "scopes-label": t("consent.scopes"),
      "no-scopes-label": t("consent.no_scopes"),
    },
  };
};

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

/** What every field atom shares: name, hook, label and the error shown on it. */
function fieldBase(field: Field, scope: AtomScope): AtomAttributes {
  const name = text(field.name);
  const error = text(scope.filter("fieldError", name, scope.variable("errors")));
  return {
    name,
    "data-testid": `zitadel-field-${text(scope.filter("testid", name))}`,
    label: text(scope.filter("t", field.text_key)),
    invalid: error !== "",
    error: error === "" ? undefined : error,
  };
}

/** A field's help text, or the hint from its rules, as the slot content of its atom. */
function fieldHelp(field: Field, scope: AtomScope): string | undefined {
  const help = text(
    scope.filter("fieldRuleHint", scope.filter("fieldHelp", field.text_key), field),
  );
  return help === "" ? undefined : `<span slot="help">${escapeText(help)}</span>`;
}

/** A text box, from a field whose type is not a checkbox or a select. */
const bindField: AtomBinder = (source, scope) => {
  const field = (source ?? {}) as Field;
  const placeholder = text(scope.filter("fieldPlaceholder", field.text_key));
  const recover = scope.variable("recover") as { name?: string; text_key?: string } | undefined;
  const forgot = recover !== undefined && recover !== null && field.type === "password";
  return {
    attributes: {
      ...fieldBase(field, scope),
      type: field.type,
      value: text(field.value),
      autocomplete: field.autocomplete,
      readonly: field.read_only === true,
      required: field.required === true,
      placeholder: placeholder === "" ? undefined : placeholder,
      "forgot-password-href": forgot ? "#" : undefined,
      "forgot-password-action": forgot ? recover.name : undefined,
      "forgot-password-label": forgot ? text(scope.filter("t", recover.text_key)) : undefined,
    },
    children: fieldHelp(field, scope),
  };
};

/** A checkbox, from a boolean field. It is required when its value must be true. */
const bindCheckbox: AtomBinder = (source, scope) => {
  const field = (source ?? {}) as Field;
  return {
    attributes: {
      ...fieldBase(field, scope),
      value: "true",
      checked: Boolean(field.value),
      required: field.validation?.const === true,
    },
  };
};

/** A select, from a field with a closed set of values. */
const bindSelect: AtomBinder = (source, scope) => {
  const field = (source ?? {}) as Field;
  const placeholder = text(scope.filter("fieldPlaceholder", field.text_key));
  return {
    attributes: {
      ...fieldBase(field, scope),
      value: text(field.value),
      options: JSON.stringify(scope.filter("selectOptions", field.validation?.enum)),
      required: field.required === true,
      placeholder: placeholder === "" ? undefined : placeholder,
    },
  };
};

const BINDERS: Readonly<Record<string, AtomBinder>> = {
  "zl-consent": bindConsent,
  "zl-field": bindField,
  "zl-checkbox": bindCheckbox,
  "zl-select": bindSelect,
};

/**
 * Registers `{% atom %}` on the engine.
 *
 * @param engine - The engine to register the tag on.
 * @param locale - The dictionary the engine renders in.
 */
export function registerAtomTag(engine: Liquid, locale: Locale): void {
  engine.registerTag(ATOM_TAG, {
    render(ctx, _emitter, hash: Record<string, unknown>) {
      const tag = text(hash.tag);
      const manifest = findManifest(tag);
      if (manifest === undefined) {
        console.warn(`[zitadel-login] {% atom %} does not know the atom "${tag}"`);
        return "";
      }
      const scope: AtomScope = {
        locale,
        filter: (name, ...args) => {
          const impl = engine.filters[name];
          return typeof impl === "function"
            ? (impl as (this: unknown, ...values: unknown[]) => unknown).call(
                { context: ctx },
                ...args,
              )
            : undefined;
        },
        variable: (name) => ctx.getSync([name]),
      };
      const binding = BINDERS[tag]?.(hash.from, scope) ?? { attributes: {} };
      const attributes: AtomAttributes = { ...binding.attributes };
      for (const [name, value] of Object.entries(hash)) {
        if (!RESERVED_KEYS.includes(name)) {
          attributes[name] = literal(value);
        }
      }
      const allowed = new Set(manifest.attrs);
      const written = Object.entries(attributes)
        .filter(([name]) => allowed.has(name) || /^(data|aria)-/.test(name) || isPlainSlot(name))
        .map(([name, value]) => writeAttribute(name, value))
        .filter((attribute) => attribute !== "");
      const open = [tag, ...written].join(" ");
      return `<${open}>${binding.children ?? ""}</${tag}>`;
    },
  });
}

/**
 * A template's value as an attribute value. LiquidJS hands its literals `nil`,
 * `blank` and `empty` over as placeholder objects; their `valueOf()` is the
 * `null` or `""` they stand for. LiquidJS is not imported here, so the engine
 * stays a lazy chunk.
 */
function literal(value: unknown): AtomValue {
  const plain = typeof value === "object" && value !== null ? value.valueOf() : value;
  return plain === null || typeof plain === "string" || typeof plain === "boolean"
    ? plain
    : text(plain);
}

/** The two attributes any element takes that an atom's manifest does not list. */
function isPlainSlot(name: string): boolean {
  return name === "class" || name === "slot";
}

/** One attribute as markup, or `""` when its value leaves it off. */
function writeAttribute(name: string, value: AtomValue): string {
  if (value === undefined || value === null || value === false) {
    return "";
  }
  if (value === true) {
    return name;
  }
  return `${name}="${escapeAttribute(String(value))}"`;
}

/** A filter's result as a string; anything but a string is empty. */
function text(value: unknown): string {
  if (typeof value === "string") {
    return value;
  }
  if (typeof value === "number" || typeof value === "boolean") {
    return String(value);
  }
  return "";
}

/** A value with a blank string counted as absent. */
function nonBlank(value: string | undefined): string | undefined {
  return value === undefined || value.trim() === "" ? undefined : value;
}

/** Escapes text for use inside a double-quoted attribute. */
function escapeAttribute(value: string): string {
  return value
    .replaceAll("&", "&amp;")
    .replaceAll('"', "&quot;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;");
}

/** Escapes text for use as the content of an element. */
function escapeText(value: string): string {
  return value.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");
}
