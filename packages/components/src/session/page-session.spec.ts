import { describe, expect, it as base } from "vitest";

import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { ZITADEL_SESSION_CHANGED_EVENT } from "@zitadel/api/config";

import { createPageSession, type PageSession, pageSession } from "./page-session.js";

/**
 * The project every session in this spec belongs to.
 */
const PROJECT = { projectId: "test", proxyPath: "https://page-session.test.invalid" };

/**
 * The path of the session on the server.
 */
const SESSION_URL = `${PROJECT.proxyPath}/api/v1/projects/:project_id/sessions/me`;

/**
 * What the server answers a session read with.
 */
type Answer = "signed-in" | "signed-out" | "other-project" | "failure";

/**
 * Builds the response for one {@link Answer}.
 *
 * @param answer - What the server says.
 * @returns The response.
 */
function responseFor(answer: Answer): Response {
  if (answer === "signed-out") {
    return HttpResponse.json({ code: "auth.unauthorized", message: "none" }, { status: 401 });
  }
  if (answer === "other-project") {
    return HttpResponse.json({ code: "sess.project_mismatch", message: "other" }, { status: 403 });
  }
  if (answer === "failure") {
    return new HttpResponse(null, { status: 500 });
  }
  return HttpResponse.json({ project_id: PROJECT.projectId, user_id: "user-1" });
}

/**
 * A request the server holds until the test says how it ends.
 */
interface Held {
  /**
   * Resolves once the request has reached the server.
   */
  readonly arrived: Promise<void>;
  /**
   * Lets the request answer.
   *
   * @param answer - What the server says.
   */
  release(answer: Answer): void;
}

/**
 * The server as a test drives it.
 */
interface Backend {
  /**
   * Answers every read that is not held with `answer`.
   *
   * @param answer - What the server says.
   */
  answer(answer: Answer): void;
  /**
   * Holds the next read.
   *
   * @returns The held read.
   */
  holdRead(): Held;
  /**
   * Holds the next revoke. Released as `signed-in` it revokes the session, as `signed-out` it finds
   * none.
   *
   * @returns The held revoke.
   */
  holdRevoke(): Held;
  /**
   * Answers the next revoke as the server does for a session that ended after its token was read.
   */
  loseSessionBeforeRevoke(): void;
}

/**
 * Creates a {@link Held} and the promise its handler waits on.
 *
 * @returns The handle for the test, the answer for the handler and the arrival signal.
 */
function held() {
  let release = (_answer: Answer): void => {};
  let arrive = (): void => {};
  const answered = new Promise<Answer>((resolve) => {
    release = resolve;
  });
  const arrived = new Promise<void>((resolve) => {
    arrive = resolve;
  });
  return { handle: { arrived, release }, answered, arrive };
}

/**
 * The Vitest `it`, extended with a server and a page session of its own.
 */
const it = base.extend<{ backend: Backend; events: EventTarget; session: PageSession }>({
  // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
  backend: async ({}, use) => {
    let current: Answer = "signed-in";
    const server = setupServer(
      http.get(SESSION_URL, () => responseFor(current)),
      http.get(`${SESSION_URL}/csrf`, () => HttpResponse.json({ csrf_token: "csrf" })),
      http.delete(SESSION_URL, () => new HttpResponse(null, { status: 204 })),
    );
    server.listen({ onUnhandledRequest: "error" });
    try {
      await use({
        loseSessionBeforeRevoke() {
          server.use(
            http.delete(
              SESSION_URL,
              () => HttpResponse.json({ code: "sess.not_found", message: "gone" }, { status: 404 }),
              { once: true },
            ),
          );
        },
        answer(answer) {
          current = answer;
        },
        holdRead() {
          const request = held();
          server.use(
            http.get(
              SESSION_URL,
              async () => {
                request.arrive();
                return responseFor(await request.answered);
              },
              { once: true },
            ),
          );
          return request.handle;
        },
        holdRevoke() {
          const request = held();
          server.use(
            http.delete(
              SESSION_URL,
              async () => {
                request.arrive();
                return (await request.answered) === "signed-in"
                  ? new HttpResponse(null, { status: 204 })
                  : responseFor("signed-out");
              },
              { once: true },
            ),
          );
          return request.handle;
        },
      });
    } finally {
      server.close();
    }
  },
  // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
  events: async ({}, use) => {
    await use(new EventTarget());
  },
  session: async ({ events, backend: _backend }, use) => {
    await use(createPageSession(PROJECT, events));
  },
});

