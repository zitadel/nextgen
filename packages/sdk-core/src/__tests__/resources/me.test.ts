import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { operations } from "@zitadel/api/generated/operations";
import { applySession } from "@zitadel/api-mock";
import { it as mockIt } from "@zitadel/api-mock/vitest";
import { HttpResponse, http } from "msw";
import { describe, expect, it, vi } from "vitest";

import {
  createSessionStore,
  sessionStore,
  type ZitadelSessionSnapshot,
} from "../../hooks/session-store.js";
import {
  excludedOperations,
  followSession,
  pendingWriteOperations,
  selfReadOperations,
  selfStores,
} from "../../resources/me.js";

const selfOperations = operations.filter(
  (entry) =>
    (entry.auth === "session" || entry.auth === "person") &&
    /^\/(users|sessions)\/me(\/|$)/.test(entry.path),
);

describe("self-scoped operations", () => {
  it.each(selfOperations.map((entry) => [entry.id]))(
    "%s is a store, a pending write or an excluded read",
    (id) => {
      const covered: readonly string[] = [
        ...selfReadOperations,
        ...pendingWriteOperations,
        ...Object.keys(excludedOperations),
      ];
      expect(covered).toContain(id);
    },
  );

  it("exposes a store for every read in the list", () => {
    expect(Object.keys(selfStores).sort()).toEqual([...selfReadOperations].sort());
  });

  it.each(selfReadOperations.map((id) => [id]))("%s is a GET operation", (id) => {
    const entry = operations.find((op) => op.id === id);
    expect(entry?.method).toBe("GET");
  });

  it.each(pendingWriteOperations.map((id) => [id]))("%s changes data", (id) => {
    const entry = operations.find((op) => op.id === id);
    expect(entry?.method).not.toBe("GET");
  });
});

/**
 * The API origin the self reads go to: another origin than the page's, so only an explicit
 * `credentials: "include"` sends the session cookie with them.
 */
const API_ORIGIN = "https://api.example.test";

/**
 * The project the self reads in this file run for.
 */
const PROJECT = { projectId: "proj-self", proxyPath: API_ORIGIN };

/**
 * A session of {@link PROJECT} for the mock to answer with.
 */
const BOB = {
  project_id: "proj-self",
  user_id: "user-1",
  user: { user_id: "user-1", display: "Bob" },
};

/**
 * The answer the server gives a read of the caller's teams when nobody is signed in.
 *
 * @returns The 401 handler of the teams read.
 */
function teamsSignedOut(): ReturnType<typeof http.get> {
  return http.get(`${API_ORIGIN}/api/v1/projects/proj-self/users/me/teams`, () => {
    return HttpResponse.json({ error: "unauthenticated" }, { status: 401 });
  });
}

/**
 * The answer the server gives a read of the caller's teams when someone is signed in.
 *
 * @returns The handler of the teams read.
 */
function teamsSignedIn(): ReturnType<typeof http.get> {
  return http.get(`${API_ORIGIN}/api/v1/projects/proj-self/users/me/teams`, () => {
    return HttpResponse.json({ teams: [] });
  });
}

/**
 * The reads of the caller's teams that the server saw with the given page size.
 *
 * @param requests - Every request the server saw.
 * @param limit - The page size that tells one test's store from another's.
 * @returns The matching reads.
 */
function teamReads(requests: readonly Request[], limit: number): Request[] {
  return requests.filter((request) => {
    const url = new URL(request.url);
    return (
      url.pathname === "/api/v1/projects/proj-self/users/me/teams" &&
      url.searchParams.get("limit") === String(limit)
    );
  });
}

/**
 * Lets the store's last subscriber leave and waits out nanostores' unmount delay, so the store is
 * released.
 *
 * @param unsubscribe - The last subscriber's function that stops listening.
 */
