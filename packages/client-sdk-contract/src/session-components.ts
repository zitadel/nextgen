import { signOut, type ZitadelSessionStore } from "@zitadel/sdk-core/session";

import { describe, expect, onTestFinished, type TestAPI, vi } from "vitest";

/** The text every SDK's glue puts inside `ZitadelSignedIn`. */
export const SIGNED_IN_CONTENT = "signed-in content";

/** The text every SDK's glue puts inside `ZitadelSignedOut`. */
export const SIGNED_OUT_CONTENT = "signed-out content";

/** The text every SDK's glue puts inside a session component nested in the opposite one. It never shows. */
export const NESTED_CONTENT = "nested content";

/** The part of the `@zitadel/api-mock` per-test mock the cases drive. */
interface SessionReadMock {
  refuseNextSessionRead(status: number, body: unknown): void;
  delayNextSessionReadUntil(released: Promise<void>): void;
}

/** One mounted page that holds both session components. */
export interface MountedSessionComponents {
  /** The element both session components are mounted under. */
  readonly root: ParentNode;
  /** The text the page shows, after the framework rendered what is pending. */
  text(): string;
  unmount(): void;
}

export interface SessionComponentsGlue<Fixtures extends { mock: SessionReadMock }> {
  /** The `it` of `@zitadel/api-mock/vitest-browser`, or one extended from it. */
  readonly it: TestAPI<Fixtures>;
  /** `applySession` of `@zitadel/api-mock`. */
  applySession(session: { project_id: string; user_id: string } | null): void;
  /** The store the SDK's session hook reads. */
  store(): ZitadelSessionStore;
  /**
   * Mounts `ZitadelSignedIn` and `ZitadelSignedOut` side by side in one `tbody`, each around a table
   * row. A row holds a component of the app's own that renders {@link SIGNED_IN_CONTENT} or
   * {@link SIGNED_OUT_CONTENT}, then the opposite session component around {@link NESTED_CONTENT}.
   *
   * The row, the app's component and the nesting are each something a framework can get wrong
   * while plain text still works.
   */
  mount(): Promise<MountedSessionComponents>;
  /**
   * Mounts `ZitadelSignedIn` around `read(SIGNED_IN_CONTENT)` and `ZitadelSignedOut` around
   * `read(SIGNED_OUT_CONTENT)`, each written the way an app of this framework writes content that
   * must run only while it is shown.
   */
  mountReading(read: (content: string) => string): Promise<MountedSessionComponents>;
}

/**
 * Checks what `ZitadelSignedIn` and `ZitadelSignedOut` show for every state of the session, in the
 * browser.
 *
 * Call it before anything else in the file that reads the session: the first case needs a page on
 * which the session was never read.
 */
export function describeSessionComponents<Fixtures extends { mock: SessionReadMock }>(
  glue: SessionComponentsGlue<Fixtures>,
): void {
  const { applySession, store } = glue;
  const test = glue.it;
  const mount = async (): Promise<MountedSessionComponents> => {
    const page = await glue.mount();
    onTestFinished(() => {
      page.unmount();
    });
    return page;
  };
  const session = { project_id: "session-components", user_id: "user-1" };
  const failure = { error: "boom" };

  describe("ZitadelSignedIn and ZitadelSignedOut", () => {
    test("show neither while the first read runs, and neither once it failed", async ({ mock }) => {
      let release = (): void => {};
      const released = new Promise<void>((resolve) => {
        release = resolve;
      });
      onTestFinished(() => {
        release();
      });
      mock.delayNextSessionReadUntil(released);
      mock.refuseNextSessionRead(502, failure);

      const page = await mount();
      expect(store().getSnapshot().status).toBe("loading");
      expect(page.text()).toBe("");

      release();
      await vi.waitFor(() => {
        expect(store().getSnapshot().status).toBe("error");
      });
      expect(page.text()).toBe("");
    });

    test("show only the signed-in content while a user is signed in", async () => {
      applySession(session);
      await store().refresh();

      const page = await mount();

      await vi.waitFor(() => {
        expect(page.text()).toBe(SIGNED_IN_CONTENT);
      });
    });

    test("show only the signed-out content while no user is signed in", async () => {
      applySession(null);
      await store().refresh();

      const page = await mount();

      await vi.waitFor(() => {
        expect(page.text()).toBe(SIGNED_OUT_CONTENT);
      });
    });

    test.for([
      { state: "a user is signed in", value: session, content: SIGNED_IN_CONTENT },
      { state: "no user is signed in", value: null, content: SIGNED_OUT_CONTENT },
    ])("put no element around the content while $state", async ({ value, content }) => {
      applySession(value);
      await store().refresh();

      const page = await mount();

      await vi.waitFor(() => {
        page.text();
        const items = Array.from(page.root.querySelectorAll("tbody > tr"), (item) => {
          return item.textContent;
        });
        expect(items).toEqual([content]);
      });
    });

    test.for([
      { state: "a user is signed in", value: session, content: SIGNED_IN_CONTENT },
      { state: "no user is signed in", value: null, content: SIGNED_OUT_CONTENT },
    ])("run only the content that is shown while $state", async ({ value, content }) => {
      applySession(value);
      await store().refresh();
      const reads: string[] = [];

      const page = await glue.mountReading((read) => {
        reads.push(read);
        return read;
      });
      onTestFinished(() => {
        page.unmount();
      });

      await vi.waitFor(() => {
        expect(page.text()).toBe(content);
      });
      expect(new Set(reads)).toEqual(new Set([content]));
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
    });

    test("keep the signed-in content while a refresh runs", async ({ mock }) => {
      applySession(session);
      await store().refresh();
      const page = await mount();
      await vi.waitFor(() => {
        expect(page.text()).toBe(SIGNED_IN_CONTENT);
      });

      let release = (): void => {};
      const released = new Promise<void>((resolve) => {
        release = resolve;
      });
      onTestFinished(() => {
        release();
      });
      mock.delayNextSessionReadUntil(released);
      const refreshed = store().refresh();

      await vi.waitFor(() => {
        expect(store().getSnapshot().isRefreshing).toBe(true);
      });
      expect(page.text()).toBe(SIGNED_IN_CONTENT);
      release();
      await refreshed;
    });

    test.for<[string, () => Promise<unknown>]>([
      [
        "on zitadel-session-changed",
        async () => {
          applySession(null);
          document.dispatchEvent(new CustomEvent("zitadel-session-changed", { bubbles: true }));
        },
      ],
      ["once signOut() ends the session", () => signOut()],
    ])("switch to the signed-out content %s", async ([, end]) => {
      applySession(session);
      await store().refresh();
      const page = await mount();
      await vi.waitFor(() => {
        expect(page.text()).toBe(SIGNED_IN_CONTENT);
      });

      await end();

      await vi.waitFor(() => {
        expect(page.text()).toBe(SIGNED_OUT_CONTENT);
      });
    });

    test("switch every mounted copy, each its own root, when the session changes", async () => {
      applySession(session);
      await store().refresh();
      const pages = [await mount(), await mount()];
      const shown = () => {
        return pages.map((page) => {
          return page.text();
        });
      };
      await vi.waitFor(() => {
        expect(shown()).toEqual([SIGNED_IN_CONTENT, SIGNED_IN_CONTENT]);
      });

      applySession(null);
      await store().refresh();

      await vi.waitFor(() => {
        expect(shown()).toEqual([SIGNED_OUT_CONTENT, SIGNED_OUT_CONTENT]);
      });
    });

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
    });
  });
}
