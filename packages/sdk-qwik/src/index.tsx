import type {
  ZitadelLogin as ZitadelLoginElement,
  ZitadelLogout as ZitadelLogoutElement,
  ZitadelMyDetails as ZitadelMyDetailsElement,
  ZitadelMyPassword as ZitadelMyPasswordElement,
  ZitadelMyAccounts as ZitadelMyAccountsElement,
  ZitadelMyApps as ZitadelMyAppsElement,
  ZitadelMyPasskeys as ZitadelMyPasskeysElement,
  ZitadelMyDeletion as ZitadelMyDeletionElement,
  ZitadelMySessions as ZitadelMySessionsElement,
  ZitadelMyProfile as ZitadelMyProfileElement,
  ZitadelSession as ZitadelSessionElement,
} from "@zitadel/components";
import type {
  ZitadelLoginConfig,
  ZitadelLoginHandlers,
  ZitadelLogoutConfig,
  ZitadelLogoutHandlers,
  ZitadelMyConfig,
  ZitadelMyHandlers,
  ZitadelSessionConfig,
  ZitadelSessionHandlers,
} from "@zitadel/sdk-core/types";

/*
 * Registers <zitadel-login>, <zitadel-logout>, <zitadel-session> and the <zitadel-my-*> account
 * widgets in the browser.
 * The edge build of the components package has no elements, so this does nothing there.
 */
import "@zitadel/components";
import {
  component$,
  Slot,
  createSignal,
  isServer,
  useSignal,
  useVisibleTask$,
  type JSXOutput,
  type QRL,
  type Signal,
} from "@qwik.dev/core";
import { sessionGate, sessionStore } from "@zitadel/sdk-core/session";
import { standardAttributes, widgetTags, withDetail } from "@zitadel/sdk-core/types";
import {
  configureZitadel,
  getApi,
  getZitadelConfig,
  type ZitadelConfig,
  type ZitadelProject,
} from "@zitadel/sdk-core/config";

import type { ZitadelWidgetAttributes } from "./types.js";

/**
 * Re-exports {@link configureZitadel}, {@link getApi} and {@link getZitadelConfig} from
 * `@zitadel/sdk-core/config`, so an app wires the API client from this one package.
 *
 * {@link configureZitadel} sets the project the SDK talks to and returns the project handle,
 * {@link getApi} returns the configured API client, and {@link getZitadelConfig} reads the
 * configuration back. They exist here so a Qwik app configures the SDK from this one package.
 *
 * @example
 * ```ts
 * import { configureZitadel } from "@zitadel/sdk-qwik";
 *
 * export const project = configureZitadel({ projectId: "my-project", proxyPath: "/__nextgen" });
 * ```
 */
export { configureZitadel, getApi, getZitadelConfig };
export type { ZitadelConfig, ZitadelProject };

export { sessionStore } from "@zitadel/sdk-core/session";
export type {
  ZitadelClientSession,
  ZitadelSessionError,
  ZitadelSessionErrorCode,
  ZitadelSessionSnapshot,
  ZitadelSessionStatus,
  ZitadelSessionStore,
} from "@zitadel/sdk-core/session";

/*
 * The session actions. Reading the session is a hook; signing in and signing out are plain
 * functions that run in the browser only.
 */
export { signIn, signOut } from "@zitadel/sdk-core/session";
export type { ZitadelSignInOptions, ZitadelSignOutOptions } from "@zitadel/sdk-core/session";
export { useSession } from "./hooks/session.js";
export type { ZitadelSessionResult } from "./hooks/types.js";
export { useUser } from "./hooks/user.js";
export {
  useMyProfile,
  useMyUserSchema,
  useMySessionDetails,
  useMySessions,
  useMyPasskeys,
  useMyIdentityLinks,
  useMyConsents,
  useMyPasswordState,
  useMyAccessTokens,
  useMyTeams,
} from "./hooks/me.js";
export type { ZitadelUserResult } from "./hooks/types.js";
export { userStore } from "@zitadel/sdk-core/session";
export type {
  ZitadelUserSnapshot,
  ZitadelUserStore,
} from "@zitadel/sdk-core/session";
export type {
  ZitadelFlowPurpose,
  ZitadelFlowStep,
  ZitadelFlowBehavior,
  ZitadelFlowCompleteDetail,
  ZitadelFlowErrorDetail,
  ZitadelFlowInputDetail,
  ZitadelFlowRedirectDetail,
  ZitadelFlowStepDetail,
  ZitadelSignoutDetail,
  ZitadelSessionErrorDetail,
  ZitadelProfileUpdateDetail,
} from "./types.js";

/*
 * Re-exported so scaffolded apps can wire the business copy overlay without a
 * direct @zitadel/components dependency (strict package managers reject those).
 */
export { businessLocales } from "@zitadel/components";

/**
 * Assigns a widget config value to the element as a DOM property.
 *
 * An `undefined` value is assigned too, not skipped. The widget elements restore their own default
 * when a property is unset, so a cleared prop, for example the session card's heading, goes back
 * to "Signed in as" instead of keeping its last value.
 *
 * Qwik 2 binds custom-element JSX props as attributes only, because its client renderer has no
 * property-setting path for elements. The widgets expose their config as property-only members
 * (`project` and `locales` are not attribute-backed) or as camelCase properties backed by
 * kebab-case attributes (`projectId` and `project-id`). Neither survives Qwik's lower-cased
 * attribute binding, so all configuration is applied imperatively on the element by the binders.
 *
 * @typeParam E - The element type.
 * @typeParam K - A property key of the element.
 * @param el - The widget element to write to.
 * @param key - The property to assign.
 * @param value - The value to assign, or `undefined` to restore the element's default.
 */
function setProp<E extends Element, K extends keyof E>(
  el: E,
  key: K,
  value: E[K] | undefined,
): void {
  el[key] = value as E[K];
}

/**
 * The attribute-backed config of a widget, as a record from attribute name to value.
 *
 * It is emitted declaratively in the JSX. Under server rendering in Qwik Router the widget arrives
 * as server-rendered markup and Qwik resumes it instead of re-rendering, so the `ref` binder never
 * runs, and the visible task re-binds only after the widget has upgraded and rendered "requires a
 * configured project" (and booted a `login` flow on a register page). Attributes are serialized
 * into the server HTML, so the widget reads them the moment it upgrades.
 *
 * Qwik renders lower-case kebab-case attributes verbatim. An `undefined` value omits the
 * attribute, and a boolean attribute is present or absent. The property binders still run in the
 * browser, so property-only config (the full project handle, `locales`) is applied on top.
 */
type Attrs = Record<string, string | undefined>;

/**
 * Builds the project attributes shared by every widget.
 *
 * The project handle wins over the discrete `projectId` and `proxyPath` props when both are set.
 * The `publishable-key` attribute is browser-safe by design, so it can ride in server markup.
 * Without it a resumed widget would start its first flow, or run a single-sign-on handoff
 * exchange, with no bearer token before the property handle is restored in the browser.
 *
 * @param props - The project handle and the discrete project props.
 * @returns The project attributes, with unset values omitted.
 */
function projectAttrs(props: {
  readonly project?: ZitadelProject;
  readonly projectId?: string;
  readonly proxyPath?: string;
}): Attrs {
  return {
    "project-id": props.project?.projectId ?? props.projectId,
    "proxy-path": proxyPathAttr(props.project?.proxyPath ?? props.proxyPath),
    url: props.project?.url,
    // Browser-safe by construction, so it can ride in server markup.
    // Without it a resumed widget would start its first flow, or run an SSO
    // handoff exchange, with no bearer before the property handle is restored.
    "publishable-key": props.project?.publishableKey,
  };
}

