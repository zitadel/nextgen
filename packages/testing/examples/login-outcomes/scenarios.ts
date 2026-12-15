/**
 * Changes to one project's login, as a developer or an agent would make
 * them. `base/` is what `zitadel project create` plus
 * `zitadel auth-method sso enable --provider google` write: a password
 * sign-in with Google. Each scenario edits a copy of it.
 */
import { readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";

const here = import.meta.dirname;

export const base = join(here, "base");

// biome-ignore lint/suspicious/noExplicitAny: scenarios edit loosely typed config JSON.
type Json = Record<string, any>;

export interface Scenario {
  id: string;
  change: string;
  /** Edits the copy that becomes the change. */
  edit(dir: string): Promise<void>;
  /** Edits the copy that becomes the configuration before the change. */
  before?(dir: string): Promise<void>;
  /** Passed as the run's `accept`. */
  accept?: string[];
  /** Titles (or parts of them) of the checks that must fail; none means a pass. */
  fails: string[];
  /** A part of the title of a check that must come back not checked. */
  unchecked?: string;
}

/** A good and a broken version of three everyday edits. */
export const scenarios: Scenario[] = [
  {
    id: "1a",
    change: "Add a required first name, ask for it at sign-up, take it from Google's given_name",
    edit: (dir) => addFirstName(dir, "given_name"),
    fails: [],
  },
  {
    id: "1b",
    change: "The same, but the mapping names a claim Google does not send (first_name)",
    edit: (dir) => addFirstName(dir, "first_name"),
    fails: ["A new person can sign up with google"],
  },
  {
    id: "2a",
    change: "Require MFA: password, then a passkey (the password-passkey preset's flow)",
    edit: (dir) => requireMfa(dir, { enrollment: true }),
    fails: [],
  },
  {
    id: "2b",
    change: "The same, but the passkey step after the password only signs in with a passkey",
    edit: (dir) => requireMfa(dir, { enrollment: false }),
    fails: [
      "A new person can sign up with google",
      "Someone who signed up with a password before the change",
      "Someone who signed up with google before the change",
    ],
  },
  {
    id: "3a",
    change: "Add a terms checkbox at sign-up, beside the sign-up challenge, on both sign-up steps",
    edit: (dir) => addTerms(dir, ["register", "register-sso"]),
    fails: [],
  },
  {
    id: "3b",
    change: "The same, but only the password sign-up step asks for it",
    edit: (dir) => addTerms(dir, ["register"]),
    fails: ["A new person can sign up with google"],
  },
];

/**
 * Changes that once passed and must not: each breaks something the checks
 * did not look at closely enough.
 */
export const traps: Scenario[] = [
  {
    id: "4",
    change: "Take the Google button off every step, leaving the connection in place",
    edit: (dir) =>
      edit(dir, "flows/default-login.json", (flow) => {
        for (const step of flow.steps as Json[]) {
          delete step.sso_providers;
        }
      }),
    fails: [
      "A new person can sign up with google",
      "Someone who signed up with google before the change",
    ],
  },
  {
    id: "5",
    change: "Point the Google connection at another issuer",
    edit: (dir) =>
      edit(dir, "idps/google.json", (connection) => {
        connection.oidc.issuer = "https://login.example.com";
      }),
    fails: ["Apply the change"],
  },
  {
    id: "6",
    change: "Map an optional nickname from a claim Google does not send",
    edit: async (dir) => {
      await edit(dir, "schemas/default-human-user.json", (schema) => {
        schema.properties.nickname = { type: "string", maxLength: 50, description: "Nickname." };
      });
      await edit(dir, "idps/google.json", (connection) => {
        connection.claim_mapping.nickname = "nick_name";
      });
    },
    fails: ["A new person can sign up with google"],
  },
  {
    id: "7",
    change: "Turn MFA off again",
    before: (dir) => requireMfa(dir, { enrollment: true }),
    edit: (dir) => mfaOff(dir),
    fails: ["The change turns MFA off"],
  },
  {
    id: "7a",
    change: "Turn MFA off again, on purpose (--accept mfa-off)",
    before: (dir) => requireMfa(dir, { enrollment: true }),
    edit: (dir) => mfaOff(dir),
    accept: ["mfa-off"],
    fails: [],
  },
  {
    id: "8",
    change: "Fix a Google sign-up that was already broken before the change",
    before: (dir) => addTerms(dir, ["register"]),
    edit: (dir) => addTerms(dir, ["register", "register-sso"]),
    fails: [],
    unchecked: "Someone who signed up with google before the change",
  },
];

async function addFirstName(dir: string, claim: string): Promise<void> {
  await edit(dir, "schemas/default-human-user.json", (schema) => {
    schema.properties.first_name = {
      type: "string",
      minLength: 1,
      maxLength: 100,
      description: "First name.",
    };
    schema.required.push("first_name");
  });
  await askOn(dir, "first_name", ["register", "register-sso"]);
  await edit(dir, "idps/google.json", (connection) => {
    connection.claim_mapping.first_name = claim;
  });
}

async function requireMfa(dir: string, options: { enrollment: boolean }): Promise<void> {
  const flow = JSON.parse(
    await readFile(join(here, "fragments", "password-passkey-login.json"), "utf8"),
  ) as Json;
  if (!options.enrollment) {
    const step = flow.steps.find((candidate: Json) => candidate.name === "passkey");
    step.actions = step.actions.filter((action: Json) => action.kind !== "passkey_register");
    delete step.transitions.passkey_register;
  }
  await writeFile(
    join(dir, ".zitadel", "flows", "default-login.json"),
    JSON.stringify(flow, null, 2),
  );
  await writeFile(
    join(dir, ".zitadel", "policies", "authentication.json"),
    JSON.stringify({ policy: "authentication", config: { mfa_enabled: true } }, null, 2),
  );
  await writeFile(
    join(dir, ".zitadel", "policies", "factor_enrollment.json"),
    JSON.stringify({ policy: "factor_enrollment", config: { first_enrollment: "none" } }, null, 2),
  );
}

async function mfaOff(dir: string): Promise<void> {
  await writeFile(
    join(dir, ".zitadel", "policies", "authentication.json"),
    JSON.stringify({ policy: "authentication", config: { mfa_enabled: false } }, null, 2),
  );
}

async function addTerms(dir: string, steps: string[]): Promise<void> {
  await edit(dir, "schemas/default-human-user.json", (schema) => {
    schema.properties.terms_accepted = {
      type: "boolean",
      const: true,
      description: "Accepted the terms.",
    };
    schema.required.push("terms_accepted");
  });
  await askOn(dir, "terms_accepted", steps);
}

async function askOn(dir: string, field: string, steps: string[]): Promise<void> {
  await edit(dir, "flows/default-login.json", (flow) => {
    for (const step of flow.steps as Json[]) {
      if (steps.includes(step.name)) {
        step.fields.push(field);
      }
    }
  });
}

async function edit(dir: string, file: string, change: (json: Json) => void): Promise<void> {
  const path = join(dir, ".zitadel", file);
  const json = JSON.parse(await readFile(path, "utf8")) as Json;
  change(json);
  await writeFile(path, JSON.stringify(json, null, 2));
}
