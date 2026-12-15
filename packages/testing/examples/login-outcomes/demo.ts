/**
 * Runs the login outcome checks on six changes to one project, a good and a
 * broken version of three everyday edits, and prints what each would tell
 * the developer or agent who made it.
 *
 *   ZITADEL_SERVER_BINARY=… pnpm exec tsx examples/login-outcomes/demo.ts
 *
 * `base/` is what `zitadel project create` plus
 * `zitadel auth-method sso enable --provider google` write: a password
 * sign-in with Google. Each scenario copies it and edits the copy.
 */
import { cp, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { bootLocalServer } from "../../src/lifecycle";
import { runOutcomeChecks } from "../../src/outcomes/checks";
import { formatReport } from "../../src/outcomes/report";

const here = import.meta.dirname;
const base = join(here, "base");

// biome-ignore lint/suspicious/noExplicitAny: the demo edits loosely typed config JSON.
type Json = Record<string, any>;

interface Scenario {
  id: string;
  change: string;
  edit(dir: string): Promise<void>;
}

const scenarios: Scenario[] = [
  {
    id: "1a",
    change: "Add a required first name, ask for it at sign-up, take it from Google's given_name",
    edit: (dir) => addFirstName(dir, "given_name"),
  },
  {
    id: "1b",
    change: "The same, but the mapping names a claim Google does not send (first_name)",
    edit: (dir) => addFirstName(dir, "first_name"),
  },
  {
    id: "2a",
    change: "Require MFA: password, then a passkey (the password-passkey preset's flow)",
    edit: (dir) => requireMfa(dir, { enrollment: true }),
  },
  {
    id: "2b",
    change: "The same, but the passkey step after the password only signs in with a passkey",
    edit: (dir) => requireMfa(dir, { enrollment: false }),
  },
  {
    id: "3a",
    change: "Add a terms checkbox at sign-up, beside the sign-up challenge, on both sign-up steps",
    edit: (dir) => addTerms(dir, ["register", "register-sso"]),
  },
  {
    id: "3b",
    change: "The same, but only the password sign-up step asks for it",
    edit: (dir) => addTerms(dir, ["register"]),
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

const only = process.argv.slice(2);
const server = await bootLocalServer();
const summary: string[] = [];
try {
  for (const scenario of scenarios.filter(
    (candidate) => only.length === 0 || only.includes(candidate.id),
  )) {
    const dir = await mkdtemp(join(tmpdir(), `login-outcomes-${scenario.id}-`));
    await cp(base, dir, { recursive: true });
    await scenario.edit(dir);
    const report = await runOutcomeChecks({
      configDir: dir,
      baselineDir: base,
      baseUrl: server.baseUrl,
    });
    process.stdout.write(`\n━━ ${scenario.id}. ${scenario.change}\n\n${formatReport(report)}\n`);
    const failed = report.results.filter((result) => !result.ok).length;
    summary.push(
      `${scenario.id}  ${failed === 0 ? "pass" : `FAIL (${failed})`}  ${scenario.change}`,
    );
    await rm(dir, { recursive: true, force: true });
  }
} finally {
  await server.stop();
}
process.stdout.write(`\n━━ Summary\n${summary.join("\n")}\n`);
