import type {
  ZitadelLoginConfig,
  ZitadelLogoutConfig,
  ZitadelSessionConfig,
} from "@zitadel/sdk-core/types";

/**
 * The project handle every parity config passes. Its coordinates differ from the discrete
 * `projectId` and `proxyPath` the configs also pass, so a wrapper that writes one to the element's
 * attribute and the other to its property leaves the element holding whichever write came last.
 */
export const parityProject = { projectId: "proj-handle", proxyPath: "/__handle" };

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
