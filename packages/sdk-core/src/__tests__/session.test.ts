import { configureZitadel, type ZitadelProject } from "@zitadel/api/config";
import { applySession, clearSession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest";
import { describe, expect } from "vitest";

import { getSession } from "../session.js";

/**
 * The project every read in this file signs in to; nothing is configured, so each read names it.
 */
const PROJECT_ID = "proj-1";

/**
 * The answer of a read that signs no one in.
 */
const SIGNED_OUT = { isAuthenticated: false, session: null };

/**
 * `it` in a browser without a page origin: `window` exists, so the read runs, but a relative proxy
 * path cannot be resolved, so only an absolute one reaches the mock.
 */
const inBrowser = it.extend<{ browserWindow: object }>({
  browserWindow: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      const browserWindow = {};
      Reflect.set(globalThis, "window", browserWindow);
      await use(browserWindow);
      Reflect.deleteProperty(globalThis, "window");
    },
    { auto: true },
  ],
});

/**
 * `it` on a page at `http://localhost/`, so the same-origin default proxy path resolves to the mock.
 */
const onPage = inBrowser.extend<{ pageLocation: { href: string } }>({
  pageLocation: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      const pageLocation = { href: "http://localhost/" };
      Reflect.set(globalThis, "location", pageLocation);
      await use(pageLocation);
      Reflect.deleteProperty(globalThis, "location");
    },
    { auto: true },
  ],
});

/**
 * The project and proxy path that `configureZitadel()` sets up for the reads that name neither. The
 * proxy path is relative, so it reaches the mock only on a page, and a read without a page that
 * reaches the mock took the explicit path it was given.
 */
const CONFIGURED = {
  projectId: "proj-configured",
  proxyPath: "/configured",
};

/**
 * The fixture that sets up {@link CONFIGURED} through `configureZitadel()`. The configuration is
 * write-once and stays for the rest of the file, so the tests that use it come after the ones that
 * need nothing configured.
 *
 * @param context - The test context; the fixture needs none of it.
 * @param use - Hands the configured project to the test.
 * @returns Once the test has run.
 */
async function configuredProject(
  // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
  {},
  use: (project: ZitadelProject) => Promise<void>,
): Promise<void> {
  await use(configureZitadel(CONFIGURED));
}

/**
 * `it` in a browser without a page, with {@link CONFIGURED} set up.
 */
const whenConfigured = inBrowser.extend<{ project: ZitadelProject }>({
  project: [configuredProject, { auto: true }],
});

/**
 * `it` on a page, with {@link CONFIGURED} set up, so its relative proxy path resolves.
 */
const onConfiguredPage = onPage.extend<{ project: ZitadelProject }>({
  project: [configuredProject, { auto: true }],
});

