/**
 * Changes to one project's login, as a developer or an agent would make
 * them. `base/` is what `zitadel project create` plus
 * `zitadel auth-method sso enable --provider google` write: a password
 * sign-in with Google. Each scenario edits a copy of it.
 */
import { cp, readFile, rm, writeFile } from "node:fs/promises";
import { join } from "node:path";

const here = import.meta.dirname;

export const base = join(here, "base");

// biome-ignore lint/suspicious/noExplicitAny: scenarios edit loosely typed config JSON.
export type Json = Record<string, any>;

export interface Scenario {
  id: string;
  change: string;
  /** Edits the copy that becomes the change. */
  edit(dir: string): Promise<void>;
  /** Edits the copy that becomes the configuration before the change. */
  before?(dir: string): Promise<void>;
  /** Passed as the run's `accept`. */
  accept?: string[];
  /** Passed as the run's `revert`. */
  revert?: boolean;
  /** Titles (or parts of them) of the checks that must fail. */
  fails: string[];
  /** Titles (or parts of them) of the checks that must come back not verified. */
  unverified?: string[];
  /** The ids of the checks that must come back accepted; none when left out. */
  accepted?: string[];
  /** The ids of the checks that must pass with a warning; others may warn too. */
  warns?: string[];
  /** Run on the change alone, without a configuration before it. */
  alone?: boolean;
}

/**
 * What a scenario's run must come to: failed when a check must fail, not
 * verified when none fails and one cannot be verified, passed otherwise.
 */
export function expectedVerdict(scenario: Scenario): "passed" | "failed" | "unverified" {
  if (scenario.fails.length > 0) {
    return "failed";
  }
  return scenario.unverified?.length ? "unverified" : "passed";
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
      "Someone who holds only a password can still sign in",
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
    accepted: ["mfa-off"],
  },
  {
    id: "8",
    change: "Fix a Google sign-up that was already broken before the change",
    before: (dir) => addTerms(dir, ["register"]),
    edit: (dir) => addTerms(dir, ["register", "register-sso"]),
    fails: [],
    // Nobody could sign up with Google under the baseline, so nothing shows
    // whether the people who have a Google sign-in still get in: not a pass.
    unverified: ["Someone who signed up with google before the change"],
  },
  {
    id: "8a",
    change: "The same fix, going ahead without that check (--accept existing:google)",
    before: (dir) => addTerms(dir, ["register"]),
    edit: (dir) => addTerms(dir, ["register", "register-sso"]),
    accept: ["existing:google"],
    fails: [],
    accepted: ["existing:google"],
  },
];

/**
 * Changes that mean to take something away, a promise the project declared,
 * and the way back.
 */
