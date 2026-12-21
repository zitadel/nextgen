import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it as mockIt } from "@zitadel/api-mock/vitest";
import { HttpResponse, http } from "msw";
import { describe, expect, vi } from "vitest";

import { resourceStore } from "../../hooks/resource-binding.js";
import { ZitadelRuntimeError } from "../../runtime-error.js";

const API_ORIGIN = "https://api.example.test";

const BASE = `${API_ORIGIN}/api/v1/projects/proj-self`;

const PROJECT = { projectId: "proj-self", proxyPath: API_ORIGIN };

/**
 * `it` with a page, no project configured when the test starts, a CSRF token the server hands out,
 * and every request the server saw.
 */
const onPage = mockIt.extend<{ requests: Request[] }>({
  requests: [
    async ({ server, mock }, use) => {
      const requests: Request[] = [];
      const record = ({ request }: { request: Request }): void => {
        requests.push(request);
      };
      Reflect.set(globalThis, "document", new EventTarget());
      Reflect.set(globalThis, "window", {});
      _resetConfigForTesting();
      server.resetHandlers(
        http.get(`${BASE}/sessions/me/csrf`, () => HttpResponse.json({ csrf_token: "csrf-1" })),
        ...mock.handlers,
        http.get(`${API_ORIGIN}/*`, () => HttpResponse.json({})),
      );
      applySession({ project_id: "proj-self", user_id: "user_self" });
      server.events.on("request:start", record);
      await use(requests);
      server.events.removeListener("request:start", record);
      _resetConfigForTesting();
      Reflect.deleteProperty(globalThis, "document");
      Reflect.deleteProperty(globalThis, "window");
    },
    { auto: true },
  ],
});

/**
 * The reads of one path that the server saw.
 *
 * @param requests - Every request the server saw.
 * @param suffix - The path after the project.
 * @returns The `GET` requests of that path.
 */
function reads(requests: readonly Request[], suffix: string): Request[] {
  return requests.filter((request) => {
    return request.method === "GET" && new URL(request.url).pathname.endsWith(suffix);
  });
}

