// What the login needs of a Zitadel SDK for TypeScript: a handful of calls
// over the generated client. An SDK would ship this file; nothing in it knows
// about pages, React or cookies.
import "server-only";

import { ApiError } from "@zitadel/api/runtime/fetch";
import { ZitadelClient } from "@zitadel/api/runtime/client";
import {
  completeUserPasskeyRegistration,
  createSignIn,
  createSignUp,
  createUserPasskeyRegistration,
  getMySession,
  revokeSession,
  verifySignIn,
} from "@zitadel/api/generated/endpoints/zitadelNextGen";

const baseUrl = process.env.ZITADEL_URL ?? "";
const project = process.env.ZITADEL_PROJECT_ID ?? "";
const origin = process.env.APP_ORIGIN ?? "http://localhost:3001";
const client = new ZitadelClient({ baseUrl, token: process.env.ZITADEL_PROJECT_SECRET });
const asVisitor = new ZitadelClient({ baseUrl });

/** The visitor the server speaks for. */
export type Visitor = { ip?: string; user_agent?: string };

/** A prompt for `navigator.credentials`. */
export type Passkey = { action: "get" | "create"; options: Record<string, unknown> };

/** The person behind a request. */
export type Caller = { userId: string; sessionId: string; name: string };

/** The code of a refusal by Zitadel, `undefined` for any other error. */
export const codeOf = (error: unknown) => (error instanceof ApiError ? error.code : undefined);

/** Starts a sign-in. Without a password it only answers what the page can offer. */
export const signIn = (visitor: Visitor, identifier?: string, password?: string) =>
  createSignIn(client, project, { origin, client: visitor, identifier, password });

/** Sends the browser's answer to the passkey prompt of a sign-in. */
export const continueWithPasskey = (visitor: Visitor, attemptId: string, credential: string) =>
  verifySignIn(client, project, attemptId, {
    origin,
    client: visitor,
    passkey: JSON.parse(credential),
  });

/** Creates an account for a stranger and signs them in. */
export const signUp = (visitor: Visitor, email: string, password: string, captcha: string) =>
  createSignUp(client, project, {
    origin,
    client: visitor,
    attributes: { email },
    password,
    captcha,
  });

/** Who holds the session token, `null` when nobody does. */
export async function callerOf(session: string | undefined): Promise<Caller | null> {
  if (!session) return null;
  try {
    const found = await getMySession(asVisitor, project, {
      headers: { cookie: `__Host-zitadel_session=${session}` },
      cache: "no-store",
    });
    const userId = found.user_id ?? "";
    return { userId, sessionId: found.session_id, name: found.user?.identifier ?? userId };
  } catch (error) {
    if (error instanceof ApiError && (error.status === 401 || error.status === 404)) return null;
    throw error;
  }
}

export const signOut = (caller: Caller) => revokeSession(client, project, caller.sessionId);

/** Starts adding a passkey to a signed-in person's account. */
export async function addPasskey(caller: Caller) {
  const started = await createUserPasskeyRegistration(client, project, caller.userId, {
    rp_id: new URL(origin).hostname,
    rp_origins: [origin],
    username: caller.name,
  });
  const passkey: Passkey = { action: "create", options: started.options };
  return { id: started.registration_id, passkey };
}

/** Stores the passkey the browser created. */
export const savePasskey = (caller: Caller, id: string, credential: string) =>
  completeUserPasskeyRegistration(client, project, caller.userId, id, {
    attestation: JSON.parse(credential),
  });
