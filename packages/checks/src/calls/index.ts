import type { Login } from "../login";
import { SignInCalls } from "./driver";
import { walkCalls } from "./walk";

/**
 * The sign-in calls an app's server makes when the app draws its own login:
 * whoever gets in walks them on a page that shows what each answer lists,
 * without a browser. It says what the project's settings let people do. What
 * the app's own pages make of the answers is for `appLogin` to say.
 */
export const signInCalls: Login = {
  async open(target, idp) {
    const calls = new SignInCalls(target);
    return {
      walk: (person, intent, facts) => walkCalls(calls, person, intent, facts, idp),
      async close() {},
    };
  },
};
