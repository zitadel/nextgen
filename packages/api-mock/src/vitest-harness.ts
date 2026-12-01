/**
 * The lifecycle shared by the `msw/node` (`./vitest`) and `msw/browser`
 * (`./vitest-browser`) harnesses. Each entry supplies only how its MSW
 * substrate starts, swaps handlers, and stops.
 */
import type { RequestHandler } from "msw";

import { afterAll, beforeAll, beforeEach } from "vitest";

import { clearBranding } from "./branding.js";
import { setupMockHandlers, type MockHandle, type MockHandlerOptions } from "./handlers.js";
import { clearPasskey } from "./passkey.js";
import { clearTerminalResume } from "./resumed-flow.js";
import { clearSession } from "./session.js";
import { clearSsoProviders } from "./sso-providers.js";

export interface MockFlowApi {
  /** The handle serving the current test: its flow actor and captured requests. */
  readonly current: MockHandle;
}

export interface MockSubstrate {
  start(): unknown;
  use(handlers: RequestHandler[]): void;
  stop(): unknown;
}

/**
 * Registers the suite hooks: the substrate starts once, every test gets a
 * fresh handler set (so a widget mounted by one test never sees flow state,
 * branding, SSO providers, or the passkey offer left by another), and the
 * substrate stops after the last test. Handlers are swapped before a test
 * rather than cleared after it, so a request a widget sends while being
 * unmounted is still answered.
 *
 * @param create - Starts the MSW substrate on the first handler set.
 * @param options - How every test's mock behaves, such as the accounts that already exist.
 * @returns The mock serving the current test.
 */
export function registerMockFlowApi(
  create: (handlers: RequestHandler[]) => MockSubstrate,
  options: MockHandlerOptions = {},
): MockFlowApi {
  let handle = setupMockHandlers(options);
  const substrate = create(handle.handlers);

  beforeAll(async () => {
    await substrate.start();
  });

  beforeEach(() => {
    handle = setupMockHandlers(options);
    substrate.use(handle.handlers);
    clearBranding();
    clearSsoProviders();
    clearPasskey();
    clearSession();
    clearTerminalResume();
  });

  afterAll(async () => {
    await substrate.stop();
  });

  return {
    get current() {
      return handle;
    },
  };
}
