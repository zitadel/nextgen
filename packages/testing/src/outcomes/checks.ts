import { readdir, readFile } from "node:fs/promises";
import { join } from "node:path";

import { apiBaseUrl } from "@zitadel/api/runtime/base-url";

import type { DriverTarget, FlowField } from "./driver";
import { IdpDouble } from "./idp";
import { Person, walk, type JourneyIntent, type JourneyResult } from "./journey";
import {
  factorTypes,
  isAccepted,
  judgeClaim,
  judgeRequirement,
  judgeSkipAttempt,
  removals,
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
   * Failing checks the change means to fail, by id: a removed protection
   * (`mfa-off`), a removed connection (`connection-off:google`), or any
   * check (`signup:password` when the change drops password sign-up).
   */
  accept?: string[];
  /**
   * Also check the way back: people who signed up under the change must
   * still get in once the baseline is applied again. Needs `baselineDir`.
   */
  revert?: boolean;
}

export type CheckGroup = "apply" | "new" | "existing" | "security" | "declared" | "revert";

export interface CheckResult {
  /**
   * Stable name of the check, for `accept` and for `require` in
   * `.zitadel/checks.json`: `signup:password`, `signin:google`,
   * `existing:password`, `mfa`, `connection-off:google`, …
   */
  id: string;
  group: CheckGroup;
  title: string;
  ok: boolean;
  /** What a person saw and did, step by step. */
  trail: string[];
  /** Why it failed, in the words of the step or the server. */
  failure?: string;
  /** Extra facts on a pass, such as which claims landed. */
  notes: string[];
  /** Passed, but something a person would trip over later. */
  warnings: string[];
  /** The check could not run, so it says nothing either way. */
  unchecked?: boolean;
  /** It failed, and the change means it to: named in `accept`. */
  accepted?: boolean;
}

export interface OutcomeReport {
  ok: boolean;
  results: CheckResult[];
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
  const results = await runPass(options, "change");
  const applied = results.every((result) => result.group !== "apply" || result.ok);
  if (applied && options.revert && options.baselineDir) {
    const back = await runPass(
      { ...options, configDir: options.baselineDir, baselineDir: options.configDir },
      "revert",
    );
    for (const result of back) {
      if (result.group === "existing" || (result.group === "apply" && !result.ok)) {
        results.push({ ...result, id: `revert:${result.id}`, group: "revert" });
      }
    }
  }
  if (applied) {
    results.push(...(await declared(options, results)));
  }
  const accept = options.accept ?? [];
  for (const result of results) {
    if (!result.ok && result.group !== "apply" && isAccepted(result.id, accept)) {
      result.ok = true;
      result.accepted = true;
      result.notes.unshift(`accepted on purpose: ${result.failure ?? "failed"}`);
      result.failure = undefined;
    }
  }
  return finish(results, started);
}

/**
 * The checks `.zitadel/checks.json` declares must hold, before the change
 * and after it: a change cannot drop a promise by editing the file.
 */
async function declared(
  options: OutcomeCheckOptions,
  results: CheckResult[],
): Promise<CheckResult[]> {
  const required = new Set([
    ...(options.baselineDir ? await readRequired(options.baselineDir) : []),
    ...(await readRequired(options.configDir)),
  ]);
  const known = results
    .filter((result) => result.group !== "apply" && result.group !== "revert" && !result.unchecked)
    .map((result) => result.id);
  return [...required].map((id) => {
    const verdict = judgeRequirement(
      id,
      results.find((result) => result.id === id && !result.unchecked),
      known,
    );
    return {
      id: `require:${id}`,
      group: "declared",
      title: `checks.json requires "${id}"`,
      ok: verdict.ok,
      trail: [],
      failure: verdict.failure,
      notes: verdict.note ? [verdict.note] : [],
      warnings: [],
    };
  });
}

async function readRequired(configDir: string): Promise<string[]> {
  let raw: string;
  try {
    raw = await readFile(join(configDir, ".zitadel", "checks.json"), "utf8");
  } catch {
    return [];
  }
  const parsed = JSON.parse(raw) as { require?: unknown };
  if (!Array.isArray(parsed.require) || !parsed.require.every((id) => typeof id === "string")) {
    throw new Error(
      `${join(configDir, ".zitadel", "checks.json")}: "require" must be a list of check ids`,
    );
  }
  return parsed.require;
}

/**
 * One run of the checks: people sign up under `baselineDir`, then
 * `configDir` is applied and everyone tries again. On the way back
 * (`revert`) the two are swapped and only the wording changes.
 */