describe("createPageSession()", () => {
  it("is loading before anything reads", ({ session }) => {
    expect(session.getState().status).toBe("loading");
  });

  it.for<[Answer, string]>([
    ["signed-in", "authenticated"],
    ["signed-out", "unauthenticated"],
    ["other-project", "other-project"],
    ["failure", "error"],
  ])("shows %s as %s", async ([answer, status], { backend, session }) => {
    backend.answer(answer);

    expect((await session.settled()).status).toBe(status);
  });

  it("answers many callers with one read", async ({ backend, session }) => {
    const read = backend.holdRead();
    const callers = [session.settled(), session.settled(), session.settled()];
    await read.arrived;
    backend.answer("signed-out");

    read.release("signed-in");

    const states = await Promise.all(callers);
    expect(states.map((state) => state.status)).toEqual([
      "authenticated",
      "authenticated",
      "authenticated",
    ]);
  });

  it("reads again, quietly, for a caller that finds a failed read", async ({
    backend,
    session,
  }) => {
    backend.answer("failure");
    await session.settled();
    backend.answer("signed-in");
    const seen: [string, boolean][] = [];
    session.subscribe((state) => {
      seen.push([state.status, state.isRefreshing]);
    });

    await session.settled();

    expect(seen).toEqual([["authenticated", false]]);
  });

  it("publishes nothing when the quiet retry fails too", async ({ backend, session }) => {
    backend.answer("failure");
    const before = await session.settled();
    let published = 0;
    session.subscribe(() => {
      published += 1;
    });

    const after = await session.settled();

    expect([after, published]).toEqual([before, 0]);
  });

  it("keeps showing the user while it reads again after another tab signs in", async ({
    backend,
    events,
    session,
  }) => {
    await session.settled();
    const read = backend.holdRead();

    events.dispatchEvent(
      new CustomEvent(ZITADEL_SESSION_CHANGED_EVENT, { detail: { change: "signed-in" } }),
    );
    const meanwhile = session.getState();
    read.release("signed-in");
    await session.settled();

    expect(meanwhile.status).toBe("authenticated");
  });

  it("keeps the last answer when a later read fails", async ({ backend, session }) => {
    await session.settled();
    backend.answer("failure");

    const state = await session.refresh();

    expect([state.status, state.error !== null]).toEqual(["authenticated", true]);
  });

  it("never shows the answer of a read that a newer one replaced", async ({ backend, session }) => {
    const older = backend.holdRead();
    const settled = session.settled();
    await older.arrived;
    backend.answer("signed-out");
    const newer = session.refresh();

    older.release("signed-in");

    expect([(await settled).status, (await newer).status]).toEqual([
      "unauthenticated",
      "unauthenticated",
    ]);
  });

  it("answers a refresh whose read never answers with the read that replaced it", async ({
    backend,
    session,
  }) => {
    const never = backend.holdRead();
    const first = session.refresh();
    await never.arrived;

    await session.refresh();

    expect((await first).status).toBe("authenticated");
  });

  it("reads again when another tab changes the session", async ({ backend, events, session }) => {
    await session.settled();
    backend.answer("signed-out");

    events.dispatchEvent(new Event(ZITADEL_SESSION_CHANGED_EVENT));

    expect((await session.settled()).isRefreshing).toBe(false);
    expect(session.getState().status).toBe("unauthenticated");
  });

  it("reads nothing on a change while nobody has read yet", ({ events, session }) => {
    events.dispatchEvent(new Event(ZITADEL_SESSION_CHANGED_EVENT));

    expect(session.getState().status).toBe("loading");
  });
});

