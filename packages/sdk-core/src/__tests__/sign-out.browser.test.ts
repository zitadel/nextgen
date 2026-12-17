import "@zitadel/components";

import { configureZitadel, ZITADEL_SESSION_CHANGED_EVENT } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { Session } from "@zitadel/components/session";
import { it } from "@zitadel/api-mock/vitest-browser";
import { delay, http } from "msw";
import { describe, expect } from "vitest";

import { signOut } from "../session.js";

/**
 * `signOut()` on a real page with the real components, whose broadcast listens on the channel a
 * sign-out is announced on. The rest of `signOut()` is tested in `sign-out.configured.test.ts`.
 */
const PROJECT = configureZitadel({ projectId: "sign-out-proj", proxyPath: "/__nextgen" });

/**
 * `it` signed in as Bob.
 */
const signedIn = it.extend<{ session: undefined }>({
  session: [
    async ({ mock: _mock }, use) => {
      applySession({
        project_id: PROJECT.projectId,
        user_id: "user-1",
        user: { user_id: "user-1", display: "Bob", identifier: "bob@example.com" },
      });
      await use(undefined);
    },
    { auto: true },
  ],
});

/**
 * Resolves once `channel` has received `end`, with every message it received before it. A channel
 * delivers in the order the messages were posted, so nothing sent earlier is still on its way.
 */
function messagesUntilEnd(channel: BroadcastChannel): Promise<unknown[]> {
  const messages: unknown[] = [];
  return new Promise((resolve) => {
    channel.addEventListener("message", (event: MessageEvent<unknown>) => {
      if (event.data === "end") {
        resolve(messages);
      } else {
        messages.push(event.data);
      }
    });
  });
}

describe("signOut() on a page with the components", () => {
  signedIn(
    "gives up on a request that never answers, and signs out on the next call",
    { timeout: 30_000 },
    async ({ worker }) => {
      worker.use(http.get("*/sessions/me/csrf", () => delay("infinite"), { once: true }));

      await expect(signOut()).rejects.toMatchObject({ code: "E_ZITADEL_SIGN_OUT_FAILED" });
      await expect(signOut()).resolves.toBeUndefined();
    },
  );

  signedIn("fires zitadel-signout before a component that hides on sign-out is gone", async () => {
    const session = Session.of(PROJECT);
    await session.refresh();
    let fired = 0;
    const listener = (): void => {
      fired += 1;
    };
    document.addEventListener("zitadel-signout", listener);
    const stop = session.subscribe(() => {
      if (session.get().data?.user === null) {
        document.removeEventListener("zitadel-signout", listener);
      }
    });

    try {
      await signOut();

      expect(fired).toBe(1);
    } finally {
      stop();
      document.removeEventListener("zitadel-signout", listener);
    }
  });

  signedIn("shows signed in until the work of a zitadel-signout listener is done", async () => {
    const session = Session.of(PROJECT);
    await session.refresh();
    const seen: string[] = [];
    const listener = (event: Event): void => {
      const { waitUntil } = (event as CustomEvent<{ waitUntil: (work: unknown) => void }>).detail;
      waitUntil(
        new Promise<void>((resolve) => {
          setTimeout(() => {
            seen.push(session.get().data?.user ? "authenticated" : "unauthenticated");
            resolve();
          }, 300);
        }),
      );
    };
    document.addEventListener("zitadel-signout", listener);

    try {
      await signOut();

      expect([...seen, session.get().data?.user ? "authenticated" : "unauthenticated"]).toEqual([
        "authenticated",
        "unauthenticated",
      ]);
    } finally {
      document.removeEventListener("zitadel-signout", listener);
    }
  });

  signedIn("tells the other tabs once, and not this page", async () => {
    const here: unknown[] = [];
    const listener = (event: Event): void => {
      here.push((event as CustomEvent<unknown>).detail);
    };
    document.addEventListener(ZITADEL_SESSION_CHANGED_EVENT, listener);
    const tab = new BroadcastChannel("zitadel-session");
    const marker = new BroadcastChannel("zitadel-session");
    const heard = messagesUntilEnd(tab);

    try {
      await signOut();
      marker.postMessage("end");

      expect({ otherTab: await heard, thisPage: here }).toEqual({
        otherTab: [{ change: "signed-out" }],
        thisPage: [],
      });
    } finally {
      document.removeEventListener(ZITADEL_SESSION_CHANGED_EVENT, listener);
      tab.close();
      marker.close();
    }
  });

  signedIn(
    "succeeds and fires zitadel-signout while the components' channel is closed",
    async () => {
      let fired = 0;
      const listener = (): void => {
        fired += 1;
      };
      document.addEventListener("zitadel-signout", listener);
      window.dispatchEvent(new PageTransitionEvent("pagehide", { persisted: true }));

      try {
        await signOut();

        expect(fired).toBe(1);
      } finally {
        window.dispatchEvent(new PageTransitionEvent("pageshow", { persisted: true }));
        document.removeEventListener("zitadel-signout", listener);
      }
    },
  );
});
