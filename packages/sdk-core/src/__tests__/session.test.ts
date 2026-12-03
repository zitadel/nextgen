import { applySession, clearSession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest";
import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { afterEach, beforeEach, describe, expect, vi } from "vitest";

import { getSession } from "../session.js";

const PROXY_PATH = "http://localhost/__nextgen";

const SIGNED_OUT = { isAuthenticated: false, session: null };

beforeEach(() => {
  _resetConfigForTesting();
  vi.stubGlobal("window", {});
  configureZitadel({ projectId: "proj-1", proxyPath: PROXY_PATH });
});

afterEach(() => {
  vi.unstubAllGlobals();
  _resetConfigForTesting();
});

describe("getSession()", () => {
  it("maps the identity of the signed-in session", async () => {
    applySession({
      project_id: "proj-1",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        identifier_property: "email",
        display: "Bob",
      },
    });

    const result = await getSession();

    expect(result).toEqual({
      isAuthenticated: true,
      session: {
        userId: "user-1",
        identifier: "bob@example.com",
        identifierProperty: "email",
        display: "Bob",
      },
    });
  });

  it("nulls absent identity attributes instead of dropping the session", async () => {
    applySession({
      project_id: "proj-1",
      user_id: "user-2",
    });

    const result = await getSession();

    expect(result).toEqual({
      isAuthenticated: true,
      session: {
        userId: "user-2",
        identifier: null,
        identifierProperty: null,
        display: null,
      },
    });
  });

  it("reads as signed out when nobody is signed in", async () => {
    clearSession();

    await expect(getSession()).resolves.toEqual(SIGNED_OUT);
  });

  it.each([null, ""])(
    "treats an anonymous session (user_id = %s) as signed out",
    async (userId) => {
      applySession({
        project_id: "proj-1",
        user_id: userId,
      });

      await expect(getSession()).resolves.toEqual(SIGNED_OUT);
    },
  );

  it.for([
    [401, "auth.unauthorized"],
    [403, "sess.project_mismatch"],
    [404, "sess.not_found"],
  ] as const)(
    "treats canonical HTTP %i / %s as definitive signed-out",
    async ([status, code], { mock }) => {
      mock.refuseNextSessionRead(status, { code, message: "No live session" });

      await expect(getSession()).resolves.toEqual(SIGNED_OUT);
    },
  );

  it.for([
    [401, { error: "no session" }],
    [404, { error: "no session" }],
    [401, { code: "auth.unauthorized" }],
    [404, { code: "route.not_found", message: "Wrong route" }],
    [401, { code: "sess.not_found", message: "Status/code mismatch" }],
    [404, { code: "auth.unauthorized", message: "Status/code mismatch" }],
    [403, { code: "auth.csrf_invalid", message: "Not a project mismatch" }],
  ] as const)("throws on non-canonical HTTP %i error body %#", async ([status, body], { mock }) => {
    mock.refuseNextSessionRead(status, body);

    await expect(getSession()).rejects.toMatchObject({
      code: "E_ZITADEL_SESSION_READ_FAILED",
      message: expect.stringContaining(`HTTP ${status}`),
    });
  });

  it("throws on other failures instead of silently rendering signed-out", async ({ mock }) => {
    mock.refuseNextSessionRead(502, { error: "boom" });

    await expect(getSession()).rejects.toMatchObject({
      code: "E_ZITADEL_SESSION_READ_FAILED",
      message: expect.stringContaining("HTTP 502"),
    });
  });

  it("throws on a framework's HTML 404 — only the backend's canonical 404 means signed out", async ({
    mock,
  }) => {
    mock.refuseNextSessionRead(404, "<!DOCTYPE html><h1>404</h1>");

    await expect(getSession()).rejects.toThrow(/HTTP 404/);
  });

  it("reads through a proxy path with trailing slashes", async () => {
    applySession({
      project_id: "proj-1",
      user_id: "u",
    });

    await expect(getSession({ proxyPath: `${PROXY_PATH}/` })).resolves.toMatchObject({
      isAuthenticated: true,
    });
  });

  it("prefers an explicit proxyPath over the configured one", async () => {
    _resetConfigForTesting();
    configureZitadel({ projectId: "proj-1", proxyPath: "/configured" });
    applySession({
      project_id: "proj-1",
      user_id: "u",
    });

    await expect(getSession({ proxyPath: PROXY_PATH })).resolves.toMatchObject({
      isAuthenticated: true,
    });
  });

  it("falls back to the configureZitadel() proxy path when set", async () => {
    applySession({
      project_id: "proj-1",
      user_id: "u",
    });

    await expect(getSession()).resolves.toMatchObject({ isAuthenticated: true });
  });

  it("reads a session of another project as signed out", async () => {
    _resetConfigForTesting();
    configureZitadel({ projectId: "proj-app", proxyPath: PROXY_PATH });
    applySession({
      project_id: "proj-other",
      user_id: "u",
    });

    await expect(getSession()).resolves.toEqual(SIGNED_OUT);
  });

  it("signs in a session of the configured project", async () => {
    _resetConfigForTesting();
    configureZitadel({ projectId: "proj-app", proxyPath: PROXY_PATH });
    applySession({
      project_id: "proj-app",
      user_id: "u",
    });

    await expect(getSession()).resolves.toMatchObject({ isAuthenticated: true });
  });

  it("prefers an explicit projectId over the configured one", async () => {
    _resetConfigForTesting();
    configureZitadel({ projectId: "proj-configured", proxyPath: PROXY_PATH });
    applySession({
      project_id: "proj-explicit",
      user_id: "u",
    });

    const result = await getSession({ projectId: "proj-explicit" });

    expect(result.isAuthenticated).toBe(true);
  });

  it("reads as signed out when no project is known", async () => {
    _resetConfigForTesting();
    applySession({
      project_id: "proj-1",
      user_id: "u",
    });

    await expect(getSession({ proxyPath: PROXY_PATH })).resolves.toEqual(SIGNED_OUT);
  });

  it("refuses to run outside a browser", async () => {
    vi.stubGlobal("window", undefined);

    await expect(getSession()).rejects.toMatchObject({
      name: "ZitadelRuntimeError",
      code: "E_ZITADEL_SESSION_NO_BROWSER",
    });
  });
});
