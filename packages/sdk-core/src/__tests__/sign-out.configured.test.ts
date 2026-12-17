import { configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest";
import { http, HttpResponse } from "msw";
import { describe, expect } from "vitest";

import { sessionStore, signOut, type ZitadelSessionSnapshot } from "../session.js";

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
 * A promise, and the function that resolves it.
 */
function deferred(): { promise: Promise<void>; resolve: () => void } {
  let settle = (): void => {};
  const promise = new Promise<void>((resolve) => {
    settle = resolve;
  });
  return {
    promise,
    resolve: () => {
      settle();
    },
  };
}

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
 * Holds the next `zitadel-signout` open: a listener passes work to `waitUntil` that ends when the
 * test calls `finish`. `fired` resolves once the event is delivered.
 */
function holdSignout(): { fired: Promise<void>; finish: () => void } {
  const fired = deferred();
  const work = deferred();
  page.addEventListener(
    "zitadel-signout",
    (event) => {
      (event as CustomEvent<{ waitUntil: (work: Promise<void>) => void }>).detail.waitUntil(
        work.promise,
      );
      fired.resolve();
    },
    { once: true },
  );
  return { fired: fired.promise, finish: work.resolve };
}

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

  signedIn("fires a zitadel-signout that bubbles when it ended a session", async () => {
    const bubbled: boolean[] = [];
    const listener = (event: Event): void => {
      bubbled.push(event.bubbles);
    };
    page.addEventListener("zitadel-signout", listener);

    try {
      await signOut();
    } finally {
      page.removeEventListener("zitadel-signout", listener);
    }

    expect(bubbled).toEqual([true]);
  });

  signedIn("fires no zitadel-signout when there was no session to end", async () => {
    applySession(null);
    let fired = 0;
    const listener = (): void => {
      fired += 1;
    };
    page.addEventListener("zitadel-signout", listener);

    try {
      await signOut();
    } finally {
      page.removeEventListener("zitadel-signout", listener);
    }

    expect(fired).toBe(0);
  });

  signedIn("fires zitadel-session-stale when there was no session to end", async () => {
    applySession(null);
    const details: unknown[] = [];
    const listener = (event: Event): void => {
      details.push((event as CustomEvent<unknown>).detail);
    };
    page.addEventListener("zitadel-session-stale", listener);

    try {
      await signOut();
    } finally {
      page.removeEventListener("zitadel-session-stale", listener);
    }

    expect(details).toEqual([{ projectId: BOB.project_id, askedAt: expect.any(Number) }]);
  });

  signedIn("keeps a user who signed in while it waited for the server", async ({ server }) => {
    const asked = deferred();
    const answer = deferred();
    applySession(null);
    await sessionStore().refresh();
    server.use(
      http.get(
        "*/sessions/me/csrf",
        async () => {
          asked.resolve();
          await answer.promise;
          return HttpResponse.json(
            { code: "auth.unauthorized", message: "no session" },
            { status: 401 },
          );
        },
        { once: true },
      ),
    );

    const signingOut = signOut();
    await asked.promise;
    applySession(BOB);
    await sessionStore().refresh();
    answer.resolve();
    await signingOut;

    expect(sessionStore().getSnapshot().status).toBe("authenticated");
  });

  signedIn.for([
    { when: "as the event is delivered", after: () => undefined },
    {
      when: "once the sign-out has finished",
      after: (finished: Promise<void>) => finished,
    },
  ])("fires once for a listener that calls signOut() $when", async ({ after }) => {
    const finished = deferred();
    const calls: Promise<void>[] = [];
    let fired = 0;
    const listener = (): void => {
      fired += 1;
      if (fired > 3) {
        return;
      }
      const wait = after(finished.promise);
      calls.push(wait ? wait.then(() => signOut()) : signOut());
    };
    page.addEventListener("zitadel-signout", listener);

    try {
      await signOut();
      finished.resolve();
      await Promise.all(calls);
    } finally {
      page.removeEventListener("zitadel-signout", listener);
    }

    expect(fired).toBe(1);
  });

  signedIn("revokes once for two calls made at the same time", async () => {
    const heard: string[] = [];
    const listener = (event: Event): void => {
      heard.push(event.type);
    };
    page.addEventListener("zitadel-signout", listener);
    page.addEventListener("zitadel-session-stale", listener);

    try {
      await Promise.all([signOut(), signOut()]);
    } finally {
      page.removeEventListener("zitadel-signout", listener);
      page.removeEventListener("zitadel-session-stale", listener);
    }

    expect(heard).toEqual(["zitadel-signout"]);
  });

  signedIn.for([
    {
      says: "signed out",
      matches: (snapshot: ZitadelSessionSnapshot) => snapshot.status === "unauthenticated",
    },
    {
      says: "signed out and settled",
      matches: (snapshot: ZitadelSessionSnapshot) =>
        snapshot.status === "unauthenticated" && !snapshot.isRefreshing,
    },
  ])("can be called by a subscriber whenever the session store says $says", async ({ matches }) => {
    applySession(null);
    await sessionStore().refresh();
    const calls: Promise<void>[] = [];
    const unsubscribe = sessionStore().subscribe((snapshot) => {
      if (matches(snapshot) && calls.length < 3) {
        calls.push(signOut());
      }
    });

    try {
      await calls[0];
      await sessionStore().settled();
    } finally {
      unsubscribe();
    }

    expect(calls).toHaveLength(1);
  });

  signedIn("can be called whenever the session store shows an error", async ({ mock }) => {
    const calls: Promise<void>[] = [];
    applySession(null);
    mock.failNextSessionReadWithNetworkError();
    await sessionStore().refresh();
    mock.failNextSessionReadWithNetworkError();

    const unsubscribe = sessionStore().subscribe((snapshot) => {
      if (snapshot.error !== null && calls.length < 3) {
        calls.push(signOut());
      }
    });
    try {
      await calls[0];
      await sessionStore().settled();
    } finally {
      unsubscribe();
    }

    expect(calls).toHaveLength(1);
  });

  signedIn(
    "rejects both of two calls made at the same time when the revoke fails",
    async ({ mock }) => {
      mock.failNextSignOutWithNetworkError();

      const results = await Promise.allSettled([signOut(), signOut()]);

      expect(results.map((result) => result.status)).toEqual(["rejected", "rejected"]);
    },
  );

  signedIn("revokes a session that began while listener work was running", async () => {
    const held = holdSignout();
    const first = signOut();
    await held.fired;
    await sessionStore().refresh();
    applySession(BOB);

    await signOut();
    const { status } = await sessionStore().refresh();
    held.finish();
    await first;

    expect(status).toBe("unauthenticated");
  });

  signedIn("navigates only once the revoke of a later call has answered", async ({ location }) => {
    const held = holdSignout();
    const first = signOut();
    await held.fired;
    await sessionStore().refresh();
    applySession(BOB);

    const second = signOut({ redirectTo: "/bye" });
    held.finish();
    await first;

    expect(location.href).toBe("/bye");
    await second;
  });

  signedIn(
    "waits for the listener work of a later sign-out before it navigates",
    async ({ location }) => {
      const held = holdSignout();
      const first = signOut();
      await held.fired;
      await sessionStore().refresh();
      applySession(BOB);
      const seen: string[] = [];
      page.addEventListener(
        "zitadel-signout",
        (event) => {
          (event as CustomEvent<{ waitUntil: (work: Promise<void>) => void }>).detail.waitUntil(
            (async () => {
              await sessionStore().refresh();
              seen.push(location.href);
            })(),
          );
        },
        { once: true },
      );

      const later = signOut({ redirectTo: "/bye" });
      held.finish();
      await Promise.all([first, later]);

      expect([...seen, location.href]).toEqual([PAGE, "/bye"]);
    },
  );

  signedIn("does not navigate for a later call whose revoke failed", async ({ location, mock }) => {
    const held = holdSignout();
    const first = signOut();
    await held.fired;
    await sessionStore().refresh();
    applySession(BOB);
    mock.failNextSignOutWithNetworkError();

    const second = await signOut({ redirectTo: "/bye" }).catch((error: unknown) => error);
    held.finish();
    await first;

    expect([second, location.href]).toEqual([
      expect.objectContaining({ code: "E_ZITADEL_SIGN_OUT_FAILED" }),
      PAGE,
    ]);
  });

  signedIn(
    "runs listener work that awaits its own signOut() before it navigates",
    async ({ location }) => {
      const seen: string[] = [];
      const listener = (event: Event): void => {
        (event as CustomEvent<{ waitUntil: (work: Promise<void>) => void }>).detail.waitUntil(
          (async () => {
            await signOut();
            seen.push(location.href);
          })(),
        );
      };
      page.addEventListener("zitadel-signout", listener, { once: true });

      await signOut({ redirectTo: "/bye" });

      expect(seen).toEqual([PAGE]);
    },
  );

  signedIn(
    "leaves the navigation of a signOut() awaited in listener work to the first call",
    async ({ location }) => {
      const seen: string[] = [];
      const listener = (event: Event): void => {
        (event as CustomEvent<{ waitUntil: (work: Promise<void>) => void }>).detail.waitUntil(
          (async () => {
            await signOut({ redirectTo: "/bye" });
            seen.push(location.href);
          })(),
        );
      };
      page.addEventListener("zitadel-signout", listener, { once: true });

      await signOut();

      expect([...seen, location.href]).toEqual([PAGE, "/bye"]);
    },
  );

  signedIn(
    "does not navigate a second call before the first one's listener work ends",
    async ({ location }) => {
      const held = holdSignout();
      const first = signOut();
      await held.fired;
      const second = signOut({ redirectTo: "/bye" });
      await sessionStore().refresh();
      await sessionStore().refresh();
      const whileWorking = location.href;
      held.finish();
      await Promise.all([first, second]);

      expect([whileWorking, location.href]).toEqual([PAGE, "/bye"]);
    },
  );

  signedIn("navigates to the redirectTo that was passed last", async ({ location }) => {
    await Promise.all([signOut({ redirectTo: "/first" }), signOut({ redirectTo: "/bye" })]);

    expect(location.href).toBe("/bye");
  });

  signedIn("signs out on the next call after a revoke failed", async ({ location, mock }) => {
    mock.failNextSignOutWithNetworkError();
    await signOut().catch(() => {});

    await signOut({ redirectTo: "/bye" });

    expect(location.href).toBe("/bye");
  });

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

  withTab("tells the other tabs nothing when the revoke fails", async ({ heard, mock }) => {
    mock.failNextSignOutWithNetworkError();

    await signOut().catch(() => {});

    expect(await heard()).toEqual([]);
  });
});
