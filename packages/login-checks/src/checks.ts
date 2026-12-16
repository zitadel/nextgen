import { readdir, readFile } from "node:fs/promises";
import { join } from "node:path";

import { apiBaseUrl } from "@zitadel/api/runtime/base-url";

import { fromBaseline, readJson } from "./configuration";
import type { DriverTarget, FlowField } from "./driver";
import {
  explainApply,
  explainFinding,
  explainFloor,
  explainNobodyBefore,
  explainNobodyToSeed,
  explainRemoval,
  explainRevertedConnection,
  explainStaleAccept,
  explainWalk,
  together,
  type Explanation,
  type Finding,
  type Places,
} from "./explain";
import { IdpDouble } from "./idp";
import { Person, walk, type JourneyIntent, type JourneyResult } from "./journey";
import {
  comparedWithBefore,
  deriveProfiles,
  signUpWithoutPassword,
  waysIn,
  type CredentialMethods,
  type FlowShape,
  type Profile,
} from "./profiles";
import {
  declaredPromises,
  describePromise,
  expectedRefusals,
  judgePromise,
  parsePromises,
  promisedProfiles,
  promisesInForce,
  refusedTitle,
  type DeclaredPromise,
  type LoginPromise,
  type Outcome,
} from "./promises";
import {
  factorTypes,
  acceptedBy,
  judgeClaim,
  judgeSkipAttempt,
  removals,
  runVerdict,
  type CheckStatus,
  type SessionFactor,
} from "./rules";
import { generate } from "./values";
import {
  ApplyError,
  CheckProject,
  readConnections,
  type ConnectionInfo,
  type Deploy,
} from "./workspace";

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
  /** How a configuration reaches the server: what `zitadel deploy` does, as the host runs it. */
  deploy: Deploy;
  /** Stops the run: every request in flight is given up, and the run throws the signal's reason. */
  signal?: AbortSignal;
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
  | "profiles"
  | "security"
  | "removed"
  | "declared"
  | "revert";

export interface CheckResult {
  /**
   * Stable name of the check, for `accept`: `signup:password`,
   * `signin:google`, `existing:password`, `profile:password+passkey`, `mfa`,
   * `connection-off:google`, `promise:no-self-registration`, …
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
  /**
   * What the reason means to someone who has to act on it, in a sentence or
   * two. Set on every check that did not pass, and kept when it is accepted.
   */
  explanation?: string;
  /**
   * What to change in `.zitadel/` so that the check passes, where the
   * checks know. Never set on a check that passed or was accepted.
   */
  suggestedFix?: string;
  /** Extra facts on a pass, such as which claims landed. */
  notes: string[];
  /** Passed, but something a person would trip over later. */
  warnings: string[];
  /**
   * What the walk behind the check came to on its own, before `accept` and
   * before any comparison with the configuration before the change. Set on
   * the checks that walk a person through the login.
   */
  outcome?: Outcome;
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
  /** The credentials a user can come to hold under this configuration. */
  methods: CredentialMethods;
  /** The `objectType` of the schema people sign in with. */
  userType?: string;
  /** The property people identify themselves with. */
  identifier?: string;
  /** The shortest password the policy allows, when it sets one. */
  passwordMinLength?: number;
  /** Where its steps, connections and schema are defined, for a fix to name. */
  places: Places;
}

interface SchemaProperty {
  type?: string;
  format?: string;
  enum?: unknown[];
  const?: unknown;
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
  // Read both configurations first: a file that cannot be read fails the run
  // before a project is made for it or anything is walked.
  const promisedBefore = options.baselineDir
    ? await fromBaseline(readPromises(options.baselineDir))
    : undefined;
  const promisedNow = await readPromises(options.configDir);
  const promises = declaredPromises(promisedBefore, promisedNow);
  const revert = options.revert === true && options.baselineDir !== undefined;
  const before = options.baselineDir
    ? await fromBaseline(readFacts(options.baselineDir))
    : undefined;
  const facts = await readFacts(options.configDir);
  const results = await walkAll(
    options,
    { before, facts },
    revert,
    promisedProfiles(promises.map(({ promise }) => promise)),
  );
  // A cancelled run has no results: every walk after the cancel failed on it.
  options.signal?.throwIfAborted();
  if (results.every((result) => result.group !== "apply" || result.status === "passed")) {
    expectRefusals(results, promisesInForce(promisedBefore, promisedNow));
    results.push(...declared(promises, results, revert, facts.places));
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
      // Whoever accepts it means it: what it is stays said, a fix is not asked for.
      delete result.suggestedFix;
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
      ...explainStaleAccept(id),
      notes: [],
      warnings: [],
    });
  }
  for (const result of results) {
    // A check that passed has nothing to explain, whatever its walk came to
    // before a promise or the comparison with before turned it into a pass.
    if (result.status === "passed") {
      delete result.explanation;
      delete result.suggestedFix;
    }
  }
  return finish(results, started);
}

