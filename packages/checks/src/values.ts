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
  };
}

/** What a login that asks for `property` asks, read off its definition in the user schema. */
export function fieldFor(property: string, definition: SchemaProperty = {}): AskedField {
  return {
    name: property,
    type:
      definition.format === "email"
        ? "email"
        : definition.type === "boolean"
          ? "checkbox"
          : definition.type === "number" || definition.type === "integer"
            ? "number"
            : "text",
    validation: {
      format: definition.format,
      enum: definition.enum,
      const: definition.const,
      min_length: definition.minLength,
      max_length: definition.maxLength,
    },
  };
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
  /** Picks the shortest password the policy allows, as a person who types as little as they can. */
  readonly shortestPassword: boolean;
  private password: string | undefined;

  constructor(label: string, options: { shortestPassword?: boolean } = {}) {
    this.label = label;
    this.shortestPassword = options.shortestPassword ?? false;
    const tag = randomBytes(5).toString("hex");
    this.email = `${label}-${tag}@outcome.example.com`;
  }

  /** Whether they have a password to type: one they chose on a step, or were given. */
  hasPassword(): boolean {
    return this.password !== undefined;
  }

  /**
   * Give them a password no step asked for, as an import or an administrator
   * would: at least `minLength` long. Returns it, to store on their account.
   */
  givePassword(minLength?: number): string {
    this.password = makePassword(minLength, this.shortestPassword);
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
      this.password ??= makePassword(field.validation?.min_length, this.shortestPassword);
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
 * minimum length when `shortest`, otherwise comfortably above it.
 */
export function makePassword(minLength: number | undefined, shortest: boolean): string {
  const length = shortest ? Math.max(minLength ?? 8, 8) : Math.max(22, (minLength ?? 0) + 4);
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

/** A valid value for a field, from the rules the server sends with it. */
export function generate(field: AskedField, persona: Pick<Persona, "email">): unknown {
  const rules = field.validation ?? {};
  if (rules.const !== undefined) {
    return rules.const;
  }
  if (rules.enum && rules.enum.length > 0) {
    return rules.enum[0];
  }
  switch (field.type) {
    case "email":
      return persona.email;
    case "checkbox":
      return true;
    case "number":
      return 42;
    case "url":
      return "https://outcome.example.com/";
    case "date":
      return "1990-01-31";
    case "date_time":
      return "2026-01-31T10:00:00Z";
    case "tel":
      return "+41790000000";
    default:
      break;
  }
  if (rules.format === "email") {
    return persona.email;
  }
  if (rules.format === "uuid") {
    return "8f9c3c5e-3f0a-4c55-9a43-7a1d0d6f2e11";
  }
  if (rules.format === "uri") {
    return "https://outcome.example.com/";
  }
  const min = rules.min_length ?? 1;
  const max = rules.max_length ?? 64;
  const base = `${field.name.replace(/[^a-z]/gi, "")}-value`;
  return base.padEnd(Math.min(Math.max(min, base.length), max), "x").slice(0, max);
}
