import { readdir, readFile } from "node:fs/promises";
import { join } from "node:path";

import { apiBaseUrl } from "@zitadel/api/runtime/base-url";

import type { DriverTarget, FlowField } from "./driver";
import { IdpDouble } from "./idp";
import { Person, walk, type JourneyIntent, type JourneyResult } from "./journey";
import {
  factorTypes,
  acceptedBy,
  judgeClaim,
  judgeRequirement,
  judgeSkipAttempt,
  removals,
  runVerdict,
  type CheckStatus,
  type SessionFactor,
} from "./rules";
import { generate } from "./values";
import { ApplyError, CheckProject, readConnections, type ConnectionInfo } from "./workspace";

export interface OutcomeCheckOptions {
  /** The folder holding the `.zitadel/` to check: the change. */
  configDir: string;
  /**
   * The folder holding the `.zitadel/` as it was before the change. People
   * sign up under it first, so the checks can tell whether they still get in.
   */
  baselineDir?: string;
  /** The instance to check on: a local `zitadel start` or an isolated project's server. */
  baseUrl: string;
  /** The app origin the sign-ins come from. */
  origin?: string;
  /**
   * Checks the change means not to pass, by id: a removed protection
   * (`mfa-off`), a removed connection (`connection-off:google`), or any
   * check that failed or could not be verified (`signup:password` when the
   * change drops password sign-up).
   */
  accept?: string[];
  /**
   * Also check the way back: apply the baseline again on the same project,
   * and everyone who has an account by then, from before the change and
   * under it, must still get in. Needs `baselineDir`.
   */
  revert?: boolean;
}

export type CheckGroup =
  | "apply"
  | "new"
  | "existing"
  | "security"
  | "removed"
  | "declared"
  | "revert";

export interface CheckResult {
  /**
   * Stable name of the check, for `accept` and for `require` in
   * `.zitadel/checks.json`: `signup:password`, `signin:google`,
   * `existing:password`, `mfa`, `connection-off:google`, …
   */
  id: string;
  group: CheckGroup;
  title: string;
  /**
   * What the check came to: `passed`, `failed`, `unverified` (it could not
   * reach a verdict, so it says nothing either way) or `accepted` (failed or
   * unverified, and named in `accept`).
   */
  status: CheckStatus;
  /** What a person saw and did, step by step. */
  trail: string[];
  /**
   * Why the check did not pass, in the words of the step or the server: what
   * failed, or what kept it from being verified. Kept when it is accepted.
   */
  reason?: string;
  /** Extra facts on a pass, such as which claims landed. */
  notes: string[];
  /** Passed, but something a person would trip over later. */
  warnings: string[];
}

export interface OutcomeReport {
  /**
   * `passed` only when every check passed or was accepted by name. `failed`
   * when at least one failed. `unverified` when none failed and at least one
   * could not be verified: nothing is known to be broken, and nothing shows
   * that it is not.
   */
  verdict: ReturnType<typeof runVerdict>;
  /** How many checks came to each status. */
  counts: Record<CheckStatus, number>;
  results: CheckResult[];
  /** The checks accepted by name: what a `passed` verdict cost. */
  accepted: string[];
  durationMs: number;
}

interface ConfigFacts {
  properties: Map<string, SchemaProperty>;
  required: Set<string>;
  connections: ConnectionInfo[];
  mfa: boolean;
}

interface SchemaProperty {
  type?: string;
  format?: string;
  enum?: unknown[];
  minLength?: number;
  maxLength?: number;
}

/**
 * Check a change to a project's login by its outcomes: can people sign up,
 * sign in, use their provider and their second factor, and can the people
 * who signed up before the change still get in. The checks are derived from
 * the configuration, so nobody writes them; each one walks the real Flow API
 * on a throwaway project, without a browser.
 */
