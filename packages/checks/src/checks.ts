import { createZitadelApi, ZitadelClient } from "@zitadel/api/client";
import { apiBaseUrl } from "@zitadel/api/runtime/base-url";

import {
  APPLIED,
  applyName,
  existingName,
  floorName,
  profileName,
  promiseName,
  revertExistingName,
  revertNewName,
  revertProfileName,
  signInAgainName,
  signUpName,
  someone,
  type ApplyId,
  type CheckGroup,
  type CheckName,
} from "./catalog";
import {
  factsFor,
  fromBaseline,
  readConfigFacts,
  type ConfigFacts,
  type ConnectionInfo,
  type SchemaProperty,
} from "./configuration";
import {
  explainApply,
  explainFinding,
  explainFloor,
  explainNobodyBefore,
  explainNobodyToSeed,
  explainRemoval,
  explainRemovedPromise,
  explainRevertedConnection,
  explainStaleAccept,
  explainWalk,
  screenOf,
  together,
  type Explanation,
  type Finding,
  type Places,
} from "./explain";
import { freePort } from "./app/server";
import { IdpDouble } from "./idp";
import {
  Person,
  type CheckTarget,
  type Credential,
  type JourneyIntent,
  type JourneyResult,
  type OpenLogin,
  type Walk,
} from "./login";
import { chooseLogin, loginOf, type ChosenLogin, type LoginKind } from "./logins";
import { comparedWithBefore, holders, waysIn, type Holder } from "./profiles";
import {
  addedHolders,
  declaredPromises,
  expectedRefusals,
  isPromised,
  judgePromise,
  promisedProfiles,
  promisesInForce,
  readPromises,
  refusalHolds,
  refusedTitle,
  signedUpWith,
  signUpTries,
  type CheckPromise,
  type DeclaredPromise,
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
import {
  attributesOf,
  fieldFor,
  generate,
  lengthFor,
  valueAt,
  type LengthBounds,
  type PersonaOptions,
} from "./values";
import { howOf, wayThrough } from "./ways";
import { ApplyError, CheckProject, type Apply } from "./workspace";

export interface CheckOptions {
  /** The folder holding the `.zitadel/` to check: the change. */
  configDir: string;
  /**
   * The folder holding the `.zitadel/` as it was before the change. People
   * sign up under it first, so the checks can tell whether they still get in.
   */
  baselineDir?: string;
  /** The instance to check on: a local `zitadel start` or an isolated project's server. */
  baseUrl: string;
  /** How a configuration reaches the server, as the host runs it. */
  apply: Apply;
  /** Stops the run: every request in flight is given up, and the run throws the signal's reason. */
  signal?: AbortSignal;
  /**
   * Walks this login and not the one the configuration has. Settings that let
   * people in through the stored flow and not through the sign-in calls, or
   * the other way round, show up when the same change is checked with both.
   */
  login?: "flow" | "calls";
  /**
   * The app origin the sign-ins come from. An app the checks start has to
   * listen on its port; without one they pick a free port for it.
   */
  origin?: string;
  /**
   * Checks the change means not to pass, by id: a removed protection
   * (`mfa-off`), a removed connection (`connection-off:google`) or user
   * schema (`schema-off:partner-user`), or any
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

export type { CheckGroup };

export interface CheckResult {
  /**
   * Stable name of the check, for `accept`: `signup:password`,
   * `signin:google`, `existing:password`, `profile:password+passkey`,
   * `profile:partner-user:password`, `mfa`, `connection-off:google`,
   * `promise:no-self-registration`, …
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

export interface CheckReport {
  /**
   * `passed` only when every check passed or was accepted by name. `failed`
   * when at least one failed. `unverified` when none failed and at least one
   * could not be verified: nothing is known to be broken, and nothing shows
   * that it is not.
   */
  verdict: ReturnType<typeof runVerdict>;
  /**
   * Which login people were walked through: the stored flow, the sign-in calls
   * an app's server makes, or the pages of the app that `checks.json` names.
   */
  login: LoginKind;
  /** How many checks came to each status. */
  counts: Record<CheckStatus, number>;
  results: CheckResult[];
  /** The checks accepted by name: what a `passed` verdict cost. */
  accepted: string[];
  durationMs: number;
}

/**
 * Check a change to a project's configuration by its outcomes: can people
 * sign up, sign in, use their provider and their second factor, and can the
 * people who signed up before the change still get in. The checks are derived
 * from the configuration, so nobody writes them; each one walks the login on a
 * throwaway project: the stored flow over the Flow API, the sign-in calls
 * where there is no flow, or, where `checks.json` names an app that draws its
 * own, the app's pages in a browser.
 */
export async function runChecks(options: CheckOptions): Promise<CheckReport> {
  const started = Date.now();
  // Read both configurations first: a file that cannot be read fails the run
  // before a project is made for it or anything is walked.
  const promisedBefore = options.baselineDir
    ? await fromBaseline(readPromises(options.baselineDir))
    : undefined;
  const promisedNow = await readPromises(options.configDir);
  const promises = declaredPromises(promisedBefore, promisedNow);
  const revert = options.revert === true && options.baselineDir !== undefined;
  // The login as it is now stands for before the change too: what changes is
  // the configuration it runs against.
  const login = await chooseLogin(options);
  const before = options.baselineDir
    ? await fromBaseline(readConfigFacts(options.baselineDir, login))
    : undefined;
  const facts = await readConfigFacts(options.configDir, login, before);
  const declaredNow = promises.map(({ promise }) => promise);
  const results = await walkAll(options, login, { before, facts }, revert, declaredNow);
  // A cancelled run has no results: every walk after the cancel failed on it.
  options.signal?.throwIfAborted();
  if (results.every((result) => result.group !== "apply" || result.status === "passed")) {
    expectRefusals(results, [
      ...promisesInForce(promisedBefore, promisedNow),
      ...signUpTries(facts, before, declaredNow).probes,
    ]);
    results.push(...declared(promises, results, revert, facts.places));
  }

  const accept = options.accept ?? [];
  const removed = before ? removals(before, facts) : [];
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
  return finish(results, login.kind, started);
}

/**
 * A promise in force that says someone must be refused turns the check that
 * was derived to show they get in around: refused is then what it passes
 * on. When they get in after all, the check stands as derived, and the
 * promise fails.
 */
function expectRefusals(results: CheckResult[], inForce: CheckPromise[]): void {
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
    const promise = expected.get(result.id);
    const outcome = result.outcome;
    if (!promise || !outcome || !refusalHolds(promise, outcome)) {
      continue;
    }
    result.title = refusedTitle(result.id, promise.name) ?? result.title;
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
  return promises.map((entry) => {
    const { id, promise, origin, dropped } = entry;
    const verdict = judgePromise({ promise, results, revert, places });
    const passed = verdict.status === "passed";
    if (dropped && passed) {
      return {
        ...promiseName(entry),
        status: "failed",
        trail: [],
        reason: `the change removes this promise from checks.json; it still holds, and dropping it takes --accept ${id}`,
        ...explainRemovedPromise(promise.name),
        notes: [verdict.note].filter((note) => note !== undefined),
        warnings: [],
      };
    }
    return {
      ...promiseName(entry),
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

/** Someone who signed up in an earlier phase and signs in again in a later one. */
interface Member {
  person: Person;
  /** Their way in, as `ways.ts` names it. */
  way: string;
  connection?: ConnectionInfo;
  /** The configuration they signed up under. */
  facts: ConfigFacts;
}

/** A profile, and the people made through the API to hold what it says. */
interface ProfileSubject extends Holder {
  /** The one who signs in under the change; nothing has touched them until then. */
  person?: Person;
  /** How another person who holds the same fared before the change. */
  before?: JourneyResult;
  /** Why they could not be made. */
  failure?: string;
  /** Their schema came with the change. */
  added?: true;
}

/**
 * Every walk, on one throwaway project: people sign up under the baseline,
 * the change is applied and everyone tries, and with `revert` the baseline
 * is applied again and everyone who has an account tries once more.
 */
async function walkAll(
  options: CheckOptions,
  chosen: ChosenLogin,
  { before, facts }: { before: ConfigFacts | undefined; facts: ConfigFacts },
  revert: boolean,
  promises: CheckPromise[],
): Promise<CheckResult[]> {
  const namedProfiles = promisedProfiles(promises);
  const origin = options.origin ?? `http://localhost:${chosen.app ? await freePort() : 3000}`;
  const results: CheckResult[] = [];
  const idp = new IdpDouble();
  await idp.start();
  const project = await CheckProject.create(options.baseUrl, origin, {
    apply: options.apply,
    signal: options.signal,
  }).catch(async (error: unknown) => {
    await idp.stop();
    throw error;
  });
  let login: OpenLogin | undefined;
  try {
    const open = async (): Promise<Walk> => {
      login ??= await loginOf(chosen, options.configDir).open(project.target, idp);
      return login.walk;
    };
    const existing: Member[] = [];
    // Ways in that did not work before the change either: nobody to check with.
    const uncovered: { way: string; journey: JourneyResult }[] = [];
    let subjects: ProfileSubject[] = [];

    if (options.baselineDir && before) {
      const applied = await apply(project, options.baselineDir, idp, "apply:before");
      results.push(applied);
      if (applied.status !== "passed") {
        return results;
      }
      const walk = await open();
      // People who signed up before the change, one per way in. Whoever has a
      // password picks the shortest one allowed, so a stricter policy shows
      // whether it locks out the people who already have one.
      const way = before.signsUpWith;
      const earlier = makeUp(`before-${way}`, origin, before, { shortestPassword: true });
      const signedUp = await walk(earlier, { purpose: "register", by: way }, before);
      if (signedUp.ok && earlier.holds()[way]) {
        earlier.userId = signedUp.userId;
        existing.push({ person: earlier, way, facts: before });
      } else {
        const failure = signedUp.failure ?? `the sign-up did not have them come by a ${way}`;
        uncovered.push({ way, journey: { ...signedUp, failure } });
      }
      for (const connection of before.connections) {
        const way = wayThrough(connection.slug);
        const person = makeUp(`before-${connection.slug}`, origin, before);
        const journey = await walk(person, ssoIntent(person, connection, before), before);
        if (journey.ok) {
          person.userId = journey.userId;
          existing.push({ person, way, connection, facts: before });
        } else {
          uncovered.push({ way, journey });
        }
      }
      // Returning users by what they hold, whatever sign-up gives today. They
      // are made before the change, as the people they stand for were; one of
      // each kind tries the configuration before the change, another is kept
      // untouched for the change.
      subjects = await seedProfiles(walk, project, holders(before, namedProfiles), origin, {
        tryBefore: true,
      });
    }

    const applied = await apply(project, options.configDir, idp, "apply:change");
    results.push(applied);
    if (applied.status !== "passed") {
      return results;
    }
    const walk = await open();
    if (!before) {
      // Nothing to make them under before the change: they hold what this
      // configuration lets a user hold.
      subjects = await seedProfiles(walk, project, holders(facts, namedProfiles), origin);
    }
    const added = await seedProfiles(walk, project, addedHolders(facts, before, promises), origin);
    subjects.push(...added.map((subject) => ({ ...subject, added: true as const })));
    const newcomers: Member[] = [];

    // New people, with a password or a passkey of their own.
    const tries = signUpTries(facts, before, promises);
    for (const way of tries.ways) {
      const newcomer = makeUp(`new-${way}`, origin, facts);
      const signedUp = await signUp(walk, project.target, {
        check: signUpName(way),
        person: newcomer,
        intent: { purpose: "register", by: way },
        facts,
        expect: { ways: [way] },
        doors: SIGN_IN_DOORS[chosen.kind],
      });
      if (tries.extra.has(way) && tries.probes.length === 0) {
        const { outcome } = signedUp.result;
        if (outcome && !signedUpWith(way, outcome)) {
          if (!outcome.signedIn && (outcome.stopped === "broken" || outcome.inconclusive)) {
            results.push(notKnown(signedUp.result, way));
          }
          // The login does not offer it, so the promise is not about anybody here.
          continue;
        }
      }
      results.push(signedUp.result);
      // Whoever was given the other one instead is not who this is about.
      if (signedUp.ok && newcomer.holds()[way]) {
        newcomers.push({ person: newcomer, way, facts });
        const again = await walk(newcomer, { purpose: "login" }, facts);
        results.push(
          await judge(project.target, signInAgainName(way), again, facts, {
            sameUser: newcomer.userId,
            ways: waysIn(newcomer.holds()),
          }),
        );
      }
    }

    // New people, through each provider.
    for (const connection of facts.connections) {
      const way = wayThrough(connection.slug);
      const person = makeUp(`new-${connection.slug}`, origin, facts);
      const intent = ssoIntent(person, connection, facts);
      const first = await signUp(walk, project.target, {
        check: signUpName(way),
        person,
        intent,
        facts,
        expect: {
          ways: ["sso"],
          provider: { connection, sent: intent.sso?.claims ?? {} },
          claims: true,
        },
        doors: [
          {
            how: "by starting at the sign-up",
            intent: (other) => ({ ...ssoIntent(other, connection, facts), purpose: "register" }),
          },
        ],
      });
      results.push(first.result);
      if (first.ok) {
        newcomers.push({ person, way, connection, facts });
        const again = await walk(person, intent, facts);
        results.push(
          await judge(project.target, signInAgainName(way), again, facts, {
            sameUser: person.userId,
            ways: ["sso"],
            provider: { connection, sent: intent.sso?.claims ?? {} },
          }),
        );
      }
    }

    // People who were there before the change.
    for (const member of existing) {
      results.push(
        await signInAgain(walk, project.target, member, facts, existingName(member.way)),
      );
    }
    // Nobody to try with says nothing about the people who do have such an
    // account, from a configuration older than the baseline.
    for (const { way, journey } of uncovered) {
      const how = howOf(way);
      results.push({
        ...existingName(way),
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
      const isFromBefore = before !== undefined && !subject.added;
      results.push(await profileCheck(walk, project.target, subject, facts, isFromBefore));
    }

    if (facts.mfa) {
      results.push(await floorCheck(walk, project, facts, origin));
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
      const back = await apply(project, options.baselineDir, idp, "apply:revert");
      results.push(back);
      if (back.status !== "passed") {
        return results;
      }
      const kept = new Set(before.connections.map((connection) => connection.slug));
      for (const member of existing) {
        results.push(
          wayBack(
            await signInAgain(walk, project.target, member, before, revertExistingName(member.way)),
          ),
        );
      }
      for (const subject of subjects) {
        const { person } = subject;
        // The revert takes a schema that came with the change away again.
        if (person && (!subject.added || isPromised(promises, subject, "revert"))) {
          const under = factsFor(before, subject.facts);
          const journey = await walk(person, { purpose: "login" }, under);
          const result = await judge(project.target, revertProfileName(subject), journey, under, {
            sameUser: person.userId,
            ways: waysIn(person.holds()),
          });
          results.push(
            wayBack(againstBefore(result, subject, "is locked out after a revert, as before")),
          );
        }
      }
      for (const member of newcomers) {
        const result = await signInAgain(
          walk,
          project.target,
          member,
          before,
          revertNewName(member.way),
        );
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
    await login?.close();
    await idp.stop();
    await project.dispose();
  }
}

/**
 * The floor: with MFA on, nobody gets a session on one factor. Someone new
 * takes the skip link while signing up. Where sign-up does not get that far,
 * as in a project that has closed it, someone who holds only a password, or
 * only a passkey where there are no passwords, takes it at sign-in instead.
 */
async function floorCheck(
  walk: Walk,
  project: CheckProject,
  facts: ConfigFacts,
  origin: string,
): Promise<CheckResult> {
  // Only the Flow API names the refusal. An app words it as it likes, and the
  // sign-in calls go on asking for the second factor, so there it is enough
  // that whoever tries to go on without one stays out.
  // A session on one factor breaks the floor, whatever the app does with it.
  const judged = (attempt: JourneyResult) =>
    judgeSkipAttempt({
      ...attempt,
      ...(attempt.session ? { ok: true, factors: attempt.session } : {}),
      ...(facts.places.calls ? { skipped: "gave the first factor again" } : {}),
      turnedAway:
        (facts.places.app !== undefined || facts.places.calls === true) &&
        attempt.stopped !== "broken" &&
        // A page may word its refusal like one of what was typed.
        !(facts.places.calls && attempt.inconclusive),
    });
  let journey = await walk(
    makeUp("skips-mfa", origin, facts),
    { purpose: "register", skipSecondFactor: true },
    facts,
  );
  let verdict = judged(journey);
  const notes: string[] = [];
  if (verdict.status === "unverified" && !journey.skippedAt && facts.userType) {
    const returning = makeUp("skips-mfa-at-sign-in", origin, facts);
    const { password } = facts.methods;
    try {
      await project.seed(
        returning,
        { password, passkey: !password },
        {
          userType: facts.userType,
          attributes: attributesFor(returning, facts),
          passwordLength: facts.passwordLength,
        },
      );
      const attempt = await walk(returning, { purpose: "login", skipSecondFactor: true }, facts);
      const second = judged(attempt);
      if (second.status !== "unverified" || attempt.skippedAt) {
        notes.push(
          `sign-up did not get as far as a second factor (${journey.failure ?? "no reason given"}), so someone who holds only a ${password ? "password" : "passkey"} tried at sign-in`,
        );
        journey = attempt;
        verdict = second;
      }
    } catch {
      // Nobody to try with at sign-in either: what sign-up showed stands.
    }
  }
  return {
    ...floorName(facts.places),
    status: verdict.status,
    trail: journey.trail,
    reason: verdict.reason,
    ...(verdict.status === "passed"
      ? {}
      : explainFloor({
          status: verdict.status,
          methods: methodsOf(journey.session ?? journey.factors),
          skippedAt: journey.skippedAt,
          failure: journey.failure,
          places: facts.places,
        })),
    notes: [...(verdict.note ? [verdict.note] : []), ...notes],
    warnings: [],
  };
}

/**
 * A sign-up that broke, or that turned somebody away for a reason that is not
 * about them, with a way nothing says the login offers. Whether it does is
 * what the promises about every new person hang on.
 */
function notKnown({ outcome: _, ...result }: CheckResult, way: Credential): CheckResult {
  return {
    ...result,
    status: "unverified",
    reason: `a promise is about everybody new, and whether they can sign up ${howOf(way)} is not known (${result.reason ?? "no reason given"})`,
  };
}

/** The claims that carry somebody's address. */
const ADDRESS_CLAIMS: readonly string[] = ["email", "preferred_username", "upn"];

/** Somebody new to every configuration, with an address that fits each property it ends up in. */
function makeUp(
  label: string,
  origin: string,
  { properties, connections }: ConfigFacts,
  options: PersonaOptions = {},
): Person {
  const typed = [...properties.values()].filter(({ format }) => format?.endsWith("email"));
  const sent = connections.flatMap(({ claimMapping }) =>
    Object.entries(claimMapping)
      .filter(([, claim]) => ADDRESS_CLAIMS.includes(claim))
      .map(([property]) => properties.get(property)),
  );
  return new Person(label, origin, { ...options, email: lengthFor([...typed, ...sent]) });
}

function ssoIntent(person: Person, connection: ConnectionInfo, facts: ConfigFacts): JourneyIntent {
  return {
    purpose: "login",
    sso: { slug: connection.slug, claims: claimsFor(person, connection, facts) },
  };
}

/** Another way for someone new to come by an account, where the sign-up turns them away. */
interface Door {
  /** How they get in there, as a report says it. */
  how: string;
  /** @param by - What they mean to sign up with, where they do not come for a provider. */
  intent(person: Person, by?: Credential): JourneyIntent;
}

const BY_FORM: Door = {
  how: "by typing who they are into the sign-in",
  intent: (_, by) => ({ purpose: "register", from: "form", by }),
};
const BY_LINK: Door = {
  how: "by the link to sign up on the sign-in",
  intent: (_, by) => ({ purpose: "register", from: "link", by }),
};

/**
 * Where people sign in, somebody nobody knows is often sent on to sign up. The
 * call that signs people in never makes an account, and a link in a stored
 * flow starts the sign-up that turned them away.
 */
const SIGN_IN_DOORS: Record<LoginKind, Door[]> = {
  flow: [BY_FORM],
  calls: [],
  app: [BY_LINK, BY_FORM],
};

/**
 * Someone new signs up. Where that does not get them in, others like them try
 * the other `doors`, and the run looks whether it left an account behind: a
 * sign-up is closed only when nobody new gets in by any way there is. The
 * check stays failed whatever the others came to, since it is about the way
 * that people are shown.
 */
async function signUp(
  walk: Walk,
  target: CheckTarget,
  attempt: {
    check: CheckName;
    person: Person;
    intent: JourneyIntent;
    facts: ConfigFacts;
    expect: Expectations;
    doors: Door[];
  },
): Promise<{ ok: boolean; result: CheckResult }> {
  const { check, person, intent, facts, expect, doors } = attempt;
  const had = await users(target);
  const journey = await walk(person, intent, facts);
  person.userId = journey.userId;
  const result = await judge(target, check, journey, facts, expect);
  const { outcome } = result;
  const { by } = intent;
  /** Whether a walk got them in the way they meant to, and not with something else. */
  const through = ({ signedIn, factors }: JourneyResult): boolean =>
    signedIn && (!by || factors.length === 0 || methodsOf(factors).includes(by));
  if (through(journey) || !outcome) {
    return { ok: journey.ok, result };
  }
  for (const { how, intent: other } of doors) {
    const next = makeUp(`other-${person.label}`, target.origin, facts);
    if (!intent.sso && by !== "passkey") {
      // Whoever nobody knows types a password all the same.
      next.givePassword(facts.passwordLength);
    }
    const tried = await walk(next, other(next, by), facts);
    if (tried.signedIn && (!outcome.signedIn || through(tried))) {
      result.reason = `${result.reason}; someone new does get in ${how} (${tried.trail.join(", ")})`;
      outcome.signedIn = true;
      outcome.by = how;
      outcome.methods = methodsOf(tried.factors);
      outcome.factorTypes = factorTypes(tried.factors);
      outcome.enrolled = tried.enrolled;
    }
    if (through(tried)) {
      return { ok: false, result };
    }
    if (tried.session) {
      outcome.session = methodsOf(tried.session);
      outcome.problems.push(`${how}: ${tried.failure ?? "no reason given"}`);
    }
    if (!tried.session && (tried.stopped === "broken" || tried.inconclusive)) {
      outcome.inconclusive = true;
      outcome.problems.push(`${how}: ${tried.failure ?? "no reason given"}`);
    }
  }
  if (outcome.signedIn) {
    // The account there is now is one that somebody got in to.
    return { ok: journey.ok, result };
  }
  const left = [...(await users(target))].some((id) => !had.has(id));
  if (left) {
    outcome.created = true;
    result.warnings.push(
      "the sign-up did not get them in and left an account behind, so they cannot sign up again under the same name",
    );
  }
  return { ok: false, result };
}

/** The ids of the newest users of the project, more than one sign-up can add. */
async function users({ baseUrl, projectId, projectSecret, signal }: CheckTarget) {
  const api = createZitadelApi(new ZitadelClient({ baseUrl, token: projectSecret, signal }));
  const { users: newest } = await api.queryUsers(projectId, {
    limit: 100,
    sorting: { field: "created_at", direction: "desc" },
  });
  return new Set(newest.map(({ id }) => id));
}

/** Someone with an account signs in again the way they signed up, judged against `under`. */
async function signInAgain(
  walk: Walk,
  target: CheckTarget,
  member: Member,
  under: ConfigFacts,
  check: CheckName,
): Promise<CheckResult> {
  const facts = factsFor(under, member.facts);
  const intent: JourneyIntent = member.connection
    ? ssoIntent(member.person, member.connection, member.facts)
    : { purpose: "login" };
  const journey = await walk(member.person, intent, facts);
  return judge(target, check, journey, facts, {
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
 * Make the people each of `returning` stands for, through the API, under the
 * configuration just applied. A profile whose person cannot be made is kept,
 * with the reason, so its check says it was not verified.
 *
 * @param options.tryBefore - Have another one like them sign in right away.
 */
async function seedProfiles(
  walk: Walk,
  project: CheckProject,
  returning: readonly Holder[],
  origin: string,
  options: { tryBefore: boolean } = { tryBefore: false },
): Promise<ProfileSubject[]> {
  const subjects: ProfileSubject[] = [];
  for (const holder of returning) {
    const subject: ProfileSubject = { ...holder };
    const { profile, facts } = holder;
    subjects.push(subject);
    const make = async (label: string): Promise<Person> => {
      const person = makeUp(`${label}-${profile.key.replace("+", "-")}`, origin, facts);
      if (!facts.userType) {
        throw new Error("no schema under .zitadel/schemas declares x-auth-methods");
      }
      await project.seed(person, profile.holds, {
        userType: facts.userType,
        attributes: attributesFor(person, facts),
        passwordLength: facts.passwordLength,
      });
      return person;
    };
    try {
      if (options.tryBefore) {
        const earlier = await make("held");
        subject.before = await walk(earlier, { purpose: "login" }, facts);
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
  walk: Walk,
  target: CheckTarget,
  subject: ProfileSubject,
  under: ConfigFacts,
  baseline: boolean,
): Promise<CheckResult> {
  const { profile, person } = subject;
  const facts = factsFor(under, subject.facts);
  const check = profileName(subject, baseline);
  if (!person) {
    return {
      ...check,
      status: "unverified",
      trail: [],
      reason: `could not make someone who holds ${profile.phrase} through the API (${subject.failure ?? "no reason given"}), so there is no one to try it with`,
      ...explainNobodyToSeed(profile.phrase, subject.failure),
      notes: [],
      warnings: [],
    };
  }
  const journey = await walk(person, { purpose: "login" }, facts);
  const result = await judge(target, check, journey, facts, {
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
    result.title = `${someone(subject)} ${lockedOut}`;
  }
  return result;
}

/**
 * The attributes a user made through the API gets: the identifier and what
 * the schema requires, each valid for its definition. The person keeps them,
 * so a step that asks for one later gets the same answer.
 */
function attributesFor(person: Person, facts: ConfigFacts): Record<string, unknown> {
  const names = new Set(facts.required);
  if (facts.identifier) {
    names.add(facts.identifier);
  }
  return attributesOf(
    [...names].map((name) => [name, person.valueFor(fieldFor(name, facts.properties.get(name)))]),
  );
}

async function apply(
  project: CheckProject,
  dir: string,
  idp: IdpDouble,
  id: ApplyId,
): Promise<CheckResult> {
  try {
    const warnings = await project.apply(dir, idp, APPLIED[id]);
    return {
      ...applyName(id),
      status: "passed",
      trail: [],
      notes: [],
      warnings: warnings.map((warning) => `on deploy: ${warning}`),
    };
  } catch (error) {
    const failure = error instanceof ApplyError ? error.detail : String(error);
    const fix = error instanceof ApplyError ? error.fix : undefined;
    return {
      ...applyName(id),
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
 *
 * `list.ts` says each of these in a sentence, for a list of the checks made
 * before a run: a rule added or dropped here changes a sentence there.
 */
async function judge(
  target: CheckTarget,
  check: CheckName,
  journey: JourneyResult,
  facts: ConfigFacts,
  expect: Expectations = {},
): Promise<CheckResult> {
  const { group } = check;
  const methods = methodsOf(journey.factors);
  const outcome: Outcome = {
    signedIn: journey.signedIn,
    ...(journey.session ? { session: methodsOf(journey.session) } : {}),
    ...(journey.stopped ? { stopped: journey.stopped } : {}),
    ...(journey.inconclusive ? { inconclusive: true } : {}),
    problems: [],
    methods,
    factorTypes: factorTypes(journey.factors),
    enrolled: journey.enrolled,
    asked: Object.fromEntries(journey.asked),
    fromProvider: [],
    ...(journey.stuck ? { stuck: journey.stuck } : {}),
  };
  const result: CheckResult = {
    ...check,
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
    const value = valueAt(attributes, name);
    if (value === undefined || value === "") {
      const message = `the user has no "${name}", which the schema now requires`;
      // Someone from before the change got in; that no step asks them for
      // the new property is worth knowing, not a lockout.
      if (group === "existing" || group === "profiles") {
        result.warnings.push(`${message}, and no ${screenOf(places)} of the sign-in asks for it`);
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
      const stored = valueAt(attributes, property);
      const verdict = judgeClaim({
        property,
        claim,
        provider: providerName,
        sent: sent[claim],
        stored,
        askedOn: askedOn && `${screenOf(places)} "${askedOn}"`,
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
          filled: stored !== undefined && stored !== "",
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
 * Whether the stand-in for a connection sends only what its provider sends:
 * true of a connection made from a template the checks know the claims of.
 * Any other connection gets every claim its mapping names.
 */
export function sendsOnlyItsOwnClaims(connection: ConnectionInfo): boolean {
  return connection.template !== undefined && PROVIDER_CLAIMS[connection.template] !== undefined;
}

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
    const length = lengthFor(
      Object.entries(connection.claimMapping)
        .filter(([, source]) => source === claim)
        .map(([mapped]) => facts.properties.get(mapped)),
    );
    const standard = standardClaim(claim, person, length, connection.template);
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
function standardClaim(
  claim: string,
  person: Person,
  { min = 0, max }: LengthBounds,
  template?: string,
): unknown {
  const local = person.email.split("@")[0] ?? "person";
  // What tells people apart is at the end of a name.
  const named = (name: string) =>
    name.slice(-Math.min(name.length, max ?? Infinity)).padEnd(min, "a");
  switch (claim) {
    case "preferred_username":
      // GitHub's is the account's handle; Entra's is a sign-in address.
      return template === "github" ? named(local) : person.email;
    case "email":
    case "upn":
      return person.email;
    case "email_verified":
      return true;
    case "name":
      return named(`Ada ${local}`);
    case "given_name":
      return named("Ada");
    case "family_name":
      return named(local);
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
  if (definition.enum && definition.enum.length > 1) {
    // The last option, so a value the person was asked for (the first) differs.
    return definition.enum.at(-1);
  }
  return generate({ ...fieldFor(property, definition), name: `provider-${property}` }, person);
}

async function readAttributes(
  target: CheckTarget,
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

function finish(results: CheckResult[], login: LoginKind, started: number): CheckReport {
  const counts: Record<CheckStatus, number> = { passed: 0, failed: 0, unverified: 0, accepted: 0 };
  for (const result of results) {
    counts[result.status] += 1;
  }
  return {
    verdict: runVerdict(results.map((result) => result.status)),
    login,
    counts,
    results,
    accepted: results.filter((result) => result.status === "accepted").map((result) => result.id),
    durationMs: Date.now() - started,
  };
}