describe("getSession()", () => {
  onPage("reads the default proxy path and maps the identity", async () => {
    applySession({
      project_id: PROJECT_ID,
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        identifier_property: "email",
        display: "Bob",
      },
    });

    const result = await getSession({ projectId: PROJECT_ID });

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

  onPage("nulls absent identity attributes instead of dropping the session", async () => {
    applySession({
      project_id: PROJECT_ID,
      user_id: "user-2",
    });

    const result = await getSession({ projectId: PROJECT_ID });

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

  onPage("reads as signed out when nobody is signed in", async () => {
    clearSession();

    await expect(getSession({ projectId: PROJECT_ID })).resolves.toEqual(SIGNED_OUT);
  });

  onPage.each([null, ""])(
    "treats an anonymous session (user_id = %s) as signed out",
    async (userId) => {
      applySession({
        project_id: PROJECT_ID,
        user_id: userId,
      });

      await expect(getSession({ projectId: PROJECT_ID })).resolves.toEqual(SIGNED_OUT);
    },
  );

  onPage.for([
    [401, "auth.unauthorized"],
    [403, "sess.project_mismatch"],
    [404, "sess.not_found"],
  ] as const)(
    "treats canonical HTTP %i / %s as definitive signed-out",
    async ([status, code], { mock }) => {
      mock.refuseNextSessionRead(status, { code, message: "No live session" });

      await expect(getSession({ projectId: PROJECT_ID })).resolves.toEqual(SIGNED_OUT);
    },
  );

  onPage.for([
    [401, { error: "no session" }],
    [404, { error: "no session" }],
    [401, { code: "auth.unauthorized" }],
    [404, { code: "route.not_found", message: "Wrong route" }],
    [401, { code: "sess.not_found", message: "Status/code mismatch" }],
    [404, { code: "auth.unauthorized", message: "Status/code mismatch" }],
    [403, { code: "auth.csrf_invalid", message: "Not a project mismatch" }],
  ] as const)("throws on non-canonical HTTP %i error body %#", async ([status, body], { mock }) => {
    mock.refuseNextSessionRead(status, body);

    await expect(getSession({ projectId: PROJECT_ID })).rejects.toMatchObject({
      code: "E_ZITADEL_SESSION_READ_FAILED",
      message: expect.stringContaining(`HTTP ${status}`),
    });
  });

  onPage("throws on other failures instead of silently rendering signed-out", async ({ mock }) => {
    mock.refuseNextSessionRead(502, { error: "boom" });

    await expect(getSession({ projectId: PROJECT_ID })).rejects.toMatchObject({
      code: "E_ZITADEL_SESSION_READ_FAILED",
      message: expect.stringContaining("HTTP 502"),
    });
  });

  onPage(
    "throws on a framework's HTML 404 — only the backend's canonical 404 means signed out",
    async ({ mock }) => {
      mock.refuseNextSessionRead(404, "<!DOCTYPE html><h1>404</h1>");

      await expect(getSession({ projectId: PROJECT_ID })).rejects.toThrow(/HTTP 404/);
    },
  );

  onPage("reads through a proxy path with trailing slashes", async () => {
    applySession({
      project_id: PROJECT_ID,
      user_id: "u",
    });

    await expect(
      getSession({ projectId: PROJECT_ID, proxyPath: "/__nextgen/" }),
    ).resolves.toMatchObject({
      isAuthenticated: true,
    });
  });

  inBrowser("prefers an explicit proxyPath over the default one", async () => {
    applySession({
      project_id: PROJECT_ID,
      user_id: "u",
    });

    await expect(
      getSession({ projectId: PROJECT_ID, proxyPath: "http://localhost/explicit" }),
    ).resolves.toMatchObject({
      isAuthenticated: true,
    });
  });

  onPage("reads a session of another project as signed out", async () => {
    applySession({
      project_id: "proj-other",
      user_id: "u",
    });

    await expect(getSession({ projectId: "proj-app" })).resolves.toEqual(SIGNED_OUT);
  });

  onPage("asks the server for the session of the explicit projectId", async () => {
    applySession({
      project_id: "proj-explicit",
      user_id: "u",
    });

    const result = await getSession({ projectId: "proj-explicit" });

    expect(result.isAuthenticated).toBe(true);
  });

  onPage(
    "reads as signed out, without asking the server, when no project is known",
    async ({ mock }) => {
      mock.refuseNextSessionRead(502, { error: "a read would throw" });

      await expect(getSession()).resolves.toEqual(SIGNED_OUT);
    },
  );

  it("refuses to run outside a browser", async () => {
    await expect(getSession({ projectId: PROJECT_ID })).rejects.toMatchObject({
      name: "ZitadelRuntimeError",
      code: "E_ZITADEL_SESSION_NO_BROWSER",
    });
  });

  whenConfigured("reads the project that configureZitadel() set up", async () => {
    applySession({
      project_id: CONFIGURED.projectId,
      user_id: "u",
    });

    await expect(getSession({ proxyPath: "http://localhost/explicit" })).resolves.toMatchObject({
      isAuthenticated: true,
    });
  });

  whenConfigured("prefers an explicit proxyPath over the configured one", async () => {
    applySession({
      project_id: PROJECT_ID,
      user_id: "u",
    });

    await expect(
      getSession({ projectId: PROJECT_ID, proxyPath: "http://localhost/explicit" }),
    ).resolves.toMatchObject({
      isAuthenticated: true,
    });
  });

  onConfiguredPage("reads through the proxy path that configureZitadel() set up", async () => {
    applySession({
      project_id: PROJECT_ID,
      user_id: "u",
    });

    await expect(getSession({ projectId: PROJECT_ID })).resolves.toMatchObject({
      isAuthenticated: true,
    });
  });
});