/**
 * A promise in force that says someone must be refused turns the check that
 * was derived to show they get in around: refused is then what it passes
 * on. When they get in after all, the check stands as derived, and the
 * promise fails.
 */
function expectRefusals(results: CheckResult[], inForce: LoginPromise[]): void {
  const expected = expectedRefusals(inForce, results);
  // Where sign-up is promised closed, nobody signed up before the change
  // either, and that leaves no one missing: returning users are the profiles.
  for (const [index, result] of [...results.entries()].reverse()) {
    const [, way] = /^existing:(.+)$/.exec(result.id) ?? [];
    if (way && !result.outcome && expected.has(`signup:${way}`)) {
      results.splice(index, 1);
    }
  }
  for (const result of results) {
    const name = expected.get(result.id);
    const outcome = result.outcome;
    if (!name || !outcome || outcome.signedIn || outcome.stopped === "broken") {
      continue;
    }
    result.title = refusedTitle(result.id, name) ?? result.title;
    result.status = "passed";
    result.reason = undefined;
    result.notes = [`refused: ${outcome.problems.join("; ") || "no reason given"}`];
    result.warnings = [];
  }
}

/**
 * The promises `.zitadel/checks.json` makes, each as a check of its own,
 * read against what the walks came to.
 */
function declared(
  promises: DeclaredPromise[],
  results: CheckResult[],
  revert: boolean,
  places: Places,
): CheckResult[] {
  return promises.map(({ id, promise, origin }) => {
    const verdict = judgePromise({ promise, results, revert, places });
    const passed = verdict.status === "passed";
    return {
      id,
      group: "declared",
      title: `Promised (${promise.name}): ${describePromise(promise)}`,
      status: verdict.status,
      trail: [],
      reason: verdict.reason,
      ...(verdict.explanation ? { explanation: verdict.explanation } : {}),
      ...(verdict.suggestedFix ? { suggestedFix: verdict.suggestedFix } : {}),
      // Where a promise that is not in the change's file comes from: beside
      // the pass, or beside the reason it is not one.
      notes: passed ? [verdict.note, origin].filter((note) => note !== undefined) : [],
      warnings: passed || !origin ? [] : [origin],
    };
  });
}

