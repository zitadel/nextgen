import {
  CHECKS_FILE,
  ConfigurationError,
  notJson,
  readText,
  type ConfigFacts,
} from "./configuration";
import {
  explainPromiseBreak,
  explainPromiseUnread,
  inChecks,
  inItsOwnWords,
  together,
  type Explanation,
  type Places,
} from "./explain";
import type { Credential, StuckStep } from "./login";
import { holders, PROFILE_PHRASES, type Holder } from "./profiles";
import type { CheckStatus, Verdict } from "./rules";
import { connectionOf, howOf, isOwnWay, OWN_WAYS } from "./ways";

/**
 * What a walk came to, read on its own: before `accept`, and before a
 * returning user is compared with how they fared before the change. A
 * promise is judged against it, so neither accepting a check nor a lockout
 * that was there already keeps a promise.
 */
export interface Outcome {
  /** The person got a session. */
  signedIn: boolean;
  /**
   * The ways the session was proven that Zitadel gave out although the app
   * did not let them in. It keeps no promise that they stay out.
   */
  session?: string[];
  /**
   * How the walk ended when the person did not get what they came for:
   * `refused` by the server, `stuck` on a step they could not answer, or
   * `broken`, which says nothing about the person.
   */
  stopped?: "refused" | "stuck" | "broken";
  /**
   * The person was refused or stuck for a reason that does not say whether
   * people like them may get in, such as a name that is taken. It keeps no
   * promise that they stay out.
   */
  inconclusive?: true;
  /**
   * How someone new got in, where the sign-up itself turned them away: `by
   * typing who they are into the sign-in`.
   */
  by?: string;
  /** Someone new has an account now, though the sign-up did not get them in. */
  created?: true;
  /** Why the walk does not hold on its own terms; empty when it does. */
  problems: string[];
  /** The ways the session was proven: `password`, `passkey`, `sso`. */
  methods: string[];
  /** The factor types the session holds, as the server counts them. */
  factorTypes: number;
  /** What the person created on the way in: a passkey, a password. */
  enrolled: Credential[];
  /** Properties a step made the person type, by the step that asked. */
  asked: Record<string, string>;
  /** Properties that arrived from the provider's claims without the person typing them. */
  fromProvider: string[];
  /** The step the walk could not get past. */
  stuck?: StuckStep;
}

/**
 * Something a project says must stay true of its login, whatever the flows
 * look like: who, doing what, and how it must end. `.zitadel/checks.json`
 * holds them, and each is a check of its own (`promise:<name>`).
 *
 * @example
 * { "name": "no-self-registration", "who": "new", "does": "sign_up", "ends": "refused" }
 */
export interface CheckPromise {
  /** Names the promise in its check id; lowercase letters, digits, `-` and `_`. */
  name: string;
  /**
   * Whom the promise is about. `new`: someone without an account. `everyone`:
   * every person the run tries with. `password`, `password+passkey` or
   * `passkey`: a returning user who holds exactly that. A connection's slug:
   * someone who already has an account through it. A connection whose slug
   * is one of these words is `connection:` and its slug: `connection:password`.
   */
  who: string;
  /** What a new person does; `sign_up` when left out. Returning users sign in. */
  does?: "sign_up" | "sign_in";
  /**
   * The way a new person takes: `password`, `passkey`, or a connection's slug.
   * Every way when left out.
   */
  with?: string;
  /** Read the promise after the way back (`--revert`) instead of under the change. */
  after?: "revert";
  /** How it must end: with a session, or without one. */
  ends?: "signed_in" | "refused";
  /** What the person must come to hold on the way in. */
  enrolls?: Credential;
  /** Properties the provider must fill, without a step asking the person. */
  from_provider?: string[];
  /** The fewest factor types a session may hold. */
  factors?: 1 | 2;
}

const KEYS = new Set([
  "name",
  "who",
  "does",
  "with",
  "after",
  "ends",
  "enrolls",
  "from_provider",
  "factors",
]);

const isProfile = (who: string): boolean => who in PROFILE_PHRASES;
/** What a profile's check is about: `password`, whichever user schema the person is of. */
const profileOf = (id: string): string | undefined =>
  /^(?:revert:)?profile:(?:.+:)?([^:]+)$/.exec(id)?.[1];
