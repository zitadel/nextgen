import { apiBaseUrl } from "@zitadel/api/runtime/base-url";

import { SoftwareAuthenticator } from "./authenticator";
import {
  FlowCallError,
  FlowDriver,
  type DriverTarget,
  type FlowResponse,
  type FlowStep,
  type SubmitInput,
} from "./driver";
import type { IdpDouble } from "./idp";
import { solveSignupPow } from "./pow";
import type { SessionFactor } from "./rules";
import { asksForHeldPassword, isCredentialField, Persona } from "./values";

const MAX_HOPS = 14;

/** A credential a person can hold and a step can ask for. */
export type Credential = "password" | "passkey";

/** What a person can prove themselves with at one moment. */
export type Holds = Record<Credential, boolean>;

/** A person the checks act as, with a software passkey of their own. */
export class Person extends Persona {
  readonly authenticator: SoftwareAuthenticator;
  /** The provider subject this person signs in as, per connection slug. */
  readonly subjects = new Map<string, string>();
  userId: string | undefined;

  constructor(label: string, origin: string, options: { useMinimumLength?: boolean } = {}) {
    super(label, options);
    this.authenticator = new SoftwareAuthenticator(origin);
  }

  /** What they hold right now: it grows when a step has them create a passkey or choose a password. */
  holds(): Holds {
    return { password: this.hasPassword(), passkey: this.authenticator.hasCredential() };
  }
}

export interface JourneyIntent {
  purpose: "login" | "register";
  /** Take a skip link on a second-factor step: what someone dodging MFA does. */
  skipSecondFactor?: boolean;
  /** Sign in through this connection when a step offers it. */
  sso?: { slug: string; claims: Record<string, unknown> };
}

/** The step a walk could not get past, as the person saw it. */
export interface StuckStep {
  step: string;
  /**
   * How the step stopped them. `refused`: the server refused what they did.
   * `nothing`: the step offered nothing they can do. `ended`: the flow ended
   * there without a session. `left`: the only way on led out of what they
   * came for. `provider`: the step asked for a password or a passkey, and
   * they came for a provider no step before it had offered.
   */
  why: "refused" | "nothing" | "ended" | "left" | "provider";
  /** The fields the step asked for, by name. */
  fields: string[];
  /** What the step offered. */
  offers: { name: string; kind: string }[];
  /** What the step asked for that the person does not have. */
  lacks: Credential[];
  /** The server's reason, when it refused what the person did. */
  error?: string;
}

export interface JourneyResult {
  ok: boolean;
  /** Step names in the order the person saw them, with the action taken. */
  trail: string[];
  failure?: string;
  /**
   * How a walk that is not `ok` stopped. `refused`: the server said no, on a
   * step or when the flow was started. `stuck`: a step offered nothing this
   * person can do, or the flow ended without a session. `broken`: anything
   * else, such as a server error, which says nothing about the person.
   */
  stopped?: "refused" | "stuck" | "broken";
  /** Whether the person got a session, even one that is not what they came for. */
  signedIn: boolean;
  /** The purpose no flow serves, when the server would not start one for it. */
  closed?: "login" | "register";
  userId?: string;
  /** What the session holds, as the handoff exchange reports it. */
  factors: SessionFactor[];
  /** Fields the person had to type, by the step that asked: prefilled ones excluded. */
  asked: Map<string, string>;
  /** What the person came to hold on the way: a passkey they created, a password they chose. */
  enrolled: Credential[];
  /** The step whose skip link the person took, when `skipSecondFactor` found one. */
  skippedAt?: string;
  /** The step that refused to let the person on, and the server's reason. */
  refusal?: { step: string; error: string };
  /** Where the walk stopped, for a report to explain. */
  stuck?: StuckStep;
}

/**
 * Walk one flow the way a person would, choosing what a person who wants
 * `intent` and holds what `person` holds chooses on each step: fill every
 * field, solve the sign-up check, use or create a passkey, take the provider
 * button. It ends at the handoff (signed in) or at the first step it cannot
 * get past.
 */
