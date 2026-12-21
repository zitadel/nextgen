import {
  ZitadelLogin,
  ZitadelLogout,
  ZitadelMyDetails,
  ZitadelMyPassword,
  ZitadelMyAccounts,
  ZitadelMyApps,
  ZitadelMyPasskeys,
  ZitadelMyDeletion,
  ZitadelMySessions,
  ZitadelMyProfile,
  ZitadelSession,
} from "@zitadel/components";
import { DISPATCHED_EVENTS } from "@zitadel/components/events";
import { describe, expect, it } from "vitest";

import {
  ZITADEL_MY_EVENT_HANDLERS,
  ZITADEL_MY_EVENTS,
  ZITADEL_LOGIN_EVENT_HANDLERS,
  ZITADEL_LOGIN_EVENTS,
  ZITADEL_LOGOUT_EVENT_HANDLERS,
  ZITADEL_LOGOUT_EVENTS,
  ZITADEL_SESSION_EVENT_HANDLERS,
  ZITADEL_SESSION_EVENTS,
  type ZitadelMyConfig,
  type ZitadelLoginConfig,
  type ZitadelLogoutConfig,
  type ZitadelSessionConfig,
  standardAttributes,
  widgetTags,
} from "../types.js";

/**
 * The element↔contract drift guard.
 *
 * `@zitadel/components` publishes the widget events its elements dispatch
 * ({@link DISPATCHED_EVENTS}, checked against its own source by its
 * `events.spec.ts`). This asserts that set is EXACTLY the SPA contract
 * ({@link ZITADEL_LOGIN_EVENTS} + {@link ZITADEL_LOGOUT_EVENTS} +
 * {@link ZITADEL_SESSION_EVENTS} + {@link ZITADEL_MY_EVENTS}, deduped —
 * `zitadel-signout` is shared by the logout menu and the session card). Adding or removing a widget event in the
 * elements therefore fails here until the contract is updated — and updating
 * the contract forces every SDK (via their contract-driven forwarding tests) to
 * wire or drop the event.
 */
describe("SPA widget contract ↔ @zitadel/components", () => {
  it("declares exactly the events the elements dispatch", () => {
    const declared = [
      ...new Set([
        ...ZITADEL_LOGIN_EVENTS,
        ...ZITADEL_LOGOUT_EVENTS,
        ...ZITADEL_SESSION_EVENTS,
        ...ZITADEL_MY_EVENTS,
      ]),
    ].sort();
    expect([...DISPATCHED_EVENTS].sort()).toEqual(declared);
  });

  it("maps every event to a distinct handler prop", () => {
    for (const handlers of [
      ZITADEL_LOGIN_EVENT_HANDLERS,
      ZITADEL_LOGOUT_EVENT_HANDLERS,
      ZITADEL_SESSION_EVENT_HANDLERS,
      ZITADEL_MY_EVENT_HANDLERS,
    ]) {
      const names = Object.values(handlers);
      expect(new Set(names).size).toBe(names.length);
    }
  });
});

/**
 * The tag names. `@zitadel/components` cannot depend on this package, so the
 * check lives here, where both are visible: the elements register under exactly
 * the names {@link widgetTags} defines, which every SDK reads instead of
 * spelling them out.
 */
describe("widget tags ↔ @zitadel/components", () => {
  it.each([
    ["login", ZitadelLogin],
    ["logout", ZitadelLogout],
    ["session", ZitadelSession],
    ["myProfile", ZitadelMyProfile],
    ["myPassword", ZitadelMyPassword],
    ["myAccounts", ZitadelMyAccounts],
    ["myApps", ZitadelMyApps],
    ["myPasskeys", ZitadelMyPasskeys],
    ["myDeletion", ZitadelMyDeletion],
    ["myDetails", ZitadelMyDetails],
    ["mySessions", ZitadelMySessions],
  ] as const)("registers the %s element under its tag", (widget, element) => {
    expect(customElements.get(widgetTags[widget])).toBe(element);
  });
});

