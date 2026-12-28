import type { ZitadelClientSession, ZitadelSessionStore } from "@zitadel/sdk-core/session";

import { describe, expect, type TestAPI } from "vitest";

/** The glue a UI SDK gives {@link describeSessionCallbacks}. */
export interface SessionCallbacksGlue<Fixtures extends object = object> {
  /** The `it` of `@zitadel/api-mock/vitest-browser`, or one extended from it. */
  readonly it: TestAPI<Fixtures>;
  /** `applySession` of `@zitadel/api-mock`. */
  applySession(session: { project_id: string; user_id: string } | null): void;
  /** The store the SDK's session hook reads. */
  store(): ZitadelSessionStore;
  /** The SDK's own `onSignedIn`, as the app imports it. */
  onSignedIn(callback: (session: Readonly<ZitadelClientSession>) => void): () => void;
  /** The SDK's own `onSignedOut`, as the app imports it. */
  onSignedOut(callback: () => void): () => void;
  /** The SDK's own `signOut`, as the app imports it. */
  signOut(): Promise<unknown>;
  /** Calls `configureZitadel()` for the project `session-components`, as the session component cases do. */
  configure(): void;
}

/**
 * Checks `onSignedIn` and `onSignedOut` as an SDK exports them, in the browser: each is called once
 * for its change, neither for the first answer, and an unsubscribe stops them. The engine is tested
 * once in `sdk-core`; these cases prove that the SDK's export is that engine.
 *
 * @param glue - What the SDK gives the cases.
 */
export function describeSessionCallbacks<Fixtures extends object>(
  glue: SessionCallbacksGlue<Fixtures>,
): void {
  const { applySession, store, onSignedIn, onSignedOut } = glue;
  const test = glue.it;
  const session = { project_id: "session-components", user_id: "user-1" };

  describe("onSignedIn() and onSignedOut()", () => {
    test("call onSignedIn when the user signs in after the first answer", async () => {
      glue.configure();
      applySession(null);
      await store().refresh();
      const seen: string[] = [];
      const stop = onSignedIn((signedIn) => {
        seen.push(signedIn.userId);
      });

      applySession(session);
      await store().refresh();
      stop();

      expect(seen).toEqual(["user-1"]);
    });

    test("call onSignedOut when the user signs out after the first answer", async () => {
      glue.configure();
      applySession(session);
      await store().refresh();
      let count = 0;
      const stop = onSignedOut(() => {
        count += 1;
      });

      applySession(null);
      await store().refresh();
      stop();

      expect(count).toBe(1);
    });

    test("call onSignedOut once when signOut() ends the session", async () => {
      glue.configure();
      applySession(session);
      await store().refresh();
      let count = 0;
      const stop = onSignedOut(() => {
        count += 1;
      });

      await glue.signOut();
      stop();

      expect(count).toBe(1);
    });

    test("call a callback that the change's own screen removes", async () => {
      glue.configure();
      applySession(session);
      await store().refresh();
      let count = 0;
      const screen = { remove: (): void => {} };
      const unmount = store().subscribe((snapshot) => {
        if (snapshot.status === "unauthenticated") {
          screen.remove();
        }
      });
      screen.remove = onSignedOut(() => {
        count += 1;
      });

      applySession(null);
      await store().refresh();
      screen.remove();
      unmount();

      expect(count).toBe(1);
    });

    test("call neither for a page that loads signed in", async () => {
      glue.configure();
      applySession(session);
      await store().refresh();
      let count = 0;
      const stops = [
        onSignedIn(() => {
          count += 1;
        }),
        onSignedOut(() => {
          count += 1;
        }),
      ];

      await store().refresh();
      for (const stop of stops) {
        stop();
      }

      expect(count).toBe(0);
    });

    test("stop calling once unsubscribed", async () => {
      glue.configure();
      applySession(null);
      await store().refresh();
      let count = 0;
      const stop = onSignedIn(() => {
        count += 1;
      });
      stop();

      applySession(session);
      await store().refresh();

      expect(count).toBe(0);
    });
  });
}