async function leaveForGood(unsubscribe: () => void): Promise<void> {
  vi.useFakeTimers();
  unsubscribe();
  await vi.advanceTimersByTimeAsync(5000);
  vi.useRealTimers();
}

/**
 * `it` with the mock server answering every read under {@link API_ORIGIN}, a page `window` and
 * `document` for the configuration event, no project configured when the test starts, and every
 * request the server saw.
 */
const onPage = mockIt.extend<{
  pageDocument: EventTarget;
  pageWindow: object;
  requests: Request[];
}>({
  pageDocument: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      const pageDocument = new EventTarget();
      Reflect.set(globalThis, "document", pageDocument);
      await use(pageDocument);
      Reflect.deleteProperty(globalThis, "document");
    },
    { auto: true, scope: "file" },
  ],
  pageWindow: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      const pageWindow = {};
      Reflect.set(globalThis, "window", pageWindow);
      await use(pageWindow);
      Reflect.deleteProperty(globalThis, "window");
    },
    { auto: true },
  ],
  requests: [
    async ({ server, mock }, use) => {
      const requests: Request[] = [];
      const record = ({ request }: { request: Request }): void => {
        requests.push(request);
      };
      _resetConfigForTesting();
      server.resetHandlers(
        ...mock.handlers,
        http.get(`${API_ORIGIN}/*`, () => HttpResponse.json({})),
      );
      server.events.on("request:start", record);
      await use(requests);
      server.events.removeListener("request:start", record);
      _resetConfigForTesting();
    },
    { auto: true },
  ],
});

describe("self-scoped stores on a page", () => {
  onPage("send the session cookie to an API on another origin", async ({ requests }) => {
    configureZitadel(PROJECT);
    const store = selfStores.getMyPasswordState();
    const unsubscribe = store.subscribe(() => {});
    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("ready");
    });
    unsubscribe();

    const reads = requests.filter(
      (request) => new URL(request.url).pathname === "/api/v1/projects/proj-self/users/me/password",
    );
    expect(reads.map((request) => request.credentials)).toEqual(["include"]);
  });

  onPage("read once when mounted right after configureZitadel()", async ({ requests }) => {
    configureZitadel(PROJECT);
    const store = selfStores.listMyTeams();
    const unsubscribe = store.subscribe(() => {});
    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("ready");
    });
    unsubscribe();

    const reads = requests.filter(
      (request) => new URL(request.url).pathname === "/api/v1/projects/proj-self/users/me/teams",
    );
    expect(reads).toHaveLength(1);
  });

  onPage("read again once configured after failing for want of a project", async () => {
    const store = selfStores.listMyPersonalAccessTokens();
    const unsubscribe = store.subscribe(() => {});
    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("error");
    });
    configureZitadel(PROJECT);
    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("ready");
    });
    unsubscribe();

    expect(store.getSnapshot().status).toBe("ready");
  });
});

describe("self-scoped stores on a page, by options", () => {
  onPage("report a read as an error, not a throw, before configureZitadel() runs", async () => {
    const store = selfStores.getMyUser();

    const snapshot = await store.refresh();

    expect(snapshot.status).toBe("error");
  });

  onPage("share one store for options whose keys are in a different order", () => {
    const first = selfStores.listMyPasskeys({ limit: 1, page_token: "x" });

    const second = selfStores.listMyPasskeys({ page_token: "x", limit: 1 });

    expect(second).toBe(first);
  });

  onPage("share one store for no options, empty options and options set to undefined", () => {
    const none = selfStores.listMyPersonalAccessTokens();

    const stores = [
      selfStores.listMyPersonalAccessTokens({}),
      selfStores.listMyPersonalAccessTokens({ limit: undefined }),
    ];

    expect(new Set([none, ...stores]).size).toBe(1);
  });

  onPage("read with the options the store was built with", async ({ requests }) => {
    configureZitadel(PROJECT);
    const options = { page_token: "first" };
    const store = selfStores.listMyIdentityLinks(options);
    options.page_token = "changed";

    await store.refresh();

    const reads = requests.filter(
      (request) =>
        new URL(request.url).pathname === "/api/v1/projects/proj-self/users/me/identity_links",
    );
    expect(reads.map((request) => new URL(request.url).searchParams.get("page_token"))).toEqual([
      "first",
    ]);
  });

  onPage("read the configured project when project_id is undefined", async ({ requests }) => {
    configureZitadel(PROJECT);
    const store = selfStores.getMySession({ project_id: undefined });

    await store.refresh();

    const reads = requests.filter(
      (request) =>
        new URL(request.url).pathname === `/api/v1/projects/${PROJECT.projectId}/sessions/me`,
    );
    expect(reads).toHaveLength(1);
  });
});