const isNew = (who: string): boolean => who === "new";
const isEveryone = (who: string): boolean => who === "everyone";

/**
 * Read `.zitadel/checks.json`. Strict on purpose: a misspelt key would leave
 * a promise that says less than its author meant, and passes.
 */
export function parsePromises(raw: string, path: string): CheckPromise[] {
  const fail = (message: string): never => {
    throw new ConfigurationError(path, message);
  };
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch (error) {
    return fail(notJson(error));
  }
  if (!isRecord(parsed)) {
    return fail('must be an object with "promises"');
  }
  for (const key of Object.keys(parsed)) {
    if (key !== "promises" && key !== "app" && key !== "$schema") {
      fail(`"${key}" is not something checks.json holds; it holds "promises" and "app"`);
    }
  }
  const list = parsed.promises ?? [];
  if (!Array.isArray(list)) {
    return fail('"promises" must be a list');
  }
  const names = new Set<string>();
  return list.map((entry, index) => {
    const at = (message: string): never => fail(`promise ${index + 1}: ${message}`);
    if (!isRecord(entry)) {
      return at("must be an object");
    }
    for (const key of Object.keys(entry)) {
      if (!KEYS.has(key)) {
        at(`"${key}" is not a key a promise has (${[...KEYS].join(", ")})`);
      }
    }
    const promise = entry as Partial<Record<keyof CheckPromise, unknown>>;
    const { name, who } = promise;
    if (typeof name !== "string" || !/^[a-z0-9][a-z0-9_-]*$/.test(name)) {
      return at('"name" must be lowercase letters, digits, "-" and "_"');
    }
    if (names.has(name)) {
      at(`the name "${name}" is taken by an earlier promise`);
    }
    names.add(name);
    if (typeof who !== "string" || who === "") {
      return at(
        '"who" must be "new", "everyone", "password", "password+passkey", "passkey" or a connection\'s slug',
      );
    }
    oneOf(promise.does, ["sign_up", "sign_in"], "does", at);
    oneOf(promise.after, ["revert"], "after", at);
    oneOf(promise.ends, ["signed_in", "refused"], "ends", at);
    oneOf(promise.enrolls, ["password", "passkey"], "enrolls", at);
    oneOf(promise.factors, [1, 2], "factors", at);
    if (promise.with !== undefined && (typeof promise.with !== "string" || promise.with === "")) {
      at('"with" must be "password", "passkey" or a connection\'s slug');
    }
    const provided = promise.from_provider;
    if (
      provided !== undefined &&
      !(
        Array.isArray(provided) &&
        provided.length > 0 &&
        provided.every((item) => typeof item === "string")
      )
    ) {
      at('"from_provider" must be a list of property names');
    }
    if ((promise.does !== undefined || promise.with !== undefined) && !isNew(who)) {
      at('"does" and "with" say how a new person comes in; they need "who": "new"');
    }
    if (promise.after === "revert" && promise.does === "sign_up") {
      at("nobody signs up after a revert; the people it is about sign in");
    }
    const session =
      promise.enrolls !== undefined || provided !== undefined || promise.factors !== undefined;
    if (promise.ends === undefined && !session) {
      at('says nothing: give "ends", "enrolls", "from_provider" or "factors"');
    }
    if (promise.ends === "refused" && session) {
      at('"enrolls", "from_provider" and "factors" describe a sign-in; "ends": "refused" has none');
    }
    return entry as unknown as CheckPromise;
  });
}

/**
 * The promises a configuration makes: what its `.zitadel/checks.json` holds,
 * or none when it has no such file.
 *
 * @param configDir - The folder that holds `.zitadel/`.
 */
export async function readPromises(configDir: string): Promise<CheckPromise[]> {
  const raw = await readText(configDir, CHECKS_FILE);
  return raw === undefined ? [] : parsePromises(raw, CHECKS_FILE);
}

