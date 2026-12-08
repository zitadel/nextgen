import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { operations } from "@zitadel/api/generated/operations";
import { it as mockIt } from "@zitadel/api-mock/vitest";
import { HttpResponse, http } from "msw";
import { describe, expect, it, vi } from "vitest";

import {
  excludedOperations,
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
      (request) => new URL(request.url).pathname === "/api/v1/users/me/password",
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
      (request) => new URL(request.url).pathname === "/api/v1/users/me/teams",
    );
    expect(reads).toHaveLength(1);
  });

  onPage("read again once configured after failing for want of a project", async () => {
    const store = selfStores.listMyProjects();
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
      (request) => new URL(request.url).pathname === "/api/v1/users/me/identity_links",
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
      (request) => new URL(request.url).pathname === "/api/v1/sessions/me",
    );
    expect(reads.map((request) => new URL(request.url).searchParams.get("project_id"))).toEqual([
      PROJECT.projectId,
    ]);
  });
});

describe("self-scoped stores on a page, after an answer", () => {
  onPage("drop the data when the server says nobody is signed in", async ({ server }) => {
    configureZitadel(PROJECT);
    const store = selfStores.getMyUserSchema();
    await store.refresh();
    server.use(
      http.get(`${API_ORIGIN}/api/v1/users/me/schema`, () => {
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
      http.get(`${API_ORIGIN}/api/v1/users/me/consents`, () => {
        return HttpResponse.json({ error: "unavailable" }, { status: 503 });
      }),
    );

    const snapshot = await store.refresh();

    expect(snapshot).toMatchObject({ status: "error", data: {} });
  });

  onPage("freeze the data so no caller can change what another reads", async ({ server }) => {
    configureZitadel(PROJECT);
    server.use(
      http.get(`${API_ORIGIN}/api/v1/users/me/passkeys`, () => {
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
      http.get(`${API_ORIGIN}/api/v1/users/me/passkeys`, () => {
        return HttpResponse.json({ passkeys: [], next_page_token: "next" });
      }),
    );
    const store = selfStores.listMyPasskeys({ limit: 6 });
    const snapshot = await store.refresh();

    Reflect.set(snapshot.data ?? {}, "next_page_token", "changed");

    expect(store.getSnapshot().data).toEqual({ passkeys: [], next_page_token: "next" });
  });

  onPage("read again on a sign-out", async ({ pageDocument, requests }) => {
    configureZitadel(PROJECT);
    const store = selfStores.listMySessions();
    await store.refresh();

    pageDocument.dispatchEvent(new Event("zitadel-signout"));
    await store.settled();

    const reads = requests.filter(
      (request) => new URL(request.url).pathname === "/api/v1/users/me/sessions",
    );
    expect(reads).toHaveLength(2);
  });
});

describe("self-scoped stores on a server", () => {
  it("return one loading store whatever the options", () => {
    const first = selfStores.listMyPersonalAccessTokens({ page_token: "a" });

    const second = selfStores.listMyPersonalAccessTokens({ page_token: "b" });

    expect(second).toBe(first);
  });
});
