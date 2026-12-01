// User management's second and third pictures (user-types-frame.tsx,
// revisions-frame.tsx): the user types and revisions of the partner run
// (showcase/runs.ts), as its files and its commands printed them. Nothing
// here is worked out; every value is the run's.

import type { Screen } from "./types";

/** One field of a user type, as its schema file marks it. */
export type TypeField = {
  name: string;
  format?: string;
  required: boolean;
  unique: boolean;
  identifier: boolean;
};

/** A user type: its schema file, its fields, how its users sign in, and its sign-up. */
export type UserType = {
  objectType: string;
  file: string;
  description: string;
  fields: TypeField[];
  methods: string[];
  signUp: Screen;
};

const email = (unique = true): TypeField => ({
  name: "email",
  format: "email",
  required: true,
  unique,
  identifier: true,
});

const register = (fields: Screen["fields"]): Screen => ({
  title: "Create your account",
  subtitle: "Enter your details to get started",
  fields,
  action: "Continue with password",
  nav: { lead: "Already have an account? ", link: "Sign in" },
});
const emailField = {
  label: "Email",
  type: "email",
  placeholder: "you@example.com",
  required: true,
} as const;

/**
 * The run's two user types after its first deploy: setup's
 * (.zitadel/schemas/default-human-user.json, signing in with a passkey or a
 * password, its register step asking for the email), and the partner type
 * it added (.zitadel/schemas/partner.json, a password only, its own flow
 * partner-login.json asking for the email and the company, scoped to the
 * partner portal's app).
 */
export const USER_TYPES: readonly UserType[] = [
  {
    objectType: "human-user",
    file: ".zitadel/schemas/default-human-user.json",
    description: "The default editable schema for human users.",
    fields: [email()],
    methods: ["Passkey", "Password"],
    signUp: register([emailField]),
  },
  {
    objectType: "partner",
    file: ".zitadel/schemas/partner.json",
    description: "Partners who resell the app.",
    fields: [email(), { name: "company", required: true, unique: false, identifier: false }],
    methods: ["Password"],
    signUp: register([emailField, { label: "Company", required: true }]),
  },
];

/** A revision of the partner type, as `schema list --filter revisions=equals:all` listed it. */
export type Revision = { id: string; created: string; fields: string[]; added?: string };

export const PARTNER_REVISIONS: readonly [Revision, Revision] = [
  {
    id: "sch_01M8Q770EAPDA7EWMS3MRRR8J9",
    created: "2026-11-30T21:54:11Z",
    fields: ["email", "company"],
  },
  {
    id: "sch_01M8Q77Z4BVA0FZHFED4HFEADS",
    created: "2026-11-30T21:54:42Z",
    fields: ["email", "company", "region"],
    added: "region",
  },
];

/** Sam, the made-up partner: as `user create` printed him, then as `user update` did. */
export const SAM = {
  before: { company: "Northwind", email: "sam@northwind.example" },
  after: { company: "Northwind", email: "sam@northwind.example", region: "EMEA" },
} as const;

/** What `user update --dry-run` said before Sam moved. */
export const MOVE_DRY_RUN = "The server would accept this. Nothing changed.";

/** A revision's ID cut to its last six characters, for a reader who only needs to tell two apart. */
export function shortId(id: string): string {
  return `…${id.slice(-6)}`;
}
