import { type Answer, BACKOFFICE_ORIGIN, type Demo, MAIN_ORIGIN } from "./demo";

/** The integrity mode the demo project runs in on this branch. */
export const mode: "off" | "validate_on_save" | "pinned_logins" = "pinned_logins";

const FLOW_SCHEMA_URI = "https://zitadel.com/schemas/v1/flow-definition.json";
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

  demo.step("Setup: OAuth settings, which no save writes on their own");
  const oauth = await demo.call("POST", "/releases/build", {
    bundle: { ...demo.bundle(), oauth: { enabled: true } },
    message: "OAuth settings",
  });
  demo.expect("setup: the OAuth settings are saved", oauth.status === 201, String(oauth.status));

  demo.step("Setup: create the Logins main and backoffice, and update both");
  const created = [
    await demo.call("POST", "/logins", { slug: "main", flows: ["main-login"] }),
    await demo.call("POST", "/logins", { slug: "backoffice", flows: ["backoffice-login"] }),
  ];
  demo.expect(
    "setup: both Logins are created, with no origins and no version yet",
    created.every(
      (login) =>
        login.status === 200 && login.body?.version === "" && login.body?.origins === undefined,
    ),
    created.map((login) => login.status).join(" "),
  );
  const mainFirst = await demo.call("POST", "/logins/main/update");
  const backofficeFirst = await demo.call("POST", "/logins/backoffice/update");
  demo.expect(
    "setup: both Logins are updated",
    mainFirst.body?.updated === true && backofficeFirst.body?.updated === true,
    `${mainFirst.status} ${backofficeFirst.status}`,
  );

  demo.step("Setup: the applications web, office and mobile, each choosing its Login");
  const unserved = await signUpOn(demo, MAIN_ORIGIN);
  demo.expect(
    "setup: an origin of no application is not served",
    unserved.status === 409 && unserved.code === "logins.origin_not_served",
    shown(unserved),
  );
  const web = await demo.call("POST", "/applications", {
    application: demo.document("applications", "web"),
    login: "main",
    origins: [MAIN_ORIGIN],
  });
  const office = await demo.call("POST", "/applications", {
    application: demo.document("applications", "office"),
    login: "backoffice",
    origins: [BACKOFFICE_ORIGIN],
  });
  const mobile = await demo.call("POST", "/applications", {
    application: demo.document("applications", "mobile"),
    login: "main",
  });
  demo.expect(
    "setup: the applications are saved",
    [web, office, mobile].every((application) => application.status === 201),
    [web, office, mobile].map((application) => application.status).join(" "),
  );
  const mobileClient = mobile.body?.definition?.clients?.[0];
  const throughMobile = (origin: string) =>
    signUpThroughClient(demo, origin, mobileClient?.client_id, mobileClient?.redirect_uris?.[0]);
  const onWeb = await signUpOn(demo, MAIN_ORIGIN);
  const onOffice = await signUpOn(demo, BACKOFFICE_ORIGIN);
  demo.expect(
    "setup: each origin is served the Login its application chose",
    onWeb.flow === "main-login" && onOffice.flow === "backoffice-login",
    `web: ${shown(onWeb)}; office: ${shown(onOffice)}`,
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
  const three = await saveFlow(demo, flowCollecting(demo, "main-login", ["company"]));
  demo.expect(
    "case 3: saved; main listed, update would_succeed",
    three.status < 300 &&
      listed(three).length === 1 &&
      listed(three)[0]?.login === "main" &&
      listed(three)[0]?.update === "would_succeed" &&
      listed(three)[0]?.reasons === undefined,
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
      saved.output.includes("Saved. Nothing is live yet.") &&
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
    await saveFlow(demo, demo.document("flows", "main-login")),
    await saveFlow(demo, demo.document("flows", "backoffice-login")),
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
    await saveFlow(demo, flowCollecting(demo, "main-login", ["company"])),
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
  const empty = await demo.call("POST", "/logins", { slug: "empty", flows: ["main-login"] });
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
}