/**
 * Maps a proxy path to the value its attribute must carry.
 *
 * An explicit empty proxy path means the origin root, because the API client strips trailing
 * slashes. A widget, however, treats an empty `proxy-path` attribute as unset and falls back to
 * `/__nextgen`. The value `/` survives that and normalizes to the root.
 *
 * @param path - The proxy path, or `undefined` when unset.
 * @returns `/` for an empty path, otherwise the path unchanged.
 */
function proxyPathAttr(path: string | undefined): string | undefined {
  return path === "" ? "/" : path;
}

/**
 * Maps a boolean prop to a boolean attribute value.
 *
 * @param value - The prop value.
 * @returns An empty string (attribute present) when `true`, otherwise `undefined` (omitted).
 */
function flag(value: boolean | undefined): string | undefined {
  return value ? "" : undefined;
}

/**
 * Builds the server-renderable attributes of the sign-in widget.
 *
 * The purpose defaults to `login`. The resume flow handle is emitted so a resumed widget boots
 * with it instead of starting a new flow.
 *
 * @param props - The sign-in props.
 * @returns The attributes, with unset values omitted.
 */
function loginAttrs(props: ZitadelLoginProps): Attrs {
  return {
    ...projectAttrs(props),
    purpose: props.purpose ?? "login",
    "flow-name": props.flowName,
    "post-sign-in-url": props.postSignInUrl || undefined,
    "login-hint": props.loginHint || undefined,
    "force-post-sign-in-url": flag(props.forcePostSignInUrl),
    // Without it a resumed widget would boot with no handle and start a new flow.
    "resume-flow-id": props.resumeFlowId || undefined,
    variant: props.variant,
    theme: props.theme,
    "suppress-header": flag(props.suppressHeader),
    "suppress-password-toggle": flag(props.suppressPasswordToggle),
    lang: props.lang,
  };
}

/**
 * Builds the server-renderable attributes of the sign-out widget.
 *
 * @param props - The sign-out props.
 * @returns The attributes, with unset values omitted.
 */
function logoutAttrs(props: ZitadelLogoutProps): Attrs {
  return {
    ...projectAttrs(props),
    "post-sign-out-url": props.postSignOutUrl || undefined,
    "profile-url": props.profileUrl || undefined,
    lang: props.lang,
    theme: props.theme,
  };
}

/**
 * Builds the server-renderable attributes of the session widget.
 *
 * @param props - The session props.
 * @returns The attributes, with unset values omitted.
 */
function sessionAttrs(props: ZitadelSessionProps): Attrs {
  return {
    ...projectAttrs(props),
    "post-sign-out-url": props.postSignOutUrl || undefined,
    lang: props.lang,
    heading: props.heading,
    "logout-label": props.logoutLabel,
    variant: props.variant,
    theme: props.theme,
    "suppress-header": flag(props.suppressHeader),
  };
}

/**
 * What one `<zitadel-my-*>` wrapper is made of.
 *
 * Every `<zitadel-my-*>` element shares its events, so the listeners are written once in
 * {@link useMyWidget} and an entry names only what differs.
 *
 * @example
 * ```ts
 * const entry: MyWidgetEntry = MY_PROFILE;
 * ```
 */
type MyWidgetEntry = {
  /**
   * The custom element the wrapper renders.
   */
  readonly tag:
    | typeof widgetTags.myProfile
    | typeof widgetTags.myDetails
    | typeof widgetTags.mySessions
    | typeof widgetTags.myPassword
    | typeof widgetTags.myAccounts
    | typeof widgetTags.myApps
    | typeof widgetTags.myPasskeys
    | typeof widgetTags.myDeletion;
  /**
   * The string props that are both server-rendered attributes and element properties.
   */
  readonly attributes: readonly ("variant" | "theme" | "lang")[];
};

/**
 * The entry of the account page.
 */
const MY_PROFILE: MyWidgetEntry = {
  tag: widgetTags.myProfile,
  attributes: ["variant", "theme", "lang"],
};

/**
 * The entry of the details element.
 */
const MY_DETAILS: MyWidgetEntry = {
  tag: widgetTags.myDetails,
  attributes: ["variant", "theme", "lang"],
};

/**
 * The entry of the sessions element.
 */
const MY_SESSIONS: MyWidgetEntry = {
  tag: widgetTags.mySessions,
  attributes: ["variant", "theme", "lang"],
};

/**
 * The entry of the password element.
 */
const MY_PASSWORD: MyWidgetEntry = {
  tag: widgetTags.myPassword,
  attributes: ["variant", "theme", "lang"],
};

/**
 * The entry of the accounts element.
 */
const MY_ACCOUNTS: MyWidgetEntry = {
  tag: widgetTags.myAccounts,
  attributes: ["variant", "theme", "lang"],
};

/**
 * The entry of the apps element.
 */
const MY_APPS: MyWidgetEntry = {
  tag: widgetTags.myApps,
  attributes: ["variant", "theme", "lang"],
};

/**
 * The entry of the passkeys element.
 */
const MY_PASSKEYS: MyWidgetEntry = {
  tag: widgetTags.myPasskeys,
  attributes: ["variant", "theme", "lang"],
};

/**
 * The entry of the deletion element.
 */
const MY_DELETION: MyWidgetEntry = {
  tag: widgetTags.myDeletion,
  attributes: ["variant", "theme", "lang"],
};

/**
 * Builds the server-renderable attributes of a `<zitadel-my-*>` widget.
 *
 * @param entry - The entry of the element.
 * @param props - The widget props.
 * @returns The attributes, with unset values omitted.
 */
function myAttrs(entry: MyWidgetEntry, props: ZitadelMyConfig): Attrs {
  return {
    ...projectAttrs(props),
    ...Object.fromEntries(entry.attributes.map((name) => [name, props[name]])),
    "suppress-header": flag(props.suppressHeader),
    "sign-in-url": props.signInUrl || undefined,
  };
}

/**
 * Applies the `<zitadel-login>` configuration to the element as DOM properties.
 *
 * This is the only place property-only config, such as the project handle, reaches the widget.
 * It runs in the `ref` callback at mount and again in the visible task whenever a prop changes.
 *
 * Boolean props are written as concrete booleans and the resume flow handle as a concrete string.
 * An `undefined` value would not clear the old state, so going from a handle or from `true` back
 * to unset would keep the previous value.
 *
 * @param el - The widget element.
 * @param props - The props to apply.
 */
function bindLoginConfig(el: ZitadelLoginElement, props: ZitadelLoginProps): void {
  setProp(el, "project", props.project);
  setProp(el, "projectId", props.project?.projectId ?? props.projectId);
  setProp(el, "proxyPath", proxyPathAttr(props.project?.proxyPath ?? props.proxyPath));
  setProp(el, "purpose", props.purpose ?? "login");
  setProp(el, "flowName", props.flowName);
  setProp(el, "postSignInUrl", props.postSignInUrl);
  // A concrete boolean, for the reason `suppressPasswordToggle` gives below.
  setProp(el, "forcePostSignInUrl", props.forcePostSignInUrl === true);
  // A concrete string, not the raw prop: `setProp` skips `undefined`, so
  // going from a handle back to unset would otherwise keep the old handle.
  setProp(el, "resumeFlowId", props.resumeFlowId ?? "");
  setProp(el, "variant", props.variant);
  setProp(el, "theme", props.theme);
  setProp(el, "suppressHeader", props.suppressHeader === true);
  // A concrete boolean, not the raw prop: `setProp` skips `undefined`, so
  // going from `true` back to unset would otherwise leave the toggle hidden.
  setProp(el, "suppressPasswordToggle", props.suppressPasswordToggle === true);
  setProp(el, "locales", props.locales);
  setProp(el, "lang", props.lang);
}

