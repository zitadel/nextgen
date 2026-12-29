/**
 * Which login a run walks people through, and how it is opened. The list of
 * the checks asks the same, since which checks there are depends on it.
 */
import { appLogin } from "./app/index";
import { readApp, type AppSettings } from "./app/settings";
import { signInCalls } from "./calls/index";
import { hasFlows } from "./configuration";
import { storedFlow } from "./flow/index";
import type { Login } from "./login";

/**
 * The logins the checks can walk: the stored flow, the sign-in calls, or the
 * pages of the app that `checks.json` names.
 */
export type LoginKind = "flow" | "calls" | "app";

export interface ChosenLogin {
  kind: LoginKind;
  /** The app whose pages are walked, for `app`. */
  app?: AppSettings;
}

/**
 * The login of a configuration, for the change and for what was there before
 * it: a run compares settings, and people walk the same login under both.
 *
 * - The app, where `checks.json` names one.
 * - The stored flow, where either configuration has one. A change that
 *   deletes the last flow takes away the login that was served from it, so it
 *   is held to that.
 * - The sign-in calls otherwise: without a flow they are the only way in.
 *
 * @param options.login - Walks this one instead, whatever the files say.
 */
export async function chooseLogin(options: {
  configDir: string;
  baselineDir?: string;
  login?: "flow" | "calls";
}): Promise<ChosenLogin> {
  // Read whatever was asked for, so that a file with a mistake is never passed over.
  const app = await readApp(options.configDir);
  if (options.login) {
    return { kind: options.login };
  }
  if (app) {
    return { kind: "app", app };
  }
  const dirs = [options.configDir, ...(options.baselineDir ? [options.baselineDir] : [])];
  const flows = await Promise.all(dirs.map(hasFlows));
  return { kind: flows.includes(true) ? "flow" : "calls" };
}

/** @param dir - The folder that holds `.zitadel/`, which an app is started in. */
export function loginOf({ kind, app }: ChosenLogin, dir: string): Login {
  if (app) {
    return appLogin(app, dir);
  }
  return kind === "calls" ? signInCalls : storedFlow;
}
