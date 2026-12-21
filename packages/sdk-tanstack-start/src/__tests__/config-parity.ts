import type {
  ZitadelLoginConfig,
  ZitadelLogoutConfig,
  ZitadelSessionConfig,
} from "@zitadel/sdk-core/types";

import { expect } from "vitest";

/**
 * The project handle every parity config passes. Its coordinates differ from the discrete
 * `projectId` and `proxyPath` the configs also pass, so a wrapper that writes one to the element's
 * attribute and the other to its property leaves the element holding whichever write came last.
 */
const parityProject = { projectId: "proj-handle", proxyPath: "/__handle" };

/**
 * Every `<zitadel-login>` config key, each set to a distinct value. `Required<…>` makes `tsc` fail
 * here when a key is added to the config type, so a new key cannot skip the parity check.
 */
export const loginConfig: Required<ZitadelLoginConfig> = {
  project: parityProject,
  projectId: "proj-parity",
  proxyPath: "/__parity",
  variant: "page",
  theme: "dark",
  suppressHeader: true,
  suppressPasswordToggle: true,
  purpose: "register",
  flowName: "parity-flow",
  postSignInUrl: "/parity-after-login",
  forcePostSignInUrl: true,
  resumeFlowId: "flow_parity",
  locales: { en: { "identifier.title": "Parity" } },
  lang: "de",
  loginHint: "parity@example.com",
};

/**
 * Every `<zitadel-session>` config key, each set to a distinct value.
 */
export const sessionConfig: Required<ZitadelSessionConfig> = {
  project: parityProject,
  projectId: "proj-parity",
  proxyPath: "/__parity",
  postSignOutUrl: "/parity-after-sign-out",
  heading: "Parity heading",
  logoutLabel: "Parity sign out",
  variant: "page",
  theme: "dark",
  suppressHeader: true,
  locales: { en: { "signed-in.logout": "Parity leave" } },
  lang: "de",
};

/**
 * Every `<zitadel-logout>` config key, each set to a distinct value.
 */
export const logoutConfig: Required<ZitadelLogoutConfig> = {
  project: parityProject,
  projectId: "proj-parity",
  proxyPath: "/__parity",
  postSignOutUrl: "/parity-after-sign-out",
  theme: "dark",
  profileUrl: "https://app.example.com/account",
  locales: { en: { "logout.profile": "Parity account" } },
  lang: "de",
};

/**
 * The project coordinates the element holds: the handle's, which win over the discrete props.
 */
export const handleWins = {
  projectId: parityProject.projectId,
  proxyPath: parityProject.proxyPath,
};

/**
 * Reads the element's value of every key in a config.
 *
 * @param el - The widget element.
 * @param config - The config whose keys to read.
 * @returns The element's value for each key of `config`.
 */
export function elementValues(el: object, config: object): Record<string, unknown> {
  return Object.fromEntries(
    Object.keys(config).map((key) => {
      return [key, Reflect.get(el, key)];
    }),
  );
}

/**
 * Waits until a login widget shows its first step, so no request it started is still in flight
 * when the test ends.
 *
 * A widget removed from the page still acts on a late answer, and a later test that finishes every
 * flow (`applyTerminalResume()`) turns that answer into a navigation away from the test page. Remove
 * this once a removed widget stops acting on its requests (#3648).
 *
 * @param el - The `<zitadel-login>` element.
 * @returns Once the step, or the error that stopped it starting, is shown: the widget renders
 * only its loader until then.
 */
export async function firstStepShown(el: Element): Promise<void> {
  await expect
    .poll(() => {
      return el.shadowRoot?.querySelector("form") ?? null;
    })
    .not.toBeNull();
}