/**
 * Applies the `<zitadel-logout>` configuration to the element as DOM properties.
 *
 * This is the only place property-only config, such as the project handle, reaches the widget.
 * It runs in the `ref` callback at mount and again in the visible task whenever a prop changes.
 * @param el - The widget element.
 * @param props - The props to apply.
 */
function bindLogoutConfig(el: ZitadelLogoutElement, props: ZitadelLogoutProps): void {
  setProp(el, "project", props.project);
  setProp(el, "projectId", props.project?.projectId ?? props.projectId);
  setProp(el, "proxyPath", proxyPathAttr(props.project?.proxyPath ?? props.proxyPath));
  setProp(el, "postSignOutUrl", props.postSignOutUrl);
  setProp(el, "theme", props.theme);
  setProp(el, "locales", props.locales);
  setProp(el, "lang", props.lang);
}

/**
 * Applies the `<zitadel-session>` configuration to the element as DOM properties.
 *
 * This is the only place property-only config, such as the project handle, reaches the widget.
 * It runs in the `ref` callback at mount and again in the visible task whenever a prop changes.
 * @param el - The widget element.
 * @param props - The props to apply.
 */
function bindSessionConfig(el: ZitadelSessionElement, props: ZitadelSessionProps): void {
  setProp(el, "project", props.project);
  setProp(el, "projectId", props.project?.projectId ?? props.projectId);
  setProp(el, "proxyPath", proxyPathAttr(props.project?.proxyPath ?? props.proxyPath));
  setProp(el, "postSignOutUrl", props.postSignOutUrl);
  setProp(el, "heading", props.heading);
  setProp(el, "logoutLabel", props.logoutLabel);
  setProp(el, "variant", props.variant);
  setProp(el, "theme", props.theme);
  setProp(el, "suppressHeader", props.suppressHeader === true);
  setProp(el, "locales", props.locales);
  setProp(el, "lang", props.lang);
}

/**
 * Applies the configuration of a `<zitadel-my-*>` element to it as DOM properties.
 *
 * This is the only place property-only config, such as the project handle, reaches the widget.
 * It runs in the `ref` callback at mount and again in the visible task whenever a prop changes.
 *
 * @param el - The widget element.
 * @param entry - The entry of the element.
 * @param props - The props to apply.
 */
function bindMyConfig(
  el:
    | ZitadelMyProfileElement
    | ZitadelMyDetailsElement
    | ZitadelMySessionsElement
    | ZitadelMyPasswordElement
    | ZitadelMyAccountsElement
    | ZitadelMyAppsElement
    | ZitadelMyPasskeysElement
    | ZitadelMyDeletionElement,
  entry: MyWidgetEntry,
  props: ZitadelMyConfig,
): void {
  setProp(el, "project", props.project);
  setProp(el, "projectId", props.project?.projectId ?? props.projectId);
  setProp(el, "proxyPath", proxyPathAttr(props.project?.proxyPath ?? props.proxyPath));
  for (const name of entry.attributes) {
    setProp(el, name, props[name]);
  }
  setProp(el, "locales", props.locales);
  setProp(el, "suppressHeader", props.suppressHeader === true);
  setProp(el, "signInUrl", props.signInUrl);
}

/**
 * Turns the plain-callback handlers of the shared single-page-app contract into Qwik props.
 *
 * Every handler becomes an optional QRL and its name gets a `$` suffix, so `onFlowComplete`
 * becomes `onFlowComplete$`. Qwik can pass a function across the server and browser boundary only
 * as a QRL, a lazily loaded and serializable reference, which is why the props carry the suffix.
 * Deriving the prop set from the handlers in `@zitadel/sdk-core` means it cannot drift from the
 * events the widget emits: a new event in the contract surfaces here as a new `on...$` prop with no
 * change to this package.
 *
 * A QRL loads lazily, so its code may not have run when the event fires. The widget does not wait
 * for a Qwik callback before it navigates, so async work a callback starts can be cut off when the
 * page changes. Finish that work before the navigation, or do not rely on it.
 *
 * @typeParam H - A handler record from `@zitadel/sdk-core`, such as `ZitadelLoginHandlers`.
 */
type Qrlify<H> = {
  readonly [K in keyof H as `${K & string}$`]?: H[K] extends ((detail: infer D) => void) | undefined
    ? QRL<(detail: D) => void>
    : never;
};

/**
 * The props of {@link ZitadelLogin}.
 *
 * It combines the shared sign-in configuration from `@zitadel/sdk-core`, the standard HTML
 * attributes, the `on...$` QRL callbacks derived from the sign-in handlers, and
 * `ref`.
 *
 * Supply the project through `project` (the project handle that {@link configureZitadel}
 * returns), or through the discrete `projectId` and `proxyPath` props. The widget uses whichever
 * is present, and the handle wins when both are set.
 *
 * A callback may return a promise, but the widget does not wait for it: each handler is a Qwik QRL
 * that loads lazily, so the widget can navigate before the handler has run and registered its
 * `waitUntil`, and async work the callback starts can be cut off when the page changes. Only `zitadel-flow-complete`, `zitadel-flow-redirect` and
 * `zitadel-signout` navigate; the other events carry no `waitUntil`, so nothing waits for them.
 *
 * @example
 * ```tsx
 * const props: ZitadelLoginProps = {
 *   project,
 *   purpose: "register",
 *   onFlowComplete$: $(async (detail) => {
 *     await exchangeHandoff(detail.handoff_token);
 *   }),
 * };
 * ```
 */
export type ZitadelLoginProps = ZitadelLoginConfig &
  ZitadelWidgetAttributes &
  Qrlify<ZitadelLoginHandlers> & {
    /**
     * A signal that receives the underlying `<zitadel-login>` element once it mounts.
     *
     * Use it for code that needs the element itself, for example to focus it or call its methods.
     * It plays the role of a forwarded ref in other frameworks: Qwik cannot hand a ref to a custom
     * element any other way, and the component fills the signal next to its own host signal, so
     * event forwarding keeps working. The value is `undefined` until the element mounts, and on
     * the server. Left unset, nothing is exposed.
     *
     * @example
     * ```tsx
     * const login = useSignal<ZitadelLoginElement>();
     * <ZitadelLogin project={project} ref={login} />;
     * ```
     */
    readonly ref?: Signal<ZitadelLoginElement | undefined>;
  };

/**
 * Renders the `<zitadel-login>` sign-in widget: the whole login flow in one element, driven by the
 * Zitadel flow API through the same-origin proxy path.
 *
 * Use it on a login or register page, with `purpose` choosing which. For a bare sign-out button
 * use {@link ZitadelLogout}, and for a signed-in card use {@link ZitadelSession}.
 *
 * The element is written statically in the component's JSX, not built at render time. Its
 * attribute-backed configuration (`project-id`, `proxy-path`, `url`, `publishable-key`, `purpose`,
 * `flow-name`, `resume-flow-id` and the rest) is emitted into the server-rendered markup, so a
 * resumed widget can read it the moment it upgrades. The publishable key is browser-safe by
 * design. Property-only configuration (the full project handle, `locales`) is applied in the
 * browser: Qwik 2 binds custom-element props as attributes only, so a `ref` callback assigns the
 * DOM properties at mount, before the widget's first render, and a visible task re-applies them
 * whenever a prop changes and wires the native listeners that forward the widget's `zitadel-*`
 * events to the `on...$` callbacks.
 *
 * Callbacks are QRLs, which Qwik loads the first time an event needs them. The widget does not wait
 * for a Qwik callback before it navigates, so async work a callback starts can be cut off when the
 * page changes. An unset or empty `resumeFlowId` and `postSignInUrl` write no attribute, a `false`
 * flag writes none, and an empty `proxyPath` is written as `/`.
 *
 * The element is defined only in the browser. On the server, and on edge runtimes without a DOM,
 * the component renders the unknown tag with its attributes.
 *
 * @example
 * ```tsx
 * import { ZitadelLogin } from "@zitadel/sdk-qwik";
 *
 * export default () => (
 *   <ZitadelLogin
 *     project={{ projectId: "my-project", proxyPath: "/__nextgen" }}
 *     onFlowComplete$={async () => {
 *       await markSignedIn();
 *     }}
 *   />
 * );
 * ```
 *
 * @see {@link ZitadelLoginProps}
 */
