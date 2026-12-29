/**
 * Changes to one project's login, as a developer or an agent would make
 * them. `base/` is what `zitadel project create` plus
 * `zitadel connection add google` write: a password
 * sign-in with Google. Each scenario edits a copy of it.
 */
import { cp, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { runChecks, type CheckOptions, type CheckReport } from "../../src/checks/index";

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
  /** Titles (or parts of them) that must be among the checks that pass. */
  passes?: string[];
  /** Run on the change alone, without a configuration before it. */
  alone?: boolean;
  /**
   * What comes out differently when the same people go through the sign-in
   * calls: those take nothing from a flow, so a mistake only a flow can hold
   * locks nobody out there, and a rule only a flow holds is not kept.
   */
  overCalls?: Partial<Pick<Scenario, "fails" | "unverified" | "accepted" | "warns" | "passes">>;
}

/**
 * What a scenario's run must come to: failed when a check must fail, not
 * verified when none fails and one cannot be verified, passed otherwise.
 */
export function expectedVerdict(
  scenario: Pick<Scenario, "fails" | "unverified">,
): "passed" | "failed" | "unverified" {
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
    overCalls: { fails: [] },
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
    overCalls: { fails: [] },
  },
];

/**
 * Changes that once passed and must not: each breaks something the checks
 * did not look at closely enough.
 */