export async function walk(
  target: DriverTarget,
  person: Person,
  intent: JourneyIntent,
  idp: IdpDouble | undefined,
): Promise<JourneyResult> {
  const driver = new FlowDriver(target);
  const trail: string[] = [];
  let ssoDone = false;
  let skippedAt: string | undefined;
  const asked = new Map<string, string>();
  const enrolled: Credential[] = [];
  const detours = new Set<string>();
  const fill = (step: FlowStep): Record<string, unknown> => {
    const hadPassword = person.hasPassword();
    const fields: Record<string, unknown> = {};
    for (const field of step.fields) {
      if (!field.read_only && field.value === undefined && !asked.has(field.name)) {
        asked.set(field.name, step.name);
      }
      fields[field.name] = person.valueFor(field);
    }
    if (!hadPassword && person.hasPassword() && !enrolled.includes("password")) {
      enrolled.push("password");
    }
    return fields;
  };
  const fail = (
    failure: string,
    stopped: NonNullable<JourneyResult["stopped"]>,
    more: Pick<JourneyResult, "refusal" | "stuck" | "closed"> & { signedIn?: boolean } = {},
  ): JourneyResult => ({
    ok: false,
    trail,
    failure,
    stopped,
    signedIn: more.signedIn ?? false,
    ...(more.closed ? { closed: more.closed } : {}),
    factors: [],
    asked,
    enrolled,
    skippedAt,
    refusal: more.refusal,
    stuck: more.stuck,
  });
  try {
    let response = await driver.start(intent.purpose).catch((error: unknown) => {
      if (error instanceof FlowCallError && error.status === 404) {
        return undefined;
      }
      throw error;
    });
    if (!response) {
      const what = intent.purpose === "register" ? "sign-up" : "sign-in";
      return fail(
        `${what} is closed: no flow serves the "${intent.purpose}" purpose, so the server would not start one`,
        "refused",
        { closed: intent.purpose },
      );
    }
    for (let hop = 0; hop < MAX_HOPS; hop += 1) {
      const sso = intent.sso;
      if (response.handoff_token) {
        // Someone who came for their provider and got in another way did not
        // get what the check is about.
        if (sso && !ssoDone) {
          return fail(`got in without ${sso.slug}: no step on the way offered it`, "stuck", {
            signedIn: true,
          });
        }
        const exchanged = await exchange(target, response.handoff_token);
        return {
          ok: true,
          trail,
          signedIn: true,
          userId: exchanged.userId,
          factors: exchanged.factors,
          asked,
          enrolled,
          skippedAt,
        };
      }
      const step = response.step;
      const stuckAt = (why: StuckStep["why"], error?: string): StuckStep => ({
        step: step.name,
        why,
        fields: step.fields.map((field) => field.name),
        offers: step.actions.map((action) => ({ name: action.name, kind: action.kind })),
        lacks: lacking(step, person.holds(), intent.purpose),
        ...(error ? { error } : {}),
      });
      // The walk is deterministic: a step that refused once refuses again.
      if (step.error) {
        trail.push(`${step.name} ✗`);
        const stuck = stuckAt("refused", step.error);
        const why = stuck.lacks.length > 0 ? ` (${describeLack(step, stuck.lacks)})` : "";
        return fail(`stuck at step "${step.name}": ${step.error}${why}`, "refused", {
          refusal: { step: step.name, error: step.error },
          stuck,
        });
      }
      if (step.complete && !response.handoff_token) {
        return fail(
          `flow ended at "${step.name}" (${step.complete}) without signing the person in`,
          "stuck",
          { stuck: stuckAt("ended") },
        );
      }
      // A link that was the only thing left to take, and led out of what the
      // person came for.
      if (detours.size > 0 && step.purpose && step.purpose !== intent.purpose) {
        return fail(
          `the only way on led to "${step.name}", which is for ${step.purpose}, not ${intent.purpose}`,
          "stuck",
          { stuck: stuckAt("left") },
        );
      }

      // A provider sign-in, when this person came for one and the step offers it.
      if (sso && !ssoDone && step.sso_providers?.some((p) => p.id === sso.slug)) {
        if (!idp) {
          return fail(`step "${step.name}" offers ${sso.slug}, but no IdP double runs`, "broken");
        }
        trail.push(`${step.name} → sign in with ${sso.slug}`);
        response = await providerSignIn(target, driver, sso.slug, sso.claims, idp);
        ssoDone = true;
        continue;
      }
      // They have no password or passkey here: their provider is their way in.
      if (sso && !ssoDone && (step.challenge || step.fields.some(isCredentialField))) {
        trail.push(`${step.name} ✗`);
        return fail(
          `step "${step.name}" asks for a ${step.challenge ? "passkey" : "password"}, and no step before it offered ${sso.slug}`,
          "stuck",
          { stuck: stuckAt("provider") },
        );
      }

      // A pending passkey ceremony: answer it with the software passkey.
      if (step.challenge) {
        const { challenge_id, method, options } = step.challenge;
        const creates = method === "passkey_register";
        const proof = creates
          ? person.authenticator.create(options)
          : person.authenticator.get(options);
        if (creates && !enrolled.includes("passkey")) {
          enrolled.push("passkey");
        }
        trail.push(`${step.name} → ${creates ? "create passkey" : "use passkey"}`);
        response = await driver.submit({
          action: method,
          fields: fill(step),
          challenge_response: { challenge_id, method, proof },
          ...(await gateProofs(driver, step)),
        });
        continue;
      }

      const choice = chooseAction(step, person.holds(), intent, detours);
      if ("stuck" in choice) {
        trail.push(`${step.name} ✗`);
        return fail(choice.stuck, "stuck", { stuck: stuckAt("nothing") });
      }
      if (choice.skips) {
        skippedAt = step.name;
      }
      if (choice.detour) {
        detours.add(`${step.name}:${choice.action}`);
      }
      const input: SubmitInput = { action: choice.action, fields: fill(step) };
      const kind = step.actions.find((candidate) => candidate.name === choice.action)?.kind;
      if (kind === "submit") {
        Object.assign(input, await gateProofs(driver, step));
      }
      trail.push(
        `${step.name} → ${choice.action}${input.gate_proofs ? " (solved the sign-up challenge)" : ""}`,
      );
      response = await driver.submit(input);
    }
    return fail(`did not finish within ${MAX_HOPS} steps`, "broken");
  } catch (error) {
    if (error instanceof FlowCallError) {
      // A flow the server will not start or continue is its answer to this
      // person; a server error is no answer at all.
      return fail(error.message, error.status < 500 ? "refused" : "broken");
    }
    return fail(String(error), "broken");
  }
}