async function readPromises(configDir: string): Promise<LoginPromise[]> {
  const file = ".zitadel/checks.json";
  let raw: string;
  try {
    raw = await readFile(join(configDir, file), "utf8");
  } catch {
    return [];
  }
  return parsePromises(raw, file);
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

/** A profile, and the people made through the API to hold what it says. */
interface ProfileSubject {
  profile: Profile;
  /** The one who signs in under the change; nothing has touched them until then. */
  person?: Person;
  /** How another person who holds the same fared before the change. */
  before?: JourneyResult;
  /** Why they could not be made. */
  failure?: string;
}

/**
 * Every walk, on one throwaway project: people sign up under the baseline,
 * the change is applied and everyone tries, and with `revert` the baseline
 * is applied again and everyone who has an account tries once more.
 */
async function walkAll(
  options: OutcomeCheckOptions,
  { before, facts }: { before: ConfigFacts | undefined; facts: ConfigFacts },
  revert: boolean,
  namedProfiles: string[],
): Promise<CheckResult[]> {
  const origin = options.origin ?? "http://localhost:3000";
  const results: CheckResult[] = [];
  const idp = new IdpDouble();
  await idp.start();
  const project = await CheckProject.create(options.baseUrl, origin, {
    deploy: options.deploy,
    signal: options.signal,
  }).catch(async (error: unknown) => {
    await idp.stop();
    throw error;
  });
  try {
    const existing: Member[] = [];
    // Ways in that did not work before the change either: nobody to check with.
    const uncovered: { key: string; how: string; journey: JourneyResult }[] = [];
    let subjects: ProfileSubject[] = [];

    if (options.baselineDir && before) {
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
      // Returning users by what they hold, whatever sign-up gives today. They
      // are made before the change, as the people they stand for were; one of
      // each kind tries the configuration before the change, another is kept
      // untouched for the change.
      subjects = await seedProfiles(project, idp, before, origin, {
        tryBefore: true,
        named: namedProfiles,
      });
    }

    const applied = await apply(project, options.configDir, idp, "the change", "apply:change");
    results.push(applied);
    if (applied.status !== "passed") {
      return results;
    }
    if (!before) {
      // Nothing to make them under before the change: they hold what this
      // configuration lets a user hold.
      subjects = await seedProfiles(project, idp, facts, origin, {
        tryBefore: false,
        named: namedProfiles,
      });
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
        { ways: ["password"] },
      ),
    );
    if (signUp.ok) {
      newcomer.userId = signUp.userId;
      newcomers.push({ person: newcomer, key: "password", how: "with a password", facts });
      const again = await walk(project.target, newcomer, { purpose: "login" }, idp);
      results.push(
        await judge(project.target, "signin:password", "new", "…and sign in again", again, facts, {
          sameUser: newcomer.userId,
          ways: waysIn(newcomer.holds()),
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
          {
            ways: ["sso"],
            provider: { connection, sent: intent.sso?.claims ?? {} },
            claims: true,
          },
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
            {
              sameUser: person.userId,
              ways: ["sso"],
              provider: { connection, sent: intent.sso?.claims ?? {} },
            },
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
        ...explainNobodyBefore(how, journey.failure),
        notes: [],
        warnings: [],
      });
    }

    // Returning users by what they hold.
    for (const subject of subjects) {
      results.push(await profileCheck(project.target, idp, subject, facts, before !== undefined));
    }

    if (facts.mfa) {
      results.push(await floorCheck(project, idp, facts, origin));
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
        ...explainRemoval(removal),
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
          wayBack(
            await signInAgain(project.target, idp, member, before, {
              id: `revert:existing:${member.key}`,
              group: "revert",
              title: `Someone who signed up ${member.how} before the change still gets in after a revert`,
            }),
          ),
        );
      }
      for (const subject of subjects) {
        const { profile, person } = subject;
        if (person) {
          const journey = await walk(project.target, person, { purpose: "login" }, idp);
          const result = await judge(
            project.target,
            `revert:profile:${profile.key}`,
            "revert",
            `Someone who holds ${profile.phrase} still gets in after a revert`,
            journey,
            before,
            { sameUser: person.userId, ways: waysIn(person.holds()) },
          );
          results.push(
            wayBack(againstBefore(result, subject, "is locked out after a revert, as before")),
          );
        }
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
          explain(result, explainRevertedConnection(member.connection.slug));
        }
        results.push(wayBack(result));
      }
    }

    return results;
  } finally {
    await idp.stop();
    await project.dispose();
  }
}

/**
 * The floor: with MFA on, nobody gets a session on one factor. Someone new
 * takes the skip link while signing up. Where sign-up does not get that far,
 * as in a project that has closed it, someone who holds only a password
 * takes it at sign-in instead.
 */
