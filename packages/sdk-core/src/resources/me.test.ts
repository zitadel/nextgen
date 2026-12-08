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
} from "./me.js";

const selfOperations = operations.filter(
  (entry) => entry.auth === "session" && /^\/(users|sessions)\/me(\/|$)/.test(entry.path),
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

  it("reports a read as an error, not a throw, before configureZitadel() runs", async () => {
    const store = selfStores.getMyUser();
    const snapshot = await store.refresh();
    expect(snapshot.status).toBe("error");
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
 * `it` with the mock server answering every read under {@link API_ORIGIN}, a page `document` for
 * the configuration event, no project configured when the test starts, and every request the
 * server saw.
 */
const onPage = mockIt.extend<{ pageDocument: EventTarget; requests: Request[] }>({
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
    const unsubscribe = store.$state.subscribe(() => {});
    await vi.waitFor(() => {
      expect(store.get().status).toBe("ready");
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
    const unsubscribe = store.$state.subscribe(() => {});
    await vi.waitFor(() => {
      expect(store.get().status).toBe("ready");
    });
    unsubscribe();

    const reads = requests.filter(
      (request) => new URL(request.url).pathname === "/api/v1/users/me/teams",
    );
    expect(reads).toHaveLength(1);
  });

  onPage("read again once configured after failing for want of a project", async () => {
    const store = selfStores.listMyProjects();
    const unsubscribe = store.$state.subscribe(() => {});
    await vi.waitFor(() => {
      expect(store.get().status).toBe("error");
    });
    configureZitadel(PROJECT);
    await vi.waitFor(() => {
      expect(store.get().status).toBe("ready");
    });
    unsubscribe();

    expect(store.get().status).toBe("ready");
  });
});