/** What a step can be answered with, or why this person cannot answer it. */
export type Choice =
  | {
      action: string;
      /** A skip link taken to dodge the second factor. */
      skips?: boolean;
      /** A link taken because nothing else on the step was open to them. */
      detour?: boolean;
    }
  | { stuck: string };

/** Links that leave what the person came for; never a way in. */
const LEAVES = /^(register|sign_?up|sign_?in|log_?in)$/i;

/**
 * What a person who wants to get in picks, given what they hold. The primary
 * submit when the step has one and they can answer it. On a passkey step,
 * their passkey if they hold one, else create one, else skip. Someone without
 * a password takes their passkey wherever a step offers it and never types a
 * password they do not have. When nothing else is open, a link that stays in
 * the flow (`Use email instead`); links that leave the purpose (`register`,
 * `sign_in`) are never taken.
 */
export function chooseAction(
  step: FlowStep,
  holds: Holds,
  intent: JourneyIntent,
  detours: ReadonlySet<string> = new Set(),
): Choice {
  const byKind = (kind: string) => step.actions.find((action) => action.kind === kind);
  const skip = step.actions.find(
    (action) => action.kind === "navigate" && /skip|later/i.test(action.name),
  );
  if (intent.skipSecondFactor && skip && step.fields.length === 0) {
    return { action: skip.name, skips: true };
  }
  const passkey = byKind("passkey");
  const register = byKind("passkey_register");
  const lacksPassword =
    !holds.password && step.fields.some((field) => asksForHeldPassword(field, intent.purpose));
  if (passkey && holds.passkey && (step.fields.length === 0 || !holds.password)) {
    return { action: passkey.name };
  }
  if (register && step.fields.length === 0) {
    return { action: register.name };
  }
  const submit =
    step.actions.find((action) => action.kind === "submit" && action.primary) ?? byKind("submit");
  if (submit && !lacksPassword) {
    return { action: submit.name };
  }
  if (register && !lacksPassword) {
    return { action: register.name };
  }
  if (passkey && holds.passkey) {
    return { action: passkey.name };
  }
  if (skip) {
    return { action: skip.name };
  }
  const detour = step.actions.find(
    (action) =>
      action.kind === "navigate" &&
      !LEAVES.test(action.name) &&
      !detours.has(`${step.name}:${action.name}`),
  );
  if (detour) {
    return { action: detour.name, detour: true };
  }
  const lacks = lacking(step, holds, intent.purpose);
  return {
    stuck:
      lacks.length > 0
        ? `step "${step.name}": ${describeLack(step, lacks)} (${describeActions(step)})`
        : `step "${step.name}" offers nothing this person can do (${describeActions(step)})`,
  };
}

/**
 * What a step asks for that the person does not have: a password it checks,
 * or a passkey on a step that takes nothing else.
 */
