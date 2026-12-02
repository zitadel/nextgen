/**
 * Vitest fixtures that serve the mock Flow API to a node or jsdom suite through `msw/node`.
 *
 * A spec imports `test` (or `it`) from here and reads the mock from its context:
 *
 * ```ts
 * import { it } from "@zitadel/api-mock/vitest";
 *
 * import { applySession } from "@zitadel/api-mock";
 *
 * it("shows the password step", async () => {
 *   applySession({ project_id: "proj_mock", user_id: "user-1" });
 * });
 * ```
 *
 * The `server` fixture starts once per file, and the `mock` fixture gives each test a fresh
 * handler set and clears every overlay, so no branding, provider, session or passkey offer from
 * one test reaches the next. Requests the mock does not serve are errors rather than reaching the
 * network. jsdom gives the suite a `location`, so a relative `proxyPath` resolves as it would in a
 * browser.
 */
import { setupServer, type SetupServer } from "msw/node";
import { test as base } from "vitest";

import { clearBranding } from "./branding.js";
import { setupMockHandlers, type MockHandle } from "./handlers.js";
import { clearPasskey } from "./passkey.js";
import { clearTerminalResume } from "./resumed-flow.js";
import { clearSession } from "./session.js";
import { clearSsoProviders } from "./sso-providers.js";

export type { MockHandle, SetupServer };

/**
 * The per-test fixture: the mock serving the current test, with its own handler set.
 */
export interface MockFixtures {
  mock: MockHandle;
}

/**
 * The per-file fixture: the `msw/node` server every test in the file shares.
 */
export interface MockFileFixtures {
  server: SetupServer;
}

/**
 * Clears every module-level overlay the mock keeps, so one test's state never reaches the next.
 */
function clearOverlays(): void {
  clearBranding();
  clearSsoProviders();
  clearPasskey();
  clearSession();
  clearTerminalResume();
}

/**
 * `test` extended with the `server` (per file) and `mock` (per test) fixtures.
 */
export const test = base.extend<MockFixtures & MockFileFixtures>({
  server: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      const server = setupServer();
      server.listen({ onUnhandledRequest: "error" });
      await use(server);
      server.close();
    },
    { auto: true, scope: "file" },
  ],
  mock: [
    async ({ server }, use) => {
      const handle = setupMockHandlers();
      clearOverlays();
      server.resetHandlers(...handle.handlers);
      await use(handle);
    },
    { auto: true },
  ],
});

/**
 * `it` with the same fixtures as `test`.
 */
export const it = test;