export async function runOutcomeChecks(options: OutcomeCheckOptions): Promise<OutcomeReport> {
  const started = Date.now();
  // Read first: a broken checks.json should fail before any walking.
  const required = [
    ...new Set([
      ...(options.baselineDir ? await readRequired(options.baselineDir) : []),
      ...(await readRequired(options.configDir)),
    ]),
  ];
  const revert = options.revert === true && options.baselineDir !== undefined;
  const results = await walkAll(options, revert);
  if (results.every((result) => result.group !== "apply" || result.status === "passed")) {
    results.push(...declared(required, results, { baseline: !!options.baselineDir, revert }));
  }

  const accept = options.accept ?? [];
  const removed = new Set(
    results.filter((result) => result.group === "removed").map((result) => result.id),
  );
  const used = new Set<string>();
  for (const result of results) {
    // A configuration the server refuses is never accepted: nothing ran on it.
    if (result.group === "apply" || result.status === "passed") {
      continue;
    }
    const by = acceptedBy(result.id, accept, removed);
    if (by) {
      used.add(by);
      result.notes.unshift(
        `accepted on purpose (--accept ${by}): ${
          result.status === "unverified" ? "not verified, " : ""
        }${result.reason ?? "failed"}`,
      );
      result.status = "accepted";
    }
  }
  // An accept that covers nothing is stale: left over, it would hide the
  // next real failure of that check.
  for (const id of accept.filter((candidate) => !used.has(candidate))) {
    results.push({
      id: `accept:${id}`,
      group: "declared",
      title: `--accept ${id} is not needed`,
      status: "failed",
      trail: [],
      reason: `no check "${id}" failed or was left unverified in this run; drop the accept so it cannot hide a later failure`,
      notes: [],
      warnings: [],
    });
  }
  return finish(results, started);
}

/**
 * The checks `.zitadel/checks.json` declares must hold, read from the
 * baseline and the change, so a change cannot drop a promise by editing the
 * file: it has to accept `require:<id>` by name.
 */
function declared(
  required: string[],
  results: CheckResult[],
  ran: { baseline: boolean; revert: boolean },
): CheckResult[] {
  const known = results
    .filter((result) => result.group !== "apply" && result.status !== "unverified")
    .map((result) => result.id);
  return required.map((id) => {
    const verdict = judgeRequirement({
      id,
      result: results.find((result) => result.id === id),
      known,
      ...ran,
    });
    return {
      id: `require:${id}`,
      group: "declared",
      title: `checks.json requires "${id}"`,
      status: verdict.status,
      trail: [],
      reason: verdict.reason,
      notes: verdict.note ? [verdict.note] : [],
      warnings: [],
    };
  });
}

async function readRequired(configDir: string): Promise<string[]> {
  const path = join(configDir, ".zitadel", "checks.json");
  let raw: string;
  try {
    raw = await readFile(path, "utf8");
  } catch {
    return [];
  }
  let parsed: { require?: unknown };
  try {
    parsed = JSON.parse(raw) as { require?: unknown };
  } catch (error) {
    throw new Error(`${path}: ${error instanceof Error ? error.message : String(error)}`);
  }
  if (!Array.isArray(parsed.require) || !parsed.require.every((id) => typeof id === "string")) {
    throw new Error(`${path}: "require" must be a list of check ids`);
  }
  return parsed.require;
}

/** Someone who signed up in an earlier phase and signs in again in a later one. */
interface Member {
  person: Person;
  key: string;
  how: string;
  connection?: ConnectionInfo;
  /** The configuration they signed up under. */
  facts: ConfigFacts;
}

/**
 * Every walk, on one throwaway project: people sign up under the baseline,
 * the change is applied and everyone tries, and with `revert` the baseline
 * is applied again and everyone who has an account tries once more.
 */