export const intent: Scenario[] = [
  {
    id: "9",
    change: "Remove the Google connection",
    edit: (dir) => removeGoogle(dir),
    fails: [
      "The change removes the google connection",
      "Someone who signed up with google before the change",
    ],
  },
  {
    id: "9a",
    change: "Remove the Google connection, on purpose (--accept connection-off:google)",
    edit: (dir) => removeGoogle(dir),
    accept: ["connection-off:google"],
    fails: [],
    accepted: ["connection-off:google", "existing:google"],
  },
  {
    id: "10",
    change:
      "Remove the Google connection on purpose, in a project whose checks.json requires Google sign-up",
    before: (dir) => declare(dir, ["signup:google", "existing:password"]),
    edit: async (dir) => {
      await declare(dir, ["existing:password"]);
      await removeGoogle(dir);
    },
    accept: ["connection-off:google"],
    fails: ['checks.json requires "signup:google"'],
    accepted: ["connection-off:google", "existing:google"],
  },
  {
    id: "11",
    change: "Add an Entra connection, and check the way back (--revert)",
    edit: (dir) => addEntra(dir),
    revert: true,
    // Entra's people lose Entra on the way back. That is what reverting an
    // addition means, and it is a lockout all the same.
    fails: ["Someone who signed up with entra under the change still gets in after a revert"],
  },
  {
    id: "11b",
    change:
      "The same, accepting that lockout (--accept revert:new:entra), while checks.json requires it not to happen",
    edit: async (dir) => {
      await addEntra(dir);
      await declare(dir, ["revert:new:entra"]);
    },
    revert: true,
    accept: ["revert:new:entra"],
    // The accept covers the lockout, not the promise: that takes its own.
    fails: ['checks.json requires "revert:new:entra"'],
    accepted: ["revert:new:entra"],
  },
  {
    id: "12",
    change: "Take Google off the sign-in steps, with a stale --accept connection-off:google",
    edit: (dir) =>
      edit(dir, "flows/default-login.json", (flow) => {
        for (const step of flow.steps as Json[]) {
          if (step.name === "identifier" || step.name === "password") {
            delete step.sso_providers;
          }
        }
      }),
    accept: ["connection-off:google"],
    fails: [
      "…and sign in again with google",
      "Someone who signed up with google before the change",
      "--accept connection-off:google is not needed",
    ],
  },
  {
    id: "13",
    change: "Stop asking Google for the email scope",
    edit: (dir) =>
      edit(dir, "idps/google.json", (connection) => {
        connection.oidc.scopes = ["openid", "profile"];
      }),
    fails: ["A new person can sign up with google"],
  },
  {
    id: "14",
    change: "Raise the password minimum from 15 to 24 (people with 15 still get in)",
    edit: (dir) =>
      edit(dir, "policies/password.json", (policy) => {
        policy.config.min_length = 24;
      }),
    fails: [],
  },
  {
    id: "11a",
    change: "Add a required first name, and check the way back (--revert)",
    edit: (dir) => addFirstName(dir, "given_name"),
    revert: true,
    fails: [],
  },
];

/**
 * Lockouts that comparing a change with the configuration before it cannot
 * see. The people they hit hold less than sign-up gives today, or something
 * else, so nobody who signs up under the baseline stands for them.
 */
export const returning: Scenario[] = [
  {
    id: "15",
    change: "Stop creating passkeys at sign-in, in a project that already requires MFA",
    before: async (dir) => {
      await requireMfa(dir, { enrollment: true });
      await removeGoogle(dir);
    },
    edit: async (dir) => {
      await requireMfa(dir, { enrollment: false });
      await removeGoogle(dir);
    },
    // Everyone who signs up before the change gets a passkey there, so they
    // all still get in. Whoever has had only a password since before MFA
    // does not, and can no longer get a passkey.
    fails: ["Someone who holds only a password can still sign in"],
  },
  {
    id: "15a",
    change: "The same, on purpose (--accept profile:password)",
    before: async (dir) => {
      await requireMfa(dir, { enrollment: true });
      await removeGoogle(dir);
    },
    edit: async (dir) => {
      await requireMfa(dir, { enrollment: false });
      await removeGoogle(dir);
    },
    accept: ["profile:password"],
    fails: [],
    accepted: ["profile:password"],
  },
  {
    id: "16",
    change:
      "Take the passkey button off the first sign-in step, where people can sign up with only a passkey",
    before: (dir) => passkeySignUp(dir),
    edit: async (dir) => {
      await passkeySignUp(dir);
      await edit(dir, "flows/default-login.json", (flow) => {
        const step = (flow.steps as Json[]).find((candidate) => candidate.name === "identifier");
        if (step) {
          step.actions = step.actions.filter((action: Json) => action.kind !== "passkey");
          delete step.transitions.passkey;
        }
      });
    },
    fails: ["Someone who holds only a passkey can still sign in"],
  },
  {
    id: "17",
    change: "A login that asks for a passkey nobody can create at sign-in, checked on its own",
    edit: async (dir) => {
      await requireMfa(dir, { enrollment: false });
      await removeGoogle(dir);
    },
    alone: true,
    fails: ["Someone who holds only a password can sign in"],
  },
  {
    id: "18",
    change: "Raise the password minimum, where people with only a password were locked out already",
    before: async (dir) => {
      await requireMfa(dir, { enrollment: false });
      await removeGoogle(dir);
    },
    edit: async (dir) => {
      await requireMfa(dir, { enrollment: false });
      await removeGoogle(dir);
      await edit(dir, "policies/password.json", (policy) => {
        policy.config.min_length = 24;
      });
    },
    // Not this change's doing, so it passes and says so.
    fails: [],
    warns: ["profile:password"],
  },
];

