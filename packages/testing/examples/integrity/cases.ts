import { cpSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { type Answer, BACKOFFICE_ORIGIN, type Demo, MAIN_ORIGIN } from "./demo";

/** The integrity mode the demo project runs in on this branch. */
export const mode: "off" | "validate_on_save" | "pinned_logins" = "pinned_logins";

const PASSWORD = "correct-horse-battery-staple";
const EMAIL = "ada@example.com";

interface Listed {
  login: string;
  update: "would_succeed" | "would_fail";
  only_would_succeed?: string[];
  reasons?: { rule: string; field?: string }[];
}

/** The Logins a save answers as not having taken the change yet. */
function listed(answer: Answer): Listed[] {
  return answer.body?.logins_to_update ?? [];
}

/** One Login of a save's list, as `name:update(rule,...)`. */
function summary(entries: Listed[]): string {
  return entries
    .map(
      (entry) =>
        `${entry.login}:${entry.update}(${(entry.reasons ?? []).map((reason) => reason.rule).join(",")})${
          entry.only_would_succeed === undefined
            ? ""
            : ` only ${entry.only_would_succeed.join(",")}`
        }`,
    )
    .join(" ");
}

/** The rules a refusal names. */
function rules(answer: Answer): string[] {
  const details = answer.body?.details?.details;
  return (details?.reasons ?? details?.failures ?? []).map(
    (reason: { rule: string }) => reason.rule,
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
function flowCollecting(demo: Demo, login: string, name: string, fields: string[]) {
  const flow = demo.flow(login, name);
  for (const step of flow.steps) {
    if (step.name === "register" || step.name === "register-sso") {
      step.fields.push(...fields);
    }
  }
  return flow;
}

/** Saves one flow of a Login, as `apply` saves a single file. */
function saveFlow(demo: Demo, login: string, flow: unknown): Promise<Answer> {
  return demo.call("POST", "/logins/apply", { logins: [{ slug: login, flows: [flow] }] });
}

/** Where a Login stands in the answer of an apply. */
// biome-ignore lint/suspicious/noExplicitAny: the demo reads whatever the server answers.
function standing(answer: Answer, login: string): any {
  return (answer.body?.logins ?? []).find(
    (entry: { login: { slug: string } }) => entry.login.slug === login,
  )?.login;
}

/** A copy of the fixture's folder that a case can edit. */
function copyOfFixture(demo: Demo): string {
  const folder = mkdtempSync(join(tmpdir(), "integrity-"));
  cpSync(join(demo.fixture, ".zitadel"), join(folder, ".zitadel"), { recursive: true });
  return folder;
}

/** Rewrites one JSON file of a folder. */
// biome-ignore lint/suspicious/noExplicitAny: the cases edit fixture documents freely.
function edit(folder: string, file: string, change: (document: any) => void): void {
  const path = join(folder, ".zitadel", file);
  const document = JSON.parse(readFileSync(path, "utf8"));
  change(document);
  writeFileSync(path, `${JSON.stringify(document, null, 2)}\n`);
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

/** The sign-up step an origin serves, or the one a client's authorization request gets. */
interface SignUp {
  status: number;
  code?: string;
  /** Which Login's flow it is: only main's offers Google. */
  flow?: "main-login" | "backoffice-login";
  company?: boolean;
}

function signUpOf(answer: Answer): SignUp {
  if (answer.status !== 201) {
    return { status: answer.status, code: answer.body?.code };
  }
  const step = JSON.stringify(answer.body?.step ?? {});
  return {
    status: answer.status,
    flow: step.includes("google") ? "main-login" : "backoffice-login",
    company: step.includes("company"),
  };
}

/** Starts a sign-up on an origin. */
async function signUpOn(demo: Demo, origin: string): Promise<SignUp> {
  return signUpOf(await demo.call("POST", "/flows", { purpose: "register" }, { origin }));
}

/**
 * Sends an authorization request of a client to the issuer on an origin, as
 * the client's browser does, then starts the sign-up the issuer's login page
 * would start for it.
 */
async function signUpThroughClient(
  demo: Demo,
  origin: string,
  clientId: string,
  redirectUri: string,
): Promise<SignUp> {
  const { protocol, host } = new URL(origin);
  const query = new URLSearchParams({
    client_id: clientId,
    redirect_uri: redirectUri,
    response_type: "code",
    code_challenge: "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM",
    code_challenge_method: "S256",
    state: "demo",
  });
  const path = `/oauth/${demo.projectId}/authorize`;
  const response = await fetch(`${demo.serverUrl}${path}?${query}`, {
    redirect: "manual",
    headers: {
      "x-forwarded-proto": protocol.replace(":", ""),
      "x-forwarded-host": host,
      "x-zitadel-login-path": "/login",
    },
  });
  const location = response.headers.get("location") ?? "";
  console.log(`\n> GET ${path}?client_id=${clientId}&...\n> issuer origin: ${origin}`);
  console.log(
    `< ${response.status}\n< location: ${location.replace(/auth_request=[^&]+/, "auth_request=<id>")}`,
  );
  if (response.status >= 400 || !location.includes("auth_request=")) {
    console.log(`< ${await response.text()}`);
    return { status: response.status, code: "no authorization request" };
  }
  const cookie = response.headers
    .getSetCookie()
    .map((entry) => entry.split(";")[0])
    .join("; ");
  const id = new URL(location, origin).searchParams.get("auth_request");
  return signUpOf(
    await demo.call(
      "POST",
      "/flows",
      { purpose: "register", auth_request_id: id },
      { origin, cookie },
    ),
  );
}

function shown(signUp: SignUp): string {
  return signUp.flow === undefined
    ? `${signUp.status} ${signUp.code}`
    : `${signUp.flow}${signUp.company ? ", asks for company" : ""}`;
}

/**
 * The acceptance cases of "pin everything, explicit update", in order. A
 * save changes nothing a Login serves; a Login moves only when it is updated.
 */
export async function cases(demo: Demo): Promise<void> {
  demo.step("Case 16: on an empty project, zitadel apply --update of the fixture alone");
  const sixteen = await demo.cli(["apply", "--update", "--non-interactive"]);
  const sixteenWeb = await signUpOn(demo, MAIN_ORIGIN);
  const sixteenOffice = await signUpOn(demo, BACKOFFICE_ORIGIN);
  demo.expect(
    "case 16: one run creates both Logins, updates them and sets each application's Login",
    sixteen.exitCode === 0 &&
      sixteen.output.includes("Updated 2 of 2 Logins.") &&
      /web\s+uses the Login main on/.test(sixteen.output) &&
      /office\s+uses the Login backoffice on/.test(sixteen.output),
    `exit ${sixteen.exitCode}`,
  );
  demo.expect(
    "case 16: each origin is served the Login its application names",
    sixteenWeb.flow === "main-login" && sixteenOffice.flow === "backoffice-login",
    `web: ${shown(sixteenWeb)}; office: ${shown(sixteenOffice)}`,
  );

  const counted = async () => ({
    builds: (await demo.call("GET", "/releases?limit=100")).body?.releases?.length as number,
    deployments: (await demo.call("GET", "/deployments?limit=100")).body?.deployments
      ?.length as number,
  });
  /** The id of every revision the project holds of a schema, a flow or a policy. */
  const revisions = async () => {
    const listed = [
      await demo.call("GET", "/schemas?limit=100"),
      await demo.call("GET", "/flow_definitions?limit=100"),
      await demo.call("GET", "/policies?limit=100"),
    ];
    const ids = JSON.stringify(listed.map((answer) => answer.body)).match(
      /"(id|revision_id)":"[^"]+"/g,
    );
    return `${listed.map((answer) => answer.status).join(" ")} ${(ids ?? []).sort().join(",")}`;
  };

  demo.step("Case 18: a second zitadel apply with no file changes");
  const revisionsBefore = await revisions();
  const eighteen = await demo.cli(["apply", "--non-interactive"]);
  demo.expect(
    "case 18: nothing is saved, no revision is created, every Login is up to date",
    eighteen.exitCode === 0 &&
      eighteen.output.includes("Nothing to save.") &&
      /main\s+up to date/.test(eighteen.output) &&
      /backoffice\s+up to date/.test(eighteen.output) &&
      revisionsBefore.startsWith("200 200 200 ") &&
      (await revisions()) === revisionsBefore,
    `exit ${eighteen.exitCode}`,
  );

  demo.step("Setup: OAuth settings, and the applications as the server holds them");
  const oauth = await demo.call("POST", "/logins/apply", {
    bundle: { oauth: { enabled: true } },
    update: true,
  });
  demo.expect("setup: the OAuth settings are saved", oauth.status === 200, String(oauth.status));
  const mainFirst = await demo.call("GET", "/logins/main");
  const applications = await demo.call("POST", "/applications/query", {});
  const application = (slug: string) => ({
    body: (applications.body?.applications ?? []).find(
      (entry: { slug: string }) => entry.slug === slug,
    ),
  });
  const web = application("web");
  const office = application("office");
  const mobile = application("mobile");
  const schemas = await demo.call("GET", "/schemas?limit=100");
  const schema = { body: (schemas.body?.schemas ?? [])[0] };
  const mobileClient = mobile.body?.definition?.clients?.[0];
  const throughMobile = (origin: string) =>
    signUpThroughClient(demo, origin, mobileClient?.client_id, mobileClient?.redirect_uris?.[0]);
  demo.expect(
    "setup: the applications and the schema are read",
    web.body?.id !== undefined && office.body?.id !== undefined && schema.body?.id !== undefined,
    `${applications.status} ${schemas.status}`,
  );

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
    "case 1: saved; both Logins listed, update would_fail",
    one.status < 300 &&
      listed(one).length === 2 &&
      listed(one).every(
        (entry) =>
          entry.update === "would_fail" &&
          entry.reasons?.[0]?.rule === "required_field_not_collected",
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
  const three = await saveFlow(
    demo,
    "main",
    flowCollecting(demo, "main", "main-login", ["company"]),
  );
  demo.expect(
    "case 3: saved; main listed, update would_succeed",
    three.status < 300 &&
      JSON.stringify(three.body?.saved) === JSON.stringify(["flow_definition/main/main-login"]) &&
      standing(three, "main")?.update === "would_succeed" &&
      standing(three, "main")?.reasons === undefined &&
      standing(three, "backoffice")?.update === "would_fail",
    `${three.status} main:${standing(three, "main")?.update} backoffice:${standing(three, "backoffice")?.update}`,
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
    "case 5: saved; both listed, update would_fail; backoffice could take the policy alone",
    five.status < 300 &&
      fiveMain?.update === "would_fail" &&
      fiveMain?.only_would_succeed === undefined &&
      fiveBackoffice?.update === "would_fail" &&
      fiveBackoffice?.only_would_succeed?.[0] === "policy/authentication",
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

  demo.step("Case 7: update every Login");
  const seven = await demo.call("POST", "/logins/update_all");
  const results: { login: string; updated: boolean; reasons?: { rule: string }[] }[] =
    seven.body?.results ?? [];
  const skipped = (login: string) => results.find((result) => result.login === login);
  demo.expect(
    "case 7: both skipped, each with its reason; nothing changes",
    seven.status === 200 &&
      skipped("main")?.updated === false &&
      skipped("main")?.reasons?.[0]?.rule === "second_factor_missing" &&
      skipped("backoffice")?.updated === false &&
      skipped("backoffice")?.reasons?.[0]?.rule === "required_field_not_collected",
    results
      .map(
        (result) =>
          `${result.login}:${result.updated}(${(result.reasons ?? []).map((reason) => reason.rule).join(",")})`,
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
  const wording = /\b(release|deployment|deploy|pin)s?\b|\bread(y|iness)\b/i;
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
    "cli: logins list and logins status say an update of each Login would fail, and why",
    list.exitCode === 0 &&
      /main: \d+ changes? since its last update\. An update would fail:/.test(list.output) &&
      /backoffice: \d+ changes? since its last update\. An update would fail:/.test(list.output) &&
      list.output.includes("does not collect the required field company") &&
      status.exitCode === 0 &&
      status.output.includes("has no second factor step"),
    `exit ${list.exitCode}, ${status.exitCode}`,
  );
  // The fixture's file is the schema without company again.
  const saved = await demo.cli(["apply", ".zitadel/schemas/end-user.json", "--non-interactive"]);
  demo.expect(
    "cli: apply saves one file and prints each Login that has not taken the change, with the command to run next",
    saved.exitCode === 0 &&
      saved.output.includes("Saved 1 resource. Nothing is live yet.") &&
      /backoffice\s+update would succeed\s+.*logins update backoffice/.test(saved.output) &&
      /main\s+update would fail/.test(saved.output) &&
      saved.output.includes("updating only the schema would succeed") &&
      /logins update main --only schema\/end-user/.test(saved.output),
    `exit ${saved.exitCode}`,
  );
  const dry = await demo.cli(["logins", "update", "backoffice", "--dry-run", "--non-interactive"]);
  const all = await demo.cli(["logins", "update", "--all", "--non-interactive"]);
  demo.expect(
    "cli: logins update --all updates backoffice and reports main with its reason",
    dry.exitCode === 0 &&
      dry.output.includes("An update of backoffice would succeed. It would change:") &&
      all.exitCode === 0 &&
      all.output.includes("Updated backoffice. It now serves:") &&
      all.output.includes("Could not update main. Nothing changed."),
    `exit ${dry.exitCode}, ${all.exitCode}`,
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
    "cli: logins update fails with the reason, --only moves one resource, logins revert goes back",
    stopped.exitCode !== 0 &&
      stopped.output.includes("Could not update main. Nothing changed.") &&
      only.exitCode === 0 &&
      reverted.exitCode === 0,
    `exit ${stopped.exitCode}, ${only.exitCode}, ${reverted.exitCode}`,
  );
  const said = [list, status, saved, dry, all, stopped, only, reverted].filter((run) => {
    return wording.test(run.output);
  });
  demo.expect(
    "cli: none of the words this mode leaves out in what these commands print",
    said.length === 0,
    said.length === 0 ? "none" : (said[0]?.output.match(wording)?.[0] ?? ""),
  );

  demo.step("Before case 10: the fixture's resources saved again, and both Logins updated");
  const again = [
    await demo.call("POST", "/policies", demo.document("policies", "authentication")),
    await demo.call("POST", "/schemas", demo.document("schemas", "end-user")),
    await saveFlow(demo, "main", demo.flow("main", "main-login")),
    await saveFlow(demo, "backoffice", demo.flow("backoffice", "backoffice-login")),
    await demo.call("POST", "/logins/main/update"),
    await demo.call("POST", "/logins/backoffice/update"),
  ];
  demo.expect(
    "before case 10: saved, and both Logins take it",
    again.every((answer) => answer.status < 300),
    again.map((answer) => answer.status).join(" "),
  );

  demo.step("Case 10: a sign-up on web's origin, and an authorization request from mobile");
  const tenWeb = await signUpOn(demo, MAIN_ORIGIN);
  // mobile has no origin: its request goes to the issuer on office's origin.
  const tenMobile = await throughMobile(BACKOFFICE_ORIGIN);
  demo.expect(
    "case 10: both get main's flow",
    tenWeb.flow === "main-login" &&
      tenMobile.flow === "main-login" &&
      !tenWeb.company &&
      !tenMobile.company,
    `web: ${shown(tenWeb)}; mobile: ${shown(tenMobile)}`,
  );

  demo.step("Case 11: update Login main");
  const elevenSaved = [
    await demo.call("POST", "/schemas", schemaWith(demo, { company: true })),
    await saveFlow(demo, "main", flowCollecting(demo, "main", "main-login", ["company"])),
  ];
  demo.expect(
    "case 11: company is saved as a required field, collected by main-login",
    elevenSaved.every((answer) => answer.status < 300),
    elevenSaved.map((answer) => answer.status).join(" "),
  );
  const eleven = await demo.call("POST", "/logins/main/update");
  const elevenWeb = await signUpOn(demo, MAIN_ORIGIN);
  const elevenMobile = await throughMobile(BACKOFFICE_ORIGIN);
  const elevenOffice = await signUpOn(demo, BACKOFFICE_ORIGIN);
  demo.expect(
    "case 11: 200; web and mobile see the change, office does not",
    eleven.status === 200 &&
      eleven.body?.updated === true &&
      elevenWeb.company === true &&
      elevenMobile.company === true &&
      elevenMobile.flow === "main-login" &&
      elevenOffice.company === false &&
      elevenOffice.flow === "backoffice-login",
    `${eleven.status}; web: ${shown(elevenWeb)}; mobile: ${shown(elevenMobile)}; office: ${shown(elevenOffice)}`,
  );

  demo.step("Case 12: set web's login to backoffice");
  const versionsBefore = await counted();
  const twelve = await demo.call("PUT", `/applications/${web.body?.id}/settings/login`, {
    login: "backoffice",
  });
  const twelveWeb = await signUpOn(demo, MAIN_ORIGIN);
  const twelveMain = await demo.call("GET", "/logins/main");
  const twelveBackoffice = await demo.call("GET", "/logins/backoffice");
  const versionsAfter = await counted();
  const using = (login: Answer) =>
    (login.body?.applications ?? [])
      .map((application: { slug: string }) => application.slug)
      .join(",");
  demo.expect(
    "case 12: 200, live at once, no Login update",
    twelve.status === 200 &&
      twelve.body?.login === "backoffice" &&
      twelveMain.body?.version === eleven.body?.version &&
      versionsAfter.deployments === versionsBefore.deployments &&
      using(twelveMain) === "mobile" &&
      using(twelveBackoffice) === "office,web",
    `${twelve.status}; main is used by ${using(twelveMain)}, backoffice by ${using(twelveBackoffice)}`,
  );
  demo.expect(
    "case 12: a sign-up on web's origin now behaves as backoffice does",
    twelveWeb.flow === "backoffice-login" && twelveWeb.company === false,
    `web: ${shown(twelveWeb)}`,
  );

  demo.step("Case 13: set an application's login to a Login that does not exist");
  const thirteen = await demo.call("PUT", `/applications/${office.body?.id}/settings/login`, {
    login: "nowhere",
  });
  demo.expect(
    "case 13: 422, login_not_found",
    thirteen.status === 422 && rules(thirteen).includes("login_not_found"),
    `${thirteen.status} ${rules(thirteen).join(",")}`,
  );

  demo.step("Case 14: remove the login from an application");
  const fourteen = await demo.call("PUT", `/applications/${web.body?.id}/settings/login`, {
    login: null,
  });
  const fourteenWeb = await signUpOn(demo, MAIN_ORIGIN);
  demo.expect(
    "case 14: 200; its origin answers logins.origin_not_served",
    fourteen.status === 200 &&
      fourteen.body?.login === null &&
      fourteenWeb.status === 409 &&
      fourteenWeb.code === "logins.origin_not_served",
    `${fourteen.status}; web: ${shown(fourteenWeb)}`,
  );

  demo.step("Case 15: a Login with no version yet, and an application pointed at it");
  const empty = await demo.call("POST", "/logins/apply", {
    logins: [{ slug: "empty", flows: [demo.flow("main", "main-login")] }],
  });
  const fifteen = await demo.call("PUT", `/applications/${web.body?.id}/settings/login`, {
    login: "empty",
  });
  demo.expect(
    "case 15: 422, login_has_no_version",
    empty.status === 200 &&
      fifteen.status === 422 &&
      rules(fifteen).includes("login_has_no_version"),
    `${empty.status} ${fifteen.status} ${rules(fifteen).join(",")}`,
  );
  await demo.call("PUT", `/applications/${web.body?.id}/settings/login`, { login: "main" });

  demo.step("CLI: an application chooses its Login");
  const chosen = await demo.cli([
    "application",
    "set-login",
    "web",
    "backoffice",
    "--non-interactive",
  ]);
  const users = await demo.cli(["logins", "status", "backoffice", "--non-interactive"]);
  const missing = await demo.cli([
    "application",
    "set-login",
    "web",
    "nowhere",
    "--non-interactive",
  ]);
  const back = await demo.cli(["application", "set-login", "web", "main", "--non-interactive"]);
  demo.expect(
    "cli: application set-login is live at once, and logins status lists the applications using the Login",
    chosen.exitCode === 0 &&
      chosen.output.includes("web uses the Login backoffice") &&
      users.exitCode === 0 &&
      /Used by:[\s\S]*\bweb\b/.test(users.output) &&
      /Used by:[\s\S]*\boffice\b/.test(users.output) &&
      back.exitCode === 0,
    `exit ${chosen.exitCode}, ${users.exitCode}, ${back.exitCode}`,
  );
  demo.expect(
    "cli: application set-login refuses a Login that does not exist",
    missing.exitCode !== 0 && missing.output.includes("the project has no Login"),
    `exit ${missing.exitCode}`,
  );
  const saidLater = [chosen, users, missing, back].filter((run) => {
    return wording.test(run.output);
  });
  demo.expect(
    "cli: none of the words this mode leaves out in what these commands print",
    saidLater.length === 0,
    saidLater.length === 0 ? "none" : "found",
  );

  const versions = async () =>
    [
      (await demo.call("GET", "/logins/main")).body?.version,
      (await demo.call("GET", "/logins/backoffice")).body?.version,
    ].join(" ");
  const work = copyOfFixture(demo);
  try {
    demo.step("Before case 17: the fixture applied again with --update");
    const restored = await demo.cli(["apply", "--update", "--non-interactive"], work);
    demo.expect("before case 17: applied", restored.exitCode === 0, `exit ${restored.exitCode}`);

    demo.step("Case 17: zitadel apply without --update, after adding a property to the schema");
    edit(work, "schemas/end-user.json", (schema) => {
      schema.properties.nickname = { type: "string", description: "What to call the user." };
    });
    const versionsBefore17 = await versions();
    const seventeen = await demo.cli(["apply", "--non-interactive"], work);
    demo.expect(
      "case 17: saved, reported per Login, and no Login serves anything new",
      seventeen.exitCode === 0 &&
        seventeen.output.includes("Saved 1 resource. Nothing is live yet.") &&
        /main\s+update would succeed/.test(seventeen.output) &&
        /backoffice\s+update would succeed/.test(seventeen.output) &&
        (await versions()) === versionsBefore17,
      `exit ${seventeen.exitCode}`,
    );
    await demo.cli(["apply", "--update", "--non-interactive"], work);

    demo.step("Case 19: change logins/main/flows/main-login.json only");
    edit(work, "logins/main/flows/main-login.json", (flow) => {
      for (const step of flow.steps) {
        if (step.name === "register" || step.name === "register-sso") {
          step.fields.push("nickname");
        }
      }
    });
    const nineteen = await demo.cli(["apply", "--non-interactive"], work);
    const nineteenMain = await demo.call("GET", "/logins/main");
    const nineteenBackoffice = await demo.call("GET", "/logins/backoffice");
    demo.expect(
      "case 19: only main has a pending change; backoffice is up to date",
      nineteen.exitCode === 0 &&
        /main\s+update would succeed/.test(nineteen.output) &&
        /backoffice\s+up to date/.test(nineteen.output) &&
        JSON.stringify(
          (nineteenMain.body?.updates ?? []).map((update: { resource: string }) => update.resource),
        ) === JSON.stringify(["flow_definition/main/main-login"]) &&
        (nineteenBackoffice.body?.updates ?? []).length === 0,
      `exit ${nineteen.exitCode}`,
    );

    demo.step("Case 20: apply --update --all-or-nothing with one Login whose update would fail");
    edit(work, "schemas/end-user.json", (schema) => {
      schema.properties.company = { type: "string", description: "The user's company." };
      schema.required.push("company");
    });
    edit(work, "logins/main/flows/main-login.json", (flow) => {
      for (const step of flow.steps) {
        if (step.name === "register" || step.name === "register-sso") {
          step.fields.push("company");
        }
      }
    });
    const versionsBefore20 = await versions();
    const twenty = await demo.cli(
      ["apply", "--update", "--all-or-nothing", "--non-interactive"],
      work,
    );
    demo.expect(
      "case 20: nothing is updated, the exit is not zero, and the reason is printed",
      twenty.exitCode !== 0 &&
        twenty.output.includes("No Login was updated.") &&
        twenty.output.includes("An update of backoffice would fail:") &&
        twenty.output.includes("backoffice-login does not collect the required field company") &&
        (await versions()) === versionsBefore20,
      `exit ${twenty.exitCode}`,
    );
  } finally {
    rmSync(work, { recursive: true, force: true });
  }

  const twins = copyOfFixture(demo);
  try {
    demo.step("Case 21: two Logins each with a flow file named sign-in.json");
    // The folder holds only the Logins shop and admin; main and backoffice stay on the server.
    for (const [from, to, flow] of [
      ["main", "shop", "main-login"],
      ["backoffice", "admin", "backoffice-login"],
    ] as const) {
      const source = join(twins, ".zitadel", "logins", from);
      const target = join(twins, ".zitadel", "logins", to);
      cpSync(source, target, { recursive: true });
      rmSync(source, { recursive: true, force: true });
      cpSync(join(target, "flows", `${flow}.json`), join(target, "flows", "sign-in.json"));
      rmSync(join(target, "flows", `${flow}.json`));
      edit(twins, `logins/${to}/flows/sign-in.json`, (document) => {
        document.name = "sign-in";
      });
      edit(twins, `logins/${to}/login.json`, (document) => {
        document.name = to;
      });
    }
    edit(twins, "applications/web.json", (document) => {
      document.login = "shop";
    });
    edit(twins, "applications/office.json", (document) => {
      document.login = "admin";
    });
    edit(twins, "applications/mobile.json", (document) => {
      document.login = "shop";
    });
    const twentyOne = await demo.cli(["apply", "--update", "--non-interactive"], twins);
    const shop = await demo.call("GET", "/logins/shop");
    const admin = await demo.call("GET", "/logins/admin");
    const onShop = await signUpOn(demo, MAIN_ORIGIN);
    const onAdmin = await signUpOn(demo, BACKOFFICE_ORIGIN);
    demo.expect(
      "case 21: each Login owns a flow named sign-in, and each origin is served its own",
      twentyOne.exitCode === 0 &&
        JSON.stringify(shop.body?.flows) === JSON.stringify(["sign-in"]) &&
        JSON.stringify(admin.body?.flows) === JSON.stringify(["sign-in"]) &&
        onShop.flow === "main-login" &&
        onAdmin.flow === "backoffice-login",
      `exit ${twentyOne.exitCode}; web: ${shown(onShop)}; office: ${shown(onAdmin)}`,
    );
    demo.expect(
      "case 21: the Logins that left the folder are listed, not deleted",
      /On the server but not in the folder:[\s\S]*login\/backoffice[\s\S]*login\/main/.test(
        twentyOne.output,
      ),
      "see above",
    );
    demo.expect(
      "cli: none of the words this mode leaves out in what apply prints",
      !wording.test(twentyOne.output),
      "none",
    );
  } finally {
    rmSync(twins, { recursive: true, force: true });
  }
}