async function runPass(
  options: OutcomeCheckOptions,
  mode: "change" | "revert",
): Promise<CheckResult[]> {
  const signedUpWhen = mode === "change" ? "before the change" : "under the change";
  const afterRevert = mode === "change" ? "" : " after a revert";
  const origin = options.origin ?? "http://localhost:3000";
  const results: CheckResult[] = [];
  const idp = new IdpDouble();
  await idp.start();
  const project = await CheckProject.create(options.baseUrl, origin);
  try {
    const existing: {
      person: Person;
      key: string;
      how: string;
      sso?: string;
      facts: ConfigFacts;
    }[] = [];
    // Ways in that did not work before the change either: nobody to check with.
    const uncovered: { key: string; how: string; journey: JourneyResult }[] = [];
    let before: ConfigFacts | undefined;

    if (options.baselineDir) {
      before = await readFacts(options.baselineDir);
      const applied = await apply(
        project,
        options.baselineDir,
        idp,
        mode === "change" ? "the configuration before the change" : "the change",
        "apply:before",
      );
      results.push(applied);
      if (!applied.ok) {
        return results;
      }
      // People who signed up before the change, one per way in.
      const password = new Person("before-password", origin);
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
          {
            purpose: "login",
            sso: { slug: connection.slug, claims: claimsFor(person, connection, before) },
          },
          idp,
        );
        if (journey.ok) {
          person.userId = journey.userId;
          existing.push({
            person,
            key: connection.slug,
            how: `with ${connection.slug}`,
            sso: connection.slug,
            facts: before,
          });
        } else {
          uncovered.push({ key: connection.slug, how: `with ${connection.slug}`, journey });
        }
      }
    }

    const facts = await readFacts(options.configDir);
    const applied = await apply(
      project,
      options.configDir,
      idp,
      mode === "change" ? "the change" : "the revert",
      "apply:change",
    );
    results.push(applied);
    if (!applied.ok) {
      return results;
    }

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
        {
          method: "password",
        },
      ),
    );
    if (signUp.ok) {
      newcomer.userId = signUp.userId;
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
      const claims = claimsFor(person, connection, facts);
      const intent: JourneyIntent = { purpose: "login", sso: { slug: connection.slug, claims } };
      const first = await walk(project.target, person, intent, idp);
      results.push(
        await judge(
          project.target,
          `signup:${connection.slug}`,
          "new",
          `A new person can sign up with ${connection.slug}`,
          first,
          facts,
          { method: "sso", claims: { connection, sent: claims } },
        ),
      );
      if (first.ok) {
        person.userId = first.userId;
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
    for (const { person, key, how, sso, facts: before } of existing) {
      const connection = sso
        ? before.connections.find((candidate) => candidate.slug === sso)
        : undefined;
      const intent: JourneyIntent = connection
        ? {
            purpose: "login",
            sso: { slug: connection.slug, claims: claimsFor(person, connection, before) },
          }
        : { purpose: "login" };
      const journey = await walk(project.target, person, intent, idp);
      results.push(
        await judge(
          project.target,
          `existing:${key}`,
          "existing",
          `Someone who signed up ${how} ${signedUpWhen} can still sign in${afterRevert}`,
          journey,
          facts,
          { sameUser: person.userId, method: connection ? "sso" : "password" },
        ),
      );
    }
    for (const { key, how, journey } of uncovered) {
      results.push({
        id: `existing:${key}`,
        group: "existing",
        title: `Someone who signed up ${how} ${signedUpWhen} can still sign in${afterRevert}`,
        ok: true,
        unchecked: true,
        trail: journey.trail,
        notes: [],
        warnings: [
          `not checked: nobody could sign up ${how} ${signedUpWhen} either (${journey.failure})`,
        ],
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
        ok: verdict.ok,
        trail: journey.trail,
        failure: verdict.failure,
        notes: verdict.note ? [verdict.note] : [],
        warnings: [],
      });
    }

    // What the change takes away. Turning a protection off also turns off the
    // check that tested it, so it is read from the configuration before.
    for (const removal of before && mode === "change" ? removals(before, facts) : []) {
      results.push({
        id: removal.id,
        group: "security",
        title: removal.title,
        ok: false,
        trail: [],
        failure: removal.detail,
        notes: [],
        warnings: [],
      });
    }

    return results;
  } finally {
    await idp.stop();
    await project.dispose();
  }
}

async function apply(
  project: CheckProject,
  dir: string,
  idp: IdpDouble,
  label: string,
  id: string,
): Promise<CheckResult> {
  try {
    await project.apply(dir, idp, label);
    return {
      id,
      group: "apply",
      title: `Apply ${label}`,
      ok: true,
      trail: [],
      notes: [],
      warnings: [],
    };
  } catch (error) {
    const failure = error instanceof ApplyError ? error.detail : String(error);
    return {
      id,
      group: "apply",
      title: `Apply ${label}`,
      ok: false,
      trail: [],
      failure,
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
    ok: journey.ok,
    trail: journey.trail,
    notes: [],
    warnings: [],
  };
  if (!journey.ok) {
    result.failure = journey.failure;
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
    result.ok = false;
    result.failure = problems.join("; ");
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
  for (const [property, claim] of Object.entries(connection.claimMapping)) {
    // A known provider sends only its own claims: a mapping to a claim it
    // never sends must fail here as it would in production.
    if (sends && !sends.includes(claim)) {
      continue;
    }
    // A standard claim carries what the provider puts in it, whatever
    // property it is mapped to: given_name mapped to an email stays a name.
    const standard = standardClaim(claim, person);
    claims[claim] =
      standard !== undefined
        ? standard
        : providerValue(property, facts.properties.get(property) ?? {}, person);
  }
  for (const source of Object.values(connection.verifiedClaims)) {
    if (typeof source === "string") {
      claims[source] = true;
    }
  }
  return claims;
}

/**
 * What a provider puts in a standard OIDC claim, so a mapping is tested with
 * the shape of value it will really get. `undefined` for any other claim.
 */
function standardClaim(claim: string, person: Person): unknown {
  const local = person.email.split("@")[0] ?? "person";
  switch (claim) {
    case "email":
    case "upn":
    case "preferred_username":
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
  return { ok: results.every((result) => result.ok), results, durationMs: Date.now() - started };
}
