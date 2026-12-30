/**
 * The checks a run would make and what each one asserts, read from the files
 * alone: no server is started and nobody is walked. It answers "what does
 * this check, exactly?" before a run, in the configuration's own names: the
 * properties its schema requires, the claims its connections map.
 *
 * The names come from `catalog.ts`, which the run uses too. The sentences
 * say what `judge`, `floorCheck` and `judgePromise` read; change one and the
 * other together.
 */
import type { AppSettings } from "./app/settings";
import {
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
  type ApplyId,
  type CheckName,
} from "./catalog";
import {
  factsFor,
  fromBaseline,
  readConfigFacts,
  type ConfigFacts,
  type ConnectionInfo,
} from "./configuration";
import { screenOf } from "./explain";
import { chooseLogin } from "./logins";
import { holders, type Profile } from "./profiles";
import {
  absent,
  addedHolders,
  declaredPromises,
  endOf,
  expectedRefusals,
  isPromised,
  promisedProfiles,
  promisesInForce,
  readPromises,
  subjectsOf,
  signUpTries,
  type DeclaredPromise,
} from "./promises";
import { sendsOnlyItsOwnClaims } from "./checks";
import { MFA_REFUSAL, removals, type Removal } from "./rules";
import { howOf, wayThrough } from "./ways";

/** A check before it has run: what it is called and what it holds the login to. */
export interface ListedCheck extends CheckName {
  /**
   * What must hold for the check to pass, a sentence each, in the
   * configuration's own names. The check fails when one of them does not.
   */
  asserts: string[];
  /**
   * What else there is to know about it: who the person is, when the check
   * runs, what it only warns about.
   */
  notes: string[];
}

/** Which checks to list: the ones a run with the same options would make. */
export interface ListOptions {
  /** The folder holding the `.zitadel/` to check: the change. */
  configDir: string;
  /** The folder holding the `.zitadel/` as it was before the change. */
  baselineDir?: string;
  /** Also list the checks of the way back. Needs `baselineDir`. */
  revert?: boolean;
  /** The login the run walks instead of the one the configuration has. */
  login?: "flow" | "calls";
}

/**
 * List the checks a run of the same configuration would make, in the order
 * it makes them, each with what it asserts. Nothing runs: the list is read
 * from the two `.zitadel/` folders.
 *
 * A check that depends on an earlier one says so in its notes: nobody signs
 * in again when the sign-up before it did not get in, and a configuration the
 * server refuses ends the run at its apply.
 *
 * @throws {ConfigurationError} When a file of either configuration cannot be read.
 * @example
 * const checks = await listChecks({ configDir: ".", baselineDir: "../before" });
 * // checks[2] → { id: "signup:password", asserts: ["They get a session, …"], … }
 */