async function floorCheck(
  project: CheckProject,
  idp: IdpDouble,
  facts: ConfigFacts,
  origin: string,
): Promise<CheckResult> {
  let journey = await walk(
    project.target,
    new Person("skips-mfa", origin),
    { purpose: "register", skipSecondFactor: true },
    idp,
  );
  let verdict = judgeSkipAttempt(journey);
  const notes: string[] = [];
  if (verdict.status === "unverified" && !journey.skippedAt && facts.userType) {
    const returning = new Person("skips-mfa-at-sign-in", origin);
    try {
      await project.seed(
        returning,
        { password: true, passkey: false },
        {
          userType: facts.userType,
          attributes: attributesFor(returning, facts),
          passwordMinLength: facts.passwordMinLength,
        },
      );
      const attempt = await walk(
        project.target,
        returning,
        { purpose: "login", skipSecondFactor: true },
        idp,
      );
      const second = judgeSkipAttempt(attempt);
      if (second.status !== "unverified" || attempt.skippedAt) {
        notes.push(
          `sign-up did not get as far as a second factor (${journey.failure ?? "no reason given"}), so someone who holds only a password tried at sign-in`,
        );
        journey = attempt;
        verdict = second;
      }
    } catch {
      // Nobody to try with at sign-in either: what sign-up showed stands.
    }
  }
  return {
    id: "mfa",
    group: "security",
    title: "Nobody gets in on one factor when MFA is on (tries the skip link)",
    status: verdict.status,
    trail: journey.trail,
    reason: verdict.reason,
    ...(verdict.status === "passed"
      ? {}
      : explainFloor({
          status: verdict.status,
          methods: methodsOf(journey.factors),
          skippedAt: journey.skippedAt,
          failure: journey.failure,
          places: facts.places,
        })),
    notes: [...(verdict.note ? [verdict.note] : []), ...notes],
    warnings: [],
  };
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
    // Whatever they hold by now is theirs to get in with: someone who made a
    // passkey at sign-up may use it where a step offers that first.
    ways: member.connection ? ["sso"] : waysIn(member.person.holds()),
    ...(member.connection
      ? { provider: { connection: member.connection, sent: intent.sso?.claims ?? {} } }
      : {}),
  });
}

/**
 * Make the people each profile stands for, through the API, under the
 * configuration just applied. A profile whose person cannot be made is kept,
 * with the reason, so its check says it was not verified.
 */
async function seedProfiles(
  project: CheckProject,
  idp: IdpDouble,
  facts: ConfigFacts,
  origin: string,
  options: { tryBefore: boolean; named: string[] },
): Promise<ProfileSubject[]> {
  const subjects: ProfileSubject[] = [];
  for (const profile of deriveProfiles(facts.methods, options.named)) {
    const subject: ProfileSubject = { profile };
    subjects.push(subject);
    const make = async (label: string): Promise<Person> => {
      const person = new Person(`${label}-${profile.key.replace("+", "-")}`, origin);
      if (!facts.userType) {
        throw new Error("no schema under .zitadel/schemas declares x-auth-methods");
      }
      await project.seed(person, profile.holds, {
        userType: facts.userType,
        attributes: attributesFor(person, facts),
        passwordMinLength: facts.passwordMinLength,
      });
      return person;
    };
    try {
      if (options.tryBefore) {
        const earlier = await make("held");
        subject.before = await walk(project.target, earlier, { purpose: "login" }, idp);
      }
      subject.person = await make("holds");
    } catch (error) {
      subject.failure = error instanceof Error ? error.message : String(error);
    }
  }
  return subjects;
}

/** Someone who holds what a profile says signs in under the change. */
async function profileCheck(
  target: DriverTarget,
  idp: IdpDouble,
  subject: ProfileSubject,
  facts: ConfigFacts,
  baseline: boolean,
): Promise<CheckResult> {
  const { profile, person } = subject;
  const id = `profile:${profile.key}`;
  const title = `Someone who holds ${profile.phrase} can ${baseline ? "still " : ""}sign in`;
  if (!person) {
    return {
      id,
      group: "profiles",
      title,
      status: "unverified",
      trail: [],
      reason: `could not make someone who holds ${profile.phrase} through the API (${subject.failure ?? "no reason given"}), so there is no one to try it with`,
      ...explainNobodyToSeed(profile.phrase, subject.failure),
      notes: [],
      warnings: [],
    };
  }
  const journey = await walk(target, person, { purpose: "login" }, idp);
  const result = await judge(target, id, "profiles", title, journey, facts, {
    sameUser: person.userId,
    ways: waysIn(profile.holds),
  });
  return againstBefore(result, subject, `is locked out, as before the change`);
}

