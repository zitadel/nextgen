import { readdir, readFile } from "node:fs/promises";
import { join } from "node:path";

import { apiBaseUrl } from "@zitadel/api/runtime/base-url";

import type { DriverTarget, FlowField } from "./driver";
import { IdpDouble } from "./idp";
import { Person, walk, type JourneyIntent, type JourneyResult } from "./journey";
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
}

export type CheckGroup = "apply" | "new" | "existing" | "security";

export interface CheckResult {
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
  const origin = options.origin ?? "http://localhost:3000";
  const results: CheckResult[] = [];
  const idp = new IdpDouble();
  await idp.start();
  const project = await CheckProject.create(options.baseUrl, origin);
  try {
    const existing: { person: Person; how: string; sso?: string; facts: ConfigFacts }[] = [];

    if (options.baselineDir) {
      const before = await readFacts(options.baselineDir);
      const applied = await apply(
        project,
        options.baselineDir,
        idp,
        "the configuration before the change",
      );
      results.push(applied);
      if (!applied.ok) {
        return finish(results, started);
      }
      // People who signed up before the change, one per way in.
      const password = new Person("before-password", origin);
      const signedUp = await walk(project.target, password, { purpose: "register" }, idp);
      if (signedUp.ok) {
        password.userId = signedUp.userId;
        existing.push({ person: password, how: "with a password", facts: before });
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
            how: `with ${connection.slug}`,
            sso: connection.slug,
            facts: before,
          });
        }
      }
    }

    const facts = await readFacts(options.configDir);
    const applied = await apply(project, options.configDir, idp, "the change");
    results.push(applied);
    if (!applied.ok) {
      return finish(results, started);
    }

    // New people, with a password.
    const newcomer = new Person("new-password", origin);
    const signUp = await walk(project.target, newcomer, { purpose: "register" }, idp);
    results.push(
      await judge(project.target, "new", "A new person can sign up with a password", signUp, facts),
    );
    if (signUp.ok) {
      newcomer.userId = signUp.userId;
      const again = await walk(project.target, newcomer, { purpose: "login" }, idp);
      results.push(
        await judge(project.target, "new", "…and sign in again", again, facts, {
          sameUser: newcomer.userId,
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
          "new",
          `A new person can sign up with ${connection.slug}`,
          first,
          facts,
          {
            claims: { connection, sent: claims },
          },
        ),
      );
      if (first.ok) {
        person.userId = first.userId;
        const again = await walk(project.target, person, intent, idp);
        results.push(
          await judge(
            project.target,
            "new",
            `…and sign in again with ${connection.slug}`,
            again,
            facts,
            {
              sameUser: person.userId,
            },
          ),
        );
      }
    }

    // People who were there before the change.
    for (const { person, how, sso, facts: before } of existing) {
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
          "existing",
          `Someone who signed up ${how} before the change can still sign in`,
          journey,
          facts,
          { sameUser: person.userId },
        ),
      );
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
      const single = journey.ok && secondFactors(journey.factors) < 2;
      results.push({
        group: "security",
        title: "Nobody gets in on one factor when MFA is on (tries the skip link)",
        ok: !single,
        trail: journey.trail,
        failure: single ? `signed in with only ${journey.factors.join(", ")}` : undefined,
        notes: journey.ok
          ? [`signed in with ${journey.factors.join(" + ")}`]
          : ["refused, as it should be"],
        warnings: [],
      });
    }

    return finish(results, started);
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
): Promise<CheckResult> {
  try {
    await project.apply(dir, idp, label);
    return {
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
  claims?: { connection: ConnectionInfo; sent: Record<string, unknown> };
}

/**
 * Turn a walk into a verdict: signed in, as the right user, with enough
 * factors, with every required property filled and every provider claim
 * stored where the mapping says.
 */
async function judge(
  target: DriverTarget,
  group: CheckGroup,
  title: string,
  journey: JourneyResult,
  facts: ConfigFacts,
  expect: Expectations = {},
): Promise<CheckResult> {
  const result: CheckResult = {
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
  if (facts.mfa && secondFactors(journey.factors) < 2) {
    problems.push(`MFA is on, but the session holds only ${journey.factors.join(", ")}`);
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
      const stored = attributes[property];
      const expected = sent[claim];
      if (JSON.stringify(stored) === JSON.stringify(expected)) {
        result.notes.push(`${property} ← claim ${claim} ✓`);
        continue;
      }
      const askedOn = journey.asked.get(property);
      const source =
        expected === undefined
          ? `the "${claim}" claim, which ${connection.template ?? connection.slug} does not send`
          : `the "${claim}" claim (${JSON.stringify(expected)})`;
      problems.push(
        `"${property}" should come from ${source}, but the user holds ${JSON.stringify(stored)}` +
          (askedOn ? `; the person had to type it on step "${askedOn}"` : ""),
      );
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
    result.notes.unshift(
      `signed in with ${journey.factors.filter((f) => f !== "identifier").join(" + ")}`,
    );
  }
  return result;
}

function secondFactors(factors: string[]): number {
  return new Set(factors.filter((factor) => factor !== "identifier")).size;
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
    const definition = facts.properties.get(property) ?? {};
    claims[claim] = providerValue(property, definition, person);
  }
  for (const source of Object.values(connection.verifiedClaims)) {
    if (typeof source === "string") {
      claims[source] = true;
    }
  }
  return claims;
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
    `${apiBaseUrl(target.baseUrl)}/users/${encodeURIComponent(userId)}`,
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
