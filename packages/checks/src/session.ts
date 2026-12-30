import type { SessionFactor } from "./rules";

/** A session as the API answers with it, as far as the checks read it. */
export interface WireSession {
  user_id?: string | null;
  factors?: { method: string; payload?: { user_verified?: boolean } }[];
}

/** Whose session it is, and how it was proven. */
export interface SignedIn {
  userId?: string;
  factors: SessionFactor[];
}

export function readSession(session: WireSession): SignedIn {
  return {
    userId: session.user_id ?? undefined,
    factors: (session.factors ?? []).map(({ method, payload }) => ({
      method,
      userVerified: payload?.user_verified,
    })),
  };
}