export async function listChecks(options: ListOptions): Promise<ListedCheck[]> {
  const promisedBefore = options.baselineDir
    ? await fromBaseline(readPromises(options.baselineDir))
    : undefined;
  const promisedNow = await readPromises(options.configDir);
  const promises = declaredPromises(promisedBefore, promisedNow);
  const login = await chooseLogin(options);
  const { app } = login;
  const before = options.baselineDir
    ? await fromBaseline(readConfigFacts(options.baselineDir, login))
    : undefined;
  const facts = await readConfigFacts(options.configDir, login, before);
  const revert = options.revert === true && before !== undefined;
  const promisesMade = promises.map(({ promise }) => promise);
  // Returning users are made before the change where there is one, so the
  // states come from that configuration, as in a run.
  const returners = holders(before ?? facts, promisedProfiles(promisesMade));
  const added = addedHolders(facts, before, promisesMade);
  const removed = before ? removals(before, facts) : [];
  const listed: ListedCheck[] = [];

  if (before) {
    listed.push(applied("apply:before"));
  }
  listed.push(applied("apply:change"));

  const tries = signUpTries(facts, before, promisesMade);
  for (const way of tries.ways) {
    listed.push({
      ...signUpName(way),
      asserts: walked(facts, { proven: howOf(way) }),
      notes: [
        ...(way === facts.signsUpWith ? [] : [ANOTHER_WAY]),
        ...(tries.extra.has(way) && tries.probes.length === 0 ? [IF_OFFERED] : []),
        ...(login.kind === "calls" ? [] : [OTHER_DOORS]),
        LEFT_BEHIND,
      ],
    });
    listed.push({
      ...signInAgainName(way),
      asserts: walked(facts, { proven: OWN_CREDENTIAL, sameAccount: SIGNED_UP }),
      notes: [AFTER_SIGN_UP],
    });
  }
  for (const connection of facts.connections) {
    const way = wayThrough(connection.slug);
    listed.push({
      ...signUpName(way),
      asserts: walked(facts, { proven: through(connection), claims: connection }),
      notes: [standIn(connection), AT_SIGN_UP, LEFT_BEHIND],
    });
    listed.push({
      ...signInAgainName(way),
      asserts: walked(facts, { proven: through(connection), sameAccount: SIGNED_UP }),
      notes: [AFTER_SIGN_UP],
    });
  }

  if (before) {
    const under = factsFor(facts, before);
    const own = existingName(before.signsUpWith);
    listed.push({
      ...own,
      asserts: returning(under, { proven: OWN_CREDENTIAL, sameAccount: SIGNED_UP }),
      notes: [
        `They sign up under the configuration before the change, with ${
          before.signsUpWith === "password"
            ? "the shortest password its policy allows"
            : "a passkey and no password"
        }, and sign in under the change.`,
        NOBODY_BEFORE,
        ...coveredBy(removed, own),
        ...missingProperty(under),
      ],
    });
    for (const connection of before.connections) {
      const check = existingName(wayThrough(connection.slug));
      listed.push({
        ...check,
        asserts: returning(under, { proven: through(connection), sameAccount: SIGNED_UP }),
        notes: [
          `They sign up ${howOf(wayThrough(connection.slug))} under the configuration before the change, and sign in under the change.`,
          NOBODY_BEFORE,
          ...coveredBy(removed, check),
          ...missingProperty(under),
        ],
      });
    }
  }

  for (const holder of [...returners, ...added]) {
    const { profile } = holder;
    const under = factsFor(facts, holder.facts);
    const isFromBefore = before !== undefined && !added.includes(holder);
    const check = profileName(holder, isFromBefore);
    listed.push({
      ...check,
      asserts: returning(under, { proven: holding(profile), sameAccount: MADE }),
      notes: [
        `The run creates them through the API${
          isFromBefore ? ", under the configuration before the change" : ""
        }, holding ${profile.phrase}.`,
        ...(isFromBefore ? [AS_BEFORE] : []),
        ...(added.includes(holder) ? [ADDED_SCHEMA] : []),
        "Not verified when the API cannot create them.",
        ...coveredBy(removed, check),
        ...missingProperty(under),
      ],
    });
  }

  if (facts.mfa) {
    listed.push({
      ...floorName(facts.places),
      asserts: [
        app
          ? `Someone who takes every skip link, and opens ${app.account} on every page they come to, is not let in on one factor type: they end with two all the same, or they are not let in.`
          : login.kind === "calls"
            ? "Someone who goes on without a second factor, by proving the first one again, gets no session."
            : `Someone who takes every skip link gets no session on one factor type: they end with two all the same, or the server refuses them (${MFA_REFUSAL}).`,
      ],
      notes: [
        `Someone new tries it while signing up. Where sign-up does not reach a second factor, someone who holds only a ${
          facts.methods.password ? "password" : "passkey"
        } tries it at sign-in.`,
        "Not verified when the sign-in stops for any other reason.",
      ],
    });
  }

  for (const removal of removed) {
    listed.push({
      id: removal.id,
      group: "removed",
      title: removal.title,
      asserts: [
        removal.connection || removal.schema
          ? `The ${
              removal.connection ? `${removal.connection} connection` : `${removal.schema} schema`
            } is still there. The files show the change removes it, so this check fails until it is accepted by name.`
          : "MFA is still required. The files show the change turns it off, so this check fails until it is accepted by name.",
      ],
      notes: ["Nobody is walked for it: it is read from the two configurations."],
    });
  }

  if (revert && before) {
    listed.push(applied("apply:revert"));
    const kept = new Set(before.connections.map((connection) => connection.slug));
    const back = "once the configuration before the change is applied again";
    listed.push({
      ...revertExistingName(before.signsUpWith),
      asserts: walked(before, { proven: OWN_CREDENTIAL, sameAccount: SIGNED_UP }),
      notes: [
        `The person of existing:${before.signsUpWith} signs in ${back}.`,
        IF_SIGNED_UP_BEFORE,
      ],
    });
    for (const connection of before.connections) {
      const way = wayThrough(connection.slug);
      listed.push({
        ...revertExistingName(way),
        asserts: walked(before, { proven: through(connection), sameAccount: SIGNED_UP }),
        notes: [`The person of existing:${way} signs in ${back}.`, IF_SIGNED_UP_BEFORE],
      });
    }
    for (const holder of [
      ...returners,
      ...added.filter((candidate) => isPromised(promisesMade, candidate, "revert")),
    ]) {
      const isFromBefore = !added.includes(holder);
      listed.push({
        ...revertProfileName(holder),
        asserts: walked(holder.facts, { proven: ANY_CREDENTIAL, sameAccount: MADE }),
        notes: [
          `The person of ${profileName(holder, isFromBefore).id} signs in ${back}.`,
          ...(isFromBefore ? [AS_BEFORE] : []),
          "Runs when the API could create them.",
        ],
      });
    }
    for (const way of tries.ways) {
      listed.push({
        ...revertNewName(way),
        asserts: walked(factsFor(before, facts), {
          proven: OWN_CREDENTIAL,
          sameAccount: SIGNED_UP,
        }),
        notes: [`The person of signup:${way} signs in ${back}.`, AFTER_SIGN_UP_UNDER_CHANGE],
      });
    }
    for (const connection of facts.connections) {
      const way = wayThrough(connection.slug);
      listed.push({
        ...revertNewName(way),
        asserts: walked(factsFor(before, facts), {
          proven: through(connection),
          sameAccount: SIGNED_UP,
        }),
        notes: [
          `The person of signup:${way} signs in ${back}.`,
          AFTER_SIGN_UP_UNDER_CHANGE,
          ...(kept.has(connection.slug)
            ? []
            : [
                `The configuration before the change has no ${connection.slug} connection, so the revert locks them out, and this check fails until it is accepted by name.`,
              ]),
        ],
      });
    }
  }

  // A promise in force that says someone must be refused turns their derived
  // check around, as in a run.
  const refusals = expectedRefusals(
    [...promisesInForce(promisedBefore, promisedNow), ...tries.probes],
    listed,
  );
  for (const check of listed) {
    const promise = refusals.get(check.id);
    if (promise) {
      check.notes.push(
        `The promise "${promise.name}" says they must be refused. Refused, this check passes under a title that says so. When they get in, the promise fails.`,
      );
    }
    const [, way] = /^existing:(.+)$/.exec(check.id) ?? [];
    const closed = way ? refusals.get(`signup:${way}`) : undefined;
    if (closed) {
      check.notes.push(
        `Left out when nobody could sign up that way before the change: the promise "${closed.name}" says sign-up is closed.`,
      );
    }
  }

  const walks = listed.map(({ id }) => ({ id }));
  for (const declared of promises) {
    listed.push(promised(declared, walks, revert, app));
  }
  return listed;
}