export const ZitadelLogin = component$<ZitadelLoginProps>((props) => {
  // The standard HTML attributes are the only extra props the element takes.
  const attributes = standardAttributes(props);
  const host = useSignal<ZitadelLoginElement>();
  // biome-ignore lint/correctness/noQwikUseVisibleTask: wrapping a web component needs an imperative mount task to set DOM properties and wire native listeners Qwik's declarative APIs cannot express.
  useVisibleTask$(
    ({ track }) => {
      const el = track(() => host.value);
      if (!el) {
        return;
      }
      // Re-run whenever any prop changes, then re-apply the config reactively.
      track(() => ({ ...props }));
      bindLoginConfig(el, props);
    },
    { strategy: "document-ready" },
  );
  return (
    <zitadel-login
      {...attributes}
      onZitadel-flow-step$={(event) => withDetail(event, props.onFlowStep$)}
      onZitadel-flow-input$={(event) => withDetail(event, props.onFlowInput$)}
      onZitadel-flow-complete$={(event) => withDetail(event, props.onFlowComplete$)}
      onZitadel-flow-redirect$={(event) => withDetail(event, props.onFlowRedirect$)}
      onZitadel-flow-error$={(event) => withDetail(event, props.onFlowError$)}
      ref={(el) => {
        host.value = el;
        if (props.ref) {
          props.ref.value = el;
        }
        bindLoginConfig(el, props);
      }}
      {...loginAttrs(props)}
    />
  );
});

/**
 * The props of {@link ZitadelLogout}.
 *
 * It combines the shared sign-out configuration from `@zitadel/sdk-core`, the standard HTML
 * attributes, the `onSignout$` QRL callback, and `ref`.
 *
 * Supply the project through `project` (the project handle that {@link configureZitadel}
 * returns), or through the discrete `projectId` and `proxyPath` props. The widget uses whichever
 * is present, and the handle wins when both are set. `onSignout$` may be async, but the widget does
 * not wait for it: a Qwik callback loads lazily, so async work it starts can be cut off.
 */
export type ZitadelLogoutProps = ZitadelLogoutConfig &
  ZitadelWidgetAttributes &
  Qrlify<ZitadelLogoutHandlers> & {
    /**
     * A signal that receives the underlying `<zitadel-logout>` element once it mounts.
     *
     * Use it for code that needs the element itself. It plays the role of a forwarded ref in other
     * frameworks, and the component fills the signal next to its own host signal, so event
     * forwarding keeps working. The value is `undefined` until the element mounts, and on the
     * server. Left unset, nothing is exposed.
     */
    readonly ref?: Signal<ZitadelLogoutElement | undefined>;
  };

/**
 * Renders the `<zitadel-logout>` widget: a sign-out button that ends the session through the
 * same-origin proxy path and then sends the browser to `postSignOutUrl`.
 *
 * Use it wherever a bare "Sign out" action is enough. To also show who is signed in, use
 * {@link ZitadelSession}.
 *
 * Like {@link ZitadelLogin}, the element is static in the JSX and its attribute-backed config rides in
 * the server-rendered markup. The property-only config is applied in the browser. A callback is a QRL
 * that Qwik loads the first time it is needed, and the widget does not wait for it before it
 * navigates. An empty `postSignOutUrl` writes no attribute.
 *
 * @example
 * ```tsx
 * import { ZitadelLogout } from "@zitadel/sdk-qwik";
 *
 * export default () => (
 *   <ZitadelLogout
 *     project={project}
 *     postSignOutUrl="/login"
 *     onSignout$={async () => {
 *       await clearCache();
 *     }}
 *   />
 * );
 * ```
 *
 * @see {@link ZitadelLogoutProps}
 */
export const ZitadelLogout = component$<ZitadelLogoutProps>((props) => {
  // The standard HTML attributes are the only extra props the element takes.
  const attributes = standardAttributes(props);
  const host = useSignal<ZitadelLogoutElement>();
  // biome-ignore lint/correctness/noQwikUseVisibleTask: wrapping a web component needs an imperative mount task to set DOM properties and wire native listeners Qwik's declarative APIs cannot express.
  useVisibleTask$(
    ({ track }) => {
      const el = track(() => host.value);
      if (!el) {
        return;
      }
      track(() => ({ ...props }));
      bindLogoutConfig(el, props);
    },
    { strategy: "document-ready" },
  );
  return (
    <zitadel-logout
      {...attributes}
      onZitadel-signout$={(event) => withDetail(event, props.onSignout$)}
      onZitadel-session-error$={(event) => withDetail(event, props.onSessionError$)}
      ref={(el) => {
        host.value = el;
        if (props.ref) {
          props.ref.value = el;
        }
        bindLogoutConfig(el, props);
      }}
      {...logoutAttrs(props)}
    >
      <Slot />
    </zitadel-logout>
  );
});

/**
 * The props of {@link ZitadelSession}.
 *
 * It combines the shared session configuration from `@zitadel/sdk-core`, the standard HTML
 * attributes, the `onSignout$` QRL callback, and `ref`.
 *
 * Supply the project through `project` (the project handle that {@link configureZitadel}
 * returns), or through the discrete `projectId` and `proxyPath` props. The widget uses whichever
 * is present, and the handle wins when both are set. `onSignout$` may be async, but the widget does
 * not wait for it: a Qwik callback loads lazily, so async work it starts can be cut off.
 */
export type ZitadelSessionProps = ZitadelSessionConfig &
  ZitadelWidgetAttributes &
  Qrlify<ZitadelSessionHandlers> & {
    /**
     * A signal that receives the underlying `<zitadel-session>` element once it mounts.
     *
     * Use it for code that needs the element itself. The value is `undefined` until the element
     * mounts, and on the server. Left unset, nothing is exposed.
     */
    readonly ref?: Signal<ZitadelSessionElement | undefined>;
  };

/**
 * Renders the `<zitadel-session>` widget: the post-sign-in "signed in as" card with a sign-out
 * button.
 *
 * Use it on pages that confirm who is signed in. For a bare sign-out button use
 * {@link ZitadelLogout}.
 *
 * Like {@link ZitadelLogin}, the element is static in the JSX and its attribute-backed config rides in
 * the server-rendered markup. The property-only config is applied in the browser. A callback is a QRL
 * that Qwik loads the first time it is needed, and the widget does not wait for it before it
 * navigates. An empty `postSignOutUrl` writes no attribute.
 *
 * @example
 * ```tsx
 * import { ZitadelSession } from "@zitadel/sdk-qwik";
 *
 * export default () => <ZitadelSession project={project} heading="Welcome back" />;
 * ```
 *
 * @see {@link ZitadelSessionProps}
 */
export const ZitadelSession = component$<ZitadelSessionProps>((props) => {
  // The standard HTML attributes are the only extra props the element takes.
  const attributes = standardAttributes(props);
  const host = useSignal<ZitadelSessionElement>();
  // biome-ignore lint/correctness/noQwikUseVisibleTask: wrapping a web component needs an imperative mount task to set DOM properties and wire native listeners Qwik's declarative APIs cannot express.
  useVisibleTask$(
    ({ track }) => {
      const el = track(() => host.value);
      if (!el) {
        return;
      }
      track(() => ({ ...props }));
      bindSessionConfig(el, props);
    },
    { strategy: "document-ready" },
  );
  return (
    <zitadel-session
      {...attributes}
      onZitadel-signout$={(event) => withDetail(event, props.onSignout$)}
      onZitadel-session-error$={(event) => withDetail(event, props.onSessionError$)}
      ref={(el) => {
        host.value = el;
        if (props.ref) {
          props.ref.value = el;
        }
        bindSessionConfig(el, props);
      }}
      {...sessionAttrs(props)}
    >
      <Slot />
    </zitadel-session>
  );
});