async function walkAll(options: OutcomeCheckOptions, revert: boolean): Promise<CheckResult[]> {
  const origin = options.origin ?? "http://localhost:3000";
  const results: CheckResult[] = [];
  const idp = new IdpDouble();
  await idp.start();
  const project = await CheckProject.create(options.baseUrl, origin);
  try {
    const existing: Member[] = [];
    // Ways in that did not work before the change either: nobody to check with.
    const uncovered: { key: string; how: string; journey: JourneyResult }[] = [];
    let before: ConfigFacts | undefined;

    if (options.baselineDir) {
      before = await readFacts(options.baselineDir);
      const applied = await apply(
        project,
        options.baselineDir,
        idp,
        "the configuration before the change",
        "apply:before",
      );
      results.push(applied);
      if (applied.status !== "passed") {
        return results;
      }
      // People who signed up before the change, one per way in. The password
      // person picks the shortest password allowed, so a stricter policy
      // shows whether it locks out the people who already have one.
      const password = new Person("before-password", origin, { shortestPassword: true });
      const signedUp = await walk(project.target, password, { purpose: "register" }, idp);
      if (signedUp.ok) {
        password.userId = signedUp.userId;
        existing.push({ person: password, key: "password", how: "with a password", facts: before });
      } else {
        uncovered.push({ key: "password", how: "with a password", journey: signedUp });
      }
      for (const connection of before.connections) {
        const person = new Person(`before-${connection.slug}`, origin);
        const journey = await walk(
          project.target,
          person,
          ssoIntent(person, connection, before),
          idp,
        );
        if (journey.ok) {
          person.userId = journey.userId;
          existing.push({
            person,
            key: connection.slug,
            how: `with ${connection.slug}`,
            connection,
            facts: before,
          });
        } else {
          uncovered.push({ key: connection.slug, how: `with ${connection.slug}`, journey });
        }
      }
    }

    const facts = await readFacts(options.configDir);
    const applied = await apply(project, options.configDir, idp, "the change", "apply:change");
    results.push(applied);
    if (applied.status !== "passed") {
      return results;
    }
    const newcomers: Member[] = [];

    // New people, with a password.
    const newcomer = new Person("new-password", origin);
    const signUp = await walk(project.target, newcomer, { purpose: "register" }, idp);
    results.push(
      await judge(
        project.target,
        "signup:password",
        "new",
        "A new person can sign up with a password",
        signUp,
        facts,
        { method: "password" },
      ),
    );
    if (signUp.ok) {
      newcomer.userId = signUp.userId;
      newcomers.push({ person: newcomer, key: "password", how: "with a password", facts });
      const again = await walk(project.target, newcomer, { purpose: "login" }, idp);
      results.push(
        await judge(project.target, "signin:password", "new", "…and sign in again", again, facts, {
          sameUser: newcomer.userId,
          method: "password",
        }),
      );
    }

    // New people, through each provider.
    for (const connection of facts.connections) {
      const person = new Person(`new-${connection.slug}`, origin);
      const intent = ssoIntent(person, connection, facts);
      const first = await walk(project.target, person, intent, idp);
      results.push(
        await judge(
          project.target,
          `signup:${connection.slug}`,
          "new",
          `A new person can sign up with ${connection.slug}`,
          first,
          facts,
          { method: "sso", claims: { connection, sent: intent.sso?.claims ?? {} } },
        ),
      );
      if (first.ok) {
        person.userId = first.userId;
        newcomers.push({
          person,
          key: connection.slug,
          how: `with ${connection.slug}`,
          connection,
          facts,
        });
        const again = await walk(project.target, person, intent, idp);
        results.push(
          await judge(
            project.target,
            `signin:${connection.slug}`,
            "new",
            `…and sign in again with ${connection.slug}`,
            again,
            facts,
            { sameUser: person.userId, method: "sso" },
          ),
        );
      }
    }

    // People who were there before the change.
    for (const member of existing) {
      results.push(
        await signInAgain(project.target, idp, member, facts, {
          id: `existing:${member.key}`,
          group: "existing",
          title: `Someone who signed up ${member.how} before the change can still sign in`,
        }),
      );
    }
    // Nobody to try with says nothing about the people who do have such an
    // account, from a configuration older than the baseline.
    for (const { key, how, journey } of uncovered) {
      results.push({
        id: `existing:${key}`,
        group: "existing",
        title: `Someone who signed up ${how} before the change can still sign in`,
        status: "unverified",
        trail: journey.trail,
        reason: `nobody could sign up ${how} before the change either (${journey.failure}), so there is no one to try it with`,
        notes: [],
        warnings: [],
      });
    }

    // The floor: with MFA on, nobody gets a session on one factor.
    if (facts.mfa) {
      const dodger = new Person("skips-mfa", origin);
      const journey = await walk(
        project.target,
        dodger,
        { purpose: "register", skipSecondFactor: true },
        idp,
      );
      const verdict = judgeSkipAttempt(journey);
      results.push({
        id: "mfa",
        group: "security",
        title: "Nobody gets in on one factor when MFA is on (tries the skip link)",
        status: verdict.status,
        trail: journey.trail,
        reason: verdict.reason,
        notes: verdict.note ? [verdict.note] : [],
        warnings: [],
      });
    }

    // What the change takes away. Removing a protection or a way in also
    // removes the check that tested it, so it is read from the baseline.
    for (const removal of before ? removals(before, facts) : []) {
      results.push({
        id: removal.id,
        group: "removed",
        title: removal.title,
        status: "failed",
        trail: [],
        reason: removal.detail,
        notes: [],
        warnings: [],
      });
    }

    // The way back: the baseline again, on the same project and its users.
    if (revert && options.baselineDir && before) {
      const back = await apply(
        project,
        options.baselineDir,
        idp,
        "the configuration before the change again",
        "apply:revert",
      );
      results.push(back);
      if (back.status !== "passed") {
        return results;
      }
      const kept = new Set(before.connections.map((connection) => connection.slug));
      for (const member of existing) {
        results.push(
          await signInAgain(project.target, idp, member, before, {
            id: `revert:existing:${member.key}`,
            group: "revert",
            title: `Someone who signed up ${member.how} before the change still gets in after a revert`,
          }),
        );
      }
      for (const member of newcomers) {
        const result = await signInAgain(project.target, idp, member, before, {
          id: `revert:new:${member.key}`,
          group: "revert",
          title: `Someone who signed up ${member.how} under the change still gets in after a revert`,
        });
        // A connection the change adds is gone after a revert, and so is the
        // way in of everyone who signed up with it meanwhile. That is what
        // reverting an addition means, and it is still a lockout: it fails,
        // and whoever means it accepts it by name.
        if (result.status === "failed" && member.connection && !kept.has(member.connection.slug)) {
          result.reason = `the revert takes ${member.connection.slug} away again, so the people who signed up with it under the change are locked out until it is back (${result.reason})`;
        }
        results.push(result);
      }
    }

    return results;
  } finally {
    await idp.stop();
    await project.dispose();
  }
}