describe("account actions", () => {
  onPage(
    "remove() on consents sends the CSRF token and refreshes the list",
    async ({ server, requests }) => {
      configureZitadel(PROJECT);
      server.use(
        http.delete(
          `${BASE}/users/me/consents/consent-1`,
          () => new HttpResponse(null, { status: 204 }),
        ),
      );
      const store = resourceStore("myConsents");
      const stop = store.subscribe(() => {});
      await vi.waitFor(() => {
        expect(store.getSnapshot().status).toBe("ready");
      });
      const before = reads(requests, "/users/me/consents").length;

      await store.actions?.remove("consent-1");

      const sent = requests.find((request) => request.method === "DELETE");
      expect(sent?.headers.get("X-Zitadel-CSRF")).toBe("csrf-1");
      expect(sent?.credentials).toBe("include");
      expect(reads(requests, "/users/me/consents").length).toBe(before + 1);
      stop();
    },
  );

  onPage(
    "a write sends no bearer even when the project has a publishable key",
    async ({ server, requests }) => {
      configureZitadel({ ...PROJECT, publishableKey: "pk_test" });
      server.use(
        http.delete(
          `${BASE}/users/me/consents/consent-1`,
          () => new HttpResponse(null, { status: 204 }),
        ),
      );

      await resourceStore("myConsents").actions?.remove("consent-1");

      const sent = requests.find((request) => request.method === "DELETE");
      expect(sent?.headers.get("Authorization")).toBe("");
    },
  );

  onPage(
    "refreshes every live store of the kind, whatever its options",
    async ({ server, requests }) => {
      configureZitadel(PROJECT);
      server.use(
        http.delete(
          `${BASE}/users/me/consents/consent-1`,
          () => new HttpResponse(null, { status: 204 }),
        ),
      );
      const plain = resourceStore("myConsents");
      const limited = resourceStore("myConsents", { limit: 7 });
      const stops = [plain.subscribe(() => {}), limited.subscribe(() => {})];
      await vi.waitFor(() => {
        expect(limited.getSnapshot().status).toBe("ready");
      });
      const before = reads(requests, "/users/me/consents").length;

      await plain.actions?.remove("consent-1");

      expect(reads(requests, "/users/me/consents").length).toBe(before + 2);
      for (const stop of stops) {
        stop();
      }
    },
  );

  onPage("rename() on passkeys sends the new name", async ({ server, requests }) => {
    configureZitadel(PROJECT);
    server.use(
      http.patch(`${BASE}/users/me/passkeys/pk-1`, () =>
        HttpResponse.json({ id: "pk-1", name: "Work laptop" }),
      ),
    );

    await resourceStore("myPasskeys").actions?.rename("pk-1", "Work laptop");

    const sent = requests.find((request) => request.method === "PATCH");
    expect(await sent?.clone().json()).toEqual({ name: "Work laptop" });
  });

  onPage(
    "remove() on passkeys also refreshes the sessions and the access tokens",
    async ({ server, requests }) => {
      configureZitadel(PROJECT);
      server.use(
        http.delete(
          `${BASE}/users/me/passkeys/pk-1`,
          () => new HttpResponse(null, { status: 204 }),
        ),
      );
      const sessions = resourceStore("mySessions");
      const stop = sessions.subscribe(() => {});
      await vi.waitFor(() => {
        expect(sessions.getSnapshot().status).toBe("ready");
      });
      const tokens = resourceStore("myAccessTokens");
      const stopTokens = tokens.subscribe(() => {});
      await vi.waitFor(() => {
        expect(tokens.getSnapshot().status).toBe("ready");
      });
      const before = reads(requests, "/users/me/sessions").length;
      const tokenReads = reads(requests, "/personal_access_tokens").length;

      await resourceStore("myPasskeys").actions?.remove("pk-1", { authAttemptId: "att-1" });
      stopTokens();
      expect(reads(requests, "/personal_access_tokens").length).toBe(tokenReads + 1);

      const sent = requests.find((request) => request.method === "DELETE");
      expect(new URL(sent?.url ?? "").searchParams.get("auth_attempt_id")).toBe("att-1");
      expect(reads(requests, "/users/me/sessions").length).toBe(before + 1);
      stop();
    },
  );

  onPage("signOut() treats a session that is already gone as success", async ({ server }) => {
    configureZitadel(PROJECT);
    server.use(
      http.delete(`${BASE}/sessions/sess-2`, () =>
        HttpResponse.json({ code: "sess.not_found" }, { status: 404 }),
      ),
    );

    await expect(resourceStore("mySessions").actions?.signOut("sess-2")).resolves.toBeUndefined();
  });

  onPage(
    "signOut() of the page's own session runs the page's sign-out",
    async ({ server, requests }) => {
      configureZitadel(PROJECT);
      server.use(
        http.delete(`${BASE}/sessions/sess-1`, () => new HttpResponse(null, { status: 204 })),
        http.get(`${BASE}/sessions/me`, () => HttpResponse.json({}, { status: 401 })),
        http.delete(`${BASE}/sessions/me`, () => new HttpResponse(null, { status: 204 })),
      );

      await resourceStore("mySessions").actions?.signOut("sess-1");

      const own = requests.filter((request) => {
        return (
          request.method === "DELETE" && new URL(request.url).pathname.endsWith("/sessions/me")
        );
      });
      expect(own).toHaveLength(1);
    },
  );

  onPage(
    "signOut() of another session leaves the page's session alone",
    async ({ server, requests }) => {
      configureZitadel(PROJECT);
      server.use(
        http.delete(`${BASE}/sessions/sess-2`, () => new HttpResponse(null, { status: 204 })),
        http.get(`${BASE}/sessions/me`, () => HttpResponse.json({})),
      );

      await resourceStore("mySessions").actions?.signOut("sess-2");

      const own = requests.filter((request) => {
        return (
          request.method === "DELETE" && new URL(request.url).pathname.endsWith("/sessions/me")
        );
      });
      expect(own).toHaveLength(0);
    },
  );

  onPage(
    "update() on the profile sends only the given attributes",
    async ({ server, requests }) => {
      configureZitadel(PROJECT);
      server.use(
        http.patch(`${BASE}/users/me`, () => HttpResponse.json({ id: "user-1", attributes: {} })),
      );

      await resourceStore("myProfile").actions?.update({ name: "Ada Lovelace", nickname: null });

      const sent = requests.find((request) => request.method === "PATCH");
      expect(await sent?.clone().json()).toEqual({
        attributes: { name: "Ada Lovelace", nickname: null },
      });
    },
  );

  onPage("remove() on access tokens revokes the token", async ({ server, requests }) => {
    configureZitadel(PROJECT);
    server.use(
      http.delete(`${API_ORIGIN}/api/v1/platform/users/me/personal_access_tokens/pat-1`, () => {
        return new HttpResponse(null, { status: 204 });
      }),
    );

    await resourceStore("myAccessTokens").actions?.remove("pat-1");

    expect(requests.some((request) => request.method === "DELETE")).toBe(true);
  });

  onPage("refuses an empty id before sending anything", async ({ requests }) => {
    configureZitadel(PROJECT);

    await expect(resourceStore("myConsents").actions?.remove(" ")).rejects.toMatchObject({
      code: "E_ZITADEL_ACTION_INVALID_ARGUMENT",
    });
    await expect(resourceStore("myPasskeys").actions?.rename("pk-1", "")).rejects.toMatchObject({
      code: "E_ZITADEL_ACTION_INVALID_ARGUMENT",
    });
    await expect(resourceStore("myProfile").actions?.update({})).rejects.toMatchObject({
      code: "E_ZITADEL_ACTION_INVALID_ARGUMENT",
    });
    expect(requests).toHaveLength(0);
  });

  onPage("throws E_ZITADEL_ACTION_NO_PROJECT before configureZitadel()", async () => {
    const failure = resourceStore("myConsents").actions?.remove("consent-1");

    await expect(failure).rejects.toBeInstanceOf(ZitadelRuntimeError);
    await expect(failure).rejects.toMatchObject({ code: "E_ZITADEL_ACTION_NO_PROJECT" });
  });

  onPage("throws E_ZITADEL_ACTION_UNAUTHENTICATED when nobody is signed in", async ({ server }) => {
    configureZitadel(PROJECT);
    server.use(http.get(`${BASE}/sessions/me/csrf`, () => HttpResponse.json({}, { status: 401 })));

    await expect(resourceStore("myConsents").actions?.remove("consent-1")).rejects.toMatchObject({
      code: "E_ZITADEL_ACTION_UNAUTHENTICATED",
    });
  });

  onPage(
    "throws E_ZITADEL_ACTION_FAILED and keeps the list when the server refuses",
    async ({ server, requests }) => {
      configureZitadel(PROJECT);
      server.use(
        http.delete(`${BASE}/users/me/consents/consent-1`, () =>
          HttpResponse.json({}, { status: 500 }),
        ),
      );
      const store = resourceStore("myConsents");
      const stop = store.subscribe(() => {});
      await vi.waitFor(() => {
        expect(store.getSnapshot().status).toBe("ready");
      });
      const before = reads(requests, "/users/me/consents").length;

      await expect(store.actions?.remove("consent-1")).rejects.toMatchObject({
        code: "E_ZITADEL_ACTION_FAILED",
      });

      expect(reads(requests, "/users/me/consents").length).toBe(before);
      stop();
    },
  );
});
