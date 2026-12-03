import type { ListMyConsents200ConsentsItem } from "@zitadel/api/generated/model";
import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { afterEach, beforeEach, describe, expect, expectTypeOf, it, vi } from "vitest";

import { listMyConnectedApps, revokeMyConnectedApp, type ZitadelConnectedApp } from "../session.js";

const PROXY_PATH = "http://localhost/__nextgen";
const API = `${PROXY_PATH}/api/v1`;
const CONSENTS = "/__nextgen/api/v1/users/me/consents";
const PROJECT = "proj-1";
const CSRF_TOKEN = "csrf_sess-1";
const AGENT = "https://agent.example.com/oauth/client-metadata.json";

/**
 * A consent as the API lists it, one per client and API.
 *
 * @param id - The consent's id.
 * @param fields - The fields that differ from the default.
 * @returns The consent.
 */
function consent(
  id: string,
  fields: Partial<ListMyConsents200ConsentsItem> = {},
): ListMyConsents200ConsentsItem {
  return {
    id,
    client_id: AGENT,
    resource: "https://zitadel.example.com/api/v1",
    scopes: ["user.read", "offline_access"],
    declined_scopes: [],
    created_at: "2026-11-01T10:00:00Z",
    updated_at: "2026-11-20T10:00:00Z",
    expires_at: "2027-02-18T10:00:00Z",
    ...fields,
  };
}

/**
 * One call the helpers made: its URL and what it sent.
 */
interface Call {
  readonly url: string;
  readonly init: RequestInit;
}

/**
 * Answers the helpers' calls by method and path, and records each.
 *
 * @param routes - The answer for each `METHOD /path`, given the URL that was called.
 * @returns The calls, in order.
 */
function serve(routes: Record<string, (url: URL) => Response>): Call[] {
  const calls: Call[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: string, init: RequestInit = {}) => {
      calls.push({ url: input, init });
      const url = new URL(input);
      const route = routes[`${init.method ?? "GET"} ${url.pathname}`];
      return route
        ? route(url)
        : Response.json({ code: "req.not_found", message: "no route" }, { status: 404 });
    }),
  );
  return calls;
}

/**
 * Answers the list with these consents on one page.
 *
 * @param consents - The consents to list.
 * @returns The route.
 */
const listing =
  (...consents: ListMyConsents200ConsentsItem[]) =>
  () =>
    Response.json({ consents, next_page_token: null });

const csrf = () => Response.json({ csrf_token: CSRF_TOKEN });
const revoked = () => new Response(null, { status: 204 });

beforeEach(() => {
  _resetConfigForTesting();
  vi.stubGlobal("window", {});
  configureZitadel({ projectId: PROJECT, proxyPath: PROXY_PATH });
});

afterEach(() => {
  vi.unstubAllGlobals();
  _resetConfigForTesting();
});

describe("ZitadelConnectedApp", () => {
  it("is built only from fields the API sends", () => {
    expectTypeOf<ListMyConsents200ConsentsItem>().toExtend<{
      id: string;
      client_id: string;
      scopes: string[];
      created_at: string;
    }>();
  });
});