function ssoIntent(person: Person, connection: ConnectionInfo, facts: ConfigFacts): JourneyIntent {
  return {
    purpose: "login",
    sso: { slug: connection.slug, claims: claimsFor(person, connection, facts) },
  };
}

/** Someone with an account signs in again the way they signed up, judged against `facts`. */
async function signInAgain(
  target: DriverTarget,
  idp: IdpDouble,
  member: Member,
  facts: ConfigFacts,
  check: { id: string; group: CheckGroup; title: string },
): Promise<CheckResult> {
  const intent: JourneyIntent = member.connection
    ? ssoIntent(member.person, member.connection, member.facts)
    : { purpose: "login" };
  const journey = await walk(target, member.person, intent, idp);
  return judge(target, check.id, check.group, check.title, journey, facts, {
    sameUser: member.person.userId,
    method: member.connection ? "sso" : "password",
  });
}

async function apply(
  project: CheckProject,
  dir: string,
  idp: IdpDouble,
  label: string,
  id: string,
): Promise<CheckResult> {
  try {
    const warnings = await project.apply(dir, idp, label);
    return {
      id,
      group: "apply",
      title: `Apply ${label}`,
      status: "passed",
      trail: [],
      notes: [],
      warnings: warnings.map((warning) => `zitadel deploy: ${warning}`),
    };
  } catch (error) {
    const failure = error instanceof ApplyError ? error.detail : String(error);
    return {
      id,
      group: "apply",
      title: `Apply ${label}`,
      status: "failed",
      trail: [],
      reason: failure,
      notes: [],
      warnings: [],
    };
  }
}

interface Expectations {
  sameUser?: string;
  /** How this person meant to get in; the session must hold it. */
  method?: "password" | "sso";
  claims?: { connection: ConnectionInfo; sent: Record<string, unknown> };
}

/**
 * Turn a walk into a verdict: signed in, as the right user, with enough
 * factors, with every required property filled and every provider claim
 * stored where the mapping says.
 */