describe("self-scoped stores on a page, after an answer", () => {
  onPage("drop the data when the server says nobody is signed in", async ({ server }) => {
    configureZitadel(PROJECT);
    const store = selfStores.getMyUserSchema();
    await store.refresh();
    server.use(
      http.get(`${API_ORIGIN}/api/v1/projects/proj-self/users/me/schema`, () => {
        return HttpResponse.json({ error: "unauthenticated" }, { status: 401 });
      }),
    );

    const snapshot = await store.refresh();

    expect(snapshot).toMatchObject({ status: "error", data: null });
  });

  onPage("keep the data when a read fails for another reason", async ({ server }) => {
    configureZitadel(PROJECT);
    const store = selfStores.listMyConsents();
    await store.refresh();
    server.use(
      http.get(`${API_ORIGIN}/api/v1/projects/proj-self/users/me/consents`, () => {
        return HttpResponse.json({ error: "unavailable" }, { status: 503 });
      }),
    );

    const snapshot = await store.refresh();

    expect(snapshot).toMatchObject({ status: "error", data: {} });
  });

  onPage("freeze the data so no caller can change what another reads", async ({ server }) => {
    configureZitadel(PROJECT);
    server.use(
      http.get(`${API_ORIGIN}/api/v1/projects/proj-self/users/me/passkeys`, () => {
        return HttpResponse.json({ passkeys: [] });
      }),
    );
    const store = selfStores.listMyPasskeys({ limit: 5 });
    const snapshot = await store.refresh();

    expect(() => {
      snapshot.data?.passkeys.push({
        id: "passkey-added",
        name: "Added",
        created_at: "2026-01-01T00:00:00Z",
      });
    }).toThrow(TypeError);
  });

  onPage("keep the data unchanged when a caller tries to replace it", async ({ server }) => {
    configureZitadel(PROJECT);
    server.use(
      http.get(`${API_ORIGIN}/api/v1/projects/proj-self/users/me/passkeys`, () => {
        return HttpResponse.json({ passkeys: [], next_page_token: "next" });
      }),
    );
    const store = selfStores.listMyPasskeys({ limit: 6 });
    const snapshot = await store.refresh();

    Reflect.set(snapshot.data ?? {}, "next_page_token", "changed");

    expect(store.getSnapshot().data).toEqual({ passkeys: [], next_page_token: "next" });
  });
});