/** Read a profile's result against how the same kind of person fared before the change. */
function againstBefore(
  result: CheckResult,
  subject: ProfileSubject,
  lockedOut: string,
): CheckResult {
  const compared = comparedWithBefore(result, subject.before);
  result.status = compared.status;
  result.reason = compared.reason;
  if (compared.note) {
    result.notes.push(compared.note);
  }
  if (compared.warning) {
    result.warnings.push(compared.warning);
  }
  if (compared.lockedOutBefore) {
    result.title = `Someone who holds ${subject.profile.phrase} ${lockedOut}`;
  }
  return result;
}

/**
 * The properties a user made through the API gets: the identifier and what
 * the schema requires, each valid for its definition. The person keeps them,
 * so a step that asks for one later gets the same answer.
 */
function attributesFor(person: Person, facts: ConfigFacts): Record<string, unknown> {
  const names = new Set(facts.required);
  if (facts.identifier) {
    names.add(facts.identifier);
  }
  const attributes: Record<string, unknown> = {};
  for (const name of names) {
    const definition = facts.properties.get(name) ?? {};
    attributes[name] = person.valueFor({
      name,
      type:
        definition.format === "email"
          ? "email"
          : definition.type === "boolean"
            ? "checkbox"
            : definition.type === "number" || definition.type === "integer"
              ? "number"
              : "text",
      validation: {
        format: definition.format,
        enum: definition.enum,
        const: definition.const,
        min_length: definition.minLength,
        max_length: definition.maxLength,
      },
    });
  }
  return attributes;
}

async function apply(
  project: CheckProject,
  dir: string,
  idp: IdpDouble,
  label: string,
  id: "apply:before" | "apply:change" | "apply:revert",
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
      warnings: warnings.map((warning) => `on deploy: ${warning}`),
    };
  } catch (error) {
    const failure = error instanceof ApplyError ? error.detail : String(error);
    const fix = error instanceof ApplyError ? error.fix : undefined;
    return {
      id,
      group: "apply",
      title: `Apply ${label}`,
      status: "failed",
      trail: [],
      reason: failure,
      ...explainApply(PHASES[id], failure, fix),
      notes: [],
      warnings: [],
    };
  }
}

const PHASES = {
  "apply:before": "before",
  "apply:change": "change",
  "apply:revert": "revert",
} as const;

/** Put an explanation on a check, in place of any it had. */
function explain(result: CheckResult, explanation: Explanation | undefined): void {
  if (!explanation) {
    return;
  }
  result.explanation = explanation.explanation;
  if (explanation.suggestedFix) {
    result.suggestedFix = explanation.suggestedFix;
  } else {
    delete result.suggestedFix;
  }
}

/**
 * A check of the way back is judged against the configuration before the
 * change, which is history: what it would take to fix names files nobody can
 * edit any more. So its explanation stands, and it suggests no fix.
 */
function wayBack(result: CheckResult): CheckResult {
  delete result.suggestedFix;
  return result;
}

interface Expectations {
  sameUser?: string;
  /** The ways this person has of getting in; the session must hold one of them. */
  ways?: string[];
  /** The connection they came to sign in with, and the claims it sends for them. */
  provider?: { connection: ConnectionInfo; sent: Record<string, unknown> };
  /** Also check that every claim the connection maps landed: what a sign-up shows. */
  claims?: boolean;
}

