import { randomBytes } from "node:crypto";

import type { SchemaProperty } from "./configuration";

/** A value a login asks someone for, with the rules it has to meet. */
export interface AskedField {
  name: string;
  type: string;
  required?: boolean;
  value?: unknown;
  read_only?: boolean;
  /**
   * The autofill tokens the server puts on the field. On a password field,
   * `current-password` means the value is checked against the one the person
   * has, and `new-password` that it becomes theirs.
   */
  autocomplete?: string;
  validation?: {
    format?: string;
    min_length?: number;
    max_length?: number;
    enum?: unknown[];
    const?: unknown;
    /** How many items a `list` has at least. */
    min_items?: number;
  };
  /**
   * What a number has to be. No step says it, and whoever fills in their age
   * knows it all the same: {@link knowing} adds it.
   */
  numbers?: NumberLimits;
  /** What an `object` has to hold, or the items of a `list`, as one field. */
  holds?: AskedField[];
}

/** How long a password or an email address may be, as far as somebody says. */
export interface LengthBounds {
  min?: number;
  max?: number;
}

/** Which numbers are allowed, as far as somebody says. */
export interface NumberLimits {
  min?: number;
  max?: number;
  /** Numbers it has to stay above and below. */
  above?: number;
  below?: number;
  multipleOf?: number;
  whole?: boolean;
}

/** The longest made-up password. Every password hashing method takes it: bcrypt stops at 72 bytes. */
const LONGEST_PASSWORD = 64;

/** How a field asks for what is not typed as text. */
const FIELD_TYPES: Record<string, string> = {
  boolean: "checkbox",
  number: "number",
  integer: "number",
  object: "object",
  array: "list",
};

/** What stands before and after the part of a value that sets people apart. */
type Frame = readonly [before: string, after: string];

/** The addresses a made-up value can be at, the shorter ones for where there is little room. */
const EMAILS: readonly Frame[] = [
  ["", "@outcome.example.com"],
  ["", "@example.com"],
  ["", "@a.test"],
];
const URLS: readonly Frame[] = [
  ["https://outcome.example.com/", ""],
  ["https://a.test/", ""],
];
const HOSTS: readonly Frame[] = [
  ["", ".example.com"],
  ["", ".test"],
];

/**
 * `own` in the first of `frames` that leaves room for all of it, as long as
 * `min` and `max` say. In the last one its end has to do, since that is what
 * sets people apart.
 */
function framed(frames: readonly Frame[], own: string, { min = 0, max = Infinity }: LengthBounds) {
  const room = ([before, after]: Frame) => max - before.length - after.length;
  const [before, after] = frames.find((frame) => room(frame) >= own.length) ??
    frames.at(-1) ?? ["", ""];
  const end = own
    .slice(-Math.max(1, Math.min(room([before, after]), own.length)))
    .replace(/^-/, "");
  return `${before}${end.padStart(min - before.length - after.length, "x")}${after}`;
}

/**
 * A valid value of each format the server checks, by the name the format has
 * in a schema. One that has room for it sets people apart.
 */
const FORMATS = new Map<
  string,
  (person: Pick<Persona, "email" | "tag">, length: LengthBounds) => string
>(
  Object.entries({
    email: ({ email }) => email,
    "idn-email": ({ email }) => email,
    uuid: ({ tag }) => `8f9c3c5e-3f0a-4c55-9a43-7a${tag}`,
    uri: ({ tag }, length) => framed(URLS, tag, length),
    "uri-reference": ({ tag }, length) => framed(URLS, tag, length),
    "uri-template": ({ tag }, length) => framed(URLS, tag, length),
    iri: ({ tag }, length) => framed(URLS, tag, length),
    "iri-reference": ({ tag }, length) => framed(URLS, tag, length),
    hostname: ({ tag }, length) => framed(HOSTS, tag, length),
    "idn-hostname": ({ tag }, length) => framed(HOSTS, tag, length),
    ipv4: () => "192.0.2.42",
    ipv6: ({ tag }) => `2001:db8::${tag.slice(0, 4)}:${tag.slice(4, 8)}`,
    date: () => "1990-01-31",
    "date-time": () => "2026-01-31T10:00:00Z",
    time: () => "10:00:00Z",
    duration: () => "P3D",
    "json-pointer": ({ tag }, length) => framed([["/", ""]], tag, length),
    "relative-json-pointer": ({ tag }, length) => framed([["0/", ""]], tag, length),
  }),
);

/** The format a field type stands for. */
const TYPE_FORMATS: Record<string, string> = {
  email: "email",
  url: "uri",
  date: "date",
  date_time: "date-time",
};