/**
 * The props of {@link ZitadelMyProfile}.
 *
 * It combines the shared configuration from `@zitadel/sdk-core`, the standard HTML attributes, the
 * `onSignout$`, `onSessionError$` and `onProfileUpdate$` QRL callbacks, and `ref`.
 *
 * Supply the project through `project` (the project handle that {@link configureZitadel}
 * returns), or through the discrete `projectId` and `proxyPath` props. The widget uses whichever
 * is present, and the handle wins when both are set.
 *
 * A callback may return a promise, but the widget does not wait for it: each handler is a Qwik QRL
 * that loads lazily, so the widget can navigate before the handler has run, and async work the
 * callback starts can be cut off when the page changes.
 *
 * @example
 * ```tsx
 * const props: ZitadelMyProfileProps = { project, variant: "page" };
 * ```
 */
export type ZitadelMyProfileProps = ZitadelMyConfig &
  ZitadelWidgetAttributes &
  Qrlify<ZitadelMyHandlers> & {
    /**
     * A signal that receives the underlying `<zitadel-my-profile>` element once it mounts.
     *
     * Use it for code that needs the element itself. The value is `undefined` until the element
     * mounts, and on the server. Left unset, nothing is exposed.
     */
    readonly ref?: Signal<ZitadelMyProfileElement | undefined>;
  };

/**
 * The props of {@link ZitadelMyDetails}.
 *
 * It combines the shared configuration from `@zitadel/sdk-core`, the standard HTML attributes, the
 * `onSignout$`, `onSessionError$` and `onProfileUpdate$` QRL callbacks, and `ref`.
 *
 * Supply the project through `project` (the project handle that {@link configureZitadel}
 * returns), or through the discrete `projectId` and `proxyPath` props. The widget uses whichever
 * is present, and the handle wins when both are set.
 *
 * A callback may return a promise, but the widget does not wait for it: each handler is a Qwik QRL
 * that loads lazily, so the widget can navigate before the handler has run, and async work the
 * callback starts can be cut off when the page changes.
 *
 * @example
 * ```tsx
 * const props: ZitadelMyDetailsProps = { project, variant: "page" };
 * ```
 */
export type ZitadelMyDetailsProps = ZitadelMyConfig &
  ZitadelWidgetAttributes &
  Qrlify<ZitadelMyHandlers> & {
    /**
     * A signal that receives the underlying `<zitadel-my-details>` element once it mounts.
     *
     * Use it for code that needs the element itself. The value is `undefined` until the element
     * mounts, and on the server. Left unset, nothing is exposed.
     */
    readonly ref?: Signal<ZitadelMyDetailsElement | undefined>;
  };

/**
 * The props of {@link ZitadelMySessions}.
 *
 * It combines the shared configuration from `@zitadel/sdk-core`, the standard HTML attributes, the
 * `onSignout$`, `onSessionError$` and `onProfileUpdate$` QRL callbacks, and `ref`.
 *
 * Supply the project through `project` (the project handle that {@link configureZitadel}
 * returns), or through the discrete `projectId` and `proxyPath` props. The widget uses whichever
 * is present, and the handle wins when both are set.
 *
 * A callback may return a promise, but the widget does not wait for it: each handler is a Qwik QRL
 * that loads lazily, so the widget can navigate before the handler has run, and async work the
 * callback starts can be cut off when the page changes.
 *
 * @example
 * ```tsx
 * const props: ZitadelMySessionsProps = { project, variant: "page" };
 * ```
 */
export type ZitadelMySessionsProps = ZitadelMyConfig &
  ZitadelWidgetAttributes &
  Qrlify<ZitadelMyHandlers> & {
    /**
     * A signal that receives the underlying `<zitadel-my-sessions>` element once it mounts.
     *
     * Use it for code that needs the element itself. The value is `undefined` until the element
     * mounts, and on the server. Left unset, nothing is exposed.
     */
    readonly ref?: Signal<ZitadelMySessionsElement | undefined>;
  };

/**
 * The props of {@link ZitadelMyPassword}.
 *
 * It combines the shared configuration from `@zitadel/sdk-core`, the standard HTML attributes, the
 * `onSignout$`, `onSessionError$` and `onProfileUpdate$` QRL callbacks, and `ref`.
 *
 * Supply the project through `project` (the project handle that {@link configureZitadel}
 * returns), or through the discrete `projectId` and `proxyPath` props. The widget uses whichever
 * is present, and the handle wins when both are set.
 *
 * A callback may return a promise, but the widget does not wait for it: each handler is a Qwik QRL
 * that loads lazily, so the widget can navigate before the handler has run, and async work the
 * callback starts can be cut off when the page changes.
 *
 * @example
 * ```tsx
 * const props: ZitadelMyPasswordProps = { project, variant: "page" };
 * ```
 */
export type ZitadelMyPasswordProps = ZitadelMyConfig &
  ZitadelWidgetAttributes &
  Qrlify<ZitadelMyHandlers> & {
    /**
     * A signal that receives the underlying `<zitadel-my-password>` element once it mounts.
     *
     * Use it for code that needs the element itself. The value is `undefined` until the element
     * mounts, and on the server. Left unset, nothing is exposed.
     */
    readonly ref?: Signal<ZitadelMyPasswordElement | undefined>;
  };

/**
 * The props of {@link ZitadelMyAccounts}.
 *
 * It combines the shared configuration from `@zitadel/sdk-core`, the standard HTML attributes, the
 * `onSignout$`, `onSessionError$` and `onProfileUpdate$` QRL callbacks, and `ref`.
 *
 * Supply the project through `project` (the project handle that {@link configureZitadel}
 * returns), or through the discrete `projectId` and `proxyPath` props. The widget uses whichever
 * is present, and the handle wins when both are set.
 *
 * A callback may return a promise, but the widget does not wait for it: each handler is a Qwik QRL
 * that loads lazily, so the widget can navigate before the handler has run, and async work the
 * callback starts can be cut off when the page changes.
 *
 * @example
 * ```tsx
 * const props: ZitadelMyAccountsProps = { project, variant: "page" };
 * ```
 */
export type ZitadelMyAccountsProps = ZitadelMyConfig &
  ZitadelWidgetAttributes &
  Qrlify<ZitadelMyHandlers> & {
    /**
     * A signal that receives the underlying `<zitadel-my-accounts>` element once it mounts.
     *
     * Use it for code that needs the element itself. The value is `undefined` until the element
     * mounts, and on the server. Left unset, nothing is exposed.
     */
    readonly ref?: Signal<ZitadelMyAccountsElement | undefined>;
  };

/**
 * The props of {@link ZitadelMyApps}.
 *
 * It combines the shared configuration from `@zitadel/sdk-core`, the standard HTML attributes, the
 * `onSignout$`, `onSessionError$` and `onProfileUpdate$` QRL callbacks, and `ref`.
 *
 * Supply the project through `project` (the project handle that {@link configureZitadel}
 * returns), or through the discrete `projectId` and `proxyPath` props. The widget uses whichever
 * is present, and the handle wins when both are set.
 *
 * A callback may return a promise, but the widget does not wait for it: each handler is a Qwik QRL
 * that loads lazily, so the widget can navigate before the handler has run, and async work the
 * callback starts can be cut off when the page changes.
 *
 * @example
 * ```tsx
 * const props: ZitadelMyAppsProps = { project, variant: "page" };
 * ```
 */
