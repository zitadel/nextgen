// Social login's picture (mapping-frame.tsx): what the made-up "Acme ID"
// sent at a first sign-in, the connection's claim_mapping, and what came of
// it. The defaults are the recorded run (showcase/runs.ts says how it was
// recorded); `firstSignIn` works out an edited state by the rules the docs
// state (apps/docs/content/docs/guides/social-sign-in.mdx: First sign-in and
// registration; Map provider claims to user attributes), and its spec checks
// it against every case the run recorded.

/** The claims Acme ID can send, in the order the recording's userinfo had them. */
export const CLAIMS = [
  "sub",
  "email",
  "email_verified",
  "given_name",
  "family_name",
  "department",
] as const;
export type Claim = (typeof CLAIMS)[number];

/** What Acme ID sends: each claim it sends, with its value; one it doesn't is absent. */
export type Sent = Partial<Record<Claim, string | boolean>>;

/** The user schema's properties, in the schema file's order. */
export const PROPERTIES = ["email", "familyName", "givenName", "department"] as const;
export type Property = (typeof PROPERTIES)[number];

/** claim_mapping: each property to the claim that fills it, none when absent. */
export type Mapping = Partial<Record<Property, Claim>>;

/** One state of the picture: what the provider sends, the mapping, and which properties the schema has. */
export type MappingState = {
  sent: Sent;
  mapping: Mapping;
  inSchema: Record<Property, boolean>;
};

// The recorded schema (default-human-user.json after the run): email is the
// identifier, required, unique in the project and formatted as an email;
// the names and the department are plain optional strings. The
// register-sso step `sso enable` wrote asks for email only.
export const REQUIRED: readonly Property[] = ["email"];
export const UNIQUE: readonly Property[] = ["email"];
const EMAIL_FORMAT: readonly Property[] = ["email"];
export const REGISTER_SSO_FIELDS: readonly Property[] = ["email"];

/** verified_claims as `sso enable` wrote it: email is verified by email_verified. */
export const VERIFIED_CLAIMS: Partial<Record<Property, Claim>> = { email: "email_verified" };

/** The recorded first sign-in: Riley Chen, sent by Acme ID's userinfo. */
export const RECORDED: MappingState = {
  sent: {
    sub: "acme-7f3c9a21",
    email: "riley.chen@acme.example",
    email_verified: true,
    given_name: "Riley",
    family_name: "Chen",
    department: "Finance",
  },
  mapping: {
    department: "department",
    email: "email",
    familyName: "family_name",
    givenName: "given_name",
  },
  inSchema: { email: true, familyName: true, givenName: true, department: true },
};

// The order `user get --json` printed Riley's attributes in.
const ATTRIBUTE_ORDER: readonly Property[] = ["givenName", "department", "email", "familyName"];

/** What a first sign-in comes to. */
export type Outcome =
  | { kind: "created"; attributes: Partial<Record<Property, string>> }
  | {
      kind: "form";
      /** The fields the register-sso form asks for, and what each is prefilled with. */
      asks: { property: Property; prefilled?: string; unverified: boolean }[];
      /** What Acme ID's claims fill all the same. */
      attributes: Partial<Record<Property, string>>;
    }
  | { kind: "refused"; at: "deploy" | "sign-in"; lines: readonly string[] };

/** The dry run's refusal of a claim_mapping row naming no property, as the run printed it. */
export function mappingRefusal(property: string): readonly string[] {
  return [
    "Error: Configuration validation failed (1 issue):",
    `  - .zitadel/idps/acme-id.json: claim_mapping target "${property}" is not a property of any schema that lists "acme-id" in sso.providers. Fix the name, or remove the row. (E_VALIDATION)`,
  ];
}

/** What the login said when a value broke the schema's email format, as the run showed it. */
export const CREATE_REFUSED =
  "We can't create your account with this sign-in method. Please contact support.";

// A loose check of the email format, enough to tell the recorded "casey"
// from an address.
const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

/** claim_mapping as the connection file holds it: its rows in key order, as `sso enable` wrote them. */
export function claimMapping(mapping: Mapping): Record<string, Claim> {
  return Object.fromEntries(
    Object.entries(mapping)
      .filter((entry): entry is [Property, Claim] => entry[1] !== undefined)
      .sort(([a], [b]) => a.localeCompare(b)),
  );
}

/**
 * A first sign-in through Acme ID by someone with no account, for `state`.
 * In order, each rule as the docs state it and the run showed it:
 * - The dry run refuses a claim_mapping row whose property the schema lacks,
 *   so nothing ships.
 * - A property is filled by the exact top-level claim it maps to, when the
 *   provider sends it; an empty value counts as not sent. One not filled is
 *   left out.
 * - A property in verified_claims is verified only when its claim is true.
 * - A required property not filled, or required and unique but not
 *   verified, makes the register-sso step show its form, prefilled with what
 *   came. Its fields are email only, which is the one required property.
 * - Otherwise a value that breaks the email format stops the account, and
 *   with none, the user is created without a form.
 */
export function firstSignIn(state: MappingState): Outcome {
  const rows = Object.keys(claimMapping(state.mapping)) as Property[];
  const missing = rows.find((property) => !state.inSchema[property]);
  if (missing) return { kind: "refused", at: "deploy", lines: mappingRefusal(missing) };

  const attributes: Partial<Record<Property, string>> = {};
  for (const property of ATTRIBUTE_ORDER) {
    const claim = state.mapping[property];
    const value = claim ? state.sent[claim] : undefined;
    if (typeof value === "string" && value !== "") attributes[property] = value;
  }
  const verified = (property: Property) => {
    const claim = VERIFIED_CLAIMS[property];
    return claim !== undefined && state.sent[claim] === true;
  };

  const asks = REQUIRED.filter(
    (property) =>
      REGISTER_SSO_FIELDS.includes(property) &&
      (attributes[property] === undefined || (UNIQUE.includes(property) && !verified(property))),
  ).map((property) => ({
    property,
    prefilled: attributes[property],
    unverified: attributes[property] !== undefined,
  }));
  if (asks.length > 0) {
    const filled = { ...attributes };
    for (const { property } of asks) delete filled[property];
    return { kind: "form", asks, attributes: filled };
  }

  const malformed = EMAIL_FORMAT.some(
    (property) => attributes[property] !== undefined && !EMAIL.test(attributes[property]),
  );
  if (malformed) return { kind: "refused", at: "sign-in", lines: [CREATE_REFUSED] };
  return { kind: "created", attributes };
}

/** A property's name made readable, as the login labels it: `familyName` → "Family name". */
export function labelOf(property: Property): string {
  const words = property.replace(/([A-Z])/g, " $1").toLowerCase();
  return words.charAt(0).toUpperCase() + words.slice(1);
}