/** They got in with something that is theirs, whatever they hold by then. */
const OWN_CREDENTIAL =
  "with a credential they hold by then: their password, or a passkey they created on the way";
const ANY_CREDENTIAL = "with a credential they hold by then";
const SIGNED_UP = "they signed up with";
const MADE = "the run made for them";
const AFTER_SIGN_UP = "Runs when the sign-up before it got in.";
const AFTER_SIGN_UP_UNDER_CHANGE = "Runs when their sign-up under the change got in.";
const IF_SIGNED_UP_BEFORE = "Runs when they could sign up before the change.";
const ANOTHER_WAY =
  "This is not how the configuration has new people sign up. They try because a promise names it or is about everybody new, or because it was the way before the change.";
const IF_OFFERED =
  "Left out when nobody new gets in that way: then the promises about everybody new are not about them. Not verified when the sign-up breaks.";
const ADDED_SCHEMA =
  "The change adds their user schema, so nobody like them was there before it. They are tried because a promise is about them.";
const OTHER_DOORS =
  "Where that does not get them in, someone new also starts at the sign-in, as somebody it does not know. That does not make this check pass, and a promise that sign-up is closed is read against it.";
const AT_SIGN_UP =
  "Where that does not get them in, someone new also starts at the sign-up. That does not make this check pass, and a promise that sign-up is closed is read against it.";
const LEFT_BEHIND = "Warns when it fails and leaves an account behind.";
const NOBODY_BEFORE = "Not verified when nobody could sign up that way before the change either.";
const AS_BEFORE =
  "Someone who holds the same also tries before the change. Locked out there in the same way, they pass with a warning: the change did not cause it. A walk that broke on either side leaves the check not verified.";

const through = (connection: ConnectionInfo): string => `through ${connection.slug}`;

const holding = (profile: Profile): string =>
  profile.holds.password && profile.holds.passkey
    ? "with their password or their passkey"
    : profile.holds.password
      ? "with their password"
      : "with their passkey";

/** One of the applies a run makes. */
function applied(id: ApplyId): ListedCheck {
  return {
    ...applyName(id),
    asserts: ["The server takes the configuration, as it would on a deploy."],
    notes: [
      "A refusal ends the run here, and cannot be accepted.",
      "What the deploy warns about is shown under it.",
    ],
  };
}

/** What a walk is held to; `judge` reads the same of the walk it is given. */
interface Held {
  /** How the session must have been proven, as the sentence says it. */
  proven: string;
  /** Whose account the session must be for, when the person had one already. */
  sameAccount?: string;
  /** The connection whose mapped claims must all have landed: what a sign-up shows. */
  claims?: ConnectionInfo;
}

/**
 * What a walk under `facts` asserts, where a missing required property
 * fails the check: someone new, and everyone on the way back.
 */
