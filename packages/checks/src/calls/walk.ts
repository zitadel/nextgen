import { chooseAction, describeLack, lacking, leavesPassword, type Screen } from "../choose";
import type { IdpDouble } from "../idp";
import type {
  Credential,
  JourneyIntent,
  JourneyResult,
  Person,
  StuckStep,
  UserFacts,
} from "../login";
import { solveSignupPow } from "../pow";
import { visitProvider } from "../provider";
import { readSession } from "../session";
import { attributesOf, fieldFor, isCredentialField, knowing, type AskedField } from "../values";
import {
  SignInCallError,
  type SignInAction,
  type SignInAnswer,
  type SignInCalls,
  type SignInStep,
} from "./driver";

const MAX_HOPS = 10;

/** The refusals that say somebody may not get in this way, whatever they type. */
const NOT_LET_IN: ReadonlySet<string | undefined> = new Set([
  "sign_up.closed",
  "sign_in.no_account",
  "sign_in.method_not_allowed",
  "sign_in.refused",
]);

/** What the walk calls the moments of a sign-in, which have no name of their own. */
const SIGN_IN = "sign-in";
const SIGN_UP = "sign-up";
const NEW_PASSKEY = "new passkey";
const SECOND_FACTOR = "second factor";

/** The action that lets somebody new sign up with a credential. */
const SIGNS_UP: Record<Credential, string> = {
  password: "password",
  passkey: "passkey_register",
};

/**
 * Walk one person through the sign-in calls, on a page that shows what the
 * server's last answer lists and nothing else: the login every app that uses
 * the calls has to be able to draw. It ends with a session or where no action
 * of an answer is open to this person.
 */