async function judge(
  target: DriverTarget,
  id: string,
  group: CheckGroup,
  title: string,
  journey: JourneyResult,
  facts: ConfigFacts,
  expect: Expectations = {},
): Promise<CheckResult> {
  const result: CheckResult = {
    id,
    group,
    title,
    status: journey.ok ? "passed" : "failed",
    trail: journey.trail,
    notes: [],
    warnings: [],
  };
  if (!journey.ok) {
    result.reason = journey.failure;
    return result;
  }
  const problems: string[] = [];
  if (expect.sameUser && journey.userId !== expect.sameUser) {
    problems.push(
      `signed in as ${journey.userId}, not as the account made at sign-up (${expect.sameUser})`,
    );
  }
  const methods = methodsOf(journey.factors);
  if (expect.method && !methods.includes(expect.method)) {
    problems.push(
      `meant to get in with ${expect.method === "sso" ? "their provider" : "a password"}, but the session holds ${methods.join(" + ") || "no factor"}`,
    );
  }
  if (facts.mfa && factorTypes(journey.factors) < 2) {
    problems.push(`MFA is on, but the session holds only ${methods.join(" + ")}`);
  }
  const attributes = journey.userId ? await readAttributes(target, journey.userId) : {};
  for (const name of facts.required) {
    if (attributes[name] === undefined || attributes[name] === "") {
      const message = `the user has no "${name}", which the schema now requires`;
      // Someone from before the change got in; that no step asks them for
      // the new property is worth knowing, not a lockout.
      if (group === "existing") {
        result.warnings.push(`${message}, and no step of the sign-in asks for it`);
      } else {
        problems.push(message);
      }
    }
  }
  if (expect.claims) {
    const { connection, sent } = expect.claims;
    for (const [property, claim] of Object.entries(connection.claimMapping)) {
      const verdict = judgeClaim({
        property,
        claim,
        provider: connection.template ?? connection.slug,
        sent: sent[claim],
        stored: attributes[property],
        askedOn: journey.asked.get(property),
      });
      (verdict.ok ? result.notes : problems).push(verdict.line);
    }
    for (const [property, step] of journey.asked) {
      if (!(property in connection.claimMapping) && facts.required.has(property)) {
        result.notes.push(`asked for "${property}" on "${step}" (no claim maps to it)`);
      }
    }
  }
  if (problems.length > 0) {
    result.status = "failed";
    result.reason = problems.join("; ");
  } else {
    result.notes.unshift(`signed in with ${methods.join(" + ")}`);
  }
  return result;
}

/** The ways a session was proven, without the identifier, each named once. */
function methodsOf(factors: SessionFactor[]): string[] {
  return [...new Set(factors.map((factor) => factor.method))].filter(
    (method) => method !== "identifier",
  );
}

/**
 * The claims a known provider puts in its ID token or userinfo. A connection
 * whose template is listed gets only these from the double; any other gets
 * every claim its mapping names.
 */
const PROVIDER_CLAIMS: Record<string, string[]> = {
  google: [
    "sub",
    "email",
    "email_verified",
    "name",
    "given_name",
    "family_name",
    "picture",
    "locale",
    "hd",
  ],
  entra: [
    "sub",
    "oid",
    "tid",
    "email",
    "name",
    "given_name",
    "family_name",
    "preferred_username",
    "upn",
  ],
  github: ["sub", "email", "email_verified", "name", "preferred_username", "picture"],
};

/**
 * The claims a provider sends for `person`: a value for every claim the
 * connection maps, valid for the schema property it lands in, plus the
 * verification claims and a stable subject.
 */
function claimsFor(
  person: Person,
  connection: ConnectionInfo,
  facts: ConfigFacts,
): Record<string, unknown> {
  let subject = person.subjects.get(connection.slug);
  if (!subject) {
    subject = `${connection.slug}-${person.email.split("@")[0]}`;
    person.subjects.set(connection.slug, subject);
  }
  const claims: Record<string, unknown> = { sub: subject };
  const sends = connection.template ? PROVIDER_CLAIMS[connection.template] : undefined;
  // A known provider sends only its own claims, and those only for the
  // scopes asked for: a mapping to a claim it never sends must fail here as
  // it would in production.
  const sent = (claim: string) =>
    !sends || (sends.includes(claim) && scopeAllows(claim, connection.scopes));
  for (const [property, claim] of Object.entries(connection.claimMapping)) {
    if (!sent(claim)) {
      continue;
    }
    // A standard claim carries what the provider puts in it, whatever
    // property it is mapped to: given_name mapped to an email stays a name.
    const standard = standardClaim(claim, person, connection.template);
    claims[claim] =
      standard !== undefined
        ? standard
        : providerValue(property, facts.properties.get(property) ?? {}, person);
  }
  for (const source of Object.values(connection.verifiedClaims)) {
    if (typeof source === "string" && sent(source)) {
      claims[source] = true;
    }
  }
  return claims;
}