/**
 * The element↔config drift guard for properties.
 *
 * The SPA SDK wrappers take their props from the config types in `types.ts`,
 * while the elements' real public properties are the Lit reactive properties
 * in `@zitadel/components`. Nothing tied the two together, so a property added
 * to an element (`resumeFlowId`) was silently missing from every wrapper. This
 * lives here, not in `@zitadel/components`, because the dependency points this
 * way: `sdk-core` already depends on the components (for the event guard
 * above) and the components never import `sdk-core`.
 *
 * Each `*_CONFIG_KEYS` object is checked against its config type by `satisfies
 * Record<keyof Config, …>`, so a key added to or removed from a config type
 * fails `tsc` until the list is updated, and the runtime tests then compare
 * the list with the element's `elementProperties`. A public element property
 * that is not a config key must be listed in `*_ELEMENT_ONLY` with a reason.
 */
const LOGIN_CONFIG_KEYS = {
  project: true,
  projectId: true,
  proxyPath: true,
  variant: true,
  theme: true,
  suppressHeader: true,
  suppressPasswordToggle: true,
  purpose: true,
  flowName: true,
  postSignInUrl: true,
  forcePostSignInUrl: true,
  resumeFlowId: true,
  loginHint: true,
  locales: true,
  lang: true,
} satisfies Record<keyof ZitadelLoginConfig, true>;

const SESSION_CONFIG_KEYS = {
  project: true,
  projectId: true,
  proxyPath: true,
  postSignOutUrl: true,
  heading: true,
  logoutLabel: true,
  variant: true,
  theme: true,
  suppressHeader: true,
  lang: true,
  locales: true,
} satisfies Record<keyof ZitadelSessionConfig, true>;

const LOGOUT_CONFIG_KEYS = {
  project: true,
  projectId: true,
  proxyPath: true,
  postSignOutUrl: true,
  theme: true,
  profileUrl: true,
  lang: true,
  locales: true,
} satisfies Record<keyof ZitadelLogoutConfig, true>;

const MY_CONFIG_KEYS = {
  project: true,
  projectId: true,
  proxyPath: true,
  lang: true,
  locales: true,
  signInUrl: true,
  variant: true,
  theme: true,
  suppressHeader: true,
} satisfies Record<keyof ZitadelMyConfig, true>;

const URL_REASON =
  "declarative full backend URL for plain HTML pages; SPA wrappers configure the backend through project or proxyPath";

const HANDLE_REASONS: Record<string, string> = {
  publishableKey:
    "declarative form of the project handle's publishableKey, which SPA wrappers pass inside project",
};

const LOGIN_ELEMENT_ONLY: Record<string, string> = {
  url: URL_REASON,
  ...HANDLE_REASONS,
  previewState: "operator preview mode, not part of the shared login config",
  previewSuccessStep: "operator preview mode, not part of the shared login config",
};

const SESSION_ELEMENT_ONLY: Record<string, string> = { url: URL_REASON, ...HANDLE_REASONS };

const LOGOUT_ELEMENT_ONLY: Record<string, string> = { url: URL_REASON, ...HANDLE_REASONS };

const MY_ELEMENT_ONLY: Record<string, string> = { url: URL_REASON, ...HANDLE_REASONS };

const MY_SECTION_ONLY: Record<string, string> = {
  ...MY_ELEMENT_ONLY,
  embedded:
    "set by <zitadel-my-profile> on the sections it draws as tabs; a wrapper renders each widget on its own",
};

type Declaration = { state?: boolean };
type ElementCtor = (
  | typeof ZitadelMyPassword
  | typeof ZitadelMyAccounts
  | typeof ZitadelMyApps
  | typeof ZitadelMyPasskeys
  | typeof ZitadelMyDeletion
  | typeof ZitadelMyProfile
  | typeof ZitadelMyDetails
  | typeof ZitadelMySessions
  | typeof ZitadelLogin
  | typeof ZitadelSession
  | typeof ZitadelLogout
) & {
  elementProperties: Map<PropertyKey, Declaration>;
};

/** Public reactive property names of an element (`@state` ones are internal). */
function publicProperties(ctor: ElementCtor, tag: string): string[] {
  document.createElement(tag);
  const names: string[] = [];
  for (const [prop, decl] of ctor.elementProperties) {
    if (!decl.state) {
      names.push(String(prop));
    }
  }
  return names;
}