describe("self-scoped stores on a page, as the signed-in user changes", () => {
  onPage("read again and reach ready after an in-place sign-in", async ({ server }) => {
    configureZitadel(PROJECT);
    applySession(null);
    await sessionStore().refresh();
    server.use(teamsSignedOut());
    const store = selfStores.listMyTeams({ limit: 31 });
    const unsubscribe = store.subscribe(() => {});
    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("error");
    });

    server.use(teamsSignedIn());
    applySession(BOB);
    await sessionStore().refresh();
    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("ready");
    });
    unsubscribe();

    expect(store.getSnapshot().status).toBe("ready");
  });

  onPage("read again and drop the data after a sign-out", async ({ server }) => {
    configureZitadel(PROJECT);
    applySession(BOB);
    await sessionStore().refresh();
    server.use(teamsSignedIn());
    const store = selfStores.listMyTeams({ limit: 32 });
    const unsubscribe = store.subscribe(() => {});
    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("ready");
    });

    server.use(teamsSignedOut());
    applySession(null);
    await sessionStore().refresh();
    await vi.waitFor(() => {
      expect(store.getSnapshot().status).toBe("error");
    });
    unsubscribe();

    expect(store.getSnapshot().data).toBeNull();
  });

  onPage(
    "read again after a sign-out when the session was answered before they followed it",
    async () => {
      configureZitadel(PROJECT);
      applySession(BOB);
      await sessionStore().refresh();
      const session = createSessionStore({ config: () => PROJECT, events: document });
      const changes: string[] = [];
      const stop = followSession(session, () => {
        changes.push(session.getSnapshot().status);
        return [];
      });

      applySession(null);
      await sessionStore().refresh();
      stop();

      expect(changes).toEqual(["unauthenticated"]);
    },
  );

  onPage("read once when the session gives its first answer", async ({ requests }) => {
    configureZitadel(PROJECT);
    applySession(BOB);
    const store = selfStores.listMyTeams({ limit: 33 });
    const session = createSessionStore({ config: () => PROJECT, events: new EventTarget() });
    const stop = followSession(session, () => [store]);
    const unsubscribe = store.subscribe(() => {});

    await session.settled();
    await store.settled();
    unsubscribe();
    stop();

    expect(teamReads(requests, 33)).toHaveLength(1);
  });

  onPage("read again with a new store once the last subscriber has left", async ({ requests }) => {
    configureZitadel(PROJECT);
    const first = selfStores.listMyTeams({ limit: 34 });
    const unsubscribe = first.subscribe(() => {});
    await first.settled();
    await leaveForGood(unsubscribe);

    const second = selfStores.listMyTeams({ limit: 34 });
    const again = second.subscribe(() => {});
    await second.settled();
    again();

    expect(teamReads(requests, 34)).toHaveLength(2);
  });

  onPage("return a new store for the same options once the last subscriber has left", async () => {
    configureZitadel(PROJECT);
    const first = selfStores.listMyTeams({ limit: 35 });
    const unsubscribe = first.subscribe(() => {});
    await first.settled();
    await leaveForGood(unsubscribe);

    const second = selfStores.listMyTeams({ limit: 35 });

    expect(second).not.toBe(first);
  });
});

describe("followSession()", () => {
  it.each([
    { data: { email: "alice@example.com" }, reads: 1 },
    { data: null, reads: 0 },
  ])(
    "reads $reads time(s) when the first answer is signed out and a store holds $data",
    ({ data, reads }) => {
      let listener: (snapshot: ZitadelSessionSnapshot) => void = () => {};
      let snapshot: ZitadelSessionSnapshot = {
        status: "error",
        session: null,
        error: { code: "session.read_failed", message: "boom" },
        isRefreshing: false,
      };
      let refreshed = 0;
      const store = {
        getSnapshot: () => ({ status: "ready" as const, data, error: null }),
        refresh: async () => {
          refreshed += 1;
          return { status: "ready" as const, data, error: null };
        },
      };
      const stop = followSession(
        {
          subscribe: (next) => {
            listener = next;
            listener(snapshot);
            return () => {};
          },
        },
        () => [store],
      );

      snapshot = { status: "unauthenticated", session: null, error: null, isRefreshing: false };
      listener(snapshot);
      stop();

      expect(refreshed).toBe(reads);
    },
  );
});

describe("self-scoped stores on a server", () => {
  it("return one loading store whatever the options", () => {
    const first = selfStores.listMyPersonalAccessTokens({ page_token: "a" });

    const second = selfStores.listMyPersonalAccessTokens({ page_token: "b" });

    expect(second).toBe(first);
  });
});