/** The OIDC scope a standard claim comes with; claims not listed come with `openid`. */
const SCOPE_OF: Record<string, string> = {
  email: "email",
  email_verified: "email",
  name: "profile",
  given_name: "profile",
  family_name: "profile",
  picture: "profile",
  locale: "profile",
  preferred_username: "profile",
};

/** Whether `scopes` brings `claim`; a connection without scopes gets the server's default, all of them. */
function scopeAllows(claim: string, scopes: string[] | undefined): boolean {
  const scope = SCOPE_OF[claim];
  return !scope || !scopes || scopes.includes(scope);
}

/**
 * What a provider puts in a standard OIDC claim, so a mapping is tested with
 * the shape of value it will really get. `undefined` for any other claim.
 */
function standardClaim(claim: string, person: Person, template?: string): unknown {
  const local = person.email.split("@")[0] ?? "person";
  switch (claim) {
    case "preferred_username":
      // GitHub's is the account's handle; Entra's is a sign-in address.
      return template === "github" ? local : person.email;
    case "email":
    case "upn":
      return person.email;
    case "email_verified":
      return true;
    case "name":
      return `Ada ${local}`;
    case "given_name":
      return "Ada";
    case "family_name":
      return local;
    case "picture":
      return `https://example.com/avatars/${local}.png`;
    case "locale":
      return "en";
    case "hd":
      return person.email.split("@")[1];
    default:
      return undefined;
  }
}

/** What a provider would send: real-looking, and never what a form filler types. */
function providerValue(property: string, definition: SchemaProperty, person: Person): unknown {
  const field: FlowField = {
    name: property,
    type: definition.format === "email" ? "email" : "text",
    validation: {
      format: definition.format,
      enum: definition.enum,
      min_length: definition.minLength,
      max_length: definition.maxLength,
    },
  };
  if (definition.enum && definition.enum.length > 1) {
    // The last option, so a value the person was asked for (the first) differs.
    return definition.enum.at(-1);
  }
  const value = generate(field, person);
  return typeof value === "string" && field.type === "text" ? `from-provider-${property}` : value;
}

async function readFacts(configDir: string): Promise<ConfigFacts> {
  const properties = new Map<string, SchemaProperty>();
  const required = new Set<string>();
  const schemaDir = join(configDir, ".zitadel", "schemas");
  for (const file of (await readdir(schemaDir).catch(() => [] as string[])).filter((n) =>
    n.endsWith(".json"),
  )) {
    const schema = JSON.parse(await readFile(join(schemaDir, file), "utf8")) as {
      properties?: Record<string, SchemaProperty>;
      required?: string[];
    };
    for (const [name, definition] of Object.entries(schema.properties ?? {})) {
      properties.set(name, definition);
    }
    for (const name of schema.required ?? []) {
      required.add(name);
    }
  }
  let mfa = false;
  try {
    const policy = JSON.parse(
      await readFile(join(configDir, ".zitadel", "policies", "authentication.json"), "utf8"),
    ) as { config?: { mfa_enabled?: boolean } };
    mfa = policy.config?.mfa_enabled === true;
  } catch {
    mfa = false;
  }
  return { properties, required, connections: await readConnections(configDir), mfa };
}

async function readAttributes(
  target: DriverTarget,
  userId: string,
): Promise<Record<string, unknown>> {
  const response = await fetch(
    `${apiBaseUrl(target.baseUrl)}/projects/${encodeURIComponent(target.projectId)}/users/${encodeURIComponent(userId)}`,
    {
      headers: { authorization: `Bearer ${target.projectSecret}` },
    },
  );
  if (!response.ok) {
    return {};
  }
  const body = (await response.json()) as { attributes?: Record<string, unknown> };
  return body.attributes ?? {};
}

function finish(results: CheckResult[], started: number): OutcomeReport {
  const counts: Record<CheckStatus, number> = { passed: 0, failed: 0, unverified: 0, accepted: 0 };
  for (const result of results) {
    counts[result.status] += 1;
  }
  return {
    verdict: runVerdict(results.map((result) => result.status)),
    counts,
    results,
    accepted: results.filter((result) => result.status === "accepted").map((result) => result.id),
    durationMs: Date.now() - started,
  };
}