export type ZitadelMyAppsProps = ZitadelMyConfig &
  ZitadelWidgetAttributes &
  Qrlify<ZitadelMyHandlers> & {
    /**
     * A signal that receives the underlying `<zitadel-my-apps>` element once it mounts.
     *
     * Use it for code that needs the element itself. The value is `undefined` until the element
     * mounts, and on the server. Left unset, nothing is exposed.
     */
    readonly ref?: Signal<ZitadelMyAppsElement | undefined>;
  };

/**
 * The props of {@link ZitadelMyPasskeys}.
 *
 * It combines the shared configuration from `@zitadel/sdk-core`, the standard HTML attributes, the
 * `onSignout$`, `onSessionError$` and `onProfileUpdate$` QRL callbacks, and `ref`.
 *
 * Supply the project through `project` (the project handle that {@link configureZitadel}
 * returns), or through the discrete `projectId` and `proxyPath` props. The widget uses whichever
 * is present, and the handle wins when both are set.
 *
 * A callback may return a promise, but the widget does not wait for it: each handler is a Qwik QRL
 * that loads lazily, so the widget can navigate before the handler has run, and async work the
 * callback starts can be cut off when the page changes.
 *
 * @example
 * ```tsx
 * const props: ZitadelMyPasskeysProps = { project, variant: "page" };
 * ```
 */
export type ZitadelMyPasskeysProps = ZitadelMyConfig &
  ZitadelWidgetAttributes &
  Qrlify<ZitadelMyHandlers> & {
    /**
     * A signal that receives the underlying `<zitadel-my-passkeys>` element once it mounts.
     *
     * Use it for code that needs the element itself. The value is `undefined` until the element
     * mounts, and on the server. Left unset, nothing is exposed.
     */
    readonly ref?: Signal<ZitadelMyPasskeysElement | undefined>;
  };

/**
 * The props of {@link ZitadelMyDeletion}.
 *
 * It combines the shared configuration from `@zitadel/sdk-core`, the standard HTML attributes, the
 * `onSignout$`, `onSessionError$` and `onProfileUpdate$` QRL callbacks, and `ref`.
 *
 * Supply the project through `project` (the project handle that {@link configureZitadel}
 * returns), or through the discrete `projectId` and `proxyPath` props. The widget uses whichever
 * is present, and the handle wins when both are set.
 *
 * A callback may return a promise, but the widget does not wait for it: each handler is a Qwik QRL
 * that loads lazily, so the widget can navigate before the handler has run, and async work the
 * callback starts can be cut off when the page changes.
 *
 * @example
 * ```tsx
 * const props: ZitadelMyDeletionProps = { project, variant: "page" };
 * ```
 */
export type ZitadelMyDeletionProps = ZitadelMyConfig &
  ZitadelWidgetAttributes &
  Qrlify<ZitadelMyHandlers> & {
    /**
     * A signal that receives the underlying `<zitadel-my-deletion>` element once it mounts.
     *
     * Use it for code that needs the element itself. The value is `undefined` until the element
     * mounts, and on the server. Left unset, nothing is exposed.
     */
    readonly ref?: Signal<ZitadelMyDeletionElement | undefined>;
  };

/**
 * Sets up the state every `<zitadel-my-*>` wrapper shares. Call it only from a component body.
 *
 * The element itself and its listeners stay in each component's JSX, because Qwik compiles the
 * `on...$` handlers of a statically written tag only.
 *
 * @param entry - The entry of the element.
 * @param props - The widget props.
 * @returns The standard attributes, the server-rendered attributes and the `ref` callback.
 * @example
 * ```ts
 * const { attributes, config, ref } = useMyWidget<ZitadelMyProfileElement, ZitadelMyProfileProps>(MY_PROFILE, props);
 * ```
 */
function useMyWidget<
  E extends
    | ZitadelMyProfileElement
    | ZitadelMyDetailsElement
    | ZitadelMySessionsElement
    | ZitadelMyPasswordElement
    | ZitadelMyAccountsElement
    | ZitadelMyAppsElement
    | ZitadelMyPasskeysElement
    | ZitadelMyDeletionElement,
  P extends ZitadelMyConfig & ZitadelWidgetAttributes & { readonly ref?: Signal<E | undefined> },
>(entry: MyWidgetEntry, props: P) {
  // The standard HTML attributes are the only extra props the element takes.
  const attributes = standardAttributes(props);
  const host = useSignal<E>();
  // biome-ignore lint/correctness/noQwikUseVisibleTask: wrapping a web component needs an imperative mount task to set DOM properties and wire native listeners Qwik's declarative APIs cannot express.
  useVisibleTask$(
    ({ track }) => {
      const el = track(() => host.value);
      if (!el) {
        return;
      }
      track(() => ({ ...props }));
      bindMyConfig(el, entry, props);
    },
    { strategy: "document-ready" },
  );
  return {
    attributes,
    config: myAttrs(entry, props),
    ref: (el: E) => {
      host.value = el;
      if (props.ref) {
        props.ref.value = el;
      }
      bindMyConfig(el, entry, props);
    },
  };
}

/**
 * Renders the `<zitadel-my-profile>` widget: the signed-in user's account page.
 *
 * The widget shows who is signed in and the account tabs, and says so when nobody is signed in.
 * Its `zitadel-signout`, `zitadel-session-error` and `zitadel-profile-update` events reach
 * `onSignout$`, `onSessionError$` and `onProfileUpdate$`.
 *
 * Like {@link ZitadelLogin}, the element's attribute-backed config rides in the server-rendered
 * markup. The property-only config is applied in the browser.
 *
 * @example
 * ```tsx
 * import { ZitadelMyProfile } from "@zitadel/sdk-qwik";
 *
 * export default () => <ZitadelMyProfile project={project} variant="page" />;
 * ```
 *
 * @see {@link ZitadelMyProfileProps}
 */
export const ZitadelMyProfile = component$<ZitadelMyProfileProps>((props) => {
  const { attributes, config, ref } = useMyWidget<ZitadelMyProfileElement, ZitadelMyProfileProps>(
    MY_PROFILE,
    props,
  );
  return (
    <zitadel-my-profile
      {...attributes}
      onZitadel-signout$={(event) => withDetail(event, props.onSignout$)}
      onZitadel-session-error$={(event) => withDetail(event, props.onSessionError$)}
      onZitadel-profile-update$={(event) => withDetail(event, props.onProfileUpdate$)}
      ref={ref}
      {...config}
    >
      <Slot />
    </zitadel-my-profile>
  );
});

/**
 * Renders the signed-in user's own details as the `<zitadel-my-details>` element.
 *
 * The element shows a form with the user's attributes, as far as the user schema lets them be edited.
 * Its `zitadel-signout`, `zitadel-session-error` and `zitadel-profile-update` events reach
 * `onSignout$`, `onSessionError$` and `onProfileUpdate$`.
 *
 * Like {@link ZitadelLogin}, the element's attribute-backed config rides in the server-rendered
 * markup. The property-only config is applied in the browser.
 *
 * @example
 * ```tsx
 * import { ZitadelMyDetails } from "@zitadel/sdk-qwik";
 *
 * export default () => <ZitadelMyDetails project={project} variant="page" />;
 * ```
 *
 * @see {@link ZitadelMyDetailsProps}
 */
