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
import { isCredentialField, Persona } from "./values";

const MAX_HOPS = 14;

/** A person the checks act as, with a software passkey of their own. */
export class Person extends Persona {
  readonly authenticator: SoftwareAuthenticator;
  /** The provider subject this person signs in as, per connection slug. */
  readonly subjects = new Map<string, string>();
  userId: string | undefined;

  constructor(label: string, origin: string, options: { shortestPassword?: boolean } = {}) {
    super(label, options);
    this.authenticator = new SoftwareAuthenticator(origin);
  }
}

export interface JourneyIntent {
  purpose: "login" | "register";
  /** Take a skip link on a second-factor step: what someone dodging MFA does. */
  skipSecondFactor?: boolean;
  /** Sign in through this connection when a step offers it. */
  sso?: { slug: string; claims: Record<string, unknown> };
}

export interface JourneyResult {
  ok: boolean;
  /** Step names in the order the person saw them, with the action taken. */
  trail: string[];
  failure?: string;
  userId?: string;
  /** What the session holds, as the handoff exchange reports it. */
  factors: SessionFactor[];
  /** Fields the person had to type, by the step that asked: prefilled ones excluded. */
  asked: Map<string, string>;
  /** The step whose skip link the person took, when `skipSecondFactor` found one. */
  skippedAt?: string;
  /** The step that refused to let the person on, and the server's reason. */
  refusal?: { step: string; error: string };
}

/**
 * Walk one flow the way a person would, choosing what a person who wants
 * `intent` chooses on each step: fill every field, solve the sign-up check,
 * use or register a passkey, take the provider button. It ends at the handoff
 * (signed in) or at the first step it cannot get past.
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
  const fill = (step: FlowStep): Record<string, unknown> => {
    const fields: Record<string, unknown> = {};
    for (const field of step.fields) {
      if (!field.read_only && field.value === undefined && !asked.has(field.name)) {
        asked.set(field.name, step.name);
      }
      fields[field.name] = person.valueFor(field);
    }
    return fields;
  };
  const fail = (failure: string, refusal?: JourneyResult["refusal"]): JourneyResult => ({
    ok: false,
    trail,
    failure,
    factors: [],
    asked,
    skippedAt,
    refusal,
  });
  try {
    let response = await driver.start(intent.purpose);
    for (let hop = 0; hop < MAX_HOPS; hop += 1) {
      const sso = intent.sso;
      if (response.handoff_token) {
        // Someone who came for their provider and got in another way did not
        // get what the check is about.
        if (sso && !ssoDone) {
          return fail(`got in without ${sso.slug}: no step on the way offered it`);
        }
        const exchanged = await exchange(target, response.handoff_token);
        return {
          ok: true,
          trail,
          userId: exchanged.userId,
          factors: exchanged.factors,
          asked,
          skippedAt,
        };
      }
      const step = response.step;
      // The walk is deterministic: a step that refused once refuses again.
      if (step.error) {
        trail.push(`${step.name} ✗`);
        return fail(`stuck at step "${step.name}": ${step.error}`, {
          step: step.name,
          error: step.error,
        });
      }
      if (step.complete && !response.handoff_token) {
        return fail(
          `flow ended at "${step.name}" (${step.complete}) without signing the person in`,
        );
      }

      // A provider sign-in, when this person came for one and the step offers it.
      if (sso && !ssoDone && step.sso_providers?.some((p) => p.id === sso.slug)) {
        if (!idp) {
          return fail(`step "${step.name}" offers ${sso.slug}, but no IdP double runs`);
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
        );
      }

      // A pending passkey ceremony: answer it with the software passkey.
      if (step.challenge) {
        const { challenge_id, method, options } = step.challenge;
        const proof =
          method === "passkey_register"
            ? person.authenticator.create(options)
            : person.authenticator.get(options);
        trail.push(
          `${step.name} → ${method === "passkey_register" ? "create passkey" : "use passkey"}`,
        );
        response = await driver.submit({
          action: method,
          fields: fill(step),
          challenge_response: { challenge_id, method, proof },
          ...(await gateProofs(driver, step)),
        });
        continue;
      }

      const action = chooseAction(step, person, intent);
      if (!action) {
        return fail(
          `step "${step.name}" offers nothing this person can do (${describeActions(step)})`,
        );
      }
      if (action.skips) {
        skippedAt = step.name;
      }
      const input: SubmitInput = { action: action.name, fields: fill(step) };
      const kind = step.actions.find((candidate) => candidate.name === action.name)?.kind;
      if (kind === "submit") {
        Object.assign(input, await gateProofs(driver, step));
      }
      trail.push(
        `${step.name} → ${action.name}${input.gate_proofs ? " (solved the sign-up challenge)" : ""}`,
      );
      response = await driver.submit(input);
    }
    return fail(`did not finish within ${MAX_HOPS} steps`);
  } catch (error) {
    const message = error instanceof FlowCallError ? error.message : String(error);
    return fail(message);
  }
}

/**
 * What a person who wants to get in picks: the primary submit when the step
 * has one; on a passkey step, their passkey if they hold one, else create one,
 * else skip. Links that leave the purpose (`register`, `sign_in`) are never
 * taken.
 */
function chooseAction(
  step: FlowStep,
  person: Person,
  intent: JourneyIntent,
): { name: string; skips?: boolean } | undefined {
  const byKind = (kind: string) => step.actions.find((action) => action.kind === kind);
  const skip = step.actions.find(
    (action) => action.kind === "navigate" && /skip|later/i.test(action.name),
  );
  if (intent.skipSecondFactor && skip && step.fields.length === 0) {
    return { name: skip.name, skips: true };
  }
  const passkey = byKind("passkey");
  const register = byKind("passkey_register");
  if (passkey && person.authenticator.hasCredential() && step.fields.length === 0) {
    return { name: passkey.name };
  }
  if (register && step.fields.length === 0) {
    return { name: register.name };
  }
  const submit =
    step.actions.find((action) => action.kind === "submit" && action.primary) ?? byKind("submit");
  if (submit) {
    return { name: submit.name };
  }
  if (register) {
    return { name: register.name };
  }
  if (passkey && person.authenticator.hasCredential()) {
    return { name: passkey.name };
  }
  return skip ? { name: skip.name } : undefined;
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
  return { gate_proofs: { signup_pow: await solveSignupPow(challenge) } };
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
  const atProvider = await fetch(authorize, { redirect: "manual" });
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
