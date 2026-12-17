import type { SessionStore } from "../session.js";

/**
 * Signs in.
 *
 * @param store - The session store.
 * @param exchange - Turns the finished login into the session cookie.
 */
export function signIn(store: SessionStore, exchange: () => Promise<void>): Promise<void> {
  return store.mutate(exchange, {
    broadcast: "signed-in",
  });
}
