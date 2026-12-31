import { ZITADEL_SESSION_CHANGED_EVENT } from "@zitadel/api/config";
import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { describe, expect, test } from "vitest";

import { otherTab, type OtherTabFixtures } from "../../../../tests/other-tab.js";
import { Session } from "./session.js";

const PROJECT = {
  projectId: "test",
  proxyPath: "https://session.test.invalid",
};

/**
 * `test` with a server that answers as signed in until a test says otherwise, and a session on an
 * event target of its own.
 */
const it = test.extend<
  {
    server: ReturnType<typeof setupServer>;
    events: EventTarget;
    session: Session;
    target: EventTarget;
    signouts: unknown[];
  } & OtherTabFixtures
>({
  otherTab,
  // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
  target: async ({}, use) => {
    await use(new EventTarget());
  },
  signouts: async ({ target }, use) => {
    const signouts: unknown[] = [];
    const listener = (event: Event): void => {
      signouts.push((event as CustomEvent<unknown>).detail);
    };
    target.addEventListener("zitadel-signout", listener);
    await use(signouts);
    target.removeEventListener("zitadel-signout", listener);
  },
  server: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      const server = setupServer(
        http.get("*/sessions/me", () => {
          return HttpResponse.json({
            project_id: PROJECT.projectId,
            user_id: "alice",
          });
        }),
        http.get("*/sessions/me/csrf", () => {
          return HttpResponse.json({ csrf_token: "csrf" });
        }),
        http.delete("*/sessions/me", () => {
          return new HttpResponse(null, { status: 204 });
        }),
      );
      server.listen();
      await use(server);
      server.close();
    },
    { auto: true },
  ],
  // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
  events: async ({}, use) => {
    await use(new EventTarget());
  },
  session: async ({ events }, use) => {
    await use(new Session(PROJECT, events));
  },
});

