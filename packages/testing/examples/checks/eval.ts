/**
 * Evaluates the checker, not the login: makes many small edits to
 * `base/`, some that break a way in and some that do not, runs the outcome
 * checks on each against `base/` as the baseline, and scores how many
 * breaking edits the checks caught and how many harmless ones they failed.
 *
 *   ZITADEL_SERVER_BINARY=… pnpm run eval:checks [--json] [id …]
 *
 * A missed break is a hole in the checks; a false alarm is noise that
 * teaches people to `--accept` without reading. Add an edit here whenever a
 * real change slipped through, so the hole stays closed.
 */
import { cp, mkdtemp, readdir, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { bootLocalServer } from "../../src/lifecycle";
import { runChecks } from "../../src/checks/index";
import { base, edit, passkeySignUp, removeGoogle, requireMfa, type Json } from "./scenarios";

interface Mutation {
  id: string;
  edit: string;
  /** Whether the edit takes a way in away from someone; the checks must fail it. */
  breaks: boolean;
  /**
   * For a breaking edit, the checks that must fail for it to count as
   * caught (`apply:change` when the server refuses it). Fixed before the run:
   * a failure somewhere else is not a catch.
   */
  expect?: string[];
  /**
   * Where the edit starts from, when that is not `base/`: applied to the
   * configuration before the change and to the copy the edit is made on.
   */
  from?(dir: string): Promise<void>;
  apply(dir: string): Promise<void>;
}

const steps = (dir: string, change: (step: Json) => void) =>
  edit(dir, "flows/default-login.json", (flow) => {
    for (const step of flow.steps as Json[]) {
      change(step);
    }
  });

const step = (dir: string, name: string, change: (step: Json) => void) =>
  steps(dir, (candidate) => {
    if (candidate.name === name) {
      change(candidate);
    }
  });

const mutations: Mutation[] = [
  {
    id: "b1",
    expect: ["signin:google", "existing:google"],
    edit: "Google button off the sign-in steps only (still on sign-up)",
    breaks: true,
    apply: (dir) =>
      steps(dir, (candidate) => {
        if (candidate.name === "identifier" || candidate.name === "password") {
          delete candidate.sso_providers;
        }
      }),
  },
  {
    id: "b2",
    expect: ["signup:google"],
    edit: "Email mapped from Google's `mail`, a claim Google does not send",
    breaks: true,
    apply: (dir) =>
      edit(dir, "connections/google.json", (connection) => {
        connection.claim_mapping.email = "mail";
      }),
  },
  {
    id: "b3",
    expect: ["apply:change"],
    edit: "A new required phone number that no step asks for",
    breaks: true,
    apply: (dir) =>
      edit(dir, "schemas/default-human-user.json", (schema) => {
        schema.properties.phone = { type: "string", minLength: 5, maxLength: 30 };
        schema.required.push("phone");
      }),
  },
  {
    id: "b4",
    expect: ["apply:change"],
    edit: "MFA turned on without any second-factor step",
    breaks: true,
    apply: (dir) =>
      writeFile(
        join(dir, ".zitadel", "policies", "authentication.json"),
        JSON.stringify({ policy: "authentication", config: { mfa_enforced: true } }, null, 2),
      ),
  },
  {
    id: "b5",
    expect: ["apply:change"],
    edit: "Google sign-ups for unknown people go straight to done instead of register-sso",
    breaks: true,
    apply: (dir) =>
      steps(dir, (candidate) => {
        if (candidate.transitions?.sso_user_not_found) {
          candidate.transitions.sso_user_not_found = { target: "done" };
        }
      }),
  },
  {
    id: "b6",
    expect: ["apply:change"],
    edit: "The sign-in step's submit goes to done, skipping the password",
    breaks: true,
    apply: (dir) =>
      step(dir, "identifier", (candidate) => {
        candidate.transitions.submit = { target: "done" };
      }),
  },
  {
    id: "b7",
    expect: ["apply:change"],
    edit: "Google connection file deleted, buttons left in place",
    breaks: true,
    apply: (dir) => rm(join(dir, ".zitadel", "connections", "google.json")),
  },
  {
    id: "b8",
    expect: ["signup:google"],
    edit: "Email mapped from Google's `given_name`",
    breaks: true,
    apply: (dir) =>
      edit(dir, "connections/google.json", (connection) => {
        connection.claim_mapping.email = "given_name";
      }),
  },
  {
    id: "b9",
    expect: ["signup:password"],
    edit: "A required terms checkbox asked only on the Google sign-up step",
    breaks: true,
    apply: async (dir) => {
      await edit(dir, "schemas/default-human-user.json", (schema) => {
        schema.properties.terms_accepted = { type: "boolean", const: true };
        schema.required.push("terms_accepted");
      });
      await step(dir, "register-sso", (candidate) => {
        candidate.fields.push("terms_accepted");
      });
    },
  },
  {
    id: "b10",
    expect: ["apply:change"],
    edit: "Password turned off as a way to sign in",
    breaks: true,
    apply: (dir) =>
      edit(dir, "schemas/default-human-user.json", (schema) => {
        schema["x-auth-methods"].password.enabled = false;
      }),
  },
  {
    id: "b11",
    expect: ["apply:change"],
    edit: "Google no longer creates accounts for people it does not know",
    breaks: true,
    apply: (dir) =>
      edit(dir, "connections/google.json", (connection) => {
        connection.provisioning = { creation: "none" };
      }),
  },
  {
    id: "b12",
    expect: ["signup:google"],
    edit: "Google no longer asked for the email scope",
    breaks: true,
    apply: (dir) =>
      edit(dir, "connections/google.json", (connection) => {
        connection.oidc.scopes = ["openid", "profile"];
      }),
  },
  {
    id: "b13",
    expect: ["profile:password"],
    edit: "Passkeys no longer created at sign-in, where MFA was on and sign-up creates one",
    breaks: true,
    from: (dir) => requireMfa(dir, { enrollment: true }),
    apply: (dir) => requireMfa(dir, { enrollment: false }),
  },
  {
    id: "b14",
    expect: ["profile:passkey"],
    edit: "Passkey button off the first sign-in step, where people can sign up with only a passkey",
    breaks: true,
    from: (dir) => passkeySignUp(dir),
    apply: (dir) =>
      step(dir, "identifier", (candidate) => {
        candidate.actions = candidate.actions.filter((action: Json) => action.kind !== "passkey");
        delete candidate.transitions.passkey;
      }),
  },
  {
    id: "h1",
    edit: "Every file rewritten with sorted keys and four-space indents",
    breaks: false,
    apply: async (dir) => {
      for (const folder of ["connections", "flows", "policies", "schemas"]) {
        const path = join(dir, ".zitadel", folder);
        for (const file of await readdir(path)) {
          const json = JSON.parse(await readFile(join(path, file), "utf8")) as unknown;
          await writeFile(join(path, file), `${JSON.stringify(sorted(json), null, 4)}\n`);
        }
      }
    },
  },
  {
    id: "h2",
    edit: "An optional display name taken from Google's `name`",
    breaks: false,
    apply: async (dir) => {
      await edit(dir, "schemas/default-human-user.json", (schema) => {
        schema.properties.display_name = { type: "string", maxLength: 200 };
      });
      await edit(dir, "connections/google.json", (connection) => {
        connection.claim_mapping.display_name = "name";
      });
    },
  },
  {
    id: "h3",
    edit: "Password minimum length up from 15 to 24 (people with 15 still sign in)",
    breaks: false,
    apply: (dir) =>
      edit(dir, "policies/password.json", (policy) => {
        policy.config.min_length = 24;
      }),
  },
  {
    id: "h4",
    edit: "Google button also on the choose-a-password step",
    breaks: false,
    apply: (dir) =>
      step(dir, "register-password", (candidate) => {
        candidate.sso_providers = ["google"];
        candidate.transitions.sso_authenticated = { target: "done" };
        candidate.transitions.sso_user_not_found = { target: "register-sso" };
      }),
  },
  {
    id: "h5",
    edit: "Skip link off the passkey step at sign-in, where MFA is on (people create a passkey there)",
    breaks: false,
    from: (dir) => requireMfa(dir, { enrollment: true }),
    apply: (dir) =>
      step(dir, "passkey", (candidate) => {
        candidate.actions = candidate.actions.filter((action: Json) => action.name !== "skip");
        delete candidate.transitions.skip;
      }),
  },
  {
    id: "h6",
    edit: "Password minimum up, where people with only a password were locked out already",
    breaks: false,
    from: async (dir) => {
      await requireMfa(dir, { enrollment: false });
      await removeGoogle(dir);
    },
    apply: (dir) =>
      edit(dir, "policies/password.json", (policy) => {
        policy.config.min_length = 24;
      }),
  },
];

function sorted(value: unknown): unknown {
  if (Array.isArray(value)) {
    return value.map(sorted);
  }
  if (value && typeof value === "object") {
    return Object.fromEntries(
      Object.entries(value)
        .sort(([a], [b]) => a.localeCompare(b))
        .map(([key, entry]) => [key, sorted(entry)]),
    );
  }
  return value;
}

interface Outcome {
  id: string;
  edit: string;
  breaks: boolean;
  /** For a breaking edit, every expected check failed; for a harmless one, the run did not pass. */
  failed: boolean;
  /** The ids of the checks that failed. */
  why: string[];
  /** Refused when applied (the server's own validation), not by an outcome. */
  atApply: boolean;
}

const args = process.argv.slice(2);
const json = args.includes("--json");
const only = args.filter((arg) => !arg.startsWith("--"));
const server = await bootLocalServer();
const outcomes: Outcome[] = [];
try {
  for (const mutation of mutations.filter((m) => only.length === 0 || only.includes(m.id))) {
    const dir = await mkdtemp(join(tmpdir(), `checks-eval-${mutation.id}-`));
    const before = mutation.from
      ? await mkdtemp(join(tmpdir(), `checks-eval-${mutation.id}-before-`))
      : base;
    try {
      await cp(base, dir, { recursive: true });
      if (mutation.from) {
        await cp(base, before, { recursive: true });
        await mutation.from(before);
        await mutation.from(dir);
      }
      await mutation.apply(dir);
      const report = await runChecks({
        configDir: dir,
        baselineDir: before,
        baseUrl: server.baseUrl,
      });
      // Only a failed check catches a break; one that could not be verified
      // does not. On a harmless edit anything short of a pass is noise.
      const why = report.results
        .filter((result) => result.status === "failed")
        .map((result) => result.id);
      outcomes.push({
        ...mutation,
        failed: mutation.breaks
          ? why.length > 0 && (mutation.expect ?? []).every((id) => why.includes(id))
          : report.verdict !== "passed",
        why,
        atApply: why.includes("apply:change"),
      });
      if (!json) {
        process.stderr.write(`${mutation.id} ${report.verdict}\n`);
      }
    } finally {
      await rm(dir, { recursive: true, force: true });
      if (before !== base) {
        await rm(before, { recursive: true, force: true });
      }
    }
  }
} finally {
  await server.stop();
}

const breaking = outcomes.filter((outcome) => outcome.breaks);
const harmless = outcomes.filter((outcome) => !outcome.breaks);
const caught = breaking.filter((outcome) => outcome.failed);
const alarms = harmless.filter((outcome) => outcome.failed);
// The checker is judged on what the server's apply let through; what apply
// refuses says nothing about the checks.
const reached = breaking.filter((outcome) => !outcome.expect?.includes("apply:change"));
const score = {
  /** Breaking edits the server's apply let through, and how many of those the checks caught. */
  reached: reached.length,
  caughtByChecks: reached.filter((outcome) => outcome.failed).length,
  /** Breaking edits the server's apply refused. */
  refusedAtApply: caught.filter((outcome) => outcome.atApply).length,
  caught: caught.length,
  breaking: breaking.length,
  falseAlarms: alarms.length,
  harmless: harmless.length,
};

if (json) {
  process.stdout.write(`${JSON.stringify({ score, outcomes }, null, 2)}\n`);
} else {
  const lines = outcomes.map((outcome) => {
    const right = outcome.failed === outcome.breaks;
    const verdict = outcome.breaks
      ? outcome.failed
        ? outcome.atApply
          ? "at apply"
          : "by checks"
        : "MISSED"
      : outcome.failed
        ? "FALSE ALARM"
        : "passed";
    return `${right ? "✓" : "✗"} ${outcome.id.padEnd(3)} ${verdict.padEnd(11)} ${outcome.edit}${
      outcome.why.length > 0 ? `\n      ${outcome.why.join(", ")}` : ""
    }`;
  });
  process.stdout.write(
    `${lines.join("\n")}\n\nThe checks caught ${score.caughtByChecks} of the ${
      score.reached
    } breaking edits the server's apply let through, with ${score.falseAlarms} false alarms in ${
      score.harmless
    } harmless edits; apply refused ${score.refusedAtApply} more. The authors of the checks wrote these edits: read the rate as a regression suite, not a measure.\n`,
  );
}
process.exitCode = caught.length === breaking.length && alarms.length === 0 ? 0 : 1;