export const ZitadelMyDetails = component$<ZitadelMyDetailsProps>((props) => {
  const { attributes, config, ref } = useMyWidget<ZitadelMyDetailsElement, ZitadelMyDetailsProps>(
    MY_DETAILS,
    props,
  );
  return (
    <zitadel-my-details
      {...attributes}
      onZitadel-signout$={(event) => withDetail(event, props.onSignout$)}
      onZitadel-session-error$={(event) => withDetail(event, props.onSessionError$)}
      onZitadel-profile-update$={(event) => withDetail(event, props.onProfileUpdate$)}
      ref={ref}
      {...config}
    >
      <Slot />
    </zitadel-my-details>
  );
});

/**
 * Renders the places the signed-in user is signed in as the `<zitadel-my-sessions>` element.
 *
 * The element lists each session of the signed-in user and lets the visitor sign each one out.
 * Its `zitadel-signout`, `zitadel-session-error` and `zitadel-profile-update` events reach
 * `onSignout$`, `onSessionError$` and `onProfileUpdate$`.
 *
 * Like {@link ZitadelLogin}, the element's attribute-backed config rides in the server-rendered
 * markup. The property-only config is applied in the browser.
 *
 * @example
 * ```tsx
 * import { ZitadelMySessions } from "@zitadel/sdk-qwik";
 *
 * export default () => <ZitadelMySessions project={project} variant="page" />;
 * ```
 *
 * @see {@link ZitadelMySessionsProps}
 */
export const ZitadelMySessions = component$<ZitadelMySessionsProps>((props) => {
  const { attributes, config, ref } = useMyWidget<ZitadelMySessionsElement, ZitadelMySessionsProps>(
    MY_SESSIONS,
    props,
  );
  return (
    <zitadel-my-sessions
      {...attributes}
      onZitadel-signout$={(event) => withDetail(event, props.onSignout$)}
      onZitadel-session-error$={(event) => withDetail(event, props.onSessionError$)}
      onZitadel-profile-update$={(event) => withDetail(event, props.onProfileUpdate$)}
      ref={ref}
      {...config}
    >
      <Slot />
    </zitadel-my-sessions>
  );
});

/**
 * Renders the password of the signed-in user as the `<zitadel-my-password>` element.
 *
 * The element asks for the current password and the new one, and changes the password.
 * Its `zitadel-signout`, `zitadel-session-error` and `zitadel-profile-update` events reach
 * `onSignout$`, `onSessionError$` and `onProfileUpdate$`.
 *
 * Like {@link ZitadelLogin}, the element's attribute-backed config rides in the server-rendered
 * markup. The property-only config is applied in the browser.
 *
 * @example
 * ```tsx
 * import { ZitadelMyPassword } from "@zitadel/sdk-qwik";
 *
 * export default () => <ZitadelMyPassword project={project} variant="page" />;
 * ```
 *
 * @see {@link ZitadelMyPasswordProps}
 */
export const ZitadelMyPassword = component$<ZitadelMyPasswordProps>((props) => {
  const { attributes, config, ref } = useMyWidget<ZitadelMyPasswordElement, ZitadelMyPasswordProps>(
    MY_PASSWORD,
    props,
  );
  return (
    <zitadel-my-password
      {...attributes}
      onZitadel-signout$={(event) => withDetail(event, props.onSignout$)}
      onZitadel-session-error$={(event) => withDetail(event, props.onSessionError$)}
      onZitadel-profile-update$={(event) => withDetail(event, props.onProfileUpdate$)}
      ref={ref}
      {...config}
    >
      <Slot />
    </zitadel-my-password>
  );
});

/**
 * Renders the linked accounts of the signed-in user as the `<zitadel-my-accounts>` element.
 *
 * The element lists the linked accounts of the signed-in user and unlinks one.
 * Its `zitadel-signout`, `zitadel-session-error` and `zitadel-profile-update` events reach
 * `onSignout$`, `onSessionError$` and `onProfileUpdate$`.
 *
 * Like {@link ZitadelLogin}, the element's attribute-backed config rides in the server-rendered
 * markup. The property-only config is applied in the browser.
 *
 * @example
 * ```tsx
 * import { ZitadelMyAccounts } from "@zitadel/sdk-qwik";
 *
 * export default () => <ZitadelMyAccounts project={project} variant="page" />;
 * ```
 *
 * @see {@link ZitadelMyAccountsProps}
 */
export const ZitadelMyAccounts = component$<ZitadelMyAccountsProps>((props) => {
  const { attributes, config, ref } = useMyWidget<ZitadelMyAccountsElement, ZitadelMyAccountsProps>(
    MY_ACCOUNTS,
    props,
  );
  return (
    <zitadel-my-accounts
      {...attributes}
      onZitadel-signout$={(event) => withDetail(event, props.onSignout$)}
      onZitadel-session-error$={(event) => withDetail(event, props.onSessionError$)}
      onZitadel-profile-update$={(event) => withDetail(event, props.onProfileUpdate$)}
      ref={ref}
      {...config}
    >
      <Slot />
    </zitadel-my-accounts>
  );
});

/**
 * Renders the apps the signed-in user let act for them as the `<zitadel-my-apps>` element.
 *
 * The element lists the connected apps of the signed-in user and revokes one or all of them.
 * Its `zitadel-signout`, `zitadel-session-error` and `zitadel-profile-update` events reach
 * `onSignout$`, `onSessionError$` and `onProfileUpdate$`.
 *
 * Like {@link ZitadelLogin}, the element's attribute-backed config rides in the server-rendered
 * markup. The property-only config is applied in the browser.
 *
 * @example
 * ```tsx
 * import { ZitadelMyApps } from "@zitadel/sdk-qwik";
 *
 * export default () => <ZitadelMyApps project={project} variant="page" />;
 * ```
 *
 * @see {@link ZitadelMyAppsProps}
 */
export const ZitadelMyApps = component$<ZitadelMyAppsProps>((props) => {
  const { attributes, config, ref } = useMyWidget<ZitadelMyAppsElement, ZitadelMyAppsProps>(
    MY_APPS,
    props,
  );
  return (
    <zitadel-my-apps
      {...attributes}
      onZitadel-signout$={(event) => withDetail(event, props.onSignout$)}
      onZitadel-session-error$={(event) => withDetail(event, props.onSessionError$)}
      onZitadel-profile-update$={(event) => withDetail(event, props.onProfileUpdate$)}
      ref={ref}
      {...config}
    >
      <Slot />
    </zitadel-my-apps>
  );
});

/**
 * Renders the passkeys of the signed-in user as the `<zitadel-my-passkeys>` element.
 *
 * The element lists the passkeys of the signed-in user and adds or removes them.
 * Its `zitadel-signout`, `zitadel-session-error` and `zitadel-profile-update` events reach
 * `onSignout$`, `onSessionError$` and `onProfileUpdate$`.
 *
 * Like {@link ZitadelLogin}, the element's attribute-backed config rides in the server-rendered
 * markup. The property-only config is applied in the browser.
 *
 * @example
 * ```tsx
 * import { ZitadelMyPasskeys } from "@zitadel/sdk-qwik";
 *
 * export default () => <ZitadelMyPasskeys project={project} variant="page" />;
 * ```
 *
 * @see {@link ZitadelMyPasskeysProps}
 */
export const ZitadelMyPasskeys = component$<ZitadelMyPasskeysProps>((props) => {
  const { attributes, config, ref } = useMyWidget<ZitadelMyPasskeysElement, ZitadelMyPasskeysProps>(
    MY_PASSKEYS,
    props,
  );
  return (
    <zitadel-my-passkeys
      {...attributes}
      onZitadel-signout$={(event) => withDetail(event, props.onSignout$)}
      onZitadel-session-error$={(event) => withDetail(event, props.onSessionError$)}
      onZitadel-profile-update$={(event) => withDetail(event, props.onProfileUpdate$)}
      ref={ref}
      {...config}
    >
      <Slot />
    </zitadel-my-passkeys>
  );
});

