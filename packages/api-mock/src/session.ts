/**
 * Module-level session the mock's `GET /sessions/me` answers with.
 *
 * Tests and the dev playground call `applySession(...)` to put the mock in the signed-in state a
 * finished sign-in leaves behind, so a session read reports an authenticated user without driving
 * a whole flow. `clearSession()` (or `applySession(null)`) puts it back to signed out, which is
 * the state a fresh mock starts in and the state `reset()` restores.
 *
 * The session type is the wire model of the read itself (`GetMySession200`), so a field a session
 * reader maps — `user_id`, `project_id` and the client-safe `user` identity — is the field the
 * server would send. `project_id` matters: a reader counts a session of another project as signed
 * out, so a test seeds the project it configured. A `state` other than `active` is answered with
 * the contract's 401, as the server answers a session it will not hold a user to.
 */
import type { GetMySession200 } from "@zitadel/api/generated/model";

/**
 * The session a test seeds: its `project_id`, which a reader holds the session to, plus whatever
 * else the case is about. The mock fills the rest of the wire record, so a test spells out only
 * the fields it asserts on.
 */
export type MockSession = Pick<GetMySession200, "project_id"> & Partial<GetMySession200>;

/**
 * The wire fields every session carries, which a seeded session overrides.
 */
const BASELINE = {
  session_id: "sess_mock",
  state: "active",
  factors: [],
  assurance_levels: [],
  created_at: "2026-01-01T00:00:00Z",
  expires_at: "2099-01-01T00:00:00Z",
} satisfies Omit<GetMySession200, "project_id">;

let current: GetMySession200 | null = null;

let sessionsSeeded = 0;

/**
 * Puts the mock in the signed-in state a finished sign-in leaves, so `GET /sessions/me` answers
 * with the given session.
 *
 * A field the seed spells with an explicit `undefined` falls back to the baseline, so a seed built
 * from an optional value cannot erase one by accident.
 *
 * @param session - The session to seed, or `null` to go back to signed out.
 */
export function applySession(session: MockSession | null | undefined): void {
  if (!session) {
    current = null;
    return;
  }
  const given: Partial<GetMySession200> = Object.fromEntries(
    Object.entries(session).filter(([, value]) => value !== undefined),
  );
  sessionsSeeded += 1;
  current = {
    ...BASELINE,
    session_id: `${BASELINE.session_id}_${sessionsSeeded}`,
    ...given,
    project_id: session.project_id,
  };
}

/**
 * Puts the mock back to signed out, the state a fresh mock starts in.
 */
export function clearSession(): void {
  current = null;
}

/**
 * The seeded session, or `null` when the mock is signed out.
 */
export function currentSession(): GetMySession200 | null {
  return current;
}