function walked(facts: ConfigFacts, held: Held): string[] {
  const required = [...facts.required];
  return [
    ...returning(facts, held),
    ...(required.length > 0
      ? [
          `The user holds a value for every property ${
            facts.places.schema ?? "the schema"
          } requires: ${required.join(", ")}.`,
        ]
      : []),
    ...(held.claims && Object.keys(held.claims.claimMapping).length > 0
      ? [
          `Every claim ${held.claims.file} maps is stored where it says: ${Object.entries(
            held.claims.claimMapping,
          )
            .map(([property, claim]) => `${property} from ${claim}`)
            .join(", ")}.`,
        ]
      : []),
  ];
}

/**
 * What a walk under `facts` asserts of someone who had an account before the
 * change. A property the schema has come to require is not held against
 * them: {@link missingProperty} says what the check does about it.
 */
function returning(facts: ConfigFacts, held: Held): string[] {
  return [
    ...(facts.places.app
      ? [
          `They get in: ${facts.places.app.account} shows their email address, and Zitadel has a session for them, proven ${held.proven}.`,
        ]
      : [`They get a session, proven ${held.proven}.`]),
    ...(held.sameAccount
      ? [`The session is for the account ${held.sameAccount}, not for another one.`]
      : []),
    ...(facts.mfa
      ? ["The session holds two factor types, because the authentication policy sets mfa_enforced."]
      : []),
  ];
}

/** What a returning user's check says of a required property they lack. */
function missingProperty(facts: ConfigFacts): string[] {
  const required = [...facts.required];
  return required.length > 0
    ? [
        `Warns, and still passes, when the user lacks a property the schema requires (${required.join(
          ", ",
        )}) and no ${screenOf(facts.places)} asks for it.`,
      ]
    : [];
}

/** Which removals shut out the people of a check, so that accepting one accepts it too. */
const coveredBy = (removed: readonly Removal[], { id }: CheckName): string[] =>
  removed
    .filter((removal) => removal.covers?.(id))
    .map((removal) => `Accepting ${removal.id} accepts this check too.`);

/** What the provider's stand-in sends for a connection. */
function standIn(connection: ConnectionInfo): string {
  return sendsOnlyItsOwnClaims(connection)
    ? `A stand-in answers for ${connection.slug}. It sends only the claims ${connection.template} sends, for the scopes the connection asks for, so a mapping to a claim it never sends fails.`
    : `A stand-in answers for ${connection.slug}, and sends every claim the mapping names.`;
}

/** A promise of `checks.json` as a check: what it is read against, and what it asks of them. */
function promised(
  declared: DeclaredPromise,
  walks: readonly { id: string }[],
  revert: boolean,
  app: AppSettings | undefined,
): ListedCheck {
  const { promise, origin, dropped } = declared;
  const ends = endOf(promise);
  const asserts: string[] = [];
  if (ends === "refused") {
    asserts.push(
      "None of them gets a session, and nobody new is left with an account. They are turned away for who they are: a name that is taken, too many requests or a page that does not say so is no refusal, and leaves this unverified.",
    );
    if (app) {
      asserts.push("Zitadel has no session for them either, whatever the app's pages say.");
    }
  }
  if (ends === "signed_in") {
    asserts.push("Each of them gets in, and the check they are read from holds.");
  }
  if (promise.enrolls) {
    asserts.push(`Each of them creates a ${promise.enrolls} on the way in.`);
  }
  if (promise.from_provider) {
    asserts.push(
      `The provider fills ${promise.from_provider.join(", ")}, and no ${
        app ? "page" : "step"
      } asks the person for it.`,
    );
  }
  if (promise.factors) {
    asserts.push(
      `Every session holds at least ${promise.factors === 1 ? "one factor type" : "two factor types"}.`,
    );
    if (promise.who === "everyone" && promise.factors === 2 && promise.after !== "revert") {
      asserts.push("The skip-link check (mfa) holds too, so MFA has to be on.");
    }
  }
  const subjects = subjectsOf(promise, walks);
  const notes: string[] = [];
  if (promise.after === "revert" && !revert) {
    notes.push("Not verified without the way back: it is read after a revert.");
  } else if (subjects.length > 0) {
    notes.push(`Read from what these checks' walks came to: ${subjects.join(", ")}.`);
  } else {
    notes.push(
      `Nobody in this list stands for them (${absent(promise)}), so it ${
        ends === "refused" ? "is not verified" : "fails"
      }.`,
    );
  }
  if (dropped) {
    notes.push(
      "The change removes this promise from checks.json. It is still checked, and fails until it is accepted by name, even while it holds.",
    );
  } else if (origin) {
    notes.push(`Checked ${origin}.`);
  }
  return { ...promiseName(declared), asserts, notes };
}
