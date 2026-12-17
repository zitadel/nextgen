import { createZitadelApi } from "@zitadel/api/client";
import { configureZitadel, getClient } from "@zitadel/api/config";

import { SessionCsrf } from "@/auth/csrf";

import { platformPaths } from "./platform-paths";

/**
 * Console SDK configuration (Console ADR 0002).
 *
 * The console holds no credential: it issues same-origin API requests and
 * lets the platform authenticate them. Where "same-origin" points differs
 * by *who serves the console*, and only by that:
 *
 * - **Dev** — Vite serves the console on :5174 and the API lives on :8080,
 *   so requests target `/api/v1` on Vite's origin, which the dev-server proxy
 *   forwards unchanged and without adding a credential (`vite.config.ts`,
 *   #1300): the session cookie rides along, as in production.
 * - **Production** — the built console is embedded in the Go binary, which
 *   serves the API under `/api/v1` (`buildHTTPMux`, ADR 077). Requests go
 *   to `/api/v1/platform/flows`, `/api/v1/projects/{project_id}/sessions/me`, … on the same origin, carrying
 *   the session cookie and (on public-plane calls) the
 *   runtime-discovered publishable key.
 *
 * Either way the base is `""`: the generated client adds `/api/v1` itself.
 * `VITE_CONSOLE_API_BASE` remains the escape hatch for a deployment that puts
 * the server behind a path or on another origin: it goes in front of the
 * `/api/v1`.
 *
 * No project id is configured here. The project the console signs into is
 * learnt at boot from `/console/runtime.json` (Console ADR 0004 §3), in
 * development as in production, and read through `getConsoleProjectId()`;
 * management calls name the selected project (`src/features/projects/project-scope.ts`).
 */
/**
 * What every console request puts in front of the API's `/api/v1` (Console
 * ADR 0002): nothing, so the page's own origin, unless `VITE_CONSOLE_API_BASE`
 * names a path or an origin. An empty var counts as unset, as it does for the
 * dev proxy (`vite.config.ts`).
 */
export const apiBase = readApiBase(import.meta.env.VITE_CONSOLE_API_BASE);

/**
 * The API base for a raw `VITE_CONSOLE_API_BASE` value: the value itself, or
 * `""` when it is unset or empty.
 */
export function readApiBase(raw: string | undefined): string {
  return raw || "";
}

/**
 * The app-wide `ZitadelProject` handle — root ADR 016: configure once,
 * derive everywhere. It carries no project id: the console learns the project
 * it signs into at boot, from the runtime document, after this module has
 * run. Callers needing it use `getConsoleProjectId()` in
 * `src/runtime/runtime.ts` (Console ADR 0004 §3); a screen that mounts
 * `<zitadel-login>` passes its own handle (`useConsoleProject`).
 */
export const project = configureZitadel({ proxyPath: apiBase, projectId: "" });

/**
 * The origin the console's API requests go to: the page's own, unless
 * `VITE_CONSOLE_API_BASE` names another. The session's CSRF token is sent only
 * there.
 */
const apiOrigin = new URL(apiBase || "/", window.location.href).origin;

/**
 * The session's CSRF token, which `src/auth/session.ts` loads and drops and
 * every write to the API's origin carries.
 */
export const csrf = new SessionCsrf(apiOrigin);

const answered = new Set<(operation: string) => void>();

/**
 * Calls `listener` with the name of every operation of {@link api} the server
 * answered with success, such as `createUser`: a refused or failed call is
 * never named. What a listener throws is dropped, so it cannot fail the call.
 *
 * @returns Stops the calls.
 */
export function onAnswered(listener: (operation: string) => void): () => void {
  answered.add(listener);
  return () => answered.delete(listener);
}

/**
 * Typed Zitadel API client: the project's client (base URL, no client-held
 * token), sending through {@link csrf}, with the platform project's requests
 * on the platform's own paths ({@link platformPaths}).
 */
export const api = createZitadelApi(getClient(project).with({ fetch: platformPaths(csrf.fetch) }), {
  onResponse: (body, operation) => {
    for (const listener of answered) {
      try {
        listener(operation);
      } catch {
        // A listener only watches: the call's answer is the caller's.
      }
    }
    return body;
  },
});