export async function removeGoogle(dir: string): Promise<void> {
  await rm(join(dir, ".zitadel", "idps", "google.json"));
  await edit(dir, "flows/default-login.json", (flow) => {
    for (const step of flow.steps as Json[]) {
      delete step.sso_providers;
    }
  });
  await edit(dir, "schemas/default-human-user.json", (schema) => {
    delete schema["x-auth-methods"].sso;
  });
}

async function addEntra(dir: string): Promise<void> {
  const google = JSON.parse(
    await readFile(join(dir, ".zitadel", "idps", "google.json"), "utf8"),
  ) as Json;
  const entra: Json = {
    ...google,
    slug: "entra",
    template: "entra",
    display_name: "Microsoft",
    oidc: {
      ...google.oidc,
      client_id: "${{ ENTRA_CLIENT_ID }}",
      client_secret: "${{ ENTRA_CLIENT_SECRET }}",
      issuer: "https://login.microsoftonline.com/common/v2.0",
    },
  };
  delete entra.verified_claims;
  await writeFile(join(dir, ".zitadel", "idps", "entra.json"), JSON.stringify(entra, null, 2));
  await edit(dir, "flows/default-login.json", (flow) => {
    for (const step of flow.steps as Json[]) {
      if (Array.isArray(step.sso_providers)) {
        step.sso_providers.push("entra");
      }
    }
  });
  await edit(dir, "schemas/default-human-user.json", (schema) => {
    schema["x-auth-methods"].sso.providers.push("entra");
  });
}

/** Write the checks the project declares must always pass. */
async function declare(dir: string, require: string[]): Promise<void> {
  await writeFile(join(dir, ".zitadel", "checks.json"), JSON.stringify({ require }, null, 2));
}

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

/** Require MFA with the password-then-passkey flow; `enrollment` keeps creating a passkey at sign-in. */
export async function requireMfa(dir: string, options: { enrollment: boolean }): Promise<void> {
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

/** The password-then-passkey flow without requiring MFA: a passkey is offered and can be skipped. */
async function passwordThenPasskey(dir: string): Promise<void> {
  await cp(
    join(here, "fragments", "password-passkey-login.json"),
    join(dir, ".zitadel", "flows", "default-login.json"),
  );
}

/**
 * The same flow, with sign-up also offering a passkey in place of a password,
 * as the passkey-first preset does: people can come to hold only a passkey.
 */
export async function passkeySignUp(dir: string): Promise<void> {
  await passwordThenPasskey(dir);
  await edit(dir, "flows/default-login.json", (flow) => {
    const step = (flow.steps as Json[]).find((candidate) => candidate.name === "register");
    if (step) {
      step.actions.push({
        name: "passkey_register",
        kind: "passkey_register",
        primary: false,
        text_key: "register.action.passkey",
      });
      step.transitions.passkey_register = { target: "done" };
    }
  });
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

/** Edit one JSON file of the copy's `.zitadel/` in place. */
export async function edit(dir: string, file: string, change: (json: Json) => void): Promise<void> {
  const path = join(dir, ".zitadel", file);
  const json = JSON.parse(await readFile(path, "utf8")) as Json;
  change(json);
  await writeFile(path, JSON.stringify(json, null, 2));
}