export function lacking(step: FlowStep, holds: Holds, purpose: string): Credential[] {
  const lacks: Credential[] = [];
  if (!holds.password && step.fields.some((field) => asksForHeldPassword(field, purpose))) {
    lacks.push("password");
  }
  const kinds = step.actions.map((action) => action.kind);
  const passkeyOnly =
    kinds.includes("passkey") && step.fields.length === 0 && !kinds.includes("submit");
  if (!holds.passkey && (passkeyOnly || step.challenge?.method === "passkey")) {
    lacks.push("passkey");
  }
  return lacks;
}

function describeLack(step: FlowStep, lacks: Credential[]): string {
  const creates = step.actions.some((action) => action.kind === "passkey_register");
  const parts = lacks.map((lack) =>
    lack === "passkey" && !creates
      ? "a passkey, which this person does not have and the step offers no way to create"
      : `a ${lack}, which this person does not have`,
  );
  return `it asks for ${parts.join(" and for ")}`;
}

async function gateProofs(
  driver: FlowDriver,
  step: FlowStep,
): Promise<Pick<SubmitInput, "gate_proofs">> {
  if (!step.gates?.signup_pow) {
    return {};
  }
  // The challenge rides only on a GET of the step, as the widget fetches it.
  const fresh = await driver.current();
  const challenge = fresh.step.gates?.signup_pow?.challenge;
  if (!challenge) {
    throw new Error(`step "${step.name}" asks for the sign-up check but issued no challenge`);
  }
  return { gate_proofs: { signup_pow: await solveSignupPow(challenge, driver.target.signal) } };
}

/**
 * A provider sign-in without a browser: submit `sso`, follow the authorize
 * redirect to the double, hand its callback to the server with the binding
 * cookie, then read the step the flow resumed on.
 */
async function providerSignIn(
  target: DriverTarget,
  driver: FlowDriver,
  slug: string,
  claims: Record<string, unknown>,
  idp: IdpDouble,
): Promise<FlowResponse> {
  idp.enqueue(slug, claims);
  const started = await driver.submit({
    action: "sso",
    sso_provider_id: slug,
    return_target: `${target.origin}/login?flow=${driver.flowId}`,
  });
  const authorize = started.step.redirect_url;
  if (!authorize) {
    throw new Error(
      `submitting ${slug} returned step "${started.step.name}" without a provider redirect`,
    );
  }
  const atProvider = await fetch(authorize, { redirect: "manual", signal: target.signal });
  const callback = new URL(atProvider.headers.get("location") ?? "");
  // The redirect URI is the app's `/__nextgen/idp/<slug>/callback`; the app
  // proxies it to the server's own path, which the check calls directly.
  const upstream = new URL(
    `${apiBaseUrl(target.baseUrl).replace(/\/api\/v1$/, "")}/idp/${slug}/callback`,
  );
  upstream.search = callback.search;
  const returned = await fetch(upstream, {
    redirect: "manual",
    headers: { cookie: driver.cookieHeader(), origin: target.origin },
    signal: target.signal,
  });
  driver.absorb(returned);
  if (returned.status >= 400) {
    throw new Error(`the ${slug} callback answered ${returned.status}`);
  }
  return driver.current();
}

async function exchange(
  target: DriverTarget,
  handoffToken: string,
): Promise<{ userId?: string; factors: SessionFactor[] }> {
  const response = await fetch(
    `${apiBaseUrl(target.baseUrl)}/projects/${encodeURIComponent(target.projectId)}/sessions/exchange`,
    {
      method: "POST",
      headers: {
        "content-type": "application/json",
        authorization: `Bearer ${target.projectSecret}`,
        origin: target.origin,
      },
      body: JSON.stringify({ handoff_token: handoffToken }),
      signal: target.signal,
    },
  );
  const body = (await response.json().catch(() => undefined)) as
    | {
        session?: {
          user_id?: string | null;
          factors?: { method: string; payload?: { user_verified?: boolean } }[];
        };
      }
    | undefined;
  if (!response.ok || !body?.session) {
    throw new Error(`exchanging the handoff answered ${response.status}`);
  }
  return {
    userId: body.session.user_id ?? undefined,
    factors: (body.session.factors ?? []).map((factor) => ({
      method: factor.method,
      userVerified: factor.payload?.user_verified,
    })),
  };
}

function describeActions(step: FlowStep): string {
  const actions = step.actions.map((action) => `${action.name}:${action.kind}`).join(", ");
  return `actions ${actions || "none"}`;
}
