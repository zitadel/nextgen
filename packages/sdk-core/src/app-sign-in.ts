import { createSignIn, verifySignIn } from "@zitadel/api/generated/endpoints/zitadelNextGen";
import type { ZitadelClient } from "@zitadel/api/runtime/client";

/**
 * What a person entered on your own login page.
 */
export interface SignInInput {
  /**
   * The origin your login page runs on, one of the project's origins.
   */
  origin: string;
  /**
   * The `attempt` of the last answer, to go on with that sign-in. Left out, a new one starts.
   */
  attempt?: string;
  /**
   * What the person signs in with, such as their email. It goes with the password.
   */
  identifier?: string;
  /**
   * The password they typed.
   */
  password?: string;
  /**
   * What the browser returned for a passkey, as `credential.toJSON()` writes it.
   */
  passkey?: Record<string, unknown>;
}

/**
 * Something the person can do to get further.
 */
export interface SignInNextAction {
  /**
   * Ask for the password, for a passkey they have, or have them set up a new passkey.
   */
  type: "password" | "passkey" | "passkey_register";
  /**
   * What the browser needs for a passkey. Read it with
   * `PublicKeyCredential.parseRequestOptionsFromJSON`, and with `parseCreationOptionsFromJSON` for
   * `passkey_register`.
   */
  options?: Record<string, unknown>;
}

/**
 * Where a sign-in stands: the person is signed in, or the project asks for more.
 */
export type SignInResult =
  | {
      /**
       * The person is signed in.
       */
      done: true;
      /**
       * The token of their session. Keep it in an `HttpOnly` cookie.
       */
      sessionToken: string;
    }
  | {
      /**
       * The project asks for more, such as a second factor.
       */
      done: false;
      /**
       * Send it with the next proof. Keep it on your server or in an `HttpOnly` cookie.
       */
      attempt: string;
      /**
       * What the person can do next. Any one of them is enough, so draw them all.
       */
      actions: SignInNextAction[];
    };

/**
 * Starts a sign-in, or goes on with one.
 */
export async function signInOnServer(
  client: ZitadelClient,
  projectId: string,
  { attempt, identifier, ...proof }: SignInInput,
  init: RequestInit,
): Promise<SignInResult> {
  const { passkey, ...first } = proof;
  const answer = attempt
    ? await verifySignIn(client, projectId, attempt, { ...proof, identifier }, init)
    : await createSignIn(client, projectId, { ...first, identifier }, init);
  if (answer.session_token) {
    return { done: true, sessionToken: answer.session_token };
  }
  if (!answer.attempt_id) {
    throw new Error("The server answered a sign-in without a session or a way to go on.");
  }
  const actions = answer.actions as SignInNextAction[];
  return { done: false, attempt: answer.attempt_id, actions };
}