const traps: Scenario[] = [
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
    overCalls: { fails: [] },
  },
  {
    id: "5",
    change: "Point the Google connection at another issuer",
    edit: (dir) =>
      edit(dir, "connections/google.json", (connection) => {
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
      await edit(dir, "connections/google.json", (connection) => {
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
    overCalls: { unverified: [] },
  },
  {
    id: "8a",
    change: "The same fix, going ahead without that check (--accept existing:google)",
    before: (dir) => addTerms(dir, ["register"]),
    edit: (dir) => addTerms(dir, ["register", "register-sso"]),
    accept: ["existing:google"],
    fails: [],
    accepted: ["existing:google"],
    overCalls: { fails: ["--accept existing:google is not needed"], accepted: [] },
  },
];

/**
 * Changes that mean to take something away, a promise the project declared,
 * and the way back.
 */
const intent: Scenario[] = [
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
      "Remove the Google connection on purpose, in a project whose checks.json promises Google sign-up",
    before: (dir) => promise(dir, [GOOGLE_SIGN_UP, PASSWORD_HOLDERS_GET_IN]),
    // Dropping the promise in the same change does not get out of it.
    edit: async (dir) => {
      await promise(dir, [PASSWORD_HOLDERS_GET_IN]);
      await removeGoogle(dir);
    },
    accept: ["connection-off:google"],
    fails: ["Promised (google-sign-up)"],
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
      "The same, accepting that lockout (--accept revert:new:entra), while checks.json promises it does not happen",
    edit: async (dir) => {
      await addEntra(dir);
      await promise(dir, [
        {
          name: "entra-survives-a-revert",
          who: "new",
          with: "entra",
          after: "revert",
          ends: "signed_in",
        },
      ]);
    },
    revert: true,
    accept: ["revert:new:entra"],
    // The accept covers the lockout, not the promise: that takes its own.
    fails: ["Promised (entra-survives-a-revert)"],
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
    overCalls: { fails: ["--accept connection-off:google is not needed"] },
  },
  {
    id: "13",
    change: "Stop asking Google for the email scope",
    edit: (dir) =>
      edit(dir, "connections/google.json", (connection) => {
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
const returning: Scenario[] = [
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
    overCalls: { fails: [] },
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
    overCalls: { fails: ["--accept profile:password is not needed"], accepted: [] },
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
    overCalls: { fails: [] },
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
    overCalls: { fails: [] },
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
    overCalls: { warns: [] },
  },
];

const GOOGLE_SIGN_UP = { name: "google-sign-up", who: "new", with: "google", ends: "signed_in" };
const PASSWORD_HOLDERS_GET_IN = {
  name: "password-holders-get-in",
  who: "password",
  ends: "signed_in",
};
const EVERYONE_NEW_HAS_A_PASSWORD = {
  name: "everyone-new-has-a-password",
  who: "new",
  does: "sign_up",
  enrolls: "password",
};
const CAN_ENROLL = {
  name: "password-holders-can-enroll",
  who: "password",
  ends: "signed_in",
  enrolls: "passkey",
};
const FIRST_NAME_FROM_GOOGLE = {
  name: "google-fills-first-name",
  who: "new",
  with: "google",
  from_provider: ["first_name"],
};
const TWO_FACTORS = { name: "two-factors", who: "everyone", factors: 2 };
const NO_PASSWORDS = {
  name: "no-passwords",
  who: "new",
  does: "sign_up",
  with: "password",
  ends: "refused",
};
export const NO_SELF_REGISTRATION = {
  name: "no-self-registration",
  who: "new",
  does: "sign_up",
  ends: "refused",
};

/**
 * What a project says must stay true of its login, in `checks.json`. The
 * four a reviewer of this design asked for: people with only a password can
 * get a passkey, Google fills the first name, everyone holds two factor
 * types, and nobody registers themselves.
 */
const promised: Scenario[] = [
  {
    id: "19",
    change:
      "Stop creating passkeys at sign-in, in a project that promises people with only a password can get one",
    before: async (dir) => {
      await requireMfa(dir, { enrollment: true });
      await removeGoogle(dir);
      await promise(dir, [CAN_ENROLL]);
    },
    edit: async (dir) => {
      await requireMfa(dir, { enrollment: false });
      await removeGoogle(dir);
      await promise(dir, [CAN_ENROLL]);
    },
    fails: [
      "Someone who holds only a password can still sign in",
      "Promised (password-holders-can-enroll)",
    ],
    overCalls: { fails: [] },
  },
  {
    id: "19a",
    change: "Raise the password minimum, where that promise was broken already",
    before: async (dir) => {
      await requireMfa(dir, { enrollment: false });
      await removeGoogle(dir);
      await promise(dir, [CAN_ENROLL]);
    },
    edit: async (dir) => {
      await requireMfa(dir, { enrollment: false });
      await removeGoogle(dir);
      await promise(dir, [CAN_ENROLL]);
      await edit(dir, "policies/password.json", (policy) => {
        policy.config.min_length = 24;
      });
    },
    // The lockout is not this change's doing, so the derived check passes
    // with a warning. A promise holds or it does not, whoever broke it.
    fails: ["Promised (password-holders-can-enroll)"],
    warns: ["profile:password"],
    overCalls: { fails: [], warns: [] },
  },
  {
    id: "20",
    change: "Take the first name from Google, and promise that Google fills it",
    edit: async (dir) => {
      await addFirstName(dir, "given_name");
      await promise(dir, [FIRST_NAME_FROM_GOOGLE]);
    },
    fails: [],
    passes: ["Promised (google-fills-first-name)"],
  },
  {
    id: "20a",
    change: "Drop the first-name mapping in that project; the sign-up step still asks for it",
    before: async (dir) => {
      await addFirstName(dir, "given_name");
      await promise(dir, [FIRST_NAME_FROM_GOOGLE]);
    },
    edit: async (dir) => {
      await addFirstName(dir, "given_name");
      await promise(dir, [FIRST_NAME_FROM_GOOGLE]);
      await edit(dir, "connections/google.json", (connection) => {
        delete connection.claim_mapping.first_name;
      });
    },
    // Sign-up with Google still works, since the person types the name: no
    // derived check fails. Only the promise knows that was not the idea.
    fails: ["Promised (google-fills-first-name)"],
  },
  {
    id: "21",
    change: "Turn MFA off on purpose, in a project that promises two factor types",
    before: async (dir) => {
      await requireMfa(dir, { enrollment: true });
      await removeGoogle(dir);
      await promise(dir, [TWO_FACTORS]);
    },
    edit: async (dir) => {
      await removeGoogle(dir);
      await promise(dir, [TWO_FACTORS]);
    },
    accept: ["mfa-off"],
    fails: ["Promised (two-factors)"],
    accepted: ["mfa-off"],
  },
  {
    id: "22",
    change: "Close self-registration and promise it stays closed (--accept signup:password)",
    before: (dir) => removeGoogle(dir),
    edit: async (dir) => {
      await removeGoogle(dir);
      await closeSignUp(dir);
      await promise(dir, [NO_SELF_REGISTRATION]);
    },
    // The change that closes sign-up still has to say so: a promise it
    // brings along does not wave its own removal through.
    accept: ["signup:password"],
    fails: [],
    accepted: ["signup:password"],
    passes: ["Promised (no-self-registration)"],
    // Leaving sign-up out of the flow closes it for the flow alone.
    overCalls: {
      fails: ["Promised (no-self-registration)", "--accept signup:password is not needed"],
      accepted: [],
      passes: [],
    },
  },
  {
    id: "22a",
    change: "Raise the password minimum in that project: sign-up stays closed, as promised",
    before: async (dir) => {
      await removeGoogle(dir);
      await closeSignUp(dir);
      await promise(dir, [NO_SELF_REGISTRATION]);
    },
    edit: async (dir) => {
      await removeGoogle(dir);
      await closeSignUp(dir);
      await promise(dir, [NO_SELF_REGISTRATION]);
      await edit(dir, "policies/password.json", (policy) => {
        policy.config.min_length = 24;
      });
    },
    fails: [],
    passes: [
      "A new person cannot sign up with a password, as promised (no-self-registration)",
      "Promised (no-self-registration)",
    ],
    overCalls: { fails: ["Promised (no-self-registration)"], passes: [] },
  },
  {
    id: "22b",
    change: "Open self-registration again in that project",
    before: async (dir) => {
      await removeGoogle(dir);
      await closeSignUp(dir);
      await promise(dir, [NO_SELF_REGISTRATION]);
    },
    edit: async (dir) => {
      await removeGoogle(dir);
      await promise(dir, [NO_SELF_REGISTRATION]);
    },
    fails: ["Promised (no-self-registration)"],
  },
  {
    id: "22c",
    change: "Close self-registration with the sign_up policy, which every login is held to",
    before: (dir) => removeGoogle(dir),
    edit: async (dir) => {
      await removeGoogle(dir);
      await edit(dir, "policies/sign_up.json", (policy) => {
        policy.config.open = false;
      });
      await promise(dir, [NO_SELF_REGISTRATION]);
    },
    accept: ["signup:password"],
    fails: [],
    accepted: ["signup:password"],
    passes: ["Promised (no-self-registration)"],
  },
  {
    id: "23",
    change: "Raise the password minimum where sign-up is closed and MFA is on",
    before: async (dir) => {
      await requireMfa(dir, { enrollment: true });
      await removeGoogle(dir);
      await closeSignUp(dir);
      await promise(dir, [NO_SELF_REGISTRATION, TWO_FACTORS]);
    },
    edit: async (dir) => {
      await requireMfa(dir, { enrollment: true });
      await removeGoogle(dir);
      await closeSignUp(dir);
      await promise(dir, [NO_SELF_REGISTRATION, TWO_FACTORS]);
      await edit(dir, "policies/password.json", (policy) => {
        policy.config.min_length = 24;
      });
    },
    // Nobody can sign up to try the skip link, so someone who holds only a
    // password tries it at sign-in: the floor is still checked.
    fails: [],
    passes: ["Nobody gets in on one factor when MFA is on", "Promised (two-factors)"],
    overCalls: {
      fails: ["Promised (no-self-registration)"],
      passes: ["Nobody gets in on one factor when MFA is on", "Promised (two-factors)"],
    },
  },
  {
    id: "24",
    change: "Drop a promise that still holds, and change nothing else",
    before: async (dir) => {
      await requireMfa(dir, { enrollment: true });
      await removeGoogle(dir);
      await promise(dir, [CAN_ENROLL]);
    },
    edit: async (dir) => {
      await requireMfa(dir, { enrollment: true });
      await removeGoogle(dir);
      await promise(dir, []);
    },
    // A promise that goes is a change of its own, whether or not it holds.
    fails: ["Promised (password-holders-can-enroll)"],
  },
  {
    id: "24a",
    change: "Drop that promise on purpose (--accept promise:password-holders-can-enroll)",
    before: async (dir) => {
      await requireMfa(dir, { enrollment: true });
      await removeGoogle(dir);
      await promise(dir, [CAN_ENROLL]);
    },
    edit: async (dir) => {
      await requireMfa(dir, { enrollment: true });
      await removeGoogle(dir);
      await promise(dir, []);
    },
    accept: ["promise:password-holders-can-enroll"],
    fails: [],
    accepted: ["promise:password-holders-can-enroll"],
  },
];

/**
 * What looks closed, accepted or unchanged and is not: each of these once
 * came out of a run as a pass.
 */
const overlooked: Scenario[] = [
  {
    id: "25",
    change: "Take sign-up out of a flow whose sign-in still sends unknown people there",
    before: (dir) => removeGoogle(dir),
    edit: async (dir) => {
      await removeGoogle(dir);
      await edit(dir, "flows/default-login.json", (flow) => {
        delete flow.purposes.register;
        const step = stepOf(flow, "identifier");
        delete step.transitions.register;
        step.actions = step.actions.filter((action: Json) => action.name !== "register");
      });
      await promise(dir, [NO_SELF_REGISTRATION]);
    },
    accept: ["signup:password"],
    fails: ["Promised (no-self-registration)"],
    accepted: ["signup:password"],
    overCalls: {
      fails: ["Promised (no-self-registration)", "--accept signup:password is not needed"],
      accepted: [],
    },
  },
  {
    id: "26",
    change: "Promise that sign-up is closed where it is open, and people have user names",
    alone: true,
    edit: async (dir) => {
      await removeGoogle(dir);
      await signInWithUsername(dir);
      await promise(dir, [NO_SELF_REGISTRATION]);
    },
    fails: ["Promised (no-self-registration)"],
    passes: ["A new person can sign up with a password"],
  },
  {
    id: "27",
    change: 'Close sign-up, and accept it for passwords, beside a connection called "password"',
    before: (dir) => callGoogle(dir, "password"),
    edit: async (dir) => {
      await callGoogle(dir, "password");
      await edit(dir, "policies/sign_up.json", (policy) => {
        policy.config.open = false;
      });
    },
    accept: ["signup:password"],
    fails: ["A new person can sign up with the password connection"],
    accepted: ["signup:password"],
  },
  {
    id: "28",
    change: "Remove the user schema some people have their account under",
    before: (dir) => addPartners(dir),
    edit: async () => {},
    revert: true,
    // The flow signs in people of one schema, so partners had no way in before.
    fails: [],
    overCalls: {
      fails: [
        "The change removes the partner-user schema",
        'Someone of "partner-user" who holds only a password can still sign in',
        'Someone of "partner-user" who holds a password and a passkey can still sign in',
        'Someone of "partner-user" who holds only a passkey can still sign in',
      ],
      passes: ['Someone of "partner-user" who holds only a password still gets in after a revert'],
    },
  },
  {
    id: "28a",
    change: "Turn passwords off for the people of one user schema",
    before: (dir) => addPartners(dir),
    edit: async (dir) => {
      await addPartners(dir);
      await edit(dir, "schemas/partner-user.json", (schema) => {
        schema["x-auth-methods"].password.enabled = false;
      });
    },
    fails: [],
    overCalls: {
      // Whoever also holds a passkey types their password first, and is told it is wrong.
      fails: [
        'Someone of "partner-user" who holds only a password can still sign in',
        'Someone of "partner-user" who holds a password and a passkey can still sign in',
      ],
    },
  },
  {
    id: "29",
    change: "Turn passwords off, so that everybody signs up and in with a passkey",
    before: (dir) => removeGoogle(dir),
    edit: (dir) => passkeysOnly(dir),
    fails: [
      "A new person can sign up with a password",
      "Someone who signed up with a password before the change",
      "Someone who holds only a password can still sign in",
    ],
    passes: ["A new person can sign up with a passkey"],
    overCalls: {
      passes: [
        "A new person can sign up with a passkey",
        "Someone who holds only a passkey can still sign in",
      ],
    },
  },
  {
    id: "29a",
    change: "Promise that nobody signs up with a password where there are only passkeys",
    alone: true,
    edit: async (dir) => {
      await passkeysOnly(dir);
      await promise(dir, [NO_PASSWORDS]);
    },
    fails: [],
    passes: ["A new person can sign up with a passkey", "Promised (no-passwords)"],
  },
  {
    id: "30",
    change: "Keep the email address people sign in with inside an account object",
    alone: true,
    edit: async (dir) => {
      await removeGoogle(dir);
      await emailInAccount(dir);
    },
    fails: [],
    passes: [
      "A new person can sign up with a password",
      "Someone who holds only a password can sign in",
    ],
  },
  {
    id: "31",
    change: "Let new passwords have 15 to 20 characters, where they had to have exactly 16",
    before: async (dir) => {
      await removeGoogle(dir);
      await passwordLength(dir, { min_length: 16, max_length: 16 });
    },
    edit: async (dir) => {
      await removeGoogle(dir);
      await passwordLength(dir, { min_length: 15, max_length: 20 });
    },
    fails: [],
    passes: [
      "A new person can sign up with a password",
      "Someone who signed up with a password before the change",
      "Someone who holds only a password can still sign in",
    ],
  },
  {
    id: "32",
    change: "Keep a user schema that lets nobody sign in, before the one people use",
    alone: true,
    edit: async (dir) => {
      await removeGoogle(dir);
      await addPartners(dir, "a-retired");
      await edit(dir, "schemas/a-retired.json", (schema) => {
        schema["x-auth-methods"] = { password: { enabled: false } };
      });
    },
    fails: [],
    passes: ["A new person can sign up with a password"],
  },
  {
    id: "33",
    change: "Promise that people with only a password get in, beside a schema for passkeys only",
    alone: true,
    edit: async (dir) => {
      await removeGoogle(dir);
      await addPartners(dir);
      await edit(dir, "schemas/partner-user.json", (schema) => {
        schema["x-auth-methods"].password.enabled = false;
      });
      await promise(dir, [PASSWORD_HOLDERS_GET_IN]);
    },
    // The flow signs in people of one schema, and a promise is about all of them.
    fails: [],
    overCalls: {
      fails: [
        'Someone of "partner-user" who holds only a password can sign in',
        "Promised (password-holders-get-in)",
      ],
      passes: ["Someone who holds only a password can sign in"],
    },
  },
  {
    id: "34",
    change:
      "Promise that people with only a password get in, beside a schema with every method off",
    alone: true,
    edit: async (dir) => {
      await removeGoogle(dir);
      await addPartners(dir);
      await edit(dir, "schemas/partner-user.json", (schema) => {
        schema["x-auth-methods"].password.enabled = false;
        schema["x-auth-methods"].passkey.enabled = false;
      });
      await promise(dir, [PASSWORD_HOLDERS_GET_IN]);
    },
    fails: [],
    overCalls: {
      fails: [
        'Someone of "partner-user" who holds only a password can sign in',
        "Promised (password-holders-get-in)",
      ],
      passes: ["Someone who holds only a password can sign in"],
    },
  },
  {
    id: "35",
    change: "Ask everyone for the day they were born and when to call them first",
    alone: true,
    edit: async (dir) => {
      await removeGoogle(dir);
      await addDates(dir, ["register"]);
    },
    fails: [],
    passes: [
      "A new person can sign up with a password",
      "Someone who holds only a password can sign in",
    ],
  },
  {
    id: "36",
    change: "Take the client secret out of the Google connection",
    edit: (dir) =>
      edit(dir, "connections/google.json", (connection) => {
        delete connection.oidc.client_secret;
      }),
    fails: ["Apply the change"],
  },
  {
    id: "37",
    change: "Promise that everyone new chooses a password, where a passkey alone signs up as well",
    alone: true,
    edit: async (dir) => {
      await passkeySignUp(dir);
      await removeGoogle(dir);
      await promise(dir, [EVERYONE_NEW_HAS_A_PASSWORD]);
    },
    fails: ["Promised (everyone-new-has-a-password)"],
    passes: ["A new person can sign up with a password", "A new person can sign up with a passkey"],
  },
  {
    id: "38",
    change:
      "Add a schema for passkeys only, where people with only a password are promised to get in",
    before: async (dir) => {
      await removeGoogle(dir);
      await promise(dir, [PASSWORD_HOLDERS_GET_IN]);
    },
    edit: async (dir) => {
      await removeGoogle(dir);
      await promise(dir, [PASSWORD_HOLDERS_GET_IN]);
      await addPartners(dir);
      await edit(dir, "schemas/partner-user.json", (schema) => {
        schema["x-auth-methods"].password.enabled = false;
      });
    },
    fails: [],
    overCalls: {
      fails: [
        'Someone of "partner-user" who holds only a password can sign in',
        "Promised (password-holders-get-in)",
      ],
      passes: ["Someone who holds only a password can still sign in"],
    },
  },
  {
    id: "39",
    change: "Take email addresses of up to 32 characters",
    alone: true,
    edit: (dir) =>
      edit(dir, "schemas/default-human-user.json", (schema) => {
        schema.properties.email.maxLength = 32;
      }),
    fails: [],
    passes: [
      "A new person can sign up with a password",
      "A new person can sign up with google",
      "Someone who holds only a password can sign in",
    ],
  },
  {
    id: "40",
    change: "Ask everyone for their age, from 18 to 35",
    alone: true,
    edit: async (dir) => {
      await removeGoogle(dir);
      await edit(dir, "schemas/default-human-user.json", (schema) => {
        schema.properties.age = { type: "integer", minimum: 18, maximum: 35 };
        schema.required.push("age");
      });
      await askOn(dir, "age", ["register"]);
    },
    // A step of a stored flow asks for a number as text, and the server
    // takes no text for one. An app that calls sign-up itself sends a number.
    fails: ["A new person can sign up with a password"],
    passes: ["Someone who holds only a password can sign in"],
    overCalls: { fails: [], passes: ["A new person can sign up with a password"] },
  },
  {
    id: "41",
    change: "Add a schema whose people name two languages at least, and how well they speak each",
    alone: true,
    edit: async (dir) => {
      await removeGoogle(dir);
      await addPartners(dir);
      await edit(dir, "schemas/partner-user.json", (schema) => {
        schema.properties.languages = {
          type: "array",
          minItems: 2,
          uniqueItems: true,
          items: {
            type: "object",
            properties: {
              note: { type: "string" },
              name: { type: "string" },
              level: { type: "integer", minimum: 1, maximum: 5 },
            },
            required: ["name", "level"],
          },
        };
        schema.required = [...(schema.required ?? []), "languages"];
      });
    },
    fails: [],
    overCalls: {
      fails: [],
      passes: ['Someone of "partner-user" who holds only a password can sign in'],
    },
  },
];

/** The project as it is, for a test that is not about a change. */
export const unchanged: Scenario = {
  id: "same",
  change: "Nothing",
  edit: async () => {},
  fails: [],
};

/** Every change, in the order the demo shows them. */
export const all: Scenario[] = [
  ...scenarios,
  ...traps,
  ...intent,
  ...returning,
  ...promised,
  ...overlooked,
];

/**
 * Checks one change the way its scenario says, on a server that runs.
 *
 * @param prepare - Edits both configurations after the scenario did.
 */
export async function runScenario(
  scenario: Scenario,
  baseUrl: string,
  { prepare, ...options }: Partial<CheckOptions> & { prepare?(dir: string): Promise<void> } = {},
): Promise<CheckReport> {
  const dirs = await scenarioDirs(scenario, prepare);
  try {
    return await runChecks({
      configDir: dirs.configDir,
      baselineDir: dirs.baselineDir,
      baseUrl,
      accept: scenario.accept,
      revert: scenario.revert,
      ...options,
    });
  } finally {
    await dirs.remove();
  }
}

/** Copies of the project for one scenario: after its change, and before it unless it stands alone. */
export async function scenarioDirs(
  scenario: Scenario,
  prepare?: (dir: string) => Promise<void>,
): Promise<{ configDir: string; baselineDir?: string; remove(): Promise<void> }> {
  const root = await mkdtemp(join(tmpdir(), `checks-${scenario.id}-`));
  const copy = async (name: string, edit?: (dir: string) => Promise<void>): Promise<string> => {
    const dir = join(root, name);
    await cp(base, dir, { recursive: true });
    await edit?.(dir);
    await prepare?.(dir);
    return dir;
  };
  return {
    configDir: await copy("change", scenario.edit),
    baselineDir: scenario.alone ? undefined : await copy("before", scenario.before),
    remove: () => rm(root, { recursive: true, force: true }),
  };
}

export async function removeGoogle(dir: string): Promise<void> {
  await rm(join(dir, ".zitadel", "connections", "google.json"));
  await edit(dir, "flows/default-login.json", (flow) => {
    for (const step of flow.steps as Json[]) {
      delete step.sso_providers;
    }
  });
  await edit(dir, "schemas/default-human-user.json", (schema) => {
    delete schema["x-auth-methods"].sso;
  });
}

/** The Google connection under another slug, as somebody may call it. */
async function callGoogle(dir: string, slug: string): Promise<void> {
  await edit(dir, "connections/google.json", (connection) => {
    connection.slug = slug;
  });
  await edit(dir, "flows/default-login.json", (flow) => {
    for (const step of flow.steps as Json[]) {
      if (step.sso_providers) {
        step.sso_providers = [slug];
      }
    }
  });
  await edit(dir, "schemas/default-human-user.json", (schema) => {
    schema["x-auth-methods"].sso.providers = [slug];
  });
}

/** What the policy lets a new password be. */
async function passwordLength(dir: string, config: Json): Promise<void> {
  await edit(dir, "policies/password.json", (policy) => {
    policy.config = config;
  });
}

/** A second user schema, whose people sign in with a user name. */
async function addPartners(dir: string, name = "partner-user"): Promise<void> {
  const schema = JSON.parse(
    await readFile(join(dir, ".zitadel/schemas/default-human-user.json"), "utf8"),
  ) as Json;
  schema.objectType = name;
  schema.title = "PartnerUserSchema";
  schema.description = "People of our partners.";
  named(schema);
  delete schema["x-auth-methods"].sso;
  await writeFile(join(dir, `.zitadel/schemas/${name}.json`), JSON.stringify(schema, null, 2));
}

/** Give a schema a user name in place of the email address. */
function named(schema: Json): void {
  schema.properties = {
    username: { type: "string", minLength: 3, maxLength: 64, "x-unique": "project" },
  };
  schema.required = ["username"];
  schema["x-identifier"] = "username";
}

async function signInWithUsername(dir: string): Promise<void> {
  await edit(dir, "schemas/default-human-user.json", named);
  await edit(dir, "flows/default-login.json", (flow) => {
    for (const step of flow.steps as Json[]) {
      step.fields = step.fields?.map((field: string) => (field === "email" ? "username" : field));
    }
  });
}

async function addEntra(dir: string): Promise<void> {
  const google = JSON.parse(
    await readFile(join(dir, ".zitadel", "connections", "google.json"), "utf8"),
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
  await writeFile(
    join(dir, ".zitadel", "connections", "entra.json"),
    JSON.stringify(entra, null, 2),
  );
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

/** Write what the project promises about its login. */
async function promise(dir: string, promises: Json[]): Promise<void> {
  await writeFile(join(dir, ".zitadel", "checks.json"), JSON.stringify({ promises }, null, 2));
}

const stepOf = (flow: Json, name: string): Json =>
  (flow.steps as Json[]).find((step) => step.name === name) as Json;

/** Close self-registration: no sign-up purpose, no link to it, no step that creates a user. */
async function closeSignUp(dir: string): Promise<void> {
  await edit(dir, "flows/default-login.json", (flow) => {
    delete flow.purposes.register;
    const gone = new Set([
      "register",
      "register-password",
      "register-passkey",
      "register-sso",
      "sso-conflict",
    ]);
    flow.steps = (flow.steps as Json[]).filter((step) => !gone.has(step.name));
    for (const step of flow.steps as Json[]) {
      for (const [name, transition] of Object.entries((step.transitions ?? {}) as Json)) {
        if (transition.purpose === "register" || gone.has(transition.target)) {
          delete step.transitions[name];
          step.actions = (step.actions ?? []).filter((action: Json) => action.name !== name);
        }
      }
    }
  });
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
  await edit(dir, "connections/google.json", (connection) => {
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
    JSON.stringify({ policy: "authentication", config: { mfa_enforced: true } }, null, 2),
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

/** No passwords and no Google: people sign up with a passkey and sign in with it. */
async function passkeysOnly(dir: string): Promise<void> {
  await removeGoogle(dir);
  await edit(dir, "schemas/default-human-user.json", (schema) => {
    schema["x-auth-methods"].password.enabled = false;
  });
  await edit(dir, "flows/default-login.json", (flow) => {
    const action = (name: string, kind: string, text: string) => ({
      name,
      kind,
      primary: kind !== "navigate",
      text_key: text,
    });
    flow.steps = [
      {
        ...stepOf(flow, "identifier"),
        fields: [],
        actions: [
          action("passkey", "passkey", "identifier.action.passkey"),
          action("register", "navigate", "identifier.action.register"),
        ],
        transitions: { passkey: { target: "done" }, register: { purpose: "register" } },
      },
      {
        ...stepOf(flow, "register"),
        actions: [action("passkey_register", "passkey_register", "register.action.passkey")],
        transitions: { passkey_register: { target: "done" } },
      },
      stepOf(flow, "done"),
    ];
  });
}

/** The same address, held by an object the schema requires. */
async function emailInAccount(dir: string): Promise<void> {
  await edit(dir, "schemas/default-human-user.json", (schema) => {
    schema.properties = {
      account: { type: "object", properties: schema.properties, required: schema.required },
    };
    schema.required = ["account"];
    schema["x-identifier"] = "account.email";
  });
  await edit(dir, "flows/default-login.json", (flow) => {
    for (const step of flow.steps as Json[]) {
      step.fields = step.fields?.map((field: string) =>
        field === "email" ? "account.email" : field,
      );
    }
  });
}

async function mfaOff(dir: string): Promise<void> {
  await writeFile(
    join(dir, ".zitadel", "policies", "authentication.json"),
    JSON.stringify({ policy: "authentication", config: { mfa_enforced: false } }, null, 2),
  );
}

async function addDates(dir: string, steps: string[]): Promise<void> {
  await edit(dir, "schemas/default-human-user.json", (schema) => {
    schema.properties.birthdate = { type: "string", format: "date" };
    schema.properties.call_at = { type: "string", format: "date-time" };
    schema.required.push("birthdate", "call_at");
  });
  await askOn(dir, "birthdate", steps);
  await askOn(dir, "call_at", steps);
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
