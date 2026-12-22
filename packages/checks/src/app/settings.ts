import { readFile } from "node:fs/promises";
import { join } from "node:path";

import { CHECKS_FILE, ConfigurationError, notJson } from "../configuration";

/**
 * An app that draws its own login, as `"app"` in `.zitadel/checks.json` names
 * it. With one, the checks walk the app's pages in a browser instead of the
 * stored flow.
 *
 * @example
 * {
 *   "app": {
 *     "command": "npm run build && npm start",
 *     "sign_in": "/sign-in",
 *     "sign_up": "/sign-up",
 *     "account": "/account"
 *   }
 * }
 */
export interface AppSettings {
  /**
   * Starts the app: a shell runs it in the folder that holds `.zitadel/`. The
   * app has to listen on the port in `PORT`.
   */
  command: string;
  /** Where people sign in, as a path on the app. */
  sign_in: string;
  /** Where people sign up. Left out when the app has no such page. */
  sign_up?: string;
  /** A page that shows a signed-in person's email address. */
  account: string;
}

const PATHS = ["sign_in", "sign_up", "account"] as const;
const KEYS: readonly string[] = ["command", ...PATHS];

/**
 * The app a configuration's `checks.json` names, or none.
 *
 * @param configDir - The folder that holds `.zitadel/`.
 * @throws {ConfigurationError} When the file names an app the checks could not start or walk.
 */
export async function readApp(configDir: string): Promise<AppSettings | undefined> {
  let raw: string;
  try {
    raw = await readFile(join(configDir, CHECKS_FILE), "utf8");
  } catch {
    return undefined;
  }
  return parseApp(raw);
}

/** Read `"app"` out of a `checks.json`. As strict as the promises beside it. */
export function parseApp(raw: string): AppSettings | undefined {
  const fail = (message: string): never => {
    throw new ConfigurationError(CHECKS_FILE, message);
  };
  let app: unknown;
  try {
    app = (JSON.parse(raw) as { app?: unknown } | null)?.app;
  } catch (error) {
    return fail(notJson(error));
  }
  if (app === undefined) {
    return undefined;
  }
  if (typeof app !== "object" || app === null || Array.isArray(app)) {
    return fail('"app" must be an object');
  }
  for (const key of Object.keys(app)) {
    if (!KEYS.includes(key)) {
      fail(`"app" has no key "${key}" (${KEYS.join(", ")})`);
    }
  }
  const given = app as Record<string, unknown>;
  if (typeof given.command !== "string" || given.command.trim() === "") {
    fail('"app" needs a "command" that starts the app');
  }
  for (const key of PATHS) {
    const path = given[key];
    if (path === undefined && key === "sign_up") {
      continue;
    }
    if (typeof path !== "string" || !/^\/(?!\/)/.test(path)) {
      fail(`"app" needs "${key}", a path on the app that starts with "/"`);
    }
  }
  return app as AppSettings;
}