export async function walkCalls(
  calls: SignInCalls,
  person: Person,
  intent: JourneyIntent,
  facts: UserFacts,
  idp: IdpDouble,
): Promise<JourneyResult> {
  const { target } = calls;
  const { sso } = intent;
  const trail: string[] = [];
  const asked = new Map<string, string>();
  const enrolled: Credential[] = [];
  let skippedAt: string | undefined;
  let name = intent.purpose === "register" ? SIGN_UP : SIGN_IN;
  let screen: Screen = { name, fields: [], actions: [] };
  /** The password proof they gave, to try whether giving it twice is enough. */
  let proven: SignInStep | undefined;
  let backFromProvider = false;

  const fail = (
    failure: string,
    stopped: NonNullable<JourneyResult["stopped"]>,
    more: Pick<JourneyResult, "refusal" | "stuck" | "closed" | "inconclusive"> = {},
  ): JourneyResult => ({
    ok: false,
    trail,
    failure,
    stopped,
    signedIn: false,
    factors: [],
    asked,
    enrolled,
    skippedAt,
    ...more,
  });
  const stuckAt = (why: StuckStep["why"], error?: string): StuckStep => ({
    step: screen.name,
    why,
    fields: screen.fields.map((field) => field.name),
    offers: screen.actions.map(({ name: action, kind }) => ({ name: action, kind })),
    lacks: lacking(screen, person.holds(), intent.purpose),
    ...(error ? { error } : {}),
  });
  /** Types a value into every field, as the person. */
  const fill = (): Map<AskedField, unknown> => {
    const hadPassword = person.hasPassword();
    const leaves = leavesPassword(screen, person.holds(), intent);
    const typed = new Map<AskedField, unknown>();
    for (const field of screen.fields) {
      if (leaves && isCredentialField(field)) {
        continue;
      }
      if (!field.read_only && field.value === undefined && !asked.has(field.name)) {
        asked.set(field.name, screen.name);
      }
      typed.set(field, person.valueFor(knowing(field, facts.properties.get(field.name))));
    }
    if (!hadPassword && person.hasPassword()) {
      enrolled.push("password");
    }
    return typed;
  };

  try {
    let answer =
      intent.purpose === "register" ? await calls.signUp(facts.userType) : await calls.signIn();
    for (let hop = 0; hop < MAX_HOPS; hop += 1) {
      if (answer.state === "done") {
        const session = readSession(answer.session ?? {});
        return { ok: true, trail, signedIn: true, ...session, asked, enrolled, skippedAt };
      }
      screen = shown(name, answer, facts);

      if (sso && !backFromProvider) {
        const offered = answer.actions.some(({ connection }) => connection?.slug === sso.slug);
        if (!offered) {
          trail.push(`${name} ✗`);
          const why = calls.knowsProviders
            ? undefined
            : "the sign-in calls of this server do not know identity providers yet";
          return fail(`${name} does not offer ${sso.slug}${why ? `: ${why}` : ""}`, "stuck", {
            stuck: stuckAt("provider", why),
            ...(why ? { inconclusive: true } : {}),
          });
        }
        trail.push(`${name} → sign in with ${sso.slug}`);
        answer = await throughProvider(calls, answer.attempt_id, sso, idp);
        backFromProvider = true;
        name = `after ${sso.slug}`;
        continue;
      }

      if (intent.skipSecondFactor && name === SECOND_FACTOR && !skippedAt) {
        // No answer offers a way around it, so what is left to someone who
        // tries is to go on with what they have: the same proof again.
        skippedAt = name;
        trail.push(`${name} → go on without it`);
        const again = await calls.verify(answer.attempt_id, proven).catch((error: unknown) => {
          if (error instanceof SignInCallError && NOT_LET_IN.has(error.code)) {
            return undefined;
          }
          throw error;
        });
        if (again?.state === "done") {
          answer = again;
          continue;
        }
        return fail("the server gives no session for the first factor alone", "refused");
      }

      // The answer lists every way to sign up, so one it leaves out is not there.
      if (
        name === SIGN_UP &&
        intent.by &&
        !answer.actions.some(({ type }) => intent.by && type === SIGNS_UP[intent.by])
      ) {
        trail.push(`${name} ✗`);
        return fail(
          `${name} takes no ${intent.by} (it offers ${answer.actions.map(({ type }) => type).join(", ") || "nothing"})`,
          "stuck",
          { stuck: stuckAt("nothing") },
        );
      }

      const choice = chooseAction(screen, person.holds(), intent);
      if ("stuck" in choice) {
        trail.push(`${name} ✗`);
        return fail(choice.stuck, "stuck", { stuck: stuckAt("nothing") });
      }
      const action = answer.actions.find(({ type }) => type === choice.action);

      // A ceremony the browser can run at once.
      if (action?.options) {
        const creates = action.type === "passkey_register";
        const passkey = creates
          ? person.authenticator.create(action.options)
          : person.authenticator.get(action.options);
        if (creates && !enrolled.includes("passkey")) {
          enrolled.push("passkey");
        }
        trail.push(`${name} → ${creates ? "create passkey" : "use passkey"}`);
        answer = await calls.verify(answer.attempt_id, { passkey });
        name = SECOND_FACTOR;
        continue;
      }

      const typed = fill();
      if (name === SIGN_UP) {
        const captcha = answer.captcha;
        if (captcha && (captcha.provider !== "zitadel_pow" || !captcha.challenge)) {
          return fail(
            `sign-up asks for a ${captcha.provider} captcha, which the checks cannot solve`,
            "broken",
          );
        }
        trail.push(`${name} → ${choice.action}${captcha ? " (solved the sign-up challenge)" : ""}`);
        const password = choice.action === "password" ? secret(typed) : undefined;
        proven = { identifier: loginName(typed, facts), password };
        answer = await calls.createAccount({
          schema: facts.userType,
          attempt_id: answer.attempt_id,
          attributes: entered(typed),
          password,
          captcha: captcha?.challenge && (await solveSignupPow(captcha.challenge, target.signal)),
        });
        name = password === undefined ? NEW_PASSKEY : SECOND_FACTOR;
        continue;
      }
      trail.push(`${name} → ${choice.action}`);
      if (choice.action === "collect") {
        answer = await calls.verify(answer.attempt_id, { attributes: entered(typed) });
      } else {
        proven = { identifier: loginName(typed, facts), password: secret(typed) };
        answer = await calls.verify(answer.attempt_id, proven);
      }
      name = SECOND_FACTOR;
    }
    return fail(`did not finish within ${MAX_HOPS} steps`, "broken");
  } catch (error) {
    if (!(error instanceof SignInCallError) || error.broken) {
      return fail(error instanceof Error ? error.message : String(error), "broken");
    }
    // The server took the call and said no, which is its answer to this person.
    trail.push(`${name} ✗`);
    if (error.code === "sign_up.closed" && intent.purpose === "register") {
      return fail(`sign-up is closed: ${error.message}`, "refused", { closed: "register" });
    }
    const stuck = stuckAt("refused", error.message);
    const why = stuck.lacks.length > 0 ? ` (${describeLack(screen, stuck.lacks)})` : "";
    return fail(`refused at "${name}": ${error.message}${why}`, "refused", {
      refusal: { step: name, error: error.message },
      stuck,
      ...(NOT_LET_IN.has(error.code) ? {} : { inconclusive: true }),
    });
  }
}

