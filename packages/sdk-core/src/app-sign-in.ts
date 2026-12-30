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
  /**
   * The visitor's address and `User-Agent` header, for the project's events and the person's list of
   * sessions. Left out, those show your server.
   */
  visitor?: {
    /**
     * Their IP address.
     */
    ip?: string;
    /**
     * Their browser's `User-Agent` header.
     */
    userAgent?: string;
  };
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
  /**
   * What to ask for together with a `password`. When it is `readOnly`, show its `value`. Left out, the
   * person is known, so ask for the password alone.
   */
  identifier?: {
    /**
     * What the person entered before, such as their email address.
     */
    value?: string;
    /**
     * Whether the person can't change it any more.
     */
    readOnly?: boolean;
  };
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
      /**
       * Who signed in: their user id in the project.
       */
      userId: string;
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
  { origin, attempt, identifier, password, passkey, visitor }: SignInInput,
  init: RequestInit,
): Promise<SignInResult> {
  if (passkey && !attempt) {
    throw new Error("A passkey answers an earlier sign-in, so send its `attempt` too.");
  }
  const body = {
    origin,
    identifier,
    password,
    ...(visitor && { client: { ip: visitor.ip, user_agent: visitor.userAgent } }),
  };
  const answer = attempt
    ? await verifySignIn(client, projectId, attempt, { ...body, passkey }, init)
    : await createSignIn(client, projectId, body, init);
  if (answer.session_token && answer.session?.user_id) {
    return { done: true, sessionToken: answer.session_token, userId: answer.session.user_id };
  }
  if (answer.state === "done" || !answer.attempt_id) {
    throw new Error("The server answered a sign-in without a session or a way to go on.");
  }
  const actions = answer.actions.map(({ type, options, identifier: ask }) => ({
    type: type as SignInNextAction["type"],
    ...(options && { options }),
    ...(ask && { identifier: { value: ask.value, readOnly: ask.read_only } }),
  }));
  return { done: false, attempt: answer.attempt_id, actions };
}