/** What a login that asks for `property` asks, read off its definition in the user schema. */
export function fieldFor(property: string, definition: SchemaProperty = {}): AskedField {
  const unsaid = definition.properties ? "object" : definition.items ? "array" : "string";
  const type = [definition.type ?? unsaid].flat().find((name) => name !== "null");
  return {
    name: property,
    type: definition.format === "email" ? "email" : (FIELD_TYPES[type ?? ""] ?? "text"),
    ...(type === "object" || type === "array" ? { holds: insideOf(definition) } : {}),
    validation: {
      format: definition.format,
      enum: definition.enum,
      const: definition.const,
      min_length: definition.minLength,
      max_length: definition.maxLength,
      min_items: definition.minItems,
    },
    ...(type === "number" || type === "integer"
      ? {
          numbers: {
            min: definition.minimum,
            max: definition.maximum,
            above: definition.exclusiveMinimum,
            below: definition.exclusiveMaximum,
            multipleOf: definition.multipleOf,
            whole: type === "integer",
          },
        }
      : {}),
  };
}

/**
 * What a value of `definition` holds at least: the items of a list, and what
 * an object requires. One that requires nothing by name takes any of its
 * properties, and may not take none.
 */
function insideOf({ properties = {}, required = [], items, minItems }: SchemaProperty) {
  if (items || minItems) {
    return [fieldFor("", items)];
  }
  const names = required.length > 0 ? required : Object.keys(properties).slice(0, 1);
  return names.map((name) => fieldFor(name, properties[name]));
}

/** A field as a step describes it, with what only the user schema says about a number. */
export function knowing(field: AskedField, definition: SchemaProperty | undefined): AskedField {
  const { type, numbers } = fieldFor(field.name, definition);
  return numbers ? { ...field, type, numbers } : field;
}

/** How long a value may be that each of these properties gets. */
export function lengthFor(properties: readonly (SchemaProperty | undefined)[]): LengthBounds {
  return {
    min: Math.max(0, ...properties.map((property) => property?.minLength ?? 0)),
    max: Math.min(...properties.map((property) => property?.maxLength ?? Infinity)),
  };
}

/**
 * A user's attributes from their values by path, where a dot in a path is a
 * level. The names come from a schema file, so no level has a prototype that a
 * property called `__proto__` could reach.
 */
export function attributesOf(values: Iterable<[string, unknown]>): Record<string, unknown> {
  const attributes: Record<string, unknown> = Object.create(null);
  for (const [path, value] of values) {
    const levels = path.split(".");
    const last = levels.pop() as string;
    let level = attributes;
    for (const name of levels) {
      level[name] ??= Object.create(null);
      level = level[name] as Record<string, unknown>;
    }
    level[last] = value;
  }
  return attributes;
}

/** The value a user has at a path. */
export const valueAt = (attributes: Record<string, unknown>, path: string): unknown =>
  path
    .split(".")
    .reduce<unknown>(
      (level, name) => (level as Record<string, unknown> | null | undefined)?.[name],
      attributes,
    );

export interface PersonaOptions {
  shortestPassword?: boolean;
  /** How long their address may be. */
  email?: LengthBounds;
}

/**
 * A made-up person the checks sign up and sign in as. Every value a step asks
 * for comes from here, so a check that signs up and then signs in uses the
 * same password, and a property the IdP double sends is the one the check
 * later expects on the user.
 */
export class Persona {
  readonly email: string;
  readonly values = new Map<string, unknown>();

  readonly label: string;
  /** What sets them apart from everyone else, in every value of theirs that can hold it. */
  readonly tag: string;
  /** Picks the shortest password the policy allows, as a person who types as little as they can. */
  readonly shortestPassword: boolean;
  private password: string | undefined;

  constructor(label: string, options: PersonaOptions = {}) {
    this.label = label;
    this.shortestPassword = options.shortestPassword ?? false;
    this.tag = randomBytes(5).toString("hex");
    this.email = framed(EMAILS, `${label}-${this.tag}`, options.email ?? {});
  }

  /** Whether they have a password to type: one they chose on a step, or were given. */
  hasPassword(): boolean {
    return this.password !== undefined;
  }

  /**
   * Give them a password no step asked for, as an import or an administrator
   * would, as long as `length` lets it be. Returns it, to store on their account.
   */
  givePassword(length: LengthBounds = {}): string {
    this.password = makePassword(length, this.shortestPassword);
    return this.password;
  }

  /**
   * The value this persona submits for `field`. The first call fixes it, so a
   * later step that asks again gets the same answer.
   */
  valueFor(field: AskedField): unknown {
    if (field.read_only && field.value !== undefined) {
      return field.value;
    }
    const key = fieldKey(field.name);
    if (key === "password") {
      // Fixed the first time a step asks, from the length that step demands,
      // so sign-in later sends the same one.
      const { min_length: min, max_length: max } = field.validation ?? {};
      this.password ??= makePassword({ min, max }, this.shortestPassword);
      return this.password;
    }
    if (this.values.has(field.name)) {
      return this.values.get(field.name);
    }
    const value = field.value ?? generate(field, this);
    this.values.set(field.name, value);
    return value;
  }

  /** Values chosen up front, for example the claims an IdP double will send. */
  preset(property: string, value: unknown): void {
    this.values.set(property, value);
  }
}

/**
 * A password with upper and lower case, a digit and a symbol: exactly the
 * minimum length when `shortest`, otherwise comfortably above it, as far as
 * the maximum allows.
 */
