/**
 * What a person who wants to get in picks, given what a login shows them and
 * what they hold. The same for every login: a step the server describes and a
 * page an app drew are both a {@link Screen}.
 */
import type { Credential, Holds, JourneyIntent } from "./login";
import { asksForHeldPassword, type AskedField } from "./values";

/** What a login shows someone at one moment: what it asks for and what it offers. */
export interface Screen {
  /** What the login calls it: a step's name, or a page's heading. */
  name: string;
  /** Whether it is a page an app drew, and not a step of a stored flow. */
  page?: true;
  fields: AskedField[];
  /** What there is to click, each with what it does. */
  actions: { name: string; kind: string; primary?: boolean }[];
  /** A passkey ceremony that is waiting for an answer. */
  challenge?: { method: string };
}

/** What a screen can be answered with, or why this person cannot answer it. */
export type Choice =
  | {
      action: string;
      /** A skip link taken to dodge the second factor. */
      skips?: boolean;
      /** A link taken because nothing else on the screen was open to them. */
      detour?: boolean;
    }
  | { stuck: string };

/** Links that leave what the person came for; never a way in. */
const LEAVES = /^(register|sign_?up|sign_?in|log_?in)$/i;

/** `step "password"`, or `page "Sign in"`. */
const called = (screen: Screen): string => `${screen.page ? "page" : "step"} "${screen.name}"`;

/**
 * What a person who wants to get in picks, given what they hold. The primary
 * submit when the screen has one and they can answer it. Where only a passkey
 * is asked for, their passkey if they hold one, else create one, else skip.
 * Someone without a password takes their passkey wherever it is offered and
 * never types a password they do not have. When nothing else is open, a link
 * that stays in the login (`Use email instead`); links that leave the purpose
 * (`register`, `sign_in`) are never taken.
 */
export function chooseAction(
  screen: Screen,
  holds: Holds,
  intent: JourneyIntent,
  detours: ReadonlySet<string> = new Set(),
): Choice {
  const byKind = (kind: string) => screen.actions.find((action) => action.kind === kind);
  const skip = screen.actions.find(
    (action) =>
      action.kind === "skip" || (action.kind === "navigate" && /skip|later/i.test(action.name)),
  );
  if (intent.skipSecondFactor && skip && screen.fields.length === 0) {
    return { action: skip.name, skips: true };
  }
  const passkey = byKind("passkey");
  const register = byKind("passkey_register");
  const detour = screen.actions.find(
    (action) =>
      action.kind === "navigate" &&
      action !== skip &&
      !LEAVES.test(action.name) &&
      !detours.has(`${screen.name}:${action.name}`),
  );
  if (register && intent.by && !holds[intent.by]) {
    if (intent.by === "passkey") {
      return { action: register.name };
    }
    // A password may be behind the link beside the passkey.
    if (detour && !byKind("submit")) {
      return { action: detour.name, detour: true };
    }
  }
  const lacksPassword =
    !holds.password && screen.fields.some((field) => asksForHeldPassword(field, intent.purpose));
  if (passkey && holds.passkey && (screen.fields.length === 0 || !holds.password)) {
    return { action: passkey.name };
  }
  if (register && screen.fields.length === 0) {
    return { action: register.name };
  }
  const submit =
    screen.actions.find((action) => action.kind === "submit" && action.primary) ?? byKind("submit");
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
  if (detour) {
    return { action: detour.name, detour: true };
  }
  const lacks = lacking(screen, holds, intent.purpose);
  return {
    stuck:
      lacks.length > 0
        ? `${called(screen)}: ${describeLack(screen, lacks)} (${describeActions(screen)})`
        : `${called(screen)} offers nothing this person can do (${describeActions(screen)})`,
  };
}

/**
 * Whether someone leaves the password on a screen empty: they sign up with a
 * passkey, and it lets them create one instead.
 */
export const leavesPassword = (screen: Screen, holds: Holds, intent: JourneyIntent): boolean =>
  intent.by === "passkey" &&
  !holds.password &&
  (screen.challenge?.method === "passkey_register" ||
    screen.actions.some((action) => action.kind === "passkey_register"));

/**
 * What a screen asks for that the person does not have: a password it checks,
 * or a passkey where nothing else is taken.
 */
export function lacking(screen: Screen, holds: Holds, purpose: string): Credential[] {
  const lacks: Credential[] = [];
  if (!holds.password && screen.fields.some((field) => asksForHeldPassword(field, purpose))) {
    lacks.push("password");
  }
  const kinds = screen.actions.map((action) => action.kind);
  const passkeyOnly =
    kinds.includes("passkey") && screen.fields.length === 0 && !kinds.includes("submit");
  if (!holds.passkey && (passkeyOnly || screen.challenge?.method === "passkey")) {
    lacks.push("passkey");
  }
  return lacks;
}

export function describeLack(screen: Screen, lacks: Credential[]): string {
  const creates = screen.actions.some((action) => action.kind === "passkey_register");
  const parts = lacks.map((lack) =>
    lack === "passkey" && !creates
      ? `a passkey, which this person does not have and the ${screen.page ? "page" : "step"} offers no way to create`
      : `a ${lack}, which this person does not have`,
  );
  return `it asks for ${parts.join(" and for ")}`;
}

function describeActions(screen: Screen): string {
  const actions = screen.actions.map((action) => `${action.name}:${action.kind}`).join(", ");
  return `actions ${actions || "none"}`;
}
