import { configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest";
import { describe, expect } from "vitest";

import { sessionStore, signOut } from "../session.js";

/**
 * The project every sign-out in this file is for. The proxy path is absolute, so the requests reach
 * the mock from Node.
 */
const PROJECT = configureZitadel({
  projectId: "sign-out-proj",
  proxyPath: "http://localhost/__nextgen",
});

const BOB = {
  project_id: PROJECT.projectId,
  user_id: "user-1",
  user: { user_id: "user-1", display: "Bob", identifier: "bob@example.com" },
};

/**
 * The page the tests stand on.
 */
const PAGE = "http://localhost/settings";

/**
 * The file's one `document`. The page's session store listens on the document it first saw, so
 * every test hands it the same one.
 */
const page = Object.assign(new EventTarget(), { baseURI: PAGE });

/**
 * `it` on a page, signed in as Bob: a `window` whose location is a plain object, so an assignment
 * to `href` is read back instead of navigating, the file's `document`, and the session store
 * holding Bob.
 */
const signedIn = it.extend<{ location: { href: string } }>({
  location: [
    async ({ mock: _mock }, use) => {
      const location = { href: PAGE };
      Reflect.set(globalThis, "window", { location });
      Reflect.set(globalThis, "document", page);
      applySession(BOB);
      await sessionStore().refresh();
      await use(location);
      Reflect.deleteProperty(globalThis, "window");
      Reflect.deleteProperty(globalThis, "document");
    },
    { auto: true },
  ],
});

/**
 * `signedIn` with a second tab of the site: a channel of its own on the session's name, which
 * records what it is told. A message posted after the sign-out marks the end of what was sent.
 */
const withTab = signedIn.extend<{ heard: () => Promise<unknown[]> }>({
  // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
  heard: async ({}, use) => {
    const tab = new BroadcastChannel("zitadel-session");
    const marker = new BroadcastChannel("zitadel-session");
    const messages: unknown[] = [];
    const done = new Promise<void>((resolve) => {
      tab.addEventListener("message", (event) => {
        const data = (event as MessageEvent<unknown>).data;
        if (data === "end") {
          resolve();
        } else {
          messages.push(data);
        }
      });
    });
    await use(async () => {
      marker.postMessage("end");
      await done;
      return messages;
    });
    tab.close();
    marker.close();
  },
});

/**
 * `withTab` on a page that has the components: their broadcast sits in its slot, posting on a
 * channel of its own, which records what reaches it.
 */
const withComponents = withTab.extend<{ pageHeard: () => Promise<unknown[]> }>({
  // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
  pageHeard: async ({}, use) => {
    const slot = Symbol.for("@zitadel/components/session-broadcast");
    const channel = new BroadcastChannel("zitadel-session");
    const marker = new BroadcastChannel("zitadel-session");
    const messages: unknown[] = [];
    const done = new Promise<void>((resolve) => {
      channel.addEventListener("message", (event) => {
        const data = (event as MessageEvent<unknown>).data;
        if (data === "page-end") {
          resolve();
        } else if (data !== "end") {
          messages.push(data);
        }
      });
    });
    Reflect.set(globalThis, slot, {
      announce: (change: string) => {
        channel.postMessage({ change });
      },
    });
    await use(async () => {
      marker.postMessage("page-end");
      await done;
      return messages;
    });
    Reflect.deleteProperty(globalThis, slot);
    channel.close();
    marker.close();
  },
});

describe("signOut()", () => {
  signedIn("revokes the session, and the session store reads signed out", async () => {
    await signOut();

    expect(await sessionStore().settled()).toMatchObject({
      status: "unauthenticated",
      session: null,
    });
  });

  signedIn("stays on the page without redirectTo", async ({ location }) => {
    await signOut();

    expect(location.href).toBe(PAGE);
  });

  signedIn("stays on the page when redirectTo is empty", async ({ location }) => {
    await signOut({ redirectTo: "" });

    expect(location.href).toBe(PAGE);
  });

  signedIn.for(["/", "/bye?from=settings", "https://www.example.com/"])(
    "navigates to %j once signed out",
    async (redirectTo, { location }) => {
      await signOut({ redirectTo });

      expect(location.href).toBe(redirectTo);
    },
  );

  signedIn("treats an already ended session as success", async ({ location }) => {
    applySession(null);

    await signOut({ redirectTo: "/bye" });

    expect(location.href).toBe("/bye");
  });

  signedIn.for(["javascript:alert(1)", "data:text/html,hello", "http://["])(
    "refuses redirectTo %j before touching the session",
    async (redirectTo, { location }) => {
      await expect(signOut({ redirectTo })).rejects.toMatchObject({
        code: "E_ZITADEL_NAVIGATION_REFUSED",
      });

      expect(location.href).toBe(PAGE);
      expect((await sessionStore().refresh()).status).toBe("authenticated");
    },
  );

  signedIn("rejects when the revoke fails, and does not navigate", async ({ location, mock }) => {
    mock.failNextSignOutWithNetworkError();

    await expect(signOut({ redirectTo: "/bye" })).rejects.toMatchObject({
      code: "E_ZITADEL_SIGN_OUT_FAILED",
      cause: expect.any(Error),
    });

    expect(location.href).toBe(PAGE);
    expect((await sessionStore().refresh()).status).toBe("authenticated");
  });

  signedIn("fires zitadel-signout on the document", async () => {
    const details: unknown[] = [];
    const listener = (event: Event): void => {
      details.push((event as CustomEvent<unknown>).detail);
    };
    page.addEventListener("zitadel-signout", listener);

    try {
      await signOut();
    } finally {
      page.removeEventListener("zitadel-signout", listener);
    }

    expect(details).toEqual([{ display: "", identifier: "", waitUntil: expect.any(Function) }]);
  });

  signedIn("fires zitadel-signout bubbling and composed, as the widgets do", async () => {
    const events: Event[] = [];
    const listener = (event: Event): void => {
      events.push(event);
    };
    page.addEventListener("zitadel-signout", listener);

    try {
      await signOut();
    } finally {
      page.removeEventListener("zitadel-signout", listener);
    }

    expect(events).toMatchObject([{ bubbles: true, composed: true }]);
  });

  signedIn.for([
    { when: "as the event is delivered", call: () => signOut() },
    { when: "after an await", call: () => Promise.resolve().then(() => signOut()) },
  ])("stops firing zitadel-signout at a listener that calls signOut() $when", async ({ call }) => {
    const calls: Promise<void>[] = [];
    let fired = 0;
    const listener = (): void => {
      fired += 1;
      if (fired < 10) {
        calls.push(call());
      }
    };
    page.addEventListener("zitadel-signout", listener);

    try {
      await signOut();
      for (const pending of calls) {
        await pending;
      }
    } finally {
      page.removeEventListener("zitadel-signout", listener);
    }

    expect(fired).toBe(2);
  });

  signedIn(
    "waits for a listener's work before a signOut() from another listener navigates",
    async ({ location }) => {
      const seen: string[] = [];
      const calls: Promise<void>[] = [];
      const save = (event: Event): void => {
        const { waitUntil } = (event as CustomEvent<{ waitUntil: (work: Promise<void>) => void }>)
          .detail;
        waitUntil(
          new Promise<void>((resolve) => {
            setTimeout(resolve, 200);
          }).then(() => {
            seen.push(location.href);
          }),
        );
      };
      const leave = (): void => {
        calls.push(signOut({ redirectTo: "/bye" }));
      };
      page.addEventListener("zitadel-signout", save);
      page.addEventListener("zitadel-signout", leave, { once: true });

      try {
        await signOut();
        await Promise.all(calls);
      } finally {
        page.removeEventListener("zitadel-signout", save);
        page.removeEventListener("zitadel-signout", leave);
      }

      expect(seen).toEqual([PAGE, PAGE]);
    },
  );

  signedIn("still navigates for a signOut() from a listener", async ({ location }) => {
    const nested: Promise<void>[] = [];
    const listener = (): void => {
      nested.push(signOut({ redirectTo: "/bye" }));
    };
    page.addEventListener("zitadel-signout", listener, { once: true });

    try {
      await signOut();
      await Promise.all(nested);
    } finally {
      page.removeEventListener("zitadel-signout", listener);
    }

    expect(location.href).toBe("/bye");
  });

  signedIn("fires zitadel-signout again for a later signOut()", async () => {
    let fired = 0;
    const listener = (): void => {
      fired += 1;
    };
    page.addEventListener("zitadel-signout", listener);

    try {
      await signOut();
      await signOut();
    } finally {
      page.removeEventListener("zitadel-signout", listener);
    }

    expect(fired).toBe(2);
  });

  signedIn("waits for a listener's waitUntil work before navigating", async ({ location }) => {
    const seen: string[] = [];
    const listener = (event: Event): void => {
      const { waitUntil } = (event as CustomEvent<{ waitUntil: (work: Promise<void>) => void }>)
        .detail;
      waitUntil(
        Promise.resolve()
          .then(() => Promise.resolve())
          .then(() => {
            seen.push(location.href);
          }),
      );
    };
    page.addEventListener("zitadel-signout", listener);

    try {
      await signOut({ redirectTo: "/bye" });
    } finally {
      page.removeEventListener("zitadel-signout", listener);
    }

    expect(seen).toEqual([PAGE]);
  });

  signedIn("does not fire zitadel-signout when the revoke fails", async ({ mock }) => {
    mock.failNextSignOutWithNetworkError();
    let fired = false;
    const listener = (): void => {
      fired = true;
    };
    page.addEventListener("zitadel-signout", listener);

    try {
      await signOut().catch(() => {});
    } finally {
      page.removeEventListener("zitadel-signout", listener);
    }

    expect(fired).toBe(false);
  });

  withTab("tells the other tabs once it revoked a session", async ({ heard }) => {
    await signOut();

    expect(await heard()).toEqual([{ change: "signed-out" }]);
  });

  withTab("tells the other tabs nothing when there was no session left", async ({ heard }) => {
    applySession(null);

    await signOut();

    expect(await heard()).toEqual([]);
  });

  withComponents(
    "tells the other tabs once through the components' broadcast",
    async ({ heard, pageHeard: _pageHeard }) => {
      await signOut();

      expect(await heard()).toEqual([{ change: "signed-out" }]);
    },
  );

  withComponents(
    "does not reach the components' own channel, so this tab reads once",
    async ({ pageHeard }) => {
      await signOut();

      expect(await pageHeard()).toEqual([]);
    },
  );

  withComponents(
    "announces nothing through the components when there was no session left",
    async ({ heard, pageHeard: _pageHeard }) => {
      applySession(null);

      await signOut();

      expect(await heard()).toEqual([]);
    },
  );

  withTab("tells the other tabs nothing when the revoke fails", async ({ heard, mock }) => {
    mock.failNextSignOutWithNetworkError();

    await signOut().catch(() => {});

    expect(await heard()).toEqual([]);
  });
});
