/**
 * Evaluates the checker, not the login: makes many small edits to
 * `base/`, some that break a way in and some that do not, runs the outcome
 * checks on each against `base/` as the baseline, and scores how many
 * breaking edits the checks caught and how many harmless ones they failed.
 *
 *   ZITADEL_SERVER_BINARY=… pnpm run eval:outcomes [--json] [id …]
 *
 * A missed break is a hole in the checks; a false alarm is noise that
 * teaches people to `--accept` without reading. Add an edit here whenever a
 * real change slipped through, so the hole stays closed.
 */
import { cp, mkdtemp, readdir, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { bootLocalServer } from "../../src/lifecycle";
import { runOutcomeChecks } from "../../src/outcomes/checks";
import { base, edit, type Json } from "./scenarios";

interface Mutation {
  id: string;
  edit: string;
  /** Whether the edit takes a way in away from someone; the checks must fail it. */
  breaks: boolean;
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
    edit: "Email mapped from Google's `mail`, a claim Google does not send",
    breaks: true,
    apply: (dir) =>
      edit(dir, "idps/google.json", (connection) => {
        connection.claim_mapping.email = "mail";
      }),
  },
  {
    id: "b3",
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
    edit: "MFA turned on without any second-factor step",
    breaks: true,
    apply: (dir) =>
      writeFile(
        join(dir, ".zitadel", "policies", "authentication.json"),
        JSON.stringify({ policy: "authentication", config: { mfa_enabled: true } }, null, 2),
      ),
  },
  {
    id: "b5",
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
    edit: "The sign-in step's submit goes to done, skipping the password",
    breaks: true,
    apply: (dir) =>
      step(dir, "identifier", (candidate) => {
        candidate.transitions.submit = { target: "done" };
      }),
  },
  {
    id: "b7",
    edit: "Google connection file deleted, buttons left in place",
    breaks: true,
    apply: (dir) => rm(join(dir, ".zitadel", "idps", "google.json")),
  },
  {
    id: "b8",
    edit: "Email mapped from Google's `given_name`",
    breaks: true,
    apply: (dir) =>
      edit(dir, "idps/google.json", (connection) => {
        connection.claim_mapping.email = "given_name";
      }),
  },
  {
    id: "b9",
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
    edit: "Password turned off as a way to sign in",
    breaks: true,
    apply: (dir) =>
      edit(dir, "schemas/default-human-user.json", (schema) => {
        schema["x-auth-methods"].password.enabled = false;
      }),
  },
  {
    id: "b11",
    edit: "Google no longer creates accounts for people it does not know",
    breaks: true,
    apply: (dir) =>
      edit(dir, "idps/google.json", (connection) => {
        connection.provisioning = { creation: "none" };
      }),
  },
  {
    id: "h5",
    edit: "Google's email no longer counted as verified",
    breaks: false,
    apply: (dir) =>
      edit(dir, "idps/google.json", (connection) => {
        delete connection.verified_claims;
      }),
  },
  {
    id: "h1",
    edit: "Every file rewritten with sorted keys and four-space indents",
    breaks: false,
    apply: async (dir) => {
      for (const folder of ["flows", "idps", "policies", "schemas"]) {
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
      await edit(dir, "idps/google.json", (connection) => {
        connection.claim_mapping.display_name = "name";
      });
    },
  },
  {
    id: "h3",
    edit: "Password minimum length up from 15 to 18",
    breaks: false,
    apply: (dir) =>
      edit(dir, "policies/password.json", (policy) => {
        policy.config.min_length = 18;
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
  /** The checks failed the edit. */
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
    const dir = await mkdtemp(join(tmpdir(), `login-outcomes-eval-${mutation.id}-`));
    try {
      await cp(base, dir, { recursive: true });
      await mutation.apply(dir);
      const report = await runOutcomeChecks({
        configDir: dir,
        baselineDir: base,
        baseUrl: server.baseUrl,
      });
      const why = report.results.filter((result) => !result.ok).map((result) => result.id);
      outcomes.push({
        ...mutation,
        failed: !report.ok,
        why,
        atApply: why.includes("apply:change"),
      });
      if (!json) {
        process.stderr.write(`${mutation.id} ${report.ok ? "passed" : "failed"}\n`);
      }
    } finally {
      await rm(dir, { recursive: true, force: true });
    }
  }
} finally {
  await server.stop();
}

const breaking = outcomes.filter((outcome) => outcome.breaks);
const harmless = outcomes.filter((outcome) => !outcome.breaks);
const caught = breaking.filter((outcome) => outcome.failed);
const alarms = harmless.filter((outcome) => outcome.failed);
const score = {
  caught: caught.length,
  /** Of those caught, how many only the outcome checks caught: apply let them through. */
  caughtByOutcome: caught.filter((outcome) => !outcome.atApply).length,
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
    `${lines.join("\n")}\n\nCaught ${score.caught} of ${score.breaking} breaking edits (${
      score.caughtByOutcome
    } that the server's apply let through); ${score.falseAlarms} false alarms in ${
      score.harmless
    } harmless ones.\n`,
  );
}
process.exitCode = caught.length === breaking.length && alarms.length === 0 ? 0 : 1;
