import { apiBaseUrl } from "@zitadel/api/runtime/base-url";

import { chooseAction, describeLack, lacking } from "../choose";
import type { IdpDouble } from "../idp";
import type {
  CheckTarget,
  Credential,
  JourneyIntent,
  JourneyResult,
  Person,
  StuckStep,
} from "../login";
import type { SessionFactor } from "../rules";
import { isCredentialField } from "../values";
import {
  FlowCallError,
  FlowDriver,
  type FlowResponse,
  type FlowStep,
  type SubmitInput,
} from "./driver";
import { solveSignupPow } from "./pow";

const MAX_HOPS = 14;

/**
 * Walk one flow the way a person would, choosing what a person who wants
 * `intent` and holds what `person` holds chooses on each step: fill every
 * field, solve the sign-up check, use or create a passkey, take the provider
 * button. It ends at the handoff (signed in) or at the first step it cannot
 * get past.
 */
export async function walkFlow(
  target: CheckTarget,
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
  target: CheckTarget,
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
  target: CheckTarget,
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