describe("Session", () => {
  it("reads who is signed in", async ({ session }) => {
    await session.settled();

    expect(session.get().data?.user?.user_id).toBe("alice");
  });

  it("reads a 401 as nobody signed in", async ({ server, session }) => {
    server.use(
      http.get("*/sessions/me", () => {
        return HttpResponse.json({ code: "auth.unauthorized" }, { status: 401 });
      }),
    );

    await session.settled();

    expect(session.get().data).toEqual({
      user: null,
      otherProject: false,
    });
  });

  it.for(["", null])(
    "reads user_id %j as nobody signed in",
    async (userId, { server, session }) => {
      server.use(
        http.get("*/sessions/me", () => {
          return HttpResponse.json({
            project_id: PROJECT.projectId,
            user_id: userId,
          });
        }),
      );

      await session.settled();

      expect(session.get().data).toEqual({
        user: null,
        otherProject: false,
      });
    },
  );

  it.for([
    {
      answer: "a 404 of another route",
      status: 404,
      body: '{"code":"route.not_found"}',
    },
    {
      answer: "a 403 for CSRF",
      status: 403,
      body: '{"code":"auth.csrf_invalid"}',
    },
    {
      answer: "a 404 HTML page",
      status: 404,
      body: "<!DOCTYPE html><h1>404</h1>",
    },
  ])("does not read $answer as signed out", async ({ status, body }, { server, session }) => {
    server.use(
      http.get("*/sessions/me", () => {
        return new HttpResponse(body, { status });
      }),
    );

    await session.settled();

    expect(session.get().status).toBe("failed");
  });

  it("keeps the user when a later read fails", async ({ server, session }) => {
    await session.settled();
    server.use(
      http.get("*/sessions/me", () => {
        return new HttpResponse(null, { status: 500 });
      }),
    );

    await session.refresh();

    expect(session.get()).toMatchObject({
      status: "failed",
      data: { user: { user_id: "alice" } },
    });
  });

  it("reads again when another tab changes the session", async ({ server, events, session }) => {
    const stop = session.subscribe(() => {});
    try {
      await session.settled();
      server.use(
        http.get("*/sessions/me", () => {
          return HttpResponse.json({
            project_id: PROJECT.projectId,
            user_id: "bob",
          });
        }),
      );

      events.dispatchEvent(new Event(ZITADEL_SESSION_CHANGED_EVENT));

      await expect
        .poll(() => {
          return session.get().data?.user?.user_id;
        })
        .toBe("bob");
    } finally {
      stop();
    }
  });

  it("gives up on a server that never answers", async ({ server, events }) => {
    server.use(
      http.get("*/sessions/me", () => {
        return new Promise<never>(() => {});
      }),
    );
    const session = new Session(PROJECT, events, 50);

    await session.settled();

    expect(session.get().status).toBe("failed");
  });

  it.for([
    {
      answer: "404 sess.not_found",
      status: 404,
      code: "sess.not_found",
      otherProject: false,
    },
    {
      answer: "403 sess.project_mismatch",
      status: 403,
      code: "sess.project_mismatch",
      otherProject: true,
    },
  ])(
    "reads $answer as nobody signed in",
    async ({ status, code, otherProject }, { server, session }) => {
      server.use(
        http.get("*/sessions/me", () => {
          return HttpResponse.json(
            {
              code,
              message: code,
            },
            { status },
          );
        }),
      );

      await session.settled();

      expect(session.get().data).toEqual({
        user: null,
        otherProject,
      });
    },
  );

  it("reads a session that names another project as nobody signed in", async ({
    server,
    session,
  }) => {
    server.use(
      http.get("*/sessions/me", () => {
        return HttpResponse.json({
          project_id: "another",
          user_id: "alice",
        });
      }),
    );

    await session.settled();

    expect(session.get().data).toEqual({
      user: null,
      otherProject: true,
    });
  });

  it("shows the new user after a sign-in", async ({ server, session }) => {
    await session.settled();
    server.use(
      http.get("*/sessions/me", () => {
        return HttpResponse.json({
          project_id: PROJECT.projectId,
          user_id: "bob",
        });
      }),
    );

    await session.signIn();
    await session.settled();

    expect(session.get().data?.user?.user_id).toBe("bob");
  });

  it("tells the other tabs once a sign-in completes", async ({ session, otherTab: tab }) => {
    await session.signIn();
    await tab.caughtUp();

    expect(tab.heard).toEqual([{ change: "signed-in" }]);
  });

  it("changes nothing when the exchange of a sign-in fails", async ({ session }) => {
    await session.settled();
    const before = session.get();

    await expect(
      session.signIn(() => {
        return Promise.reject(new Error("refused"));
      }),
    ).rejects.toThrow();

    expect(session.get()).toBe(before);
  });
});

describe("Session.of", () => {
  it.for([
    {
      other: "the same project",
      project: {},
      same: true,
    },
    {
      other: "a trailing slash on the proxy path",
      project: { proxyPath: `${PROJECT.proxyPath}/` },
      same: true,
    },
    {
      other: "another project id",
      project: { projectId: "another" },
      same: false,
    },
    {
      other: "another proxy path",
      project: { proxyPath: "http://localhost/elsewhere" },
      same: false,
    },
    {
      other: "another publishable key",
      project: { publishableKey: "pk_other" },
      same: false,
    },
    {
      other: "the platform session",
      project: { platform: true },
      same: false,
    },
    {
      other: "another url",
      project: { url: "https://elsewhere.test.invalid" },
      same: false,
    },
  ])("returns the same session for $other: $same", ({ project, same }) => {
    expect(
      Session.of({
        ...PROJECT,
        ...project,
      }) === Session.of(PROJECT),
    ).toBe(same);
  });
});

