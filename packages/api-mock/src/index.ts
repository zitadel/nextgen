/**
 * `@zitadel/api-mock` — shared mock of the sign-in calls and the session
 * endpoints of `@zitadel/api`.
 *
 * Three entry points:
 *
 * - `setupMockHandlers()` returns `{ handlers, reset, getCaptured }`. Plug
 *   `handlers` into `setupServer(...)` for node tests or pass to a worker
 *   for the browser. Callers should hold onto `reset` and `getCaptured` and
 *   call them directly. The sign-ins are per handle; the overlays are
 *   module-level and shared.
 * - `setupMock(worker)` is a convenience for the browser path that pipes the
 *   same handlers into `worker.use(...)`. The module-level `resetMock()` and
 *   `getCapturedRequests()` delegate to the most recently created handle from
 *   `setupMock`, which is safe when only one mock is active at a time.
 * - `startMockServer(port)` (from `./server.js`) — Express + MSW middleware
 *   for `apps/demo-next` and `apps/demo-nuxt`, and the console's mock dev loop
 *   (`apps/console/README.md`), which alone uses `/console/runtime.json`.
 *   Applies `defaultDevBranding` (dark theme, no font) on boot; see
 *   `default-dev-branding.ts`.
 *
 * Helpers:
 *
 * - `applyBranding(branding)` injects a tenant branding overlay merged into
 *   every response. Pass `null` (or call `clearBranding()`) to remove it.
 * - `applySession(session)` puts the mock in the signed-in state a finished sign-in leaves, so
 *   `GET /sessions/me` answers with that session. Pass `null` (or call `clearSession()`) to go
 *   back to signed out.
 * - `applySignInSettings(settings)` sets up the project people sign in to: its
 *   methods, identity providers, sign-up fields and a second factor. What it
 *   leaves out is as in a new project.
 */
import type { SetupWorker } from "msw/browser";

import { applyBranding, clearBranding } from "./branding.js";
import { applySession, clearSession } from "./session.js";
import {
  applySignInSettings,
  applyTerminalResume,
  clearSignInSettings,
  clearTerminalResume,
} from "./sign-in-settings.js";
import { setupMockHandlers, type CapturedRequest, type MockHandle } from "./handlers.js";

/** Tracks the most recent handle from setupMock() for browser-path delegation. */
let _browserHandle: MockHandle | null = null;

export function setupMock(worker: SetupWorker): SetupWorker {
  const mock = setupMockHandlers();
  _browserHandle = mock;
  worker.use(...mock.handlers);
  return worker;
}

/**
 * Reset the most recently created browser mock.
 * For node tests, prefer calling `mock.reset()` on the object returned by
 * `setupMockHandlers()` directly.
 */
export function resetMock(): void {
  _browserHandle?.reset();
}

/**
 * Return captured requests for the most recently created browser mock.
 * For node tests, prefer calling `mock.getCaptured()` on the object returned
 * by `setupMockHandlers()` directly.
 */
export function getCapturedRequests(): readonly CapturedRequest[] {
  return _browserHandle?.getCaptured() ?? [];
}

export {
  applyBranding,
  clearBranding,
  applySignInSettings,
  clearSignInSettings,
  applySession,
  clearSession,
  applyTerminalResume,
  clearTerminalResume,
  setupMockHandlers,
};
export type { MockProvider, MockSignInSettings } from "./sign-in-settings.js";
export { serverCanonicalFlow } from "./server-canonical-flow.js";
export { MOCK_AUTHORIZATION_CODE } from "./auth-request.js";
export type { MockAuthRequest } from "./auth-request.js";
export type { ProviderReturn } from "./sign-in.js";

export type { CapturedRequest, MockHandle };
export type { MockBranding } from "./branding.js";
export type { MockSession } from "./session.js";