describe("config types ↔ element properties", () => {
  describe.each([
    [widgetTags.login, ZitadelLogin, LOGIN_CONFIG_KEYS, LOGIN_ELEMENT_ONLY],
    [widgetTags.session, ZitadelSession, SESSION_CONFIG_KEYS, SESSION_ELEMENT_ONLY],
    [widgetTags.myPassword, ZitadelMyPassword, MY_CONFIG_KEYS, MY_SECTION_ONLY],
    [widgetTags.myAccounts, ZitadelMyAccounts, MY_CONFIG_KEYS, MY_SECTION_ONLY],
    [widgetTags.myApps, ZitadelMyApps, MY_CONFIG_KEYS, MY_SECTION_ONLY],
    [widgetTags.myPasskeys, ZitadelMyPasskeys, MY_CONFIG_KEYS, MY_SECTION_ONLY],
    [widgetTags.myDeletion, ZitadelMyDeletion, MY_CONFIG_KEYS, MY_SECTION_ONLY],
    [widgetTags.logout, ZitadelLogout, LOGOUT_CONFIG_KEYS, LOGOUT_ELEMENT_ONLY],
    [widgetTags.myProfile, ZitadelMyProfile, MY_CONFIG_KEYS, MY_ELEMENT_ONLY],
    [widgetTags.myDetails, ZitadelMyDetails, MY_CONFIG_KEYS, MY_SECTION_ONLY],
    [widgetTags.mySessions, ZitadelMySessions, MY_CONFIG_KEYS, MY_SECTION_ONLY],
  ] as const)("<%s>", (tag, ctor, configKeys, elementOnly) => {
    const properties = publicProperties(ctor as ElementCtor, tag);

    it("has public properties to compare", () => {
      expect(properties.length).toBeGreaterThan(0);
    });

    it("represents every public property as a config key or a justified exclusion", () => {
      const unaccounted = properties.filter(
        (name) => !(name in configKeys) && !(name in elementOnly),
      );
      expect(unaccounted).toEqual([]);
    });

    it("backs every config key with an element property", () => {
      const missing = Object.keys(configKeys).filter((key) => !properties.includes(key));
      expect(missing).toEqual([]);
    });

    it("lists only real element properties that are not config keys as exclusions", () => {
      const stale = Object.keys(elementOnly).filter(
        (name) => !properties.includes(name) || name in configKeys,
      );
      expect(stale).toEqual([]);
    });

    it("gives every exclusion a reason", () => {
      for (const [name, reason] of Object.entries(elementOnly)) {
        expect(reason.trim(), `reason for ${name}`).not.toBe("");
      }
    });
  });
});

/**
 * The standard attributes and the widget props are disjoint by construction: a
 * wrapper hands the element the standard attributes besides its own props, so
 * if a widget prop shared a name with one, the wrapper would shadow it.
 */
describe("standard attributes ↔ widget props", () => {
  it.each([
    ["ZitadelLogin", LOGIN_CONFIG_KEYS, ZITADEL_LOGIN_EVENT_HANDLERS],
    ["ZitadelMyPassword", MY_CONFIG_KEYS, ZITADEL_MY_EVENT_HANDLERS],
    ["ZitadelMyAccounts", MY_CONFIG_KEYS, ZITADEL_MY_EVENT_HANDLERS],
    ["ZitadelMyApps", MY_CONFIG_KEYS, ZITADEL_MY_EVENT_HANDLERS],
    ["ZitadelMyPasskeys", MY_CONFIG_KEYS, ZITADEL_MY_EVENT_HANDLERS],
    ["ZitadelMyDeletion", MY_CONFIG_KEYS, ZITADEL_MY_EVENT_HANDLERS],
    ["ZitadelLogout", LOGOUT_CONFIG_KEYS, ZITADEL_LOGOUT_EVENT_HANDLERS],
    ["ZitadelSession", SESSION_CONFIG_KEYS, ZITADEL_SESSION_EVENT_HANDLERS],
    ["ZitadelMyProfile", MY_CONFIG_KEYS, ZITADEL_MY_EVENT_HANDLERS],
    ["ZitadelMyDetails", MY_CONFIG_KEYS, ZITADEL_MY_EVENT_HANDLERS],
    ["ZitadelMySessions", MY_CONFIG_KEYS, ZITADEL_MY_EVENT_HANDLERS],
  ] as const)("%s has no prop that is a standard attribute", (_widget, configKeys, handlers) => {
    const props = {
      ...configKeys,
      ...Object.fromEntries(Object.values(handlers).map((n) => [n, true])),
    };
    expect(standardAttributes(props)).toEqual({});
  });
});
