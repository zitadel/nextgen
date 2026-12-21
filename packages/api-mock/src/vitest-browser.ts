/**
 * Vitest fixtures that serve the mock Flow API to a browser-mode suite through `msw/browser`.
 * Node and jsdom suites use `./vitest` instead.
 *
 * A spec imports `test` (or `it`) from here and reads the mock from its context:
 *
 * ```ts
 * import { it } from "@zitadel/api-mock/vitest-browser";
 *
 * import { applySession } from "@zitadel/api-mock";
 *
 * it("shows the password step", async () => {
 *   applySession({ project_id: "proj_mock", user_id: "user-1" });
 * });
 * ```
 *
 * The `worker` fixture starts `msw/browser` once per file, and serves this package's
 * `mockServiceWorker.js` from the test origin when the Vitest config points `publicDir` at
 * `apiMockPublicDir` (from `@zitadel/api-mock/public-dir`). The `mock` fixture gives each test a
 * fresh handler set and clears every overlay. The worker starts quiet, so MSW does not log each
 * intercepted request to the console. Requests the mock does not serve are errors, except the
 * module requests Vite's dev server answers.
 */
import { setupWorker, type SetupWorker } from "msw/browser";
import { test as base } from "vitest";

import { clearBranding } from "./branding.js";
import { setupMockHandlers, type MockHandle } from "./handlers.js";
import { withSelfHandlers } from "./self-handlers.js";
import { clearPasskey } from "./passkey.js";
import { clearTerminalResume } from "./resumed-flow.js";
import { clearSession } from "./session.js";
import { clearSsoProviders } from "./sso-providers.js";

export type { MockHandle, SetupWorker };

/**
 * The per-test fixture: the mock serving the current test, with its own handler set.
 */
export interface MockFixtures {
  mock: MockHandle;
}

/**
 * The per-file fixture: the `msw/browser` worker every test in the file shares.
 */
export interface MockFileFixtures {
  worker: SetupWorker;
}

/**
 * Dev-server module paths that pass through the worker: they are not API calls, and a page that
 * loads code lazily imports them after the worker has started.
 */
const DEV_SERVER_MODULES = /^\/(?:@|src\/|node_modules\/)/;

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
 * The worker of the running test file, and how many test APIs hold it.
 *
 * Vitest gives every API made with `test.extend` its own copy of a file fixture, so a file that
 * mixes `it` with an extended `it` would start a second worker. Both intercept requests, and the
 * one that answers keeps the handlers of whichever test last reset it, so a test's own setup, such
 * as a refused session read, would never reach its request. A module is loaded once per test file,
 * so every copy of the fixture shares this worker instead.
 */
const file: { worker: Promise<SetupWorker> | undefined; holders: number } = {
  worker: undefined,
  holders: 0,
};

/**
 * Starts a worker that lets Vite's own module requests through and rejects every other request the
 * mock does not serve.
 *
 * @returns The started `msw/browser` worker.
 */
async function startWorker(): Promise<SetupWorker> {
  const worker = setupWorker();
  await worker.start({
    onUnhandledRequest: (request, print) => {
      if (DEV_SERVER_MODULES.test(new URL(request.url).pathname)) {
        return;
      }
      print.error();
    },
    quiet: true,
  });
  return worker;
}

/**
 * `test` extended with the `worker` (per file) and `mock` (per test) fixtures.
 */
export const test = base.extend<MockFixtures & MockFileFixtures>({
  worker: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      file.worker ??= startWorker();
      file.holders += 1;
      const worker = await file.worker;
      await use(worker);
      file.holders -= 1;
      if (file.holders === 0) {
        worker.stop();
        file.worker = undefined;
      }
    },
    { auto: true, scope: "file" },
  ],
  mock: [
    async ({ worker }, use) => {
      const handle = withSelfHandlers(setupMockHandlers());
      clearOverlays();
      worker.resetHandlers(...handle.handlers);
      await use(handle);
    },
    { auto: true },
  ],
});

/**
 * `it` with the same fixtures as `test`.
 */
export const it = test;
