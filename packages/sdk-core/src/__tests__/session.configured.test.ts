import { configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest";
import { describe, expect } from "vitest";

import { getSession } from "../session.js";

/**
 * The project the explicit reads in this file sign in to.
 */
const PROJECT_ID = "proj-1";

/**
 * The project and proxy path that `configureZitadel()` sets up for the reads that name neither. The
 * proxy path is relative, so it reaches the mock only on a page, and a read without a page that
 * reaches the mock took the explicit path it was given. The configuration is write-once, so this
 * file holds every read that runs with it, and `session.test.ts` every read that runs without it.
 */
const CONFIGURED = configureZitadel({
  projectId: "proj-configured",
  proxyPath: "/configured",
});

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

describe("getSession() once configureZitadel() has run", () => {
  inBrowser("reads the project that configureZitadel() set up", async () => {
    applySession({
      project_id: CONFIGURED.projectId,
      user_id: "u",
    });

    await expect(getSession({ proxyPath: "http://localhost/explicit" })).resolves.toMatchObject({
      isAuthenticated: true,
    });
  });

  inBrowser("prefers an explicit proxyPath over the configured one", async () => {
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

  onPage("reads through the proxy path that configureZitadel() set up", async () => {
    applySession({
      project_id: PROJECT_ID,
      user_id: "u",
    });

    await expect(getSession({ projectId: PROJECT_ID })).resolves.toMatchObject({
      isAuthenticated: true,
    });
  });
});