describe("listMyConnectedApps()", () => {
  it("lists the project's session's consents through the proxy, one app per client", async () => {
    const calls = serve({
      [`GET ${CONSENTS}`]: listing(
        consent("consent_mcp", {
          resource: "https://zitadel.example.com/api/v1/mcp",
          scopes: ["project.read", "offline_access"],
          created_at: "2026-11-05T10:00:00Z",
        }),
        consent("consent_other", { client_id: "client_cli", scopes: ["user.read"] }),
        consent("consent_api"),
      ),
    });

    const apps = await listMyConnectedApps();

    expect(apps).toEqual([
      {
        clientId: AGENT,
        scopes: ["project.read", "offline_access", "user.read"],
        connectedAt: "2026-11-01T10:00:00Z",
      },
      {
        clientId: "client_cli",
        scopes: ["user.read"],
        connectedAt: "2026-11-01T10:00:00Z",
      },
    ] satisfies ZitadelConnectedApp[]);
    expect(calls).toEqual([
      {
        url: `${API}/users/me/consents?project_id=${PROJECT}&limit=100`,
        init: expect.objectContaining({ credentials: "include", cache: "no-store" }),
      },
    ]);
  });

  it("reads every page before grouping", async () => {
    const calls = serve({
      [`GET ${CONSENTS}`]: (url) =>
        url.searchParams.get("page_token") === "page-2"
          ? Response.json({ consents: [consent("consent_2", { scopes: ["team.read"] })] })
          : Response.json({ consents: [consent("consent_1")], next_page_token: "page-2" }),
    });

    const apps = await listMyConnectedApps();

    expect(apps).toEqual([
      expect.objectContaining({ scopes: ["user.read", "offline_access", "team.read"] }),
    ]);
    expect(calls.map((call) => call.url)).toEqual([
      `${API}/users/me/consents?project_id=${PROJECT}&limit=100`,
      `${API}/users/me/consents?project_id=${PROJECT}&limit=100&page_token=page-2`,
    ]);
  });

  it("stops following a server that never ends its pages", async () => {
    serve({
      [`GET ${CONSENTS}`]: () => Response.json({ consents: [], next_page_token: "again" }),
    });

    await expect(listMyConnectedApps()).rejects.toMatchObject({
      code: "E_ZITADEL_CONNECTED_APPS_READ_FAILED",
    });
  });

  it("prefers an explicit projectId and proxyPath over the configured ones", async () => {
    const calls = serve({
      "GET /elsewhere/api/v1/users/me/consents": listing(),
    });

    await listMyConnectedApps({
      projectId: "proj-explicit",
      proxyPath: "http://localhost/elsewhere/",
    });

    expect(calls[0]?.url).toBe(
      "http://localhost/elsewhere/api/v1/users/me/consents?project_id=proj-explicit&limit=100",
    );
  });

  it.for([
    [401, { code: "auth.unauthorized", message: "no session cookie" }],
    [403, { code: "sess.project_mismatch", message: "another project" }],
  ] as const)("throws E_ZITADEL_SIGNED_OUT on HTTP %i", async ([status, body]) => {
    serve({ [`GET ${CONSENTS}`]: () => Response.json(body, { status }) });

    await expect(listMyConnectedApps()).rejects.toMatchObject({ code: "E_ZITADEL_SIGNED_OUT" });
  });

  it.for([
    [502, { error: "boom" }],
    [401, { error: "a gateway's own 401" }],
    [404, { code: "req.not_found", message: "a server older than the SDK" }],
  ] as const)(
    "throws E_ZITADEL_CONNECTED_APPS_READ_FAILED on HTTP %i %#",
    async ([status, body]) => {
      serve({ [`GET ${CONSENTS}`]: () => Response.json(body, { status }) });

      await expect(listMyConnectedApps()).rejects.toMatchObject({
        code: "E_ZITADEL_CONNECTED_APPS_READ_FAILED",
        message: expect.stringContaining(`HTTP ${status}`),
      });
    },
  );

  it("refuses to run on a server", async () => {
    vi.unstubAllGlobals();
    const calls = serve({});

    await expect(listMyConnectedApps()).rejects.toMatchObject({
      code: "E_ZITADEL_SESSION_NO_BROWSER",
    });
    expect(calls).toEqual([]);
  });

  it("refuses to list without a project id", async () => {
    _resetConfigForTesting();
    const calls = serve({});

    await expect(listMyConnectedApps({ proxyPath: PROXY_PATH })).rejects.toMatchObject({
      code: "E_ZITADEL_CONFIG",
    });
    expect(calls).toEqual([]);
  });
});