describe("Session.signOut", () => {
  it("shows nobody once it ended the session", async ({ session }) => {
    await session.settled();

    await expect(session.signOut()).resolves.toBe(true);

    expect(session.get().data).toEqual({
      user: null,
      otherProject: false,
    });
  });

  it.for([
    {
      found: "a session to end",
      status: 200,
      body: { csrf_token: "csrf" },
    },
    {
      found: "no session left to end",
      status: 401,
      body: { code: "auth.unauthorized" },
    },
  ])(
    "keeps showing nobody, without reading again, once it finds $found",
    async ({ status, body }, { server, session }) => {
      await session.settled();
      server.use(
        http.get("*/sessions/me/csrf", () => {
          return HttpResponse.json(body, { status });
        }),
      );

      await session.signOut();
      await session.settled();

      expect(session.get().data).toEqual({
        user: null,
        otherProject: false,
      });
    },
  );

  it("shows nobody, as on a page that stays, when redirectTo is not http or https", async ({
    session,
  }) => {
    await session.settled();

    await session.signOut({ redirectTo: "javascript:void(0)" });

    expect(session.get().data).toEqual({
      user: null,
      otherProject: false,
    });
  });

  it("tells its onEnded listeners once when a sign-out ends the session", async ({ session }) => {
    const heard: unknown[] = [];
    session.onEnded(() => {
      heard.push(session.get().data?.user);
    });
    await session.settled();

    await session.signOut();

    expect(heard).toEqual([null]);
  });

  it("tells no onEnded listener that stopped", async ({ session }) => {
    const heard: string[] = [];
    const stop = session.onEnded(() => {
      heard.push("ended");
    });
    await session.settled();

    stop();
    await session.signOut();

    expect(heard).toEqual([]);
  });

  it("tells no onEnded listener that an earlier one stopped", async ({ session }) => {
    const heard: string[] = [];
    const later = { stop: (): void => {} };
    session.onEnded(() => {
      later.stop();
    });
    later.stop = session.onEnded(() => {
      heard.push("ended");
    });
    await session.settled();

    await session.signOut();

    expect(heard).toEqual([]);
  });

  it("tells its onEnded listeners while a page that is left still shows the user", async ({
    session,
  }) => {
    const heard: unknown[] = [];
    session.onEnded(() => {
      heard.push(session.get().data?.user?.user_id);
    });
    await session.settled();

    await session.signOut({ redirectTo: "/goodbye" });

    expect(heard).toEqual(["alice"]);
  });

  it("tells every onEnded listener when one throws", async ({ session }) => {
    const heard: string[] = [];
    session.onEnded(() => {
      throw new Error("boom");
    });
    session.onEnded(() => {
      heard.push("ended");
    });
    await session.settled();

    await expect(session.signOut()).resolves.toBe(true);

    expect(heard).toEqual(["ended"]);
  });

  it("ends the session once when an onEnded listener calls signOut() again", async ({
    session,
    target,
    signouts,
  }) => {
    const nested: Promise<boolean>[] = [];
    session.onEnded(() => {
      nested.push(session.signOut({ target }));
    });
    await session.settled();

    await session.signOut({ target, redirectTo: "/goodbye" });

    await expect(Promise.all(nested)).resolves.toEqual([false]);
    expect(signouts).toHaveLength(1);
  });

  it("fires zitadel-signout with the detail it was given", async ({
    session,
    target,
    signouts,
  }) => {
    const detail = {
      display: "Alice",
      identifier: "alice@example.com",
    };

    await session.signOut({
      target,
      detail,
    });

    expect(signouts).toEqual([detail]);
  });

  it("fires with the shown user when no detail was given", async ({
    server,
    session,
    target,
    signouts,
  }) => {
    server.use(
      http.get("*/sessions/me", () => {
        return HttpResponse.json({
          project_id: PROJECT.projectId,
          user_id: "alice",
          user: {
            display: "Alice",
            identifier: "alice@example.com",
          },
        });
      }),
    );
    await session.settled();

    await session.signOut({ target });

    expect(signouts).toEqual([
      {
        display: "Alice",
        identifier: "alice@example.com",
      },
    ]);
  });

  it("fires while the user is still shown, so a listener on screen hears it", async ({
    session,
    target,
  }) => {
    await session.settled();
    const shown: unknown[] = [];
    target.addEventListener(
      "zitadel-signout",
      () => {
        shown.push(session.get().data?.user?.user_id);
      },
      { once: true },
    );

    await session.signOut({ target });

    expect(shown).toEqual(["alice"]);
  });

  it.for([
    {
      always: false,
      fired: 0,
    },
    {
      always: true,
      fired: 1,
    },
  ])(
    "fires $fired time(s) without a session to end when always is $always",
    async ({ always, fired }, { server, session, target, signouts }) => {
      server.use(
        http.get("*/sessions/me/csrf", () => {
          return HttpResponse.json({ code: "auth.unauthorized" }, { status: 401 });
        }),
      );

      await expect(
        session.signOut({
          target,
          always,
        }),
      ).resolves.toBe(false);

      expect(signouts).toHaveLength(fired);
    },
  );

  it("fires once when the shown user's session was already gone", async ({
    server,
    session,
    target,
    signouts,
  }) => {
    await session.settled();
    server.use(
      http.get("*/sessions/me/csrf", () => {
        return HttpResponse.json({ code: "auth.unauthorized" }, { status: 401 });
      }),
    );
    target.addEventListener(
      "zitadel-signout",
      () => {
        void session.signOut({ target });
      },
      { once: true },
    );

    await session.signOut({ target });

    expect(signouts).toHaveLength(1);
  });

  it("fires once for a shown user that a redirect to another page keeps on screen", async ({
    server,
    session,
    target,
    signouts,
  }) => {
    await session.settled();
    server.use(
      http.get("*/sessions/me/csrf", () => {
        return HttpResponse.json({ code: "auth.unauthorized" }, { status: 401 });
      }),
    );
    const before = window.location.href;

    try {
      await session.signOut({ target, redirectTo: "#first" });
      await session.signOut({ target, redirectTo: "#second" });

      expect(signouts).toHaveLength(1);
    } finally {
      history.replaceState(null, "", before);
    }
  });

  it("tells the other tabs once when a listener calls signOut() again", async ({
    server,
    session,
    target,
    otherTab: tab,
  }) => {
    await session.settled();
    let tokens = 0;
    server.use(
      http.get("*/sessions/me/csrf", () => {
        tokens += 1;
        if (tokens > 1) {
          return HttpResponse.json({ code: "auth.unauthorized" }, { status: 401 });
        }
        return HttpResponse.json({ csrf_token: "csrf" });
      }),
    );
    target.addEventListener(
      "zitadel-signout",
      () => {
        void session.signOut({ target });
      },
      { once: true },
    );

    await session.signOut({ target });
    await session.settled();
    await tab.caughtUp();

    expect(tab.heard).toEqual([{ change: "signed-out" }]);
  });

  it("keeps the same data object when a read finds the same user", async ({ session }) => {
    await session.settled();
    const before = session.get().data;

    await session.refresh();

    expect(session.get().data).toBe(before);
  });

  it("shares one revoke between calls made at the same time", async ({
    server,
    session,
    target,
    signouts,
  }) => {
    server.use(
      http.delete(
        "*/sessions/me",
        () => {
          return new HttpResponse(null, { status: 204 });
        },
        { once: true },
      ),
      http.delete("*/sessions/me", () => {
        return new HttpResponse(null, { status: 500 });
      }),
    );

    const ended = await Promise.all([session.signOut({ target }), session.signOut({ target })]);

    expect({
      ended,
      fired: signouts.length,
    }).toEqual({
      ended: [true, false],
      fired: 1,
    });
  });

  it("fires once for two calls made at the same time that both always fire", async ({
    session,
    target,
    signouts,
  }) => {
    await Promise.all([
      session.signOut({
        target,
        always: true,
      }),
      session.signOut({
        target,
        always: true,
      }),
    ]);

    expect(signouts).toHaveLength(1);
  });

  it("reads again when a sign-in landed while the revoke ran", async ({ server, session }) => {
    const ends: string[] = [];
    session.onEnded(() => {
      ends.push("ended");
    });
    await session.settled();
    server.use(
      http.delete("*/sessions/me", async () => {
        server.use(
          http.get("*/sessions/me", () => {
            return HttpResponse.json({
              project_id: PROJECT.projectId,
              user_id: "bob",
            });
          }),
        );
        await session.refresh();
        return new HttpResponse(null, { status: 204 });
      }),
    );

    await session.signOut();
    await session.settled();

    expect(session.get().data?.user?.user_id).toBe("bob");
    expect(ends).toEqual([]);
  });

  it("changes nothing and fires nothing when the revoke fails", async ({
    server,
    session,
    target,
    signouts,
  }) => {
    await session.settled();
    const before = session.get();
    server.use(
      http.delete("*/sessions/me", () => {
        return new HttpResponse(null, { status: 500 });
      }),
    );

    await expect(session.signOut({ target })).rejects.toThrow();

    expect({
      same: session.get() === before,
      signouts,
    }).toEqual({
      same: true,
      signouts: [],
    });
  });

  it("asks the server again after a revoke that failed", async ({ server, session }) => {
    server.use(
      http.delete(
        "*/sessions/me",
        () => {
          return new HttpResponse(null, { status: 500 });
        },
        { once: true },
      ),
    );
    await session.signOut().catch(() => {});

    await expect(session.signOut()).resolves.toBe(true);
  });

  it("does not fire again for a listener that calls signOut()", async ({
    server,
    session,
    target,
    signouts,
  }) => {
    const nested: Promise<boolean>[] = [];
    target.addEventListener(
      "zitadel-signout",
      () => {
        server.use(
          http.get("*/sessions/me/csrf", () => {
            return HttpResponse.json({ code: "auth.unauthorized" }, { status: 401 });
          }),
        );
        nested.push(session.signOut({ target }));
      },
      { once: true },
    );

    await session.signOut({ target });
    await Promise.all(nested);

    expect(signouts).toHaveLength(1);
  });

  it("goes to redirectTo", async ({ session }) => {
    try {
      await session.signOut({ redirectTo: "#bye" });

      expect(window.location.hash).toBe("#bye");
    } finally {
      history.replaceState(null, "", window.location.pathname);
    }
  });

  it.for([
    {
      connected: true,
      hash: "#left",
    },
    {
      connected: false,
      hash: "",
    },
  ])(
    "ends on hash '$hash' when the target is connected: $connected",
    async ({ connected, hash }, { session }) => {
      const element = document.createElement("div");
      if (connected) {
        document.body.appendChild(element);
      }

      try {
        await session.signOut({
          target: element,
          redirectTo: "#left",
        });

        expect(window.location.hash).toBe(hash);
      } finally {
        element.remove();
        history.replaceState(null, "", window.location.pathname);
      }
    },
  );

  it("keeps showing another project's session when nothing was ended", async ({
    server,
    session,
  }) => {
    server.use(
      http.get("*/sessions/me", () => {
        return HttpResponse.json(
          {
            code: "sess.project_mismatch",
            message: "sess.project_mismatch",
          },
          { status: 403 },
        );
      }),
      http.get("*/sessions/me/csrf", () => {
        return HttpResponse.json(
          {
            code: "sess.project_mismatch",
            message: "sess.project_mismatch",
          },
          { status: 403 },
        );
      }),
    );
    await session.settled();

    await expect(session.signOut()).resolves.toBe(false);

    expect(session.get().data).toEqual({
      user: null,
      otherProject: true,
    });
  });

  it("tells the other tabs once it ended the session", async ({ session, otherTab: tab }) => {
    await session.signOut();
    await tab.caughtUp();

    expect(tab.heard).toEqual([{ change: "signed-out" }]);
  });

  it("tells the other tabs when an earlier revoke lost its response", async ({
    server,
    session,
    otherTab: tab,
  }) => {
    await session.settled();
    server.use(
      http.get("*/sessions/me/csrf", () => {
        return HttpResponse.json({ code: "auth.unauthorized" }, { status: 401 });
      }),
    );

    await session.signOut();
    await tab.caughtUp();

    expect(tab.heard).toEqual([{ change: "signed-out" }]);
  });

  it("tells the other tabs nothing when nobody was shown and nothing ended", async ({
    server,
    session,
    otherTab: tab,
  }) => {
    server.use(
      http.get("*/sessions/me/csrf", () => {
        return HttpResponse.json({ code: "auth.unauthorized" }, { status: 401 });
      }),
    );

    await session.signOut();
    await tab.caughtUp();

    expect(tab.heard).toEqual([]);
  });

  it("does not loop when a subscriber signs out while nobody is shown and a read runs", async ({
    server,
    session,
  }) => {
    server.use(
      http.get("*/sessions/me", () => {
        return HttpResponse.json({ code: "auth.unauthorized" }, { status: 401 });
      }),
      http.get("*/sessions/me/csrf", () => {
        return HttpResponse.json({ code: "auth.unauthorized" }, { status: 401 });
      }),
    );
    const calls: number[] = [];
    const unsubscribe = session.subscribe(() => {
      if (session.get().data?.user === null && calls.length < 25) {
        calls.push(calls.length);
        void session.signOut();
      }
    });

    await session.refresh();
    await session.settled();
    unsubscribe();

    expect(calls.length).toBeLessThan(10);
  });

  it("keeps a user who signed in while it waited for the server", async ({ server, session }) => {
    await session.settled();
    server.use(
      http.get("*/sessions/me/csrf", async () => {
        server.use(
          http.get("*/sessions/me", () => {
            return HttpResponse.json({
              project_id: PROJECT.projectId,
              user_id: "bob",
            });
          }),
        );
        await session.refresh();
        return HttpResponse.json({ code: "auth.unauthorized" }, { status: 401 });
      }),
    );

    await session.signOut();
    await session.settled();

    expect(session.get().data?.user?.user_id).toBe("bob");
  });

  it("changes nothing a subscriber sees when nobody was signed in", async ({ server, session }) => {
    server.use(
      http.get("*/sessions/me", () => {
        return HttpResponse.json({ code: "auth.unauthorized" }, { status: 401 });
      }),
      http.get("*/sessions/me/csrf", () => {
        return HttpResponse.json({ code: "auth.unauthorized" }, { status: 401 });
      }),
    );
    await session.settled();
    const seen: unknown[] = [];
    const stop = session.subscribe(() => {
      seen.push(session.get());
    });

    try {
      await session.signOut();
    } finally {
      stop();
    }

    expect(seen).toEqual([]);
  });

  it("settles a failed read into nobody with one change for a subscriber", async ({
    server,
    session,
  }) => {
    server.use(
      http.get("*/sessions/me", () => {
        return new HttpResponse(null, { status: 500 });
      }),
      http.get("*/sessions/me/csrf", () => {
        return HttpResponse.json({ code: "auth.unauthorized" }, { status: 401 });
      }),
    );
    await session.settled();
    const seen: string[] = [];
    const stop = session.subscribe(() => {
      seen.push(session.get().status);
    });

    try {
      await session.signOut();
    } finally {
      stop();
    }

    expect(seen).toEqual(["ready"]);
  });

  it("goes to redirectTo for a call made from a listener of the event", async ({
    server,
    session,
    target,
  }) => {
    const nested: Promise<boolean>[] = [];
    target.addEventListener(
      "zitadel-signout",
      () => {
        server.use(
          http.get("*/sessions/me/csrf", () => {
            return HttpResponse.json({ code: "auth.unauthorized" }, { status: 401 });
          }),
        );
        nested.push(session.signOut({ redirectTo: "#bye" }));
      },
      { once: true },
    );

    try {
      await session.signOut({ target });
      await Promise.all(nested);

      expect(window.location.hash).toBe("#bye");
    } finally {
      history.replaceState(null, "", window.location.pathname);
    }
  });

  it("rejects both of two calls made at the same time when the revoke fails", async ({
    server,
    session,
  }) => {
    server.use(
      http.delete("*/sessions/me", () => {
        return new HttpResponse(null, { status: 500 });
      }),
    );

    const results = await Promise.allSettled([session.signOut(), session.signOut()]);

    expect(
      results.map((result) => {
        return result.status;
      }),
    ).toEqual(["rejected", "rejected"]);
  });
});
