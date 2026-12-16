import { type Answer, BACKOFFICE_ORIGIN, type Demo, MAIN_ORIGIN } from "./demo";

/** The integrity mode the demo project runs in on this branch. */
export const mode: "off" | "validate_on_save" | "pinned_logins" = "pinned_logins";

const FLOW_SCHEMA_URI = "https://zitadel.com/schemas/v1/flow-definition.json";
const PASSWORD = "correct-horse-battery-staple";
const EMAIL = "ada@example.com";

interface Listed {
  login: string;
  ready: boolean;
  only?: string[];
  problems: { rule: string; field?: string }[];
}

/** The Logins a save answers as left to update. */
function listed(answer: Answer): Listed[] {
  return answer.body?.logins_to_update ?? [];
}

/** One Login of a save's list, as `name:ready(rule,...)`. */
function summary(entries: Listed[]): string {
  return entries
    .map(
      (entry) =>
        `${entry.login}:${entry.ready}(${entry.problems.map((problem) => problem.rule).join(",")})`,
    )
    .join(" ");
}

/** The rules a refusal names. */
function rules(answer: Answer): string[] {
  return (answer.body?.details?.details?.failures ?? []).map(
    (failure: { rule: string }) => failure.rule,
  );
}

/** The fixture's schema with one more property, required or not. */
function schemaWith(demo: Demo, properties: Record<string, boolean>) {
  const schema = demo.document("schemas", "end-user");
  for (const [name, required] of Object.entries(properties)) {
    schema.properties[name] = { type: "string", description: `The user's ${name}.` };
    if (required) {
      schema.required.push(name);
    }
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

function saveFlow(demo: Demo, flow: unknown): Promise<Answer> {
  return demo.call("POST", "/flow_definitions", {
    schema_uri: FLOW_SCHEMA_URI,
    flow_definition: flow,
  });
}

/** Whether the sign-up step an origin serves asks for `company`. */
async function asksForCompany(demo: Demo, origin: string): Promise<boolean | undefined> {
  const started = await demo.call("POST", "/flows", { purpose: "register" }, { origin });
  return started.status === 201
    ? JSON.stringify(started.body?.step ?? {}).includes("company")
    : undefined;
}

/**
 * Signs the user in on an origin with the password alone, through the flow
 * the origin serves, and answers the step the flow is on afterwards.
 */
async function signInWithPassword(demo: Demo, origin: string): Promise<string> {
  let answer = await demo.call("POST", "/flows", { purpose: "login" }, { origin });
  const flowId: string = answer.body?.id;
  // Each answer seals the flow's state in a new cookie.
  let cookie = answer.cookie;
  for (const fields of [{ email: EMAIL }, { "x-auth-methods#password": PASSWORD }]) {
    if (answer.status >= 300) {
      break;
    }
    answer = await demo.call(
      "POST",
      `/flows/${flowId}/submit`,
      { action: "submit", fields },
      { origin, cookie },
    );
    cookie = answer.cookie || cookie;
  }
  if (answer.status >= 300) {
    return `${answer.status} ${answer.body?.code ?? answer.body?.step?.error}`;
  }
  return answer.body?.step?.name ?? "signed in";
}

/**
 * Opens a sign-in with the attempt API, as an application's backend does.
 * The attempt keeps the configuration it was opened on.
 */
async function openAttempt(demo: Demo, origin: string): Promise<string> {
  const attempt = await demo.call("POST", "/auth_attempts", {}, { origin });
  return attempt.body?.attempt_id;
}

/** Proves the identifier and the password on an attempt, and answers its state. */
async function proveOnAttempt(demo: Demo, origin: string, attemptId: string): Promise<string> {
  let state = "";
  for (const [method, proof] of [
    ["identifier", { login_name: EMAIL }],
    ["password", { password: PASSWORD }],
  ] as const) {
    const base = `/auth_attempts/${attemptId}/challenges`;
    const challenge = await demo.call("POST", base, { method }, { origin });
    const verified = await demo.call(
      "POST",
      `${base}/${challenge.body?.challenge_id}/verify`,
      proof,
      { origin },
    );
    state = verified.body?.state ?? `${verified.status} ${verified.body?.code}`;
  }
  return state;
}

/**
 * The acceptance cases of "pin everything, explicit update", in order. A
 * save changes nothing a Login serves; a Login moves only when it is updated.
 */
export async function cases(demo: Demo): Promise<void> {
  demo.step("Setup: save the fixture's resources one by one");
  const schema = await demo.call("POST", "/schemas", demo.document("schemas", "end-user"));
  const saves = [
    schema,
    await demo.call("POST", "/idps", { idp: demo.document("idps", "google") }),
    await demo.call("POST", "/policies", demo.document("policies", "authentication")),
    await demo.call("POST", "/policies", demo.document("policies", "factor_enrollment")),
    await saveFlow(demo, demo.document("flows", "main-login")),
    await saveFlow(demo, demo.document("flows", "backoffice-login")),
  ];
  demo.expect(
    "setup: every resource is saved",
    saves.every((save) => save.status === 200 || save.status === 201),
    saves.map((save) => save.status).join(" "),
  );

  demo.step("Setup: create the Logins main and backoffice, and update both");
  const created = [
    await demo.call("POST", "/logins", {
      slug: "main",
      origins: [MAIN_ORIGIN],
      flows: ["main-login"],
    }),
    await demo.call("POST", "/logins", {
      slug: "backoffice",
      origins: [BACKOFFICE_ORIGIN],
      flows: ["backoffice-login"],
    }),
  ];
  demo.expect(
    "setup: both Logins are created, serving nothing yet",
    created.every((login) => login.status === 200 && login.body?.version === ""),
    created.map((login) => login.status).join(" "),
  );
  const unserved = await demo.call(
    "POST",
    "/flows",
    { purpose: "register" },
    { origin: MAIN_ORIGIN },
  );
  demo.expect(
    "setup: an origin serves nothing before its Login is updated",
    unserved.status === 409 && unserved.body?.code === "logins.origin_not_served",
    `${unserved.status} ${unserved.body?.code}`,
  );
  const mainFirst = await demo.call("POST", "/logins/main/update");
  const backofficeFirst = await demo.call("POST", "/logins/backoffice/update");
  demo.expect(
    "setup: both Logins are updated",
    mainFirst.body?.updated === true && backofficeFirst.body?.updated === true,
    `${mainFirst.status} ${backofficeFirst.status}`,
  );
  demo.expect(
    "setup: each origin serves its own Login",
    (await asksForCompany(demo, MAIN_ORIGIN)) === false &&
      (await asksForCompany(demo, BACKOFFICE_ORIGIN)) === false,
    "see above",
  );

  const counted = async () => ({
    builds: (await demo.call("GET", "/releases?limit=100")).body?.releases?.length as number,
    deployments: (await demo.call("GET", "/deployments?limit=100")).body?.deployments
      ?.length as number,
  });
  const before = await counted();

  demo.step("Setup: a user with a password, and a sign-in opened on the second origin");
  const user = await demo.call("POST", "/users", {
    schema: schema.body?.id,
    attributes: { email: EMAIL, name: "Ada" },
  });
  const password = await demo.call("PUT", `/users/${user.body?.id}/password`, {
    password: PASSWORD,
  });
  demo.expect(
    "setup: the user exists",
    user.status === 201 && password.status < 300,
    `${user.status} ${password.status}`,
  );
  const openedBefore = await openAttempt(demo, BACKOFFICE_ORIGIN);

  demo.step("Case 1: add required field company to end-user");
  const one = await demo.call("POST", "/schemas", schemaWith(demo, { company: true }));
  demo.expect(
    "case 1: saved; both Logins listed, ready false",
    one.status < 300 &&
      listed(one).length === 2 &&
      listed(one).every(
        (entry) => !entry.ready && entry.problems[0]?.rule === "required_field_not_collected",
      ),
    `${one.status} ${summary(listed(one))}`,
  );
  demo.expect(
    "case 1: a sign-up on either origin still does not ask for company",
    (await asksForCompany(demo, MAIN_ORIGIN)) === false &&
      (await asksForCompany(demo, BACKOFFICE_ORIGIN)) === false,
    "see above",
  );

  demo.step("Case 2: update main");
  const two = await demo.call("POST", "/logins/main/update");
  demo.expect(
    "case 2: 422, required_field_not_collected",
    two.status === 422 && rules(two).includes("required_field_not_collected"),
    `${two.status} ${rules(two).join(",")}`,
  );

  demo.step("Case 3: save main-login with company on its sign-up step");
  const three = await saveFlow(demo, flowCollecting(demo, "main-login", ["company"]));
  demo.expect(
    "case 3: saved; main listed, ready true",
    three.status < 300 &&
      listed(three).length === 1 &&
      listed(three)[0]?.login === "main" &&
      listed(three)[0]?.ready,
    `${three.status} ${summary(listed(three))}`,
  );

  demo.step("Case 4: update main");
  const beforeFour: string = mainFirst.body?.version;
  const four = await demo.call("POST", "/logins/main/update");
  demo.expect(
    "case 4: 200, updated",
    four.status === 200 && four.body?.updated === true,
    String(four.status),
  );
  demo.expect(
    "case 4: sign-up on the first origin asks for company, on the second it does not",
    (await asksForCompany(demo, MAIN_ORIGIN)) === true &&
      (await asksForCompany(demo, BACKOFFICE_ORIGIN)) === false,
    "see above",
  );

  demo.step("Case 5: set mfa_enabled: true");
  const five = await demo.call("POST", "/policies", {
    policy: "authentication",
    config: { mfa_enabled: true },
  });
  const fiveMain = listed(five).find((entry) => entry.login === "main");
  const fiveBackoffice = listed(five).find((entry) => entry.login === "backoffice");
  demo.expect(
    "case 5: saved; main listed ready false, backoffice listed ready true",
    five.status < 300 && fiveMain?.ready === false && fiveBackoffice?.ready === true,
    `${five.status} ${summary(listed(five))}`,
  );

  demo.step("Case 6: update backoffice with only policy/authentication");
  const six = await demo.call("POST", "/logins/backoffice/update", {
    resources: ["policy/authentication"],
  });
  demo.expect(
    "case 6: 200, only the policy moved",
    six.status === 200 &&
      JSON.stringify(six.body?.changed) === JSON.stringify(["policy/authentication"]),
    `${six.status} ${JSON.stringify(six.body?.changed)}`,
  );
  const second = await signInWithPassword(demo, BACKOFFICE_ORIGIN);
  const first = await signInWithPassword(demo, MAIN_ORIGIN);
  demo.expect(
    "case 6: a one-factor sign-in is not accepted on the second origin, and is on the first",
    second === "passkey" && first !== "passkey" && !/^\d/.test(first),
    `second origin: ${second}; first origin: ${first}`,
  );
  const backoffice = await demo.call("GET", "/logins/backoffice");
  demo.expect(
    "case 6: backoffice serves the saved policy, and still waits for the schema",
    JSON.stringify(
      (backoffice.body?.updates ?? []).map((update: { resource: string }) => update.resource),
    ) === JSON.stringify(["schema/end-user"]),
    JSON.stringify(backoffice.body?.updates),
  );

  demo.step("Step 4: sign-ins opened with the attempt API, before and after the update");
  const kept = await proveOnAttempt(demo, BACKOFFICE_ORIGIN, openedBefore);
  demo.expect(
    "step 4: a sign-in opened before the update keeps what it started on",
    kept === "completed",
    kept,
  );
  const onFirst = await proveOnAttempt(demo, MAIN_ORIGIN, await openAttempt(demo, MAIN_ORIGIN));
  demo.expect(
    "finding: the attempt API ignores the origin and follows the Login updated last",
    onFirst === "in_progress",
    `first origin, one factor: ${onFirst} (its own Login would complete it)`,
  );

  demo.step("Case 7: update every ready Login");
  const seven = await demo.call("POST", "/logins/update_ready");
  const results: { login: string; updated: boolean; problems: { rule: string }[] }[] =
    seven.body?.results ?? [];
  const skipped = (login: string) => results.find((result) => result.login === login);
  demo.expect(
    "case 7: both skipped, each with its problem; nothing changes",
    seven.status === 200 &&
      skipped("main")?.updated === false &&
      skipped("main")?.problems[0]?.rule === "second_factor_missing" &&
      skipped("backoffice")?.updated === false &&
      skipped("backoffice")?.problems[0]?.rule === "required_field_not_collected",
    results
      .map(
        (result) =>
          `${result.login}:${result.updated}(${result.problems.map((p) => p.rule).join(",")})`,
      )
      .join(" "),
  );

  demo.step("Case 8: revert main to its version before case 4");
  const eight = await demo.call("POST", "/logins/main/revert", { to_version: beforeFour });
  demo.expect(
    "case 8: 200 and a new version",
    eight.status === 200 &&
      eight.body?.updated === true &&
      eight.body?.version !== four.body?.version,
    String(eight.status),
  );
  demo.expect(
    "case 8: sign-up on the first origin no longer asks for company",
    (await asksForCompany(demo, MAIN_ORIGIN)) === false,
    "see above",
  );

  demo.step("Case 9: update a Login with a stale expected_version");
  const nine = await demo.call("POST", "/logins/main/update", {
    expected_version: four.body?.version,
  });
  demo.expect(
    "case 9: 409 naming the Login's version",
    nine.status === 409 &&
      nine.body?.code === "integrity.version_conflict" &&
      nine.body?.details?.details?.version === eight.body?.version,
    `${nine.status} ${nine.body?.code}`,
  );

  demo.step("Count: what the nine cases wrote underneath");
  const after = await counted();
  demo.expect(
    "count: the nine cases",
    after.builds >= before.builds,
    `${after.builds - before.builds} builds and ${after.deployments - before.deployments} deployments (the setup: ${before.builds} and ${before.deployments})`,
  );

  demo.step("CLI: the commands of this mode");
  const wording = /\b(release|deployment|deploy|pin)s?\b/i;
  const help = await demo.cli(["--help"]);
  demo.expect(
    "cli: help lists apply and logins, and leaves deploy, release and deployment out",
    /^\s*apply\b/m.test(help.output) &&
      /^\s*logins\b/m.test(help.output) &&
      !/^\s*(deploy|release|deployment)\b/m.test(help.output),
    "see above",
  );
  const refusedDeploy = await demo.cli(["deploy", "-m", "demo", "--non-interactive"]);
  demo.expect(
    "cli: deploy names the command to use instead",
    refusedDeploy.exitCode !== 0 && refusedDeploy.output.includes("logins update instead"),
    `exit ${refusedDeploy.exitCode}`,
  );
  const list = await demo.cli(["logins", "list", "--non-interactive"]);
  const status = await demo.cli(["logins", "status", "main", "--non-interactive"]);
  demo.expect(
    "cli: logins list and logins status show each Login and what stops it",
    list.exitCode === 0 &&
      /main\b.*not ready/.test(list.output) &&
      /backoffice\b.*not ready/.test(list.output) &&
      status.exitCode === 0 &&
      status.output.includes("second_factor_missing"),
    `exit ${list.exitCode}, ${status.exitCode}`,
  );
  // The fixture's file is the schema without company again.
  const saved = await demo.cli(["apply", ".zitadel/schemas/end-user.json", "--non-interactive"]);
  demo.expect(
    "cli: apply saves one file and prints the Logins to update, each with the command to run next",
    saved.exitCode === 0 &&
      /backoffice\s+ready: .*logins update backoffice/.test(saved.output) &&
      /main\s+ready: .*logins update main --only schema\/end-user/.test(saved.output),
    `exit ${saved.exitCode}`,
  );
  const dry = await demo.cli(["logins", "update", "backoffice", "--dry-run", "--non-interactive"]);
  const allReady = await demo.cli(["logins", "update", "--all-ready", "--non-interactive"]);
  demo.expect(
    "cli: logins update --all-ready updates backoffice and skips main with its problem",
    dry.exitCode === 0 &&
      allReady.exitCode === 0 &&
      /backoffice\s+updated/.test(allReady.output) &&
      /main\s+skipped/.test(allReady.output),
    `exit ${dry.exitCode}, ${allReady.exitCode}`,
  );
  const stopped = await demo.cli(["logins", "update", "main", "--non-interactive"]);
  const only = await demo.cli([
    "logins",
    "update",
    "main",
    "--only",
    "schema/end-user",
    "--non-interactive",
  ]);
  const reverted = await demo.cli([
    "logins",
    "revert",
    "main",
    "--to",
    beforeFour,
    "--non-interactive",
  ]);
  demo.expect(
    "cli: logins update refuses with the problem, --only moves one resource, logins revert goes back",
    stopped.exitCode !== 0 &&
      stopped.output.includes("was not updated") &&
      only.exitCode === 0 &&
      reverted.exitCode === 0,
    `exit ${stopped.exitCode}, ${only.exitCode}, ${reverted.exitCode}`,
  );
  const said = [list, status, saved, dry, allReady, stopped, only, reverted].filter((run) => {
    return wording.test(run.output);
  });
  demo.expect(
    "cli: no release, deployment or pin wording in what these commands print",
    said.length === 0,
    said.length === 0 ? "none" : (said[0]?.output.match(wording)?.[0] ?? ""),
  );
}