export function makePassword({ min = 0, max }: LengthBounds, shortest: boolean): string {
  const wanted = shortest ? Math.max(min, 8) : Math.max(min + 4, 22);
  const length = Math.min(wanted, max ?? LONGEST_PASSWORD, LONGEST_PASSWORD);
  return `Oc9!${randomBytes(length).toString("base64url")}`.slice(0, length);
}

/**
 * Steps name credential fields with schema pointers
 * (`x-auth-methods#password`); the trailing segment is what a person thinks in.
 */
function fieldKey(name: string): string {
  return (name.split(/[#/.]/).at(-1) ?? name).toLowerCase();
}

/** Whether a field asks for a secret only the person holds, such as a password. */
export function isCredentialField(field: AskedField): boolean {
  return field.type === "password" || fieldKey(field.name) === "password";
}

/**
 * Whether a field asks for the password the person already has, as a sign-in
 * does, and not for one to choose. The server says which with the field's
 * autofill token; without one, a sign-in checks and anything else chooses.
 */
export function asksForHeldPassword(field: AskedField, purpose: string): boolean {
  if (!isCredentialField(field)) {
    return false;
  }
  const tokens = field.autocomplete?.split(/\s+/) ?? [];
  if (tokens.includes("current-password")) {
    return true;
  }
  return !tokens.includes("new-password") && purpose === "login";
}

/**
 * A valid value for a field, from the rules the server sends with it. No two
 * people share one that is free to choose: a user name may be unique, and a
 * sign-up refused because someone has that name already says nothing about
 * whether people can sign up.
 */
export function generate(field: AskedField, person: Pick<Persona, "email" | "tag">): unknown {
  const { tag } = person;
  const rules = field.validation ?? {};
  if (rules.const !== undefined) {
    return rules.const;
  }
  if (rules.enum && rules.enum.length > 0) {
    return rules.enum[0];
  }
  switch (field.type) {
    case "checkbox":
      return true;
    case "number":
      return numberWithin(field.numbers ?? {}, tag);
    case "tel":
      return `+4179${digits(tag, 7)}`;
    case "object":
      return Object.fromEntries(
        (field.holds ?? []).map((each) => [each.name, generate(each, person)]),
      );
    case "list":
      return (field.holds ?? []).flatMap((item) => itemsOf(item, rules.min_items ?? 1, person));
    default:
      break;
  }
  const format = FORMATS.get(TYPE_FORMATS[field.type] ?? rules.format ?? "");
  if (format) {
    return format(person, { min: rules.min_length, max: rules.max_length });
  }
  const min = rules.min_length ?? 1;
  const max = rules.max_length ?? 64;
  // What tells people apart comes last, and stays where there is little room.
  const end = tag.slice(Math.max(0, tag.length - max));
  const start = `${field.name.replace(/[^a-z]/gi, "")}-`.slice(0, max - end.length);
  return `${start.padEnd(min - end.length, "x")}${end}`;
}

/** `count` items of a list, or one. They differ, since a list may take none twice. */
function itemsOf(
  item: AskedField,
  count: number,
  { email, tag }: Pick<Persona, "email" | "tag">,
): unknown[] {
  const choices = item.validation?.enum ?? [];
  return Array.from({ length: Math.max(count, 1) }, (_, nth) => {
    if (nth === 0) {
      return generate(item, { email, tag });
    }
    return (
      choices[nth % choices.length] ??
      generate(item, {
        // As long as the first one, which may be all there is room for.
        email: `${nth}${email.slice(String(nth).length)}`,
        tag: (Number.parseInt(tag, 16) + nth)
          .toString(16)
          .padStart(tag.length, "0")
          .slice(-tag.length),
      })
    );
  });
}

/** How many numbers people are spread over where there is no limit to them. */
const NUMBERS = 1_000_000;

/** One of the numbers `limits` allow, picked by `tag`, so that people have different ones. */
function numberWithin(limits: NumberLimits, tag: string): number {
  const { min = -Infinity, max = Infinity, above = -Infinity, below = Infinity } = limits;
  const { multipleOf = 1, whole } = limits;
  // The whole multiples of 0.5 are 1 apart, and those of 1.5 are 3.
  const apart = [1, 2, 3, 4, 5, 10, 100].map((times) => times * multipleOf);
  const step = (whole && apart.find((size) => Number.isInteger(size))) || multipleOf;
  const lowest = Math.max(min, above);
  const highest = Math.min(max, below);
  let last = Number.isFinite(highest) ? Math.floor(highest / step) : undefined;
  // Few things are counted below one unless there is no other way.
  let first = Number.isFinite(lowest)
    ? Math.ceil(lowest / step)
    : last === undefined || last >= 1
      ? 1
      : last - NUMBERS + 1;
  last ??= first + NUMBERS - 1;
  first += first * step <= above ? 1 : 0;
  last -= last * step >= below ? 1 : 0;
  if (last < first) {
    // There is no whole number between them, and there may well be another.
    return (lowest + highest) / 2;
  }
  const count = first + (Number.parseInt(tag, 16) % (last - first + 1));
  return Number((count * step).toPrecision(15));
}

/** `length` digits out of a hexadecimal tag. */
const digits = (tag: string, length: number): string =>
  String(Number.parseInt(tag, 16) % 10 ** length).padStart(length, "0");
