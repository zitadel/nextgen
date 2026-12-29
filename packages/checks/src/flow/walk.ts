import { apiBaseUrl } from "@zitadel/api/runtime/base-url";

import { chooseAction, describeLack, lacking, leavesPassword } from "../choose";
import type { IdpDouble } from "../idp";
import type {
  CheckTarget,
  Credential,
  JourneyIntent,
  JourneyResult,
  Person,
  StuckStep,
  UserFacts,
} from "../login";
import { solveSignupPow } from "../pow";
import { visitProvider } from "../provider";
import { MFA_REFUSAL } from "../rules";
import { readSession, type SignedIn, type WireSession } from "../session";
import { isCredentialField, knowing } from "../values";
import {
  FlowCallError,
  FlowDriver,
  type FlowResponse,
  type FlowStep,
  type SubmitInput,
} from "./driver";

const MAX_HOPS = 14;

/**
 * The step errors that say somebody may not get in this way, whatever they
 * type. Any other is about what they typed or about the flow itself.
 */
const NOT_LET_IN: ReadonlySet<string> = new Set([
  "error.invalid_credentials",
  "error.user_not_found",
  "error.sso_user_not_found",
  "error.sso_creation_disabled",
  MFA_REFUSAL,
]);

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
  facts: Pick<UserFacts, "properties">,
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
    const leaves = leavesPassword(step, person.holds(), intent);
    const fields: Record<string, unknown> = {};
    for (const field of step.fields) {
      if (leaves && isCredentialField(field)) {
        continue;
      }
      if (!field.read_only && field.value === undefined && !asked.has(field.name)) {
        asked.set(field.name, step.name);
      }
      const value = person.valueFor(knowing(field, facts.properties.get(field.name)));
      // The login that draws the step sends what is typed in a text field as text.
      fields[field.name] = field.type === "text" && value !== null ? String(value) : value;
    }
    if (!hadPassword && person.hasPassword() && !enrolled.includes("password")) {
      enrolled.push("password");
    }
    return fields;
  };
  const fail = (
    failure: string,
    stopped: NonNullable<JourneyResult["stopped"]>,
    more: Pick<JourneyResult, "refusal" | "stuck" | "closed" | "inconclusive"> & {
      signedIn?: boolean;
    } = {},
  ): JourneyResult => ({
    ok: false,
    trail,
    failure,
    stopped,
    signedIn: more.signedIn ?? false,
    ...(more.closed ? { closed: more.closed } : {}),
    ...(more.inconclusive ? { inconclusive: true } : {}),
    factors: [],
    asked,
    enrolled,
    skippedAt,
    refusal: more.refusal,
    stuck: more.stuck,
  });
  try {
    const start = intent.from ? "login" : intent.purpose;
    let response = await driver.start(start).catch((error: unknown) => {
      if (error instanceof FlowCallError && error.status === 404) {
        return undefined;
      }
      throw error;
    });
    if (!response) {
      const what = start === "register" ? "sign-up" : "sign-in";
      return fail(
        `${what} is closed: no flow serves the "${start}" purpose, so the server would not start one`,
        "refused",
        { closed: start },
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
          ...(NOT_LET_IN.has(step.error) ? {} : { inconclusive: true }),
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
      if (!intent.from && detours.size > 0 && step.purpose && step.purpose !== intent.purpose) {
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
      } else if (kind === "passkey_register") {
        // The server may want to see them at their provider once more first.
        input.return_target = returnTarget(target, driver);
      }
      trail.push(
        `${step.name} → ${choice.action}${input.gate_proofs ? " (solved the sign-up challenge)" : ""}`,
      );
      response = await driver.submit(input);
      const again = response.step.redirect_url;
      if (again && sso && idp) {
        trail.push(`${step.name} → sign in with ${sso.slug} again`);
        response = await atProvider(target, driver, sso.slug, again);
      }
    }
    return fail(`did not finish within ${MAX_HOPS} steps`, "broken");
  } catch (error) {
    if (error instanceof FlowCallError) {
      // A flow the server will not start or continue is its answer to this
      // person; a server error is no answer at all.
      return error.broken
        ? fail(error.message, "broken")
        : fail(
            error.message,
            "refused",
            error.code === "sign_up.closed" ? {} : { inconclusive: true },
          );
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
    return_target: returnTarget(target, driver),
  });
  const authorize = started.step.redirect_url;
  if (!authorize) {
    throw new Error(
      `submitting ${slug} returned step "${started.step.name}" without a provider redirect`,
    );
  }
  return atProvider(target, driver, slug, authorize);
}

/** Sign in at the provider `authorize` leads to, and read the step the flow resumed on. */
async function atProvider(
  target: CheckTarget,
  driver: FlowDriver,
  slug: string,
  authorize: string,
): Promise<FlowResponse> {
  driver.absorb(await visitProvider(target, slug, authorize, driver.cookieHeader()));
  return driver.current();
}

/** The page a provider sends the person back to, as `<zitadel-login>` names it. */
function returnTarget(target: CheckTarget, driver: FlowDriver): string {
  return `${target.origin}/login?flow=${driver.flowId}`;
}

async function exchange(target: CheckTarget, handoffToken: string): Promise<SignedIn> {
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
    | { session?: WireSession }
    | undefined;
  if (!response.ok || !body?.session) {
    throw new Error(`exchanging the handoff answered ${response.status}`);
  }
  return readSession(body.session);
}
