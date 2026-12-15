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
import { Persona } from "./values";

const MAX_HOPS = 14;

/** A person the checks act as, with a software passkey of their own. */
export class Person extends Persona {
  readonly authenticator: SoftwareAuthenticator;
  /** The provider subject this person signs in as, per connection slug. */
  readonly subjects = new Map<string, string>();
  userId: string | undefined;

  constructor(label: string, origin: string) {
    super(label);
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
  factors: string[];
  /** Fields the person had to type, by the step that asked: prefilled ones excluded. */
  asked: Map<string, string>;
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
  const fail = (failure: string): JourneyResult => ({
    ok: false,
    trail,
    failure,
    factors: [],
    asked,
  });
  try {
    let response = await driver.start(intent.purpose);
    for (let hop = 0; hop < MAX_HOPS; hop += 1) {
      if (response.handoff_token) {
        const exchanged = await exchange(target, response.handoff_token);
        return { ok: true, trail, userId: exchanged.userId, factors: exchanged.factors, asked };
      }
      const step = response.step;
      // The walk is deterministic: a step that refused once refuses again.
      if (step.error) {
        trail.push(`${step.name} ✗`);
        return fail(`stuck at step "${step.name}": ${step.error}`);
      }
      if (step.complete && !response.handoff_token) {
        return fail(
          `flow ended at "${step.name}" (${step.complete}) without signing the person in`,
        );
      }

      // A provider sign-in, when this person came for one and the step offers it.
      const sso = intent.sso;
      if (sso && !ssoDone && step.sso_providers?.some((p) => p.id === sso.slug)) {
        if (!idp) {
          return fail(`step "${step.name}" offers ${sso.slug}, but no IdP double runs`);
        }
        trail.push(`${step.name} → sign in with ${sso.slug}`);
        response = await providerSignIn(target, driver, sso.slug, sso.claims, idp);
        ssoDone = true;
        continue;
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
      const input: SubmitInput = { action, fields: fill(step) };
      const kind = step.actions.find((candidate) => candidate.name === action)?.kind;
      if (kind === "submit") {
        Object.assign(input, await gateProofs(driver, step));
      }
      trail.push(
        `${step.name} → ${action}${input.gate_proofs ? " (solved the sign-up challenge)" : ""}`,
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
function chooseAction(step: FlowStep, person: Person, intent: JourneyIntent): string | undefined {
  const byKind = (kind: string) => step.actions.find((action) => action.kind === kind);
  const skip = step.actions.find(
    (action) => action.kind === "navigate" && /skip|later/i.test(action.name),
  );
  if (intent.skipSecondFactor && skip && step.fields.length === 0) {
    return skip.name;
  }
  const passkey = byKind("passkey");
  const register = byKind("passkey_register");
  if (passkey && person.authenticator.hasCredential() && step.fields.length === 0) {
    return passkey.name;
  }
  if (register && step.fields.length === 0) {
    return register.name;
  }
  const submit =
    step.actions.find((action) => action.kind === "submit" && action.primary) ?? byKind("submit");
  if (submit) {
    return submit.name;
  }
  if (register) {
    return register.name;
  }
  if (passkey && person.authenticator.hasCredential()) {
    return passkey.name;
  }
  return skip?.name;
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
): Promise<{ userId?: string; factors: string[] }> {
  const response = await fetch(
    `${apiBaseUrl(target.baseUrl)}/sessions/exchange?project_id=${encodeURIComponent(target.projectId)}`,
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
    | { session?: { user_id?: string | null; factors?: { method: string }[] } }
    | undefined;
  if (!response.ok || !body?.session) {
    throw new Error(`exchanging the handoff answered ${response.status}`);
  }
  return {
    userId: body.session.user_id ?? undefined,
    factors: (body.session.factors ?? []).map((factor) => factor.method),
  };
}

function describeActions(step: FlowStep): string {
  const actions = step.actions.map((action) => `${action.name}:${action.kind}`).join(", ");
  return `actions ${actions || "none"}`;
}