function oneOf(
  value: unknown,
  allowed: readonly unknown[],
  key: string,
  at: (message: string) => never,
): void {
  if (value !== undefined && !allowed.includes(value)) {
    at(`"${key}" must be ${allowed.map((item) => JSON.stringify(item)).join(" or ")}`);
  }
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

/** A promise as a run checks it: under which id, and where it comes from. */
export interface DeclaredPromise {
  /** `promise:<name>`, or `promise-before:<name>` for wording the change replaced. */
  id: string;
  promise: CheckPromise;
  /** Said of a promise that is not in the change's own file as it stands. */
  origin?: string;
  /**
   * Set on a promise the change drops from `checks.json`. Dropping one is a
   * change of its own: it fails, even while it still holds, until it is
   * accepted by name, so a reviewer sees it.
   */
  dropped?: true;
}

/**
 * The promises a run checks: the change's, and the ones the configuration
 * before it made. A change cannot get out of a promise by editing the file:
 * one it drops is still checked, and fails until it is accepted by name; one
 * it rewrites is checked in both wordings.
 */
export function declaredPromises(
  before: readonly CheckPromise[] | undefined,
  change: readonly CheckPromise[],
): DeclaredPromise[] {
  const declared: DeclaredPromise[] = change.map((promise) => ({
    id: `promise:${promise.name}`,
    promise,
  }));
  for (const promise of before ?? []) {
    const now = change.find((candidate) => candidate.name === promise.name);
    if (!now) {
      declared.push({
        id: `promise:${promise.name}`,
        promise,
        origin: "the change removes this promise from checks.json",
        dropped: true,
      });
    } else if (!same(now, promise)) {
      declared.push({
        id: `promise-before:${promise.name}`,
        promise,
        origin: "as checks.json worded it before the change",
      });
    }
  }
  return declared;
}

/**
 * The promises already in force before the change: the ones it keeps as
 * they were, or all of the change's when there is nothing to compare with.
 * Only these change what a derived check expects, so a change cannot wave
 * through a new refusal by promising it in the same breath.
 */
export function promisesInForce(
  before: readonly CheckPromise[] | undefined,
  change: readonly CheckPromise[],
): CheckPromise[] {
  if (!before) {
    return [...change];
  }
  return change.filter((promise) => before.some((candidate) => same(candidate, promise)));
}

function same(a: CheckPromise, b: CheckPromise): boolean {
  const canonical = (promise: CheckPromise) =>
    JSON.stringify(Object.entries(promise).sort(([left], [right]) => left.localeCompare(right)));
  return canonical(a) === canonical(b);
}

/** The profiles promises name: states the project says it has users in. */
export function promisedProfiles(promises: readonly CheckPromise[]): string[] {
  return [...new Set(promises.map((promise) => promise.who).filter(isProfile))];
}

/**
 * The returning users that promises are about under a schema the change adds.
 * Nobody has an account there before the change, so a run that compares with
 * it would leave them out, and what a promise says of them with them.
 */
export function addedHolders(
  facts: ConfigFacts,
  before: Pick<ConfigFacts, "schemas"> | undefined,
  promises: readonly CheckPromise[],
): Holder[] {
  return holders(facts, promisedProfiles(promises)).flatMap((holder) => {
    const { userType: of } = holder.facts;
    const isAdded = before !== undefined && of !== undefined && !before.schemas.has(of);
    return isAdded && isPromised(promises, holder) ? [{ ...holder, of }] : [];
  });
}

/**
 * Whether some promise is about returning users like these.
 *
 * @param after - Only count promises about this moment.
 */
export const isPromised = (
  promises: readonly CheckPromise[],
  { profile }: Pick<Holder, "profile">,
  after?: CheckPromise["after"],
): boolean =>
  promises.some(
    (promise) =>
      (promise.who === profile.key || isEveryone(promise.who)) &&
      (after === undefined || promise.after === after),
  );

/** What new people try to sign up with beside the connections. */
export interface SignUpTries {
  ways: Credential[];
  /**
   * The ways they try only because a promise is about new people whichever
   * way they take. Nothing says that the login offers these.
   */
  extra: ReadonlySet<Credential>;
  /**
   * The same ways, where a promise says that nobody new signs up, each as a
   * promise of its own. No check was derived for these, so being turned away
   * is what they show, also when the change brings the promise.
   */
  probes: CheckPromise[];
}

/**
 * New people try what the configuration has them choose, what the one before
 * it did, since a change that takes that away has to say so, and what a
 * promise names. A promise about new people that names no way is about every
 * way there might be: the one people are shown can keep it, or be closed,
 * while another does not.
 */
export function signUpTries(
  facts: Pick<ConfigFacts, "signsUpWith" | "maySignUpWith">,
  before: Pick<ConfigFacts, "signsUpWith"> | undefined,
  promises: readonly CheckPromise[],
): SignUpTries {
  const tried = new Set<string | undefined>([
    facts.signsUpWith,
    before?.signsUpWith,
    ...promises.filter(({ who }) => isNew(who)).map((promise) => promise.with),
  ]);
  const closing = promises.find(closesSignUp);
  const extra = new Set(
    promises.some(isAboutEveryWay) ? facts.maySignUpWith.filter((way) => !tried.has(way)) : [],
  );
  return {
    ways: OWN_WAYS.filter((way) => tried.has(way) || extra.has(way)),
    extra,
    probes: closing
      ? [...extra].map((way): CheckPromise => ({ ...closing, who: "new", with: way }))
      : [],
  };
}

/** Whether a promise is about new people, whichever way they take. */
const isAboutEveryWay = ({ who, with: way }: CheckPromise): boolean =>
  (isNew(who) || isEveryone(who)) && way === undefined;

/** What proved the session somebody got, also one that only the app did not let them in with. */
const provenBy = ({ signedIn, methods, session }: Outcome): string[] =>
  signedIn ? methods : (session ?? []);

/** Whether somebody new signed up with `way`, and not with something else instead. */
export const signedUpWith = (way: Credential, outcome: Outcome): boolean =>
  provenBy(outcome).includes(way) &&
  // Whoever chose a password on the way did not sign up with a passkey alone.
  (way !== "passkey" || !outcome.enrolled.includes("password"));

/** Whether a promise says that nobody new signs up, whichever way they try. */
const closesSignUp = (promise: CheckPromise): boolean =>
  isAboutEveryWay(promise) &&
  promise.ends === "refused" &&
  promise.does !== "sign_in" &&
  promise.after === undefined;

/** How a promise must end, when it says so or implies it. */
export function endOf(promise: CheckPromise): CheckPromise["ends"] {
  return (
    promise.ends ??
    (promise.enrolls !== undefined || promise.from_provider !== undefined ? "signed_in" : undefined)
  );
}

/**
 * The ids of the checks a promise is read against, out of the ones a run
 * produced. Someone with an account through a connection is whoever signed
 * up with it before the change, or, where nobody did, whoever signed up with
 * it under the change and comes back. A returning user by what they hold is
 * one of each user schema.
 */
export function subjectsOf(
  promise: CheckPromise,
  results: readonly Pick<PromiseSubject, "id" | "outcome">[],
): string[] {
  const { who } = promise;
  const way = promise.with;
  const pick = (test: (id: string) => boolean) => results.map((result) => result.id).filter(test);
  const first = (...candidates: string[]) => {
    const found = candidates
      .map((candidate) => results.find((result) => result.id === candidate))
      .filter((result) => result !== undefined);
    const chosen = found.find((result) => result.outcome) ?? found[0];
    return chosen ? [chosen.id] : [];
  };
  if (promise.after === "revert") {
    if (isEveryone(who)) {
      return pick((id) => /^revert:(existing|new|profile):/.test(id));
    }
    if (isNew(who)) {
      return pick((id) => (way ? id === `revert:new:${way}` : id.startsWith("revert:new:")));
    }
    return isProfile(who)
      ? pick((id) => id.startsWith("revert:") && profileOf(id) === who)
      : first(`revert:existing:${who}`, `revert:new:${who}`);
  }
  if (isEveryone(who)) {
    return pick((id) => /^(signup|signin|existing|profile):/.test(id));
  }
  if (isNew(who)) {
    const prefix = promise.does === "sign_in" ? "signin:" : "signup:";
    return pick((id) => (way ? id === `${prefix}${way}` : id.startsWith(prefix)));
  }
  return isProfile(who)
    ? pick((id) => id.startsWith("profile:") && profileOf(id) === who)
    : first(`existing:${who}`, `signin:${who}`);
}

/**
 * Whether what a walk came to shows that people like this stay out: they were
 * turned away, for a reason that is about them, and left nothing behind.
 * Anything else that kept them from a session keeps no promise.
 */
const stayedOut = (outcome: Outcome): boolean =>
  !outcome.signedIn &&
  !outcome.session &&
  !outcome.created &&
  outcome.stopped !== "broken" &&
  !outcome.inconclusive;

/**
 * Whether what a walk came to keeps a promise that people are refused. One
 * about signing up with a credential also holds where the login let them in
 * with another one: nobody signs up with a password where all they get is a
 * passkey.
 */
export function refusalHolds(promise: CheckPromise, outcome: Outcome): boolean {
  const { enrolled } = outcome;
  const methods = provenBy(outcome);
  const way = promise.with;
  return (
    stayedOut(outcome) ||
    (isOwnWay(way) &&
      promise.does !== "sign_in" &&
      promise.after === undefined &&
      methods.length > 0 &&
      !methods.includes(way) &&
      !enrolled.includes(way))
  );
}

/** A check of the run, as far as judging a promise needs it. */
export interface PromiseSubject {
  id: string;
  title: string;
  status: CheckStatus;
  reason?: string;
  /** What the check's own failure means, for a promise it breaks to say the same. */
  explanation?: string;
  suggestedFix?: string;
  outcome?: Outcome;
}

/** What a promise came to, with what it means when it is not kept. */
export type PromiseVerdict = Verdict & Partial<Explanation>;

/** Nowhere to point a fix at: what judging a promise without its configuration has. */
const NOWHERE: Places = { flows: new Map(), connections: new Map() };

/** One way a subject breaks a promise: in the engine's words, and explained. */
interface Broken {
  text: string;
  explained: Explanation;
}

/**
 * Whether a promise is kept. It is read against what each walk came to on
 * its own, never against a status someone accepted. A promise the run had
 * nobody to try with is unverified, not kept.
 */
export function judgePromise(input: {
  promise: CheckPromise;
  results: readonly PromiseSubject[];
  /** Whether the run had `--revert`. */
  revert: boolean;
  /** Where the configuration keeps what a fix would change. */
  places?: Places;
}): PromiseVerdict {
  const { promise, results } = input;
  const places = input.places ?? NOWHERE;
  if (promise.after === "revert" && !input.revert) {
    return {
      status: "unverified",
      reason: "needs --revert: without it this run does not go the way back",
      ...explainPromiseUnread({ kind: "needs_revert" }),
    };
  }
  const ends = endOf(promise);
  const ids = subjectsOf(promise, results);
  const subjects = results.filter((result) => ids.includes(result.id));
  const broken: string[] = [];
  const explained: Explanation[] = [];
  const unknown: string[] = [];
  const held: string[] = [];
  if (subjects.length === 0) {
    const why = absent(promise);
    const nobody = `nobody to read it against: ${why}`;
    // Someone who must get in and is not even tried is locked out. Someone
    // who must be refused and is not tried shows nothing.
    if (ends === "refused") {
      unknown.push(nobody);
    } else {
      broken.push(nobody);
      explained.push(explainPromiseBreak({ kind: "nobody", why }, places));
    }
  }
  // The same problem on several checks is said once, with all of them named.
  const problems = new Map<string, { ids: string[]; explained: Explanation }>();
  for (const subject of subjects) {
    const read = readSubject(promise, ends, subject, places);
    for (const problem of read.broken) {
      const known = problems.get(problem.text);
      if (known) {
        known.ids.push(subject.id);
      } else {
        problems.set(problem.text, { ids: [subject.id], explained: problem.explained });
      }
    }
    if (read.broken.length > 0) {
      continue;
    }
    if (read.unknown) {
      unknown.push(`${subject.id}: ${read.unknown}`);
    } else if (read.held) {
      held.push(subject.id);
    }
  }
  for (const [problem, { ids, explained: what }] of problems) {
    broken.push(`${ids.join(", ")}: ${problem}`);
    // Where the promise is about several walks, say which of them it is.
    explained.push(subjects.length > 1 ? inChecks(what, ids) : what);
  }
  // Two factor types for everyone is also the floor: what the server does
  // with someone who takes the skip link.
  if (isEveryone(promise.who) && promise.factors === 2 && promise.after !== "revert") {
    const floor = results.find((result) => result.id === "mfa");
    if (!floor) {
      broken.push(
        "MFA is not on in this configuration (mfa_enforced), so the server holds nobody to two factor types",
      );
      explained.push(explainPromiseBreak({ kind: "mfa_off" }, places));
    } else if (floor.status === "failed") {
      broken.push(`mfa: ${floor.reason ?? "failed"}`);
      explained.push(ownExplanation(floor, floor.reason ?? "failed"));
    } else if (floor.status === "unverified") {
      unknown.push(`mfa: ${floor.reason ?? "not verified"}`);
    } else {
      held.push("mfa");
    }
  }
  if (broken.length > 0) {
    return { status: "failed", reason: broken.join("; "), ...together(explained) };
  }
  if (unknown.length > 0) {
    const reason = unknown.join("; ");
    return { status: "unverified", reason, ...explainPromiseUnread({ kind: "unknown", reason }) };
  }
  if (held.length === 0) {
    return {
      status: "unverified",
      reason: "nobody got in during this run, so no session shows it",
      ...explainPromiseUnread({ kind: "nobody_got_in" }),
    };
  }
  return { status: "passed", note: `held for ${held.join(", ")}` };
}

/** What a check says of its own failure, or the engine's words for it where it says nothing. */
function ownExplanation(subject: PromiseSubject, text: string): Explanation {
  return subject.explanation
    ? {
        explanation: subject.explanation,
        ...(subject.suggestedFix ? { suggestedFix: subject.suggestedFix } : {}),
      }
    : inItsOwnWords(text);
}

function readSubject(
  promise: CheckPromise,
  ends: CheckPromise["ends"],
  subject: PromiseSubject,
  places: Places,
): { broken: Broken[]; unknown?: string; held?: boolean } {
  const { outcome } = subject;
  if (!outcome) {
    return {
      broken: [],
      unknown: `could not be checked (${subject.reason ?? "no reason given"})`,
    };
  }
  const session = outcome.methods.join(" + ") || "no factor";
  if (ends === "refused") {
    if (refusalHolds(promise, outcome)) {
      return { broken: [], held: true };
    }
    const by = outcome.by ? ` ${outcome.by}` : "";
    if (outcome.signedIn) {
      return {
        broken: [
          {
            text: `got in${by} (signed in with ${session})`,
            explained: explainPromiseBreak({ kind: "got_in", session, by }, places),
          },
        ],
      };
    }
    const why = outcome.problems.join("; ") || "no reason given";
    if (outcome.session) {
      return {
        broken: [
          {
            text: `Zitadel signed them in, and only the app kept them out (${why})`,
            explained: explainPromiseBreak({ kind: "lost" }, places),
          },
        ],
      };
    }
    if (outcome.created) {
      return {
        broken: [
          {
            text: `they have an account now, though they did not get in (${why})`,
            explained: explainPromiseBreak({ kind: "created", why }, places),
          },
        ],
      };
    }
    return {
      broken: [],
      unknown:
        outcome.stopped === "broken"
          ? `the walk broke before it could tell (${why})`
          : `they did not get in, for a reason that does not say they may not (${why})`,
    };
  }
  if (ends === "signed_in" && (!outcome.signedIn || outcome.problems.length > 0)) {
    const text = outcome.problems.join("; ") || "did not get in";
    // The promise is broken by what broke the walk: say what the walk's own check says.
    return { broken: [{ text, explained: ownExplanation(subject, text) }] };
  }
  if (!outcome.signedIn) {
    // A promise about sessions has nothing to read where there is none.
    return { broken: [] };
  }
  const broken: Broken[] = [];
  if (promise.enrolls && !outcome.enrolled.includes(promise.enrolls)) {
    broken.push({
      text: `got in without creating a ${promise.enrolls} (signed in with ${session})`,
      explained: explainPromiseBreak(
        { kind: "not_enrolled", credential: promise.enrolls, session },
        places,
      ),
    });
  }
  // The way in a walk took is what its check's id ends on.
  const [, way] = /^(?:revert:)?(?:signup|signin|existing|new):(.+)$/.exec(subject.id) ?? [];
  const connection = way && connectionOf(way);
  for (const property of promise.from_provider ?? []) {
    if (!outcome.fromProvider.includes(property)) {
      const step = outcome.asked[property];
      broken.push({
        text: step
          ? `"${property}" did not come from the provider: the person had to type it on step "${step}"`
          : `"${property}" did not come from the provider: no claim landed in it`,
        explained: explainPromiseBreak(
          {
            kind: "not_from_provider",
            property,
            ...(step ? { askedOn: step } : {}),
            ...(connection ? { connection } : {}),
          },
          places,
        ),
      });
    }
  }
  if (promise.factors && outcome.factorTypes < promise.factors) {
    const got = countOf(outcome.factorTypes);
    const wanted = countOf(promise.factors);
    broken.push({
      text: `got in on ${got} (${session}), not ${wanted}`,
      explained: explainPromiseBreak({ kind: "factors", got, wanted, session }, places),
    });
  }
  return { broken, held: true };
}

const countOf = (count: number): string =>
  count === 1 ? "one factor type" : `${count === 2 ? "two" : count} factor types`;

/** Why no check stands for the people a promise is about. */
export function absent(promise: CheckPromise): string {
  const { who } = promise;
  if (isNew(who)) {
    const what = promise.does === "sign_in" ? "signed in again" : "signed up";
    return promise.with
      ? `nobody ${what} ${howOf(promise.with)} in this run; the configuration may not offer it`
      : `nobody ${what} in this run`;
  }
  if (isEveryone(who) || isProfile(who)) {
    return "no check for them ran";
  }
  return `nobody has an account through "${connectionOf(who) ?? who}" in this run: no connection of that name let anyone sign up`;
}

/** A promise as a sentence, for the title of its check. */
export function describePromise(promise: CheckPromise): string {
  const { who } = promise;
  const ends = endOf(promise);
  const subject = isNew(who)
    ? `a new person who ${promise.does === "sign_in" ? "signs in again" : "signs up"}${
        promise.with ? ` ${howOf(promise.with)}` : ""
      }`
    : isEveryone(who)
      ? "everyone"
      : isProfile(who)
        ? `someone who holds ${PROFILE_PHRASES[who]}`
        : `someone with an account through ${connectionOf(who) ?? who}`;
  const tail = promise.after === "revert" ? " after a revert" : "";
  if (ends === "refused") {
    return `${subject} is refused${tail}`;
  }
  if (!ends) {
    return `${subject}, once in, holds ${countOf(promise.factors ?? 1)}${tail}`;
  }
  const extras = [
    promise.enrolls ? `creating a ${promise.enrolls} on the way` : "",
    promise.from_provider
      ? `with ${promise.from_provider.join(" and ")} filled in by the provider`
      : "",
    promise.factors ? `on ${countOf(promise.factors)}` : "",
  ].filter(Boolean);
  return `${subject} gets in${extras.length > 0 ? `, ${extras.join(", ")}` : ""}${tail}`;
}

/**
 * What a check is called once a promise in force says its person must be
 * refused, and they are: the check passes for the opposite of what it was
 * derived to show, so its title has to say so.
 */
export function refusedTitle(id: string, name: string): string | undefined {
  const [, after, kind, key] =
    /^(revert:)?(signup|signin|existing|new|profile):(.+)$/.exec(id) ?? [];
  if (!kind || !key) {
    return undefined;
  }
  const tail = `${after ? " after a revert" : ""}, as promised (${name})`;
  switch (kind) {
    case "signup":
      return `A new person cannot sign up ${howOf(key)}${tail}`;
    case "signin":
      return `…and is refused when signing in again${tail}`;
    case "existing":
      return `Someone who signed up ${howOf(key)} before the change is refused${tail}`;
    case "new":
      return `Someone who signed up ${howOf(key)} under the change is refused${tail}`;
    default: {
      const [holds = key, of] = key.split(":").reverse();
      return `Someone ${of ? `of "${of}" ` : ""}who holds ${PROFILE_PHRASES[holds] ?? holds} is refused${tail}`;
    }
  }
}

/**
 * The checks a promise in force expects to end in a refusal, by id, with the
 * promise that says so.
 */
export function expectedRefusals(
  promises: readonly CheckPromise[],
  results: readonly Pick<PromiseSubject, "id" | "outcome">[],
): Map<string, CheckPromise> {
  const expected = new Map<string, CheckPromise>();
  for (const promise of promises) {
    if (endOf(promise) === "refused") {
      for (const id of subjectsOf(promise, results)) {
        expected.set(id, promise);
      }
    }
  }
  return expected;
}