const WAY_NAMES: Record<string, string> = {
  password: "a password",
  passkey: "a passkey",
  sso: "their provider",
};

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
  const methods = methodsOf(journey.factors);
  const outcome: Outcome = {
    signedIn: journey.signedIn,
    ...(journey.stopped ? { stopped: journey.stopped } : {}),
    problems: [],
    methods,
    factorTypes: factorTypes(journey.factors),
    enrolled: journey.enrolled,
    asked: Object.fromEntries(journey.asked),
    fromProvider: [],
    ...(journey.stuck ? { stuck: journey.stuck } : {}),
  };
  const result: CheckResult = {
    id,
    group,
    title,
    status: journey.ok ? "passed" : "failed",
    trail: journey.trail,
    notes: [],
    warnings: [],
    outcome,
  };
  const { places } = facts;
  const connection = expect.provider?.connection;
  if (!journey.ok) {
    result.reason = journey.failure;
    outcome.problems.push(journey.failure ?? "no reason given");
    explain(
      result,
      explainWalk({
        stopped: journey.stopped ?? "broken",
        failure: journey.failure ?? "no reason given",
        signedIn: journey.signedIn,
        closed: journey.closed,
        stuck: journey.stuck,
        ...(connection
          ? {
              provider: {
                slug: connection.slug,
                configured: facts.connections.some(({ slug }) => slug === connection.slug),
                supplies: Object.entries(connection.claimMapping)
                  .filter(([, claim]) => expect.provider?.sent[claim] !== undefined)
                  .map(([property]) => property),
              },
            }
          : {}),
        required: [...facts.required],
        places,
      }),
    );
    return result;
  }
  const { problems } = outcome;
  const findings: Finding[] = [];
  const found = (problem: string, finding: Finding): void => {
    problems.push(problem);
    findings.push(finding);
  };
  if (expect.sameUser && journey.userId !== expect.sameUser) {
    found(
      `signed in as ${journey.userId}, not as the account made at sign-up (${expect.sameUser})`,
      { kind: "other_account" },
    );
  }
  if (expect.ways && !expect.ways.some((way) => methods.includes(way))) {
    found(
      `meant to get in with ${expect.ways.map((way) => WAY_NAMES[way] ?? way).join(" or ")}, but the session holds ${methods.join(" + ") || "no factor"}`,
      { kind: "other_way", meant: expect.ways, methods },
    );
  }
  if (facts.mfa && factorTypes(journey.factors) < 2) {
    found(`MFA is on, but the session holds only ${methods.join(" + ")}`, {
      kind: "one_factor",
      methods,
    });
  }
  const attributes = journey.userId ? await readAttributes(target, journey.userId) : {};
  for (const name of facts.required) {
    if (attributes[name] === undefined || attributes[name] === "") {
      const message = `the user has no "${name}", which the schema now requires`;
      // Someone from before the change got in; that no step asks them for
      // the new property is worth knowing, not a lockout.
      if (group === "existing" || group === "profiles") {
        result.warnings.push(`${message}, and no step of the sign-in asks for it`);
      } else {
        found(message, {
          kind: "missing_property",
          property: name,
          ...(connection ? { provider: connection.slug } : {}),
        });
      }
    }
  }
  if (expect.claims && expect.provider && connection) {
    const { sent } = expect.provider;
    const providerName = connection.template ?? connection.slug;
    for (const [property, claim] of Object.entries(connection.claimMapping)) {
      const askedOn = journey.asked.get(property);
      const verdict = judgeClaim({
        property,
        claim,
        provider: providerName,
        sent: sent[claim],
        stored: attributes[property],
        askedOn,
      });
      if (verdict.ok) {
        result.notes.push(verdict.line);
      } else {
        found(verdict.line, {
          kind: "claim",
          property,
          claim,
          provider: connection.slug,
          providerName,
          ...whyNotLanded(claim, connection, sent[claim] !== undefined),
          ...(askedOn ? { askedOn } : {}),
          filled: attributes[property] !== undefined && attributes[property] !== "",
        });
      }
      if (verdict.ok && !journey.asked.has(property)) {
        outcome.fromProvider.push(property);
      }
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
    explain(result, together(findings.map((finding) => explainFinding(finding, places))));
  } else {
    result.notes.unshift(`signed in with ${methods.join(" + ")}`);
    // What a returning user had to add to their account to get in.
    if (group === "existing" || group === "profiles") {
      for (const credential of journey.enrolled) {
        result.notes.push(
          credential === "passkey"
            ? "created a passkey on the way in"
            : "chose a password on the way in",
        );
      }
    }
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
 * Why a mapped claim did not land in its property: the provider sent it and
 * the user holds something else, the connection does not ask for the scope
 * that brings it, or the provider does not send it at all.
 */
function whyNotLanded(
  claim: string,
  connection: ConnectionInfo,
  wasSent: boolean,
): Pick<Extract<Finding, { kind: "claim" }>, "why" | "scope" | "sends"> {
  if (wasSent) {
    return { why: "differs" };
  }
  const sends = connection.template ? PROVIDER_CLAIMS[connection.template] : undefined;
  const scope = SCOPE_OF[claim];
  if (scope && sends?.includes(claim) && !scopeAllows(claim, connection.scopes)) {
    return { why: "scope", scope };
  }
  return { why: "never", ...(sends ? { sends: sends.filter((name) => name !== "sub") } : {}) };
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
  const enabled = { password: false, passkey: false };
  let userType: string | undefined;
  let identifier: string | undefined;
  let schemaFile: string | undefined;
  for (const { file, content: schema } of await readJsonFiles<{
    properties?: Record<string, SchemaProperty>;
    required?: string[];
    objectType?: string;
    "x-identifier"?: string;
    "x-auth-methods"?: Record<string, { enabled?: boolean } | undefined>;
  }>(configDir, "schemas")) {
    for (const [name, definition] of Object.entries(schema.properties ?? {})) {
      properties.set(name, definition);
    }
    for (const name of schema.required ?? []) {
      required.add(name);
    }
    const methods = schema["x-auth-methods"];
    if (methods) {
      schemaFile ??= file;
      userType ??= schema.objectType;
      identifier ??= schema["x-identifier"];
      enabled.password ||= methods.password?.enabled === true;
      enabled.passkey ||= methods.passkey?.enabled === true;
    }
  }
  // A passkey is something a user can come to hold only where a step lets
  // them create one; the default schema enables passkeys for every project.
  const flowFiles = await readJsonFiles<FlowShape>(configDir, "flows");
  const flows = flowFiles.map(({ content }) => content);
  const createsPasskeys = flows.some((flow) =>
    (flow.steps ?? []).some((step) =>
      (step.actions ?? []).some((action) => action.kind === "passkey_register"),
    ),
  );
  const stepFiles = new Map<string, string>();
  for (const { file, content } of flowFiles) {
    for (const step of content.steps ?? []) {
      if (step.name !== undefined && !stepFiles.has(step.name)) {
        stepFiles.set(step.name, file);
      }
    }
  }
  const connections = await readConnections(configDir);
  const policy = async <T>(name: string): Promise<T | undefined> => {
    try {
      const file = join(configDir, ".zitadel", "policies", `${name}.json`);
      return (JSON.parse(await readFile(file, "utf8")) as { config?: T }).config;
    } catch {
      return undefined;
    }
  };
  const authentication = await policy<{ mfa_enabled?: boolean }>("authentication");
  const password = await policy<{ min_length?: number }>("password");
  return {
    properties,
    required,
    connections,
    mfa: authentication?.mfa_enabled === true,
    methods: {
      password: enabled.password,
      passkey: enabled.passkey && createsPasskeys,
      passkeyAlone: !enabled.password || flows.some(signUpWithoutPassword),
    },
    userType,
    identifier,
    passwordMinLength: password?.min_length,
    places: {
      flows: stepFiles,
      connections: new Map(connections.map(({ slug, file }) => [slug, file])),
      ...(schemaFile ? { schema: schemaFile } : {}),
    },
  };
}

/**
 * Every `.json` file of a folder under `.zitadel/`, parsed, with its path
 * from the folder that holds `.zitadel/`; none when the folder is missing.
 */
async function readJsonFiles<T>(
  configDir: string,
  folder: string,
): Promise<{ file: string; content: T }[]> {
  const dir = join(configDir, ".zitadel", folder);
  const files = (await readdir(dir).catch(() => [] as string[]))
    .filter((name) => name.endsWith(".json"))
    .sort();
  return Promise.all(
    files.map(async (name) => {
      const file = `.zitadel/${folder}/${name}`;
      return { file, content: await readJson<T>(configDir, file) };
    }),
  );
}

async function readAttributes(
  target: DriverTarget,
  userId: string,
): Promise<Record<string, unknown>> {
  const response = await fetch(
    `${apiBaseUrl(target.baseUrl)}/projects/${encodeURIComponent(target.projectId)}/users/${encodeURIComponent(userId)}`,
    {
      headers: { authorization: `Bearer ${target.projectSecret}` },
      signal: target.signal,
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
