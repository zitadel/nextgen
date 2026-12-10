/**
 * Shop's own web sessions: the access token of the code flow stays on the
 * server (contracts, section 2), and the browser holds only a random id.
 * In memory, like the orders; a restart signs everyone out.
 */
export const SESSION_COOKIE = "shop_session";
export const SIGNIN_COOKIE = "shop_signin";

export interface WebSession {
  /** The id Shop keeps the user's orders under (`shopperId`): Shop's own id when Zitadel knows it. */
  readonly userId: string;
  readonly accessToken: string;
  readonly expiresAt: number;
}

export interface PendingSignIn {
  readonly verifier: string;
  readonly returnTo: string;
}

interface Data {
  sessions: Map<string, WebSession>;
  pending: Map<string, PendingSignIn>;
}

const holder = globalThis as typeof globalThis & { __shopSessions?: Data };

const data = (): Data => {
  holder.__shopSessions ??= { sessions: new Map(), pending: new Map() };
  return holder.__shopSessions;
};

export const putSession = (id: string, session: WebSession): void => {
  data().sessions.set(id, session);
};

export function readSession(id: string | undefined, now = Date.now()): WebSession | undefined {
  if (id === undefined) {
    return undefined;
  }
  const session = data().sessions.get(id);
  if (session !== undefined && session.expiresAt <= now) {
    data().sessions.delete(id);
    return undefined;
  }
  return session;
}

export const dropSession = (id: string | undefined): void => {
  if (id !== undefined) {
    data().sessions.delete(id);
  }
};

export const putPending = (state: string, pending: PendingSignIn): void => {
  data().pending.set(state, pending);
};

/** The sign-in a callback finishes; each state is good once. */
export function takePending(state: string): PendingSignIn | undefined {
  const pending = data().pending.get(state);
  data().pending.delete(state);
  return pending;
}

/** What the support agent last answered for a user's order, shown on the orders page. */
export interface SupportNote {
  readonly status: "refunded" | "pending" | "denied" | "refused";
  readonly text: string;
  readonly decisionId?: string;
  readonly approvalUrl?: string;
}

const notes = (): Map<string, SupportNote> => {
  const holderNotes = globalThis as typeof globalThis & { __shopNotes?: Map<string, SupportNote> };
  holderNotes.__shopNotes ??= new Map();
  return holderNotes.__shopNotes;
};

export const putNote = (userId: string, orderId: string, note: SupportNote): void => {
  notes().set(`${userId}\u0000${orderId}`, note);
};

export const readNote = (userId: string, orderId: string): SupportNote | undefined =>
  notes().get(`${userId}\u0000${orderId}`);
