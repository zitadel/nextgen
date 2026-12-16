import type { ZitadelSessionStore } from "@zitadel/sdk-core/session";

import { describe, expect, type TestAPI, vi } from "vitest";

/** The text every SDK's glue puts inside `ZitadelSignedIn`. */
export const SIGNED_IN_CONTENT = "signed-in content";

/** The text every SDK's glue puts inside `ZitadelSignedOut`. */
export const SIGNED_OUT_CONTENT = "signed-out content";

/** The part of the `@zitadel/api-mock` per-test mock the cases drive. */
interface SessionReadMock {
  refuseNextSessionRead(status: number, body: unknown): void;
  delayNextSessionReadUntil(released: Promise<void>): void;
}

/** One mounted page that holds both session components. */
export interface MountedSessionComponents {
  /** The text the page shows, after the framework rendered what is pending. */
  text(): string;
  unmount(): void;
}

export interface SessionComponentsGlue {
  /** The `it` of `@zitadel/api-mock/vitest-browser`, or one extended from it. */
  readonly it: TestAPI<{ mock: SessionReadMock }>;
  /** `applySession` of `@zitadel/api-mock`. */
  applySession(session: { project_id: string; user_id: string } | null): void;
  /** The store the SDK's session hook reads. */
  store(): ZitadelSessionStore;
  /**
   * Mounts `ZitadelSignedIn` around {@link SIGNED_IN_CONTENT} and `ZitadelSignedOut` around
   * {@link SIGNED_OUT_CONTENT}, side by side.
   */
  mount(): Promise<MountedSessionComponents>;
}

/**
 * Checks what `ZitadelSignedIn` and `ZitadelSignedOut` show for every state of the session, in the
 * browser.
 *
 * The file that calls this must hold nothing else and must have configured a project: the first
 * case needs a page on which the session was never read.
 */
export function describeSessionComponents(glue: SessionComponentsGlue): void {
  const { it: test, applySession, store, mount } = glue;
  const session = { project_id: "session-components", user_id: "user-1" };
  const failure = { error: "boom" };

  describe("ZitadelSignedIn and ZitadelSignedOut", () => {
    test("show neither while the first read runs, and neither once it failed", async ({ mock }) => {
      const gate = Promise.withResolvers<void>();
      mock.delayNextSessionReadUntil(gate.promise);
      mock.refuseNextSessionRead(502, failure);

      const page = await mount();
      expect(store().getSnapshot().status).toBe("loading");
      expect(page.text()).toBe("");

      gate.resolve();
      await vi.waitFor(() => {
        expect(store().getSnapshot().status).toBe("error");
      });
      expect(page.text()).toBe("");
      page.unmount();
    });

    test("show only the signed-in content while a user is signed in", async () => {
      applySession(session);
      await store().refresh();

      const page = await mount();

      await vi.waitFor(() => {
        expect(page.text()).toBe(SIGNED_IN_CONTENT);
      });
      page.unmount();
    });

    test("show only the signed-out content while no user is signed in", async () => {
      applySession(null);
      await store().refresh();

      const page = await mount();

      await vi.waitFor(() => {
        expect(page.text()).toBe(SIGNED_OUT_CONTENT);
      });
      page.unmount();
    });

    test("keep the signed-in content when a refresh fails", async ({ mock }) => {
      applySession(session);
      await store().refresh();
      const page = await mount();
      await vi.waitFor(() => {
        expect(page.text()).toBe(SIGNED_IN_CONTENT);
      });

      mock.refuseNextSessionRead(502, failure);
      const snapshot = await store().refresh();

      expect(snapshot.error).not.toBeNull();
      expect(page.text()).toBe(SIGNED_IN_CONTENT);
      page.unmount();
    });

    test("keep the signed-out content when a refresh fails", async ({ mock }) => {
      applySession(null);
      await store().refresh();
      const page = await mount();
      await vi.waitFor(() => {
        expect(page.text()).toBe(SIGNED_OUT_CONTENT);
      });

      mock.refuseNextSessionRead(502, failure);
      const snapshot = await store().refresh();

      expect(snapshot.error).not.toBeNull();
      expect(page.text()).toBe(SIGNED_OUT_CONTENT);
      page.unmount();
    });

    test("keep the signed-in content while a refresh runs", async ({ mock }) => {
      applySession(session);
      await store().refresh();
      const page = await mount();
      await vi.waitFor(() => {
        expect(page.text()).toBe(SIGNED_IN_CONTENT);
      });

      const gate = Promise.withResolvers<void>();
      mock.delayNextSessionReadUntil(gate.promise);
      const refreshed = store().refresh();

      await vi.waitFor(() => {
        expect(store().getSnapshot().isRefreshing).toBe(true);
      });
      expect(page.text()).toBe(SIGNED_IN_CONTENT);
      gate.resolve();
      await refreshed;
      page.unmount();
    });

    test.for(["zitadel-signout", "zitadel-session-changed"])(
      "switch to the signed-out content on %s",
      async (event) => {
        applySession(session);
        await store().refresh();
        const page = await mount();
        await vi.waitFor(() => {
          expect(page.text()).toBe(SIGNED_IN_CONTENT);
        });

        applySession(null);
        document.dispatchEvent(new CustomEvent(event, { bubbles: true }));

        await vi.waitFor(() => {
          expect(page.text()).toBe(SIGNED_OUT_CONTENT);
        });
        page.unmount();
      },
    );

    test("switch to the signed-in content on zitadel-session-changed", async () => {
      applySession(null);
      await store().refresh();
      const page = await mount();
      await vi.waitFor(() => {
        expect(page.text()).toBe(SIGNED_OUT_CONTENT);
      });

      applySession(session);
      document.dispatchEvent(new CustomEvent("zitadel-session-changed", { bubbles: true }));

      await vi.waitFor(() => {
        expect(page.text()).toBe(SIGNED_IN_CONTENT);
      });
      page.unmount();
    });
  });
}