/**
 * Renders the account deletion of the signed-in user as the `<zitadel-my-deletion>` element.
 *
 * The element deletes the account of the signed-in user, after a confirmation.
 * Its `zitadel-signout`, `zitadel-session-error` and `zitadel-profile-update` events reach
 * `onSignout$`, `onSessionError$` and `onProfileUpdate$`.
 *
 * Like {@link ZitadelLogin}, the element's attribute-backed config rides in the server-rendered
 * markup. The property-only config is applied in the browser.
 *
 * @example
 * ```tsx
 * import { ZitadelMyDeletion } from "@zitadel/sdk-qwik";
 *
 * export default () => <ZitadelMyDeletion project={project} variant="page" />;
 * ```
 *
 * @see {@link ZitadelMyDeletionProps}
 */
export const ZitadelMyDeletion = component$<ZitadelMyDeletionProps>((props) => {
  const { attributes, config, ref } = useMyWidget<ZitadelMyDeletionElement, ZitadelMyDeletionProps>(
    MY_DELETION,
    props,
  );
  return (
    <zitadel-my-deletion
      {...attributes}
      onZitadel-signout$={(event) => withDetail(event, props.onSignout$)}
      onZitadel-session-error$={(event) => withDetail(event, props.onSessionError$)}
      onZitadel-profile-update$={(event) => withDetail(event, props.onProfileUpdate$)}
      ref={ref}
      {...config}
    >
      <Slot />
    </zitadel-my-deletion>
  );
});

/**
 * Changes whenever the session's answer changes, in the browser. Every session component reads it
 * while it renders, which makes Qwik render the component it is written in again.
 */
const pageGate = createSignal<ReturnType<typeof sessionGate>>(null);

/**
 * Writes each answer of the session store to {@link pageGate} and to `rendered`. It renders nothing.
 *
 * `rendered` is the signal that the last render read. On a resumed page that is a signal of the
 * server render, so writing it is what renders the page's component in the browser for the first
 * time.
 *
 * `shown` is the answer that the last render used. {@link pageGate} is stale while no session
 * component is mounted, so it can already hold the new answer, and writing that renders nothing: the
 * signal is triggered instead.
 */
const SessionConnector = component$(
  (props: {
    rendered: Signal<ReturnType<typeof sessionGate>>;
    shown: ReturnType<typeof sessionGate>;
  }) => {
    // biome-ignore lint/correctness/noQwikUseVisibleTask: the session is read in the browser only, and a resumed page ran its first render on the server, where no task runs.
    useVisibleTask$(
      ({ cleanup }) => {
        cleanup(
          sessionStore().subscribe((snapshot) => {
            const gate = sessionGate(snapshot);
            const unnoticed = pageGate.value === gate && props.shown !== gate;
            props.rendered.value = gate;
            pageGate.value = gate;
            if (unnoticed) {
              pageGate.trigger();
            }
          }),
        );
      },
      { strategy: "document-ready" },
    );
    return null;
  },
);

/**
 * Renders its children while the session is in the state that `gate` names.
 *
 * It has to stay a plain function, so that the children stay part of the render of the component
 * they are written in. A `component$` would receive them as a prop or through a `<Slot />`: Qwik
 * serializes a prop, which fails on a plain function component such as an icon, and it writes
 * unrendered Slot content into the server's HTML, where a table row escapes its hiding place.
 *
 * The signal has to be read here in the body. Read inside the JSX, Qwik binds it to a node and
 * renders nothing on a resumed page.
 */
const SessionContent = (props: {
  gate: ReturnType<typeof sessionGate>;
  children?: JSXOutput | (() => JSXOutput);
}) => {
  // A signal of its own on the server: the module's one would collect subscribers across requests.
  const rendered = isServer ? createSignal<ReturnType<typeof sessionGate>>(null) : pageGate;
  const written = rendered.value;
  // In the browser the store answers, because the signal is stale while no session component is mounted.
  const gate = isServer ? written : sessionGate(sessionStore().getSnapshot());
  const shown = gate === props.gate;
  const visible = shown ? props.children : null;
  const content = typeof visible === "function" ? visible() : visible;
  return (
    <>
      <SessionConnector rendered={rendered} shown={gate} />
      {content}
    </>
  );
};

/**
 * Shows its content only while a user is signed in, for an app's own UI.
 *
 * It reads the same session as `useSession` and takes no props. It shows nothing on the server, on the
 * edge, while hydrating, while the session is loading and when the first read failed; use
 * `useSession` to render those states. A session revoked elsewhere shows after `refresh()` or a reload.
 *
 * It is for display only and is not access control: do not put private data inside it, and protect
 * pages and data on the server.
 *
 * Do not put `ZitadelLogin` inside `ZitadelSignedOut`: a signed-in user can still need the login
 * page. Code in the content runs only while it is shown. In the React and Qwik based SDKs, pass the
 * content as a function for this, such as `{() => <p>{session?.display}</p>}`, and call no hooks in it.
 *
 * Do not put a `<Slot />` inside it: Qwik writes the slotted content into the page source while it
 * is not shown, and a slotted table row is visible there.
 *
 * Qwik renders the component that you write it in again in the browser, so that component must not
 * need a value that exists only on the server, such as one from `useServerData`.
 *
 * Do not pass it to another component in a prop: Qwik cannot serialize it, and the server render
 * fails. A `<Slot />` in that component works. On a server-rendered page, Qwik adds a hidden
 * `<script>` element next to it, so sibling styles such as `:first-child` count that element.
 *
 * @example
 * ```tsx
 * import { component$ } from "@qwik.dev/core";
 * import { ZitadelSignedIn } from "@zitadel/sdk-qwik";
 *
 * export const Header = component$(() => (
 *   <ZitadelSignedIn>
 *     <a href="/profile">Profile</a>
 *   </ZitadelSignedIn>
 * ));
 * ```
 */
export const ZitadelSignedIn = (props: { children?: JSXOutput | (() => JSXOutput) }) => {
  return <SessionContent gate="signed-in">{props.children}</SessionContent>;
};

/**
 * Shows its content only while no user is signed in, for an app's own UI.
 *
 * It reads the same session as `useSession` and takes no props. It shows nothing on the server, on the
 * edge, while hydrating, while the session is loading and when the first read failed; use
 * `useSession` to render those states. A session revoked elsewhere shows after `refresh()` or a reload.
 *
 * It is for display only and is not access control: do not put private data inside it, and protect
 * pages and data on the server.
 *
 * Do not put `ZitadelLogin` inside `ZitadelSignedOut`: a signed-in user can still need the login
 * page. Code in the content runs only while it is shown. In the React and Qwik based SDKs, pass the
 * content as a function for this, such as `{() => <p>{session?.display}</p>}`, and call no hooks in it.
 *
 * Do not put a `<Slot />` inside it: Qwik writes the slotted content into the page source while it
 * is not shown, and a slotted table row is visible there.
 *
 * Qwik renders the component that you write it in again in the browser, so that component must not
 * need a value that exists only on the server, such as one from `useServerData`.
 *
 * Do not pass it to another component in a prop: Qwik cannot serialize it, and the server render
 * fails. A `<Slot />` in that component works. On a server-rendered page, Qwik adds a hidden
 * `<script>` element next to it, so sibling styles such as `:first-child` count that element.
 *
 * @example
 * ```tsx
 * import { component$ } from "@qwik.dev/core";
 * import { ZitadelSignedOut } from "@zitadel/sdk-qwik";
 *
 * export const Header = component$(() => (
 *   <ZitadelSignedOut>
 *     <a href="/login">Sign in</a>
 *   </ZitadelSignedOut>
 * ));
 * ```
 */
export const ZitadelSignedOut = (props: { children?: JSXOutput | (() => JSXOutput) }) => {
  return <SessionContent gate="signed-out">{props.children}</SessionContent>;
};
