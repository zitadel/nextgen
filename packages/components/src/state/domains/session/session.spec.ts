import { ZITADEL_SESSION_CHANGED_EVENT } from "@zitadel/api/config";
import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { describe, expect, test } from "vitest";

import { Session } from "./session.js";

const PROJECT = {
  projectId: "test",
  proxyPath: "https://session.test.invalid",
};

/**
 * `test` with a server that answers as signed in until a test says otherwise, and a session on an
 * event target of its own.
 */
const it = test.extend<{
  server: ReturnType<typeof setupServer>;
  events: EventTarget;
  session: Session;
}>({
  server: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      const server = setupServer(
        http.get("*/sessions/me", () => {
          return HttpResponse.json({ project_id: PROJECT.projectId, user_id: "alice" });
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

    expect(session.get().data).toEqual({ user: null, otherProject: false });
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
    await session.settled();
    server.use(
      http.get("*/sessions/me", () => {
        return HttpResponse.json({ project_id: PROJECT.projectId, user_id: "bob" });
      }),
    );

    events.dispatchEvent(new Event(ZITADEL_SESSION_CHANGED_EVENT));

    await expect
      .poll(() => {
        return session.get().data?.user?.user_id;
      })
      .toBe("bob");
    stop();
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
});