describe("revokeMyConnectedApp()", () => {
  it("revokes every consent of the client, each with the session's CSRF token", async () => {
    const calls = serve({
      [`GET ${CONSENTS}`]: listing(
        consent("consent_mcp", { resource: "https://zitadel.example.com/api/v1/mcp" }),
        consent("consent_other", { client_id: "client_cli" }),
        consent("consent_api"),
      ),
      "GET /__nextgen/api/v1/sessions/me/csrf": csrf,
      [`DELETE ${CONSENTS}/consent_mcp`]: revoked,
      [`DELETE ${CONSENTS}/consent_api`]: revoked,
    });

    await expect(revokeMyConnectedApp(AGENT)).resolves.toBeUndefined();

    expect(calls.slice(1)).toEqual([
      {
        url: `${API}/sessions/me/csrf?project_id=${PROJECT}`,
        init: expect.objectContaining({ method: "GET", credentials: "include" }),
      },
      ...["consent_mcp", "consent_api"].map((id) => ({
        url: `${API}/users/me/consents/${id}?project_id=${PROJECT}`,
        init: expect.objectContaining({
          method: "DELETE",
          credentials: "include",
          headers: expect.objectContaining({ "X-Zitadel-CSRF": CSRF_TOKEN }),
        }),
      })),
    ]);
  });

  it("encodes a consent id into the path", async () => {
    const calls = serve({
      [`GET ${CONSENTS}`]: listing(consent("a/b")),
      "GET /__nextgen/api/v1/sessions/me/csrf": csrf,
      [`DELETE ${CONSENTS}/a%2Fb`]: revoked,
    });

    await revokeMyConnectedApp(AGENT);

    expect(calls[2]?.url).toBe(`${API}/users/me/consents/a%2Fb?project_id=${PROJECT}`);
  });

  it("counts a consent that is already gone as revoked, and goes on", async () => {
    const calls = serve({
      [`GET ${CONSENTS}`]: listing(consent("consent_1"), consent("consent_2")),
      "GET /__nextgen/api/v1/sessions/me/csrf": csrf,
      [`DELETE ${CONSENTS}/consent_1`]: () =>
        Response.json({ code: "consent.not_found", message: "gone" }, { status: 404 }),
      [`DELETE ${CONSENTS}/consent_2`]: revoked,
    });

    await expect(revokeMyConnectedApp(AGENT)).resolves.toBeUndefined();
    expect(calls).toHaveLength(4);
  });

  it("resolves without a write when the client holds no consent", async () => {
    const calls = serve({
      [`GET ${CONSENTS}`]: listing(consent("consent_other", { client_id: "client_cli" })),
    });

    await expect(revokeMyConnectedApp(AGENT)).resolves.toBeUndefined();
    expect(calls).toHaveLength(1);
  });

  it("throws E_ZITADEL_SIGNED_OUT and writes nothing when no one is signed in", async () => {
    const calls = serve({
      [`GET ${CONSENTS}`]: () =>
        Response.json({ code: "auth.unauthorized", message: "no session cookie" }, { status: 401 }),
    });

    await expect(revokeMyConnectedApp(AGENT)).rejects.toMatchObject({
      code: "E_ZITADEL_SIGNED_OUT",
    });
    expect(calls).toHaveLength(1);
  });

  it("throws E_ZITADEL_CONNECTED_APP_REVOKE_FAILED when the CSRF read carries no token", async () => {
    const calls = serve({
      [`GET ${CONSENTS}`]: listing(consent("consent_1")),
      "GET /__nextgen/api/v1/sessions/me/csrf": () => new Response("<html></html>"),
    });

    await expect(revokeMyConnectedApp(AGENT)).rejects.toMatchObject({
      code: "E_ZITADEL_CONNECTED_APP_REVOKE_FAILED",
    });
    expect(calls).toHaveLength(2);
  });

  it("throws E_ZITADEL_CONNECTED_APP_REVOKE_FAILED when the server refuses a revoke", async () => {
    serve({
      [`GET ${CONSENTS}`]: listing(consent("consent_1")),
      "GET /__nextgen/api/v1/sessions/me/csrf": csrf,
      [`DELETE ${CONSENTS}/consent_1`]: () =>
        Response.json(
          { code: "auth.csrf_invalid", message: "cross-site request forgery" },
          { status: 403 },
        ),
    });

    await expect(revokeMyConnectedApp(AGENT)).rejects.toMatchObject({
      code: "E_ZITADEL_CONNECTED_APP_REVOKE_FAILED",
      message: expect.stringContaining("auth.csrf_invalid"),
    });
  });

  it("refuses an empty client id", async () => {
    const calls = serve({});

    await expect(revokeMyConnectedApp("")).rejects.toMatchObject({
      code: "E_ZITADEL_CONNECTED_APP_REVOKE_FAILED",
    });
    expect(calls).toEqual([]);
  });

  it("refuses to run on a server", async () => {
    vi.unstubAllGlobals();
    const calls = serve({});

    await expect(revokeMyConnectedApp(AGENT)).rejects.toMatchObject({
      code: "E_ZITADEL_SESSION_NO_BROWSER",
    });
    expect(calls).toEqual([]);
  });
});
