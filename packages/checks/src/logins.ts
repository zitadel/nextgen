/**
 * Which login a run walks people through, and how it is opened. The list of
 * the checks asks the same, since which checks there are depends on it.
 */
import { appLogin } from "./app/index";
import { readApp, type AppSettings } from "./app/settings";
import { signInCalls } from "./calls/index";
import type { Login } from "./login";

/**
 * The logins the checks can walk: the sign-in calls, or the pages of the app
 * that `checks.json` names.
 */
export type LoginKind = "calls" | "app";

export interface ChosenLogin {
  kind: LoginKind;
  /** The app whose pages are walked, for `app`. */
  app?: AppSettings;
}

/**
 * The login of a configuration, for the change and for what was there before
 * it: a run compares settings, and people walk the same login under both.
 *
 * @param configDir - The folder that holds `.zitadel/`.
 */
export async function chooseLogin(configDir: string): Promise<ChosenLogin> {
  const app = await readApp(configDir);
  return app ? { kind: "app", app } : { kind: "calls" };
}

/** @param dir - The folder that holds `.zitadel/`, which an app is started in. */
export const loginOf = ({ app }: ChosenLogin, dir: string): Login =>
  app ? appLogin(app, dir) : signInCalls;