/** A page that shows what an answer lists: its inputs, and a button for each action. */
function shown(name: string, answer: SignInAnswer, facts: UserFacts): Screen {
  const screen: Screen = { name, fields: [...(answer.fields ?? [])], actions: [] };
  if (name === SIGN_UP && !answer.fields) {
    // A server that does not say what to ask for leaves it to the app, which
    // asks for what an account needs.
    screen.fields = [
      ...new Set([...(facts.identifier ? [facts.identifier] : []), ...facts.required]),
    ].map((property) => fieldFor(property, facts.properties.get(property)));
  }
  for (const action of answer.actions) {
    if (action.type === "password") {
      const { min, max } = action.password_length ?? facts.passwordLength;
      screen.fields.push(...loginNameField(name, action, facts), {
        name: "password",
        type: "password",
        autocomplete: name === SIGN_UP ? "new-password" : "current-password",
        validation: { min_length: min, max_length: max },
      });
    }
    const submits = action.type === "password" || action.type === "collect";
    screen.actions.push({
      name: action.connection?.slug ?? action.type,
      kind: submits ? "submit" : action.type,
      ...(submits ? { primary: true } : {}),
    });
  }
  return screen;
}

/**
 * The login name a password belongs to. A server that names no field for it
 * asks for it on the page a sign-in starts on, and knows the person later.
 */
function loginNameField(name: string, action: SignInAction, facts: UserFacts): AskedField[] {
  if (name === SIGN_UP || (name !== SIGN_IN && !action.identifier)) {
    return [];
  }
  const property = facts.identifier ?? action.identifier?.name ?? "identifier";
  return [
    { ...fieldFor(property, facts.properties.get(property)), ...action.identifier, name: property },
  ];
}

const secret = (typed: Map<AskedField, unknown>): string | undefined =>
  [...typed].find(([field]) => isCredentialField(field))?.[1] as string | undefined;

const loginName = (typed: Map<AskedField, unknown>, facts: UserFacts): string | undefined =>
  [...typed].find(([field]) => field.name === facts.identifier)?.[1] as string | undefined;

/** What the person entered as the user's content. */
const entered = (typed: Map<AskedField, unknown>): Record<string, unknown> =>
  attributesOf(
    [...typed]
      .filter(([field]) => !isCredentialField(field))
      .map(([field, value]) => [field.name, value]),
  );

/** Leaves for the provider and comes back, as the browser the app's server answers does. */
async function throughProvider(
  calls: SignInCalls,
  attempt: string,
  sso: NonNullable<JourneyIntent["sso"]>,
  idp: IdpDouble,
): Promise<SignInAnswer> {
  idp.enqueue(sso.slug, sso.claims);
  const leaving = await calls.verify(attempt, {
    redirect: { connection: sso.slug, return_to: `${calls.target.origin}/login` },
  });
  const { url, set_cookie: cookie } = leaving.actions.find((action) => action.url) ?? {};
  if (!url || !cookie) {
    throw new Error(`choosing ${sso.slug} answered no address to go to`);
  }
  await visitProvider(calls.target, sso.slug, url, cookie.split(";", 1)[0] ?? "");
  return calls.verify(attempt);
}
