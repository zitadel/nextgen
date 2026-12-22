"use server";

import { redirect } from "next/navigation";

import { caller, dropSession, keepSession, visitor } from "@/lib/session";
import * as zitadel from "@/lib/zitadel";

/** What the login page shows next. */
export type LoginState = {
  attemptId: string;
  allowed: readonly string[];
  missing: readonly string[];
  passkey?: zitadel.Passkey;
  error?: string;
  email?: string;
};

type Step = Awaited<ReturnType<typeof zitadel.signIn>>;

// The Shop's own words for the refusals it expects.
const messages: Record<string, string> = {
  "sign_in.refused": "That email and password don't match.",
  "sign_up.closed": "We're not taking new accounts right now.",
  "sign_up.captcha_refused": "Please confirm that you're human.",
  "user.already_exists": "You already have an account. Sign in instead.",
  "user.password_policy_violation": "Please choose a longer password.",
};

function messageOf(error: unknown) {
  const message = messages[zitadel.codeOf(error) ?? ""];
  if (!message) throw error;
  return message;
}

/** Signs the person in when the step is done, else answers what it needs. */
async function next(step: Step, extra: Partial<LoginState> = {}): Promise<LoginState> {
  if (step.session_token) {
    await keepSession(step.session_token);
    redirect("/");
  }
  return {
    attemptId: step.attempt_id,
    allowed: step.allowed,
    missing: step.missing,
    passkey: step.passkey,
    ...extra,
  };
}

export async function startSignIn() {
  return next(await zitadel.signIn(await visitor()));
}

export async function signIn(state: LoginState, form: FormData): Promise<LoginState> {
  const email = String(form.get("email") ?? "");
  const credential = form.get("credential");
  let step: Step;
  try {
    step = credential
      ? await zitadel.continueWithPasskey(await visitor(), state.attemptId, String(credential))
      : await zitadel.signIn(await visitor(), email, String(form.get("password") ?? ""));
  } catch (error) {
    const message = messageOf(error);
    return next(await zitadel.signIn(await visitor()), { error: message, email });
  }
  return next(step);
}

export async function signUp(_: LoginState | null, form: FormData): Promise<LoginState> {
  const email = String(form.get("email") ?? "");
  let step: Step;
  try {
    step = await zitadel.signUp(
      await visitor(),
      email,
      String(form.get("password") ?? ""),
      String(form.get("cf-turnstile-response") ?? ""),
    );
  } catch (error) {
    return { attemptId: "", allowed: [], missing: [], error: messageOf(error), email };
  }
  return next(step);
}

export async function signOut() {
  const person = await caller();
  if (person) await zitadel.signOut(person);
  await dropSession();
  redirect("/");
}

export async function savePasskey(registrationId: string, form: FormData) {
  const person = await caller();
  if (!person) redirect("/sign-in");
  await zitadel.savePasskey(person, registrationId, String(form.get("credential")));
  redirect("/");
}
