import { cpSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { BACKOFFICE_ORIGIN, type Answer, type Demo, type Failure, MAIN_ORIGIN } from "./demo";

const FLOW_SCHEMA_URI = "https://zitadel.com/schemas/v1/flow-definition.json";
const FLOWS = ["main-login", "backoffice-login"] as const;

/** The failures of a refusal, empty for any other answer. */
function failuresOf(answer: Answer): Failure[] {
  return answer.body?.details?.details?.failures ?? [];
}

/** Whether the failures or warnings name exactly these flows, each with the rule. */
function namesFlows(failures: readonly Failure[], flows: readonly string[], rule: string): boolean {
  const named = [...new Set(failures.map((failure) => failure.resource))].sort();
  const wanted = flows.map((flow) => `flow_definition/${flow}`).sort();
  return (
    JSON.stringify(named) === JSON.stringify(wanted) &&
    failures.every((failure) => failure.rule === rule)
  );
}

/** Whether a refusal names exactly these flows, each with the rule. */
function refuses(answer: Answer, flows: readonly string[], rule: string): boolean {
  return (
    answer.status === 422 &&
    answer.body?.code === "integrity.would_break" &&
    namesFlows(failuresOf(answer), flows, rule)
  );
}

/** Whether an accepted save warns about exactly these flows, each with the rule. */
function warns(answer: Answer, status: number, flows: readonly string[], rule: string): boolean {
  return answer.status === status && namesFlows(answer.warnings, flows, rule);
}

/** What a refusal named, or a save warned about, for the summary. */
function got(answer: Answer): string {
  const list = (failures: readonly Failure[]) => {
    return failures
      .map(
        (failure) =>
          `${failure.resource}:${failure.rule}${failure.field ? `:${failure.field}` : ""}`,
      )
      .join(", ");
  };
  const refused = list(failuresOf(answer));
  const warned = list(answer.warnings);
  return [String(answer.status), refused, warned === "" ? "" : `warns ${warned}`]
    .filter((part) => part !== "")
    .join(" ");
}

/** The fixture's schema with one more property, required or not. */
function schemaWith(demo: Demo, properties: Record<string, boolean>, without: string[] = []) {
  const schema = demo.document("schemas", "end-user");
  for (const [name, required] of Object.entries(properties)) {
    schema.properties[name] = { type: "string", description: `The user's ${name}.` };
    if (required) {
      schema.required.push(name);
    }
  }
  for (const name of without) {
    delete schema.properties[name];
    schema.required = schema.required.filter((field: string) => field !== name);
  }
  return schema;
}

/** A fixture flow whose sign-up steps also collect the fields. */
function flowCollecting(demo: Demo, name: string, fields: string[]) {
  const flow = demo.document("flows", name);
  for (const step of flow.steps) {
    if (step.name === "register" || step.name === "register-sso") {
      step.fields.push(...fields);
    }
  }
  return flow;
}

/**
 * The acceptance cases of the save, in order. Every save is live at once. It
 * is refused only for what is wrong with what it saves; what it leaves wrong
 * elsewhere comes back as a warning, and `strict` refuses on that too.
 */
export async function cases(demo: Demo): Promise<void> {
  demo.step("Setup: apply the fixture folder");
  const applied = await demo.call("POST", "/apply", { bundle: demo.bundle() });
  demo.expect("setup: the fixture is live", applied.status === 200, got(applied));
  const firstVersion: string = applied.body?.version;

  demo.step("Case 1: add required field company to end-user, strict");
  const strictOne = await demo.call(
    "POST",
    "/schemas?strict=true",
    schemaWith(demo, { company: true }),
  );
  demo.expect(
    "case 1, strict: 422, both flows, required_field_not_collected",
    refuses(strictOne, FLOWS, "required_field_not_collected"),
    got(strictOne),
  );

  demo.step("Case 1: add required field company to end-user");
  const one = await demo.call("POST", "/schemas", schemaWith(demo, { company: true }));
  demo.expect(
    "case 1: saved, warning about both flows, required_field_not_collected",
    warns(one, 201, FLOWS, "required_field_not_collected"),
    got(one),
  );

  demo.step("Case 2: make company optional");
  const two = await demo.call("POST", "/schemas", schemaWith(demo, { company: false }));
  demo.expect(
    "case 2: saved, no warning",
    two.status === 201 && two.warnings.length === 0,
    got(two),
  );

  demo.step("Case 3: add company to the sign-up step of both flows, one save each");
  for (const name of FLOWS) {
    const three = await demo.call("POST", "/flow_definitions", {
      schema_uri: FLOW_SCHEMA_URI,
      flow_definition: flowCollecting(demo, name, ["company"]),
    });
    demo.expect(`case 3: saved for ${name}`, three.status === 201, got(three));
  }

  demo.step("Case 4: make company required");
  const four = await demo.call("POST", "/schemas", schemaWith(demo, { company: true }));
  demo.expect(
    "case 4: saved, no warning",
    four.status === 201 && four.warnings.length === 0,
    got(four),
  );

  demo.step("Case 9: after case 4, start a sign-up on each origin");
  for (const [origin, flow] of [
    [MAIN_ORIGIN, "main-login"],
    [BACKOFFICE_ORIGIN, "backoffice-login"],
  ] as const) {
    const started = await demo.call(
      "POST",
      "/flows",
      { purpose: "register", flow_definition_name: flow },
      { origin },
    );
    demo.expect(
      `case 9: the sign-up step on ${origin} asks for company`,
      started.status === 201 && JSON.stringify(started.body?.step ?? {}).includes("company"),
      String(started.status),
    );
  }

  demo.step("Case 5: set mfa_enabled: true, strict");
  const mfaOn = { policy: "authentication", config: { mfa_enabled: true } };
  const strictFive = await demo.call("POST", "/policies?strict=true", mfaOn);
  demo.expect(
    "case 5, strict: 422, main-login only, second_factor_missing",
    refuses(strictFive, ["main-login"], "second_factor_missing"),
    got(strictFive),
  );

  demo.step("Case 5: set mfa_enabled: true");
  const five = await demo.call("POST", "/policies", mfaOn);
  demo.expect(
    "case 5: saved, warning about main-login only, second_factor_missing",
    warns(five, 201, ["main-login"], "second_factor_missing"),
    got(five),
  );
  const mfaOff = await demo.call("POST", "/policies", {
    policy: "authentication",
    config: { mfa_enabled: false },
  });
  demo.expect("case 5: set back, no warning", mfaOff.warnings.length === 0, got(mfaOff));

  demo.step("Case 6: remove name from the schema");
  const six = await demo.call("POST", "/schemas", schemaWith(demo, { company: true }, ["name"]));
  demo.expect(
    "case 6: saved, warning about both flows, unknown_field",
    warns(six, 201, FLOWS, "unknown_field"),
    got(six),
  );

  demo.step("Case 6b: save a flow that collects a field its schema does not have");
  const ownLink = await demo.call("POST", "/flow_definitions", {
    schema_uri: FLOW_SCHEMA_URI,
    flow_definition: flowCollecting(demo, "main-login", ["company"]),
  });
  demo.expect(
    "case 6b: 422, its own broken link refuses even without strict",
    refuses(ownLink, ["main-login"], "unknown_field"),
    got(ownLink),
  );

  demo.step("Case 7: apply a folder that adds a required field and collects it in both flows");
  const bundle = {
    ...demo.bundle(),
    schemas: [schemaWith(demo, { company: true, department: true })],
    flow_definitions: FLOWS.map((name) => flowCollecting(demo, name, ["company", "department"])),
  };
  const overwrite = await demo.call("POST", "/apply", { bundle });
  demo.expect(
    "case 7: 409, the saves of cases 1 to 6 were made outside the files",
    overwrite.status === 409 && overwrite.body?.code === "integrity.would_overwrite",
    got(overwrite),
  );
  const dry = await demo.call("POST", "/apply", { bundle, dry_run: true, force: true });
  demo.expect(
    "case 7: the forced dry run passes and writes nothing",
    dry.status === 200 && dry.body?.live === false,
    got(dry),
  );
  const seven = await demo.call("POST", "/apply", { bundle, force: true });
  demo.expect(
    "case 7: 200 with force, no warning",
    seven.status === 200 && seven.body?.live === true && seven.warnings.length === 0,
    got(seven),
  );

  demo.step("Case 8: save with a stale expected_version");
  const eight = await demo.call("POST", `/policies?expected_version=${firstVersion}`, {
    policy: "authentication",
    config: { mfa_enabled: false },
  });
  demo.expect(
    "case 8: 409 naming the current version",
    eight.status === 409 &&
      eight.body?.code === "integrity.version_conflict" &&
      eight.body?.details?.details?.version === seven.body?.version,
    got(eight),
  );

  demo.step("CLI: one file. zitadel apply <file> adds a required field to the schema alone");
  const folder = mkdtempSync(join(tmpdir(), "integrity-demo-"));
  cpSync(demo.fixture, folder, { recursive: true });
  const schemaFile = join(folder, ".zitadel", "schemas", "end-user.json");
  const edited = JSON.parse(readFileSync(schemaFile, "utf8"));
  edited.properties.team = { type: "string", description: "The user's team." };
  edited.required.push("team");
  writeFileSync(schemaFile, `${JSON.stringify(edited, null, 2)}\n`);
  const strictFile = await demo.cli(
    ["apply", ".zitadel/schemas/end-user.json", "--strict", "--non-interactive"],
    folder,
  );
  demo.expect(
    "cli: apply <file> --strict is refused: no flow collects the field yet",
    strictFile.exitCode !== 0 &&
      strictFile.output.includes("required_field_not_collected") &&
      strictFile.output.includes("flow_definition/main-login") &&
      strictFile.output.includes("flow_definition/backoffice-login"),
    `exit ${strictFile.exitCode}`,
  );
  const warned = await demo.cli(
    ["apply", ".zitadel/schemas/end-user.json", "--non-interactive"],
    folder,
  );
  demo.expect(
    "cli: apply <file> saves it and warns that no flow collects the field yet",
    warned.exitCode === 0 &&
      warned.output.includes("Saved. Live now.") &&
      warned.output.includes("required_field_not_collected"),
    `exit ${warned.exitCode}`,
  );

  demo.step(
    "CLI: the whole folder. zitadel apply sends the same schema with flows that collect the field",
  );
  for (const name of FLOWS) {
    const flowFile = join(folder, ".zitadel", "flows", `${name}.json`);
    const flow = JSON.parse(readFileSync(flowFile, "utf8"));
    for (const step of flow.steps) {
      if (step.name === "register" || step.name === "register-sso") {
        step.fields.push("team");
      }
    }
    writeFileSync(flowFile, `${JSON.stringify(flow, null, 2)}\n`);
  }
  const together = await demo.cli(["apply", "--strict", "--non-interactive"], folder);
  demo.expect(
    "cli: apply --strict on the folder is accepted: the files are checked together and saved together",
    together.exitCode === 0 && together.output.includes("Saved. Live now."),
    `exit ${together.exitCode}`,
  );

  demo.step("CLI: a console edit, then zitadel apply on the folder");
  const consoleEdit = await demo.call("POST", "/policies", mfaOn);
  demo.expect("cli: the console edit is saved", consoleEdit.status === 201, got(consoleEdit));
  const conflicted = await demo.cli(["apply", "--non-interactive"], folder);
  demo.expect(
    "cli: apply refuses to overwrite the console edit and names the policy",
    conflicted.exitCode !== 0 && conflicted.output.includes("policy/authentication"),
    `exit ${conflicted.exitCode}`,
  );
  const forced = await demo.cli(["apply", "--force", "--non-interactive"], folder);
  demo.expect(
    "cli: apply --force overwrites it",
    forced.exitCode === 0 && forced.output.includes("Saved. Live now."),
    `exit ${forced.exitCode}`,
  );

  demo.step("CLI: zitadel apply --dry-run, then zitadel apply, on the fixture folder");
  const checked = await demo.cli(["apply", "--dry-run", "--non-interactive"]);
  demo.expect(
    "cli: apply --dry-run validates and writes nothing",
    checked.exitCode === 0 && checked.output.includes("Nothing was saved"),
    `exit ${checked.exitCode}`,
  );
  const saved = await demo.cli(["apply", "--non-interactive"]);
  demo.expect(
    "cli: apply prints Saved. Live now.",
    saved.exitCode === 0 && saved.output.includes("Saved. Live now."),
    `exit ${saved.exitCode}`,
  );
  const help = await demo.cli(["--help"]);
  demo.expect("cli: help lists apply", /^\s*apply\b/m.test(help.output), "see above");
}