describe("PageSession.signOut()", () => {
  it.for<[Answer, boolean]>([
    ["signed-in", true],
    ["signed-out", false],
  ])(
    "shows signed out when the revoke answers %s and no read runs",
    async ([answer, ended], { backend, session }) => {
      await session.settled();
      const revoke = backend.holdRevoke();
      const call = session.signOut();

      revoke.release(answer);

      expect([await call, session.getState().status]).toEqual([ended, "unauthenticated"]);
    },
  );

  it.for<Answer>(["signed-in", "signed-out"])(
    "drops a read that was running before the revoke that answers %s",
    async (answer, { backend, session }) => {
      const read = backend.holdRead();
      void session.settled();
      await read.arrived;
      const revoke = backend.holdRevoke();
      const call = session.signOut();

      revoke.release(answer);
      await call;
      read.release("signed-in");

      expect((await session.settled()).status).toBe("unauthenticated");
    },
  );

  it("keeps the user a later read found, when there was nothing to revoke", async ({
    backend,
    session,
  }) => {
    const revoke = backend.holdRevoke();
    const call = session.signOut();
    await revoke.arrived;
    await session.refresh();

    revoke.release("signed-out");
    await call;

    expect(session.getState().status).toBe("authenticated");
  });

  it("lets a read that started after the ask answer, when there was nothing to revoke", async ({
    backend,
    session,
  }) => {
    const revoke = backend.holdRevoke();
    const call = session.signOut();
    await revoke.arrived;
    const read = backend.holdRead();
    const refreshed = session.refresh();
    await read.arrived;

    revoke.release("signed-out");
    await call;
    const meanwhile = session.getState().status;
    read.release("signed-in");

    expect([meanwhile, (await refreshed).status]).toEqual(["unauthenticated", "authenticated"]);
  });

  it("stays signed out without an error when the read that was running fails", async ({
    backend,
    session,
  }) => {
    const revoke = backend.holdRevoke();
    const call = session.signOut();
    await revoke.arrived;
    const read = backend.holdRead();
    const refreshed = session.refresh();
    await read.arrived;

    revoke.release("signed-out");
    await call;
    read.release("failure");

    expect(await refreshed).toEqual({
      status: "unauthenticated",
      session: null,
      error: null,
      isRefreshing: false,
    });
  });

  it("shows signed out over a failure that arrived first", async ({ backend, session }) => {
    backend.answer("failure");
    await session.settled();
    const revoke = backend.holdRevoke();
    const call = session.signOut();

    revoke.release("signed-out");
    await call;

    expect([session.getState().status, session.getState().error]).toEqual([
      "unauthenticated",
      null,
    ]);
  });

  it("counts a session that ended between the token read and the revoke as signed out", async ({
    backend,
    session,
  }) => {
    await session.settled();
    backend.loseSessionBeforeRevoke();

    expect([await session.signOut(), session.getState().status]).toEqual([
      false,
      "unauthenticated",
    ]);
  });

  it.for<[Answer, string]>([
    ["signed-out", "unauthenticated"],
    ["signed-in", "authenticated"],
  ])(
    "reads again, and shows %s, when a read overlapped a revoke",
    async ([after, status], { backend, session }) => {
      const revoke = backend.holdRevoke();
      const call = session.signOut();
      await revoke.arrived;
      const read = backend.holdRead();
      void session.refresh();
      await read.arrived;

      backend.answer(after);
      revoke.release("signed-in");
      await call;
      read.release("signed-in");

      expect((await session.settled()).status).toBe(status);
    },
  );

  it.for<Answer>(["signed-in", "signed-out"])(
    "runs beforePublish while the page still shows signed in, when the revoke answers %s",
    async (answer, { backend, session }) => {
      await session.settled();
      const revoke = backend.holdRevoke();
      const seen: [boolean, string][] = [];
      const call = session.signOut(undefined, {
        beforePublish: (ended) => {
          seen.push([ended, session.getState().status]);
        },
      });

      revoke.release(answer);
      await call;

      expect(seen).toEqual([[answer === "signed-in", "authenticated"]]);
    },
  );

  it("keeps showing signed in until the work beforePublish returns is done", async ({
    session,
  }) => {
    await session.settled();
    let finish = (): void => {};
    let entered = (): void => {};
    const inside = new Promise<void>((resolve) => {
      entered = resolve;
    });
    const call = session.signOut(undefined, {
      beforePublish: () => {
        entered();
        return new Promise<void>((resolve) => {
          finish = resolve;
        });
      },
    });
    await inside;
    await new Promise((resolve) => setTimeout(resolve));
    const meanwhile = session.getState().status;

    finish();
    await call;

    expect([meanwhile, session.getState().status]).toEqual(["authenticated", "unauthenticated"]);
  });

  it("signs out even when beforePublish throws", async ({ session }) => {
    await session.settled();

    await session
      .signOut(undefined, {
        beforePublish: () => {
          throw new Error("a caller's own bug");
        },
      })
      .catch(() => {});

    expect(session.getState().status).toBe("unauthenticated");
  });

  it("changes nothing and rejects when the server refuses the revoke", async ({ session }) => {
    const before = await session.settled();
    const controller = new AbortController();
    controller.abort();

    await expect(session.signOut({ signal: controller.signal })).rejects.toThrow();
    expect(session.getState()).toBe(before);
  });
});

describe("pageSession()", () => {
  it("returns the same session for the same project", () => {
    expect(pageSession({ ...PROJECT })).toBe(pageSession({ ...PROJECT }));
  });

  it.each([
    { of: "another project", project: { ...PROJECT, projectId: "other" } },
    { of: "another proxy path", project: { ...PROJECT, proxyPath: "/elsewhere" } },
    { of: "the platform", project: { ...PROJECT, platform: true } },
  ])("returns a session of its own for $of", ({ project }) => {
    expect(pageSession(project)).not.toBe(pageSession(PROJECT));
  });
});
