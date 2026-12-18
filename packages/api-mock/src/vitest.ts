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
 *
 * The `requests` fixture lists a copy of every request the server received during the test, in
 * arrival order, so a test asserts what an SDK sent without replacing the handler that answers it.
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
 * The per-test fixture: a copy of every request the server received during the test, in the order
 * it arrived. A copy, so reading its body does not consume the request the handler reads.
 */
export interface MockRequestFixtures {
  requests: Request[];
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
 * The server of the running test file, and how many test APIs hold it.
 *
 * Vitest gives every API made with `test.extend` its own copy of a file fixture, so a file that
 * mixes `it` with an extended `it` would start a second server. Both intercept requests, and the
 * one that answers keeps the handlers of whichever test last reset it, so a test's own setup, such
 * as a refused session read, would never reach its request. A module is loaded once per test file,
 * so every copy of the fixture shares this server instead.
 */
const file: { server: SetupServer | undefined; holders: number } = {
  server: undefined,
  holders: 0,
};

/**
 * Returns the file's server, starting it on first use.
 *
 * @returns The one `msw/node` server of the running test file.
 */
function fileServer(): SetupServer {
  if (file.server === undefined) {
    file.server = setupServer();
    file.server.listen({ onUnhandledRequest: "error" });
  }
  return file.server;
}

/**
 * `test` extended with the `server` (per file) and `mock` (per test) fixtures.
 */
export const test = base.extend<MockFixtures & MockFileFixtures & MockRequestFixtures>({
  requests: async ({ server }, use) => {
    const received: Request[] = [];
    const record = (event: { readonly request: Request }) => {
      received.push(event.request.clone());
    };
    server.events.on("request:start", record);
    await use(received);
    server.events.removeListener("request:start", record);
  },
  server: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      const server = fileServer();
      file.holders += 1;
      await use(server);
      file.holders -= 1;
      if (file.holders === 0) {
        server.close();
        file.server = undefined;
      }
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
