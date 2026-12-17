import { createComponent, type EventName } from "@lit/react";
import {
  configureZitadel,
  getApi,
  getZitadelConfig,
  type ZitadelConfig,
  type ZitadelProject,
} from "@zitadel/sdk-core/config";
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
import {
  isStandardAttributeName,
  standardAttributes,
  widgetTags,
  withDetail,
  ZITADEL_LOGIN_EVENTS,
  ZITADEL_LOGOUT_EVENTS,
  ZITADEL_MY_EVENT_HANDLERS,
  ZITADEL_MY_EVENTS,
  ZITADEL_SESSION_EVENTS,
  type ZitadelWidgetTag,
  type ZitadelMyHandlers,
  type ZitadelMyDetail,
  type ZitadelMyProfileProps as ZitadelMyProfileWidgetProps,
  type ZitadelLoginProps as ZitadelLoginWidgetProps,
  type ZitadelLogoutProps as ZitadelLogoutWidgetProps,
  type ZitadelSessionProps as ZitadelSessionWidgetProps,
  type ZitadelLoginEventMap,
  type ZitadelLogoutEventMap,
  type ZitadelMyEventMap,
  type ZitadelSessionEventMap,
} from "@zitadel/sdk-core/types";
import { sessionGate } from "@zitadel/sdk-core/session";
import * as React from "react";

/*
 * Registers <zitadel-login>, <zitadel-logout>, <zitadel-session> and the <zitadel-my-*> account
 * widgets in the browser.
 * The edge build of the components package has no elements, so this does nothing there.
 */
import "@zitadel/components";

import type { ZitadelWidgetAttributes } from "./types.js";
import { useSession } from "./hooks/session.js";

export { configureZitadel, getApi, getZitadelConfig };
export type { ZitadelConfig, ZitadelProject };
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
} from "@zitadel/sdk-core/types";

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
export type { ZitadelSessionResult } from "./hooks/types.js";
export { useUser } from "./hooks/user.js";
export type { ZitadelUserResult } from "./hooks/types.js";
export { userStore } from "@zitadel/sdk-core/session";
export type {
  ZitadelUserSnapshot,
  ZitadelUserStore,
} from "@zitadel/sdk-core/session";

/*
 * Re-exported so scaffolded apps can wire the business copy overlay without a
 * direct @zitadel/components dependency (strict package managers reject those).
 */
export { businessLocales } from "@zitadel/components";

/**
 * The shape `createComponent` takes as the element class: a constructor and its prototype.
 *
 * @typeParam Tag - The widget tag the class stands in for.
 */
type ElementClass<Tag extends ZitadelWidgetTag> = {
  new (): HTMLElementTagNameMap[Tag];
  prototype: HTMLElementTagNameMap[Tag];
};

/**
 * Checks that a value can stand in for an element class.
 *
 * `createComponent` types its class as a constructor but only reads `name` and `prototype`, so
 * this predicate narrows the stand-in that `asAttributes` builds without a type cast.
 *
 * @typeParam Tag - The widget tag the class stands in for.
 * @param value - The object to check.
 * @returns Whether the object has a `name` and a `prototype`.
 */
function isElementClass<Tag extends ZitadelWidgetTag>(value: object): value is ElementClass<Tag> {
  return "name" in value && "prototype" in value;
}

/**
 * The detail each widget event carries, keyed by the event name.
 */
type EventDetails = ZitadelLoginEventMap &
  ZitadelLogoutEventMap &
  ZitadelSessionEventMap &
  ZitadelMyEventMap;

/**
 * Checks that a name is one of the widget events and narrows it to the branded event name.
 *
 * `createComponent` reads the event a handler receives from a brand on the event name, and that
 * brand exists only in the type. This predicate narrows the name to it after it confirms the name
 * is a widget event, so no type cast is needed.
 *
 * @typeParam Name - The widget event name.
 * @param name - The event name to check.
 * @returns Whether the name is one of the login, logout, session or account page events.
 */
function isEventName<Name extends keyof EventDetails>(
  name: Name,
): name is Name & EventName<CustomEvent<EventDetails[Name]>> {
  return [
    ...ZITADEL_LOGIN_EVENTS,
    ...ZITADEL_LOGOUT_EVENTS,
    ...ZITADEL_SESSION_EVENTS,
    ...ZITADEL_MY_EVENTS,
  ].some((event) => event === name);
}

/**
 * Returns a widget event name typed with the event it dispatches.
 *
 * @typeParam Name - The widget event name.
 * @param name - The event name, such as `zitadel-flow-complete`.
 * @returns The same name, branded with the event type its handler receives.
 * @throws Error when the name is not a widget event.
 */
function eventName<Name extends keyof EventDetails>(
  name: Name,
): EventName<CustomEvent<EventDetails[Name]>> {
  if (!isEventName(name)) {
    throw new Error(`${name} is not a widget event`);
  }
  return name;
}

/**
 * Builds the stand-in element class that makes `createComponent` pass chosen props as attributes.
 *
 * `createComponent` binds every key found on the element's prototype as a DOM property, and a
 * property is never written into server markup. The widget starts its first flow when it
 * upgrades, before React hydrates, so the keys that define that flow must reach the browser as
 * attributes. This hides the given keys from that lookup: they are passed through as plain
 * attributes, server markup included, and the element still reads them as properties.
 *
 * On the server the standard HTML attributes (`id`, `title`, `slot`, `role` and so on) are hidden
 * too, so they are in the server markup. In the browser `createComponent` keeps them as it is,
 * because it removes such an attribute when its prop goes, which React 19 does not do for a
 * custom element.
 *
 * No element class is imported, because loading one needs a DOM and an edge runtime has none. In
 * the browser the prototype is the one of the class registered under the tag, looked up whenever a
 * prop is classified. On the server there is no class to ask, so a prop this wrapper passes is a
 * property unless it is hidden, a standard attribute or a kebab-case attribute name.
 *
 * @typeParam Tag - The widget tag the stand-in is for.
 * @param tag - The widget tag name.
 * @param keys - The prop names to pass as attributes instead of properties.
 * @returns A stand-in element class with a `name` and a lazily answering `prototype`.
 * @throws Error when the stand-in cannot be built as an element class.
 */
function asAttributes<Tag extends ZitadelWidgetTag>(
  tag: Tag,
  ...keys: readonly string[]
): ElementClass<Tag> {
  const hidden = new Set<PropertyKey>(keys);
  const prototype = new Proxy(
    {},
    {
      has: (_target, key) => {
        if (hidden.has(key)) {
          return false;
        }
        if (typeof document !== "undefined") {
          return key in (customElements.get(tag)?.prototype ?? {});
        }
        return (
          typeof key === "string" &&
          !["children", "localName", "ref"].includes(key) &&
          !isStandardAttributeName(key) &&
          !key.includes("-")
        );
      },
    },
  );
  const elementClass = { name: tag, prototype };
  if (!isElementClass<Tag>(elementClass)) {
    throw new Error(`${tag} has no element class`);
  }
  return elementClass;
}

/**
 * Returns the project coordinates as attributes, so they are in the server markup.
 *
 * The `project` handle stays a property too: it is what the element prefers once React hands it
 * over. The attributes are `project-id`, `proxy-path`, `url` and `publishable-key`; each is
 * `undefined`, and so omitted, when its source is unset. The publishable key is browser-safe by
 * design, so it rides in the markup and the element's first request carries the bearer. An empty
 * proxy path is written as `/`, because the element treats an empty `proxy-path` attribute as
 * unset and falls back to its default path, while `/` normalizes to the site root.
 *
 * @param props - The wrapper props that name the project.
 * @returns The attribute map to spread onto the element.
 */
function projectAttributes(props: {
  readonly project?: ZitadelProject;
  readonly projectId?: string;
  readonly proxyPath?: string;
}) {
  return {
    "project-id": props.project?.projectId ?? props.projectId,
    "proxy-path": proxyPathAttr(props.project?.proxyPath ?? props.proxyPath),
    url: props.project?.url,
    "publishable-key": props.project?.publishableKey,
  };
}

/**
 * Maps a proxy path to the value its attribute and property must carry.
 *
 * An explicit empty proxy path means the origin root, because the API client strips trailing
 * slashes. The element, however, treats an empty `proxy-path` as unset and falls back to
 * `/__nextgen`. The value `/` survives that and normalizes to the root.
 *
 * @param path - The proxy path, or `undefined` when unset.
 * @returns `/` for an empty path, otherwise the path unchanged.
 */
function proxyPathAttr(path: string | undefined): string | undefined {
  return path === "" ? "/" : path;
}

/**
 * Maps a boolean prop to the value of a boolean attribute.
 *
 * @param value - The prop value.
 * @returns An empty string (attribute present) when `true`, otherwise `undefined` (omitted).
 */
function flag(value: boolean | undefined): string | undefined {
  return value ? "" : undefined;
}

/**
 * The React binding of the `<zitadel-login>` element, which the widget component wraps.
 */
const ZitadelLoginElementReact = createComponent({
  react: React,
  tagName: widgetTags.login,
  elementClass: asAttributes(
    widgetTags.login,
    "purpose",
    "resumeFlowId",
    "postSignInUrl",
    "url",
    "variant",
    "theme",
    "lang",
  ),
  events: {
    onZitadelFlowStep: eventName("zitadel-flow-step"),
    onZitadelFlowInput: eventName("zitadel-flow-input"),
    onZitadelFlowComplete: eventName("zitadel-flow-complete"),
    onZitadelFlowRedirect: eventName("zitadel-flow-redirect"),
    onZitadelFlowError: eventName("zitadel-flow-error"),
  },
});

/**
 * The React binding of the `<zitadel-logout>` element, which the widget component wraps.
 */
const ZitadelLogoutElementReact = createComponent({
  react: React,
  tagName: widgetTags.logout,
  elementClass: asAttributes(widgetTags.logout, "url", "theme", "lang"),
  events: {
    onZitadelSignout: eventName("zitadel-signout"),
    onZitadelSessionError: eventName("zitadel-session-error"),
  },
});

/**
 * The React binding of the `<zitadel-session>` element, which the widget component wraps.
 */
const ZitadelSessionElementReact = createComponent({
  react: React,
  tagName: widgetTags.session,
  elementClass: asAttributes(widgetTags.session, "url", "heading", "variant", "theme", "lang"),
  events: {
    onZitadelSignout: eventName("zitadel-signout"),
    onZitadelSessionError: eventName("zitadel-session-error"),
  },
});

/**
 * The props of {@link ZitadelLogin}.
 *
 * It is the widget's own props and event callbacks, inherited from `@zitadel/sdk-core` and
 * documented there, plus the standard HTML attributes (`className`, `style`, `id`, `title`,
 * `slot`, `hidden`, `role`, `tabIndex`, `data-*` and `aria-*`), `children` and the two preview
 * props. Any other prop is ignored.
 */
export type ZitadelLoginProps = ZitadelLoginWidgetProps &
  ZitadelWidgetAttributes & {
    /**
     * The light-DOM content that fills the widget's slots, such as `attribution-trailing`.
     *
     * The widget props are framework-agnostic and carry no children, but a React host needs them
     * to fill the slots. Children are rendered inside the `<zitadel-login>` element and are not
     * part of the flow, so they never change what the widget submits.
     *
     * @defaultValue Unset: the widget renders its own content only.
     */
    children?: React.ReactNode;
    /**
     * The state the widget previews, for an operator surface that shows how a step looks.
     *
     * The flow starts as usual, then the element shows the served step in this state and submits
     * nothing. Use it in an admin tool that previews a project's sign-in, never on a page real
     * users sign in on.
     *
     * @defaultValue Unset: the widget runs the flow for real.
     */
    previewState?: ZitadelLoginElement["previewState"];
    /**
     * The terminal step the `success` preview paints.
     *
     * It is read only when {@link ZitadelLoginProps | previewState} is `success` and ignored for
     * every other state.
     *
     * @defaultValue Unset: the element paints its own `done` step.
     */
    previewSuccessStep?: string;
  };

/**
 * Renders the sign-in or sign-up flow as a React component that wraps the `<zitadel-login>`
 * widget.
 *
 * The component binds the project handle as a DOM property and writes its fields, or the discrete
 * `projectId` and `proxyPath` props, as attributes, which is what puts them into server-rendered
 * markup. It forwards the widget's `zitadel-*` events as optional callbacks that receive the
 * event's `detail`.
 *
 * A callback may return a promise. The component registers it on the `waitUntil` of the event
 * detail, so the widget waits for it, for at most two seconds, before it navigates. Only
 * `zitadel-flow-complete`, `zitadel-flow-redirect` and `zitadel-signout` navigate; the other
 * events carry no `waitUntil`, so nothing waits for them.
 *
 * The attributes `purpose`, `flow-name`, `resume-flow-id`, `post-sign-in-url`, `project-id`,
 * `proxy-path`, `url`, `publishable-key`, `variant`, `theme`, `lang`, `suppress-header`,
 * `suppress-password-toggle` and `force-post-sign-in-url` are written into server markup, because
 * the widget starts its first flow when it upgrades, before React hydrates. Passing them only as
 * properties would start a default flow first and then restart it. An unset or empty
 * `resumeFlowId` and `postSignInUrl` write no attribute, a `false` flag writes none, and an empty
 * `proxyPath` is written as `/`. Because React 19 does not apply an object property while it
 * hydrates a server-rendered custom element, pass `projectId` and `proxyPath` as strings on a
 * server-rendered page and keep the handle for a client-side app.
 *
 * The publishable key of a project handle is browser-safe, so it is written as the
 * `publishable-key` attribute and the element's first request carries it.
 *
 * Every UI SDK exports the same session helpers (`useSession` and `sessionStore`);
 * the shared read lives in `@zitadel/sdk-core/session`.
 *
 *
 * A forwarded `ref` resolves to the underlying `<zitadel-login>` element, so the upgraded web
 * component can be reached imperatively. The definition of the element registers only in the
 * browser, so on an edge runtime the import is a no-op and the tag is emitted without content.
 *
 * In a client-side app, build the handle with {@link configureZitadel} and pass it as `project`.
 * The app renders after configuration, so the prop is present when the element upgrades.
 *
 * A callback may return a promise. The component registers it on the `waitUntil` of the event
 * detail, so the widget waits for it, for at most two seconds, before it navigates. Only
 * `zitadel-flow-complete`, `zitadel-flow-redirect` and `zitadel-signout` navigate; the other
 * events carry no `waitUntil`, so nothing waits for them.
 *
 * @example
 * ```tsx
 * import { ZitadelLogin, configureZitadel } from "@zitadel/sdk-react";
 *
 * const project = configureZitadel({ projectId: "296547382910273", proxyPath: "/__nextgen" });
 *
 * export function LoginPage() {
 *   return <ZitadelLogin project={project} purpose="login" postSignInUrl="/" />;
 * }
 * ```
 *
 * @example
 * ```tsx
 * // A server-rendered page passes plain strings so the markup carries them.
 * <ZitadelLogin projectId="296547382910273" proxyPath="/__nextgen" purpose="register" />
 * ```
 *
 * @see {@link ZitadelLoginProps}
 */
export const ZitadelLogin = React.forwardRef<ZitadelLoginElement, ZitadelLoginProps>(
  function ZitadelLogin(
    {
      purpose,
      resumeFlowId,
      postSignInUrl,
      onFlowStep,
      onFlowInput,
      onFlowComplete,
      onFlowRedirect,
      onFlowError,
      ...props
    },
    ref,
  ) {
    // The standard HTML attributes are the only extra props the element takes.
    const attributes = standardAttributes(props);
    return (
      <ZitadelLoginElementReact
        {...attributes}
        ref={ref}
        project={props.project}
        projectId={props.project?.projectId ?? props.projectId}
        proxyPath={proxyPathAttr(props.project?.proxyPath ?? props.proxyPath)}
        locales={props.locales}
        previewState={props.previewState}
        previewSuccessStep={props.previewSuccessStep}
        purpose={purpose ?? "login"}
        variant={props.variant}
        theme={props.theme}
        lang={props.lang}
        suppress-header={flag(props.suppressHeader)}
        suppress-password-toggle={flag(props.suppressPasswordToggle)}
        force-post-sign-in-url={flag(props.forcePostSignInUrl)}
        flow-name={props.flowName}
        {...projectAttributes(props)}
        resume-flow-id={resumeFlowId || undefined}
        post-sign-in-url={postSignInUrl || undefined}
        login-hint={props.loginHint || undefined}
        onZitadelFlowStep={onFlowStep && ((event) => withDetail(event, onFlowStep))}
        onZitadelFlowInput={onFlowInput && ((event) => withDetail(event, onFlowInput))}
        onZitadelFlowComplete={onFlowComplete && ((event) => withDetail(event, onFlowComplete))}
        onZitadelFlowRedirect={onFlowRedirect && ((event) => withDetail(event, onFlowRedirect))}
        onZitadelFlowError={onFlowError && ((event) => withDetail(event, onFlowError))}
      >
        {props.children}
      </ZitadelLoginElementReact>
    );
  },
);

ZitadelLogin.displayName = "ZitadelLogin";

/**
 * The props of {@link ZitadelLogout}.
 *
 * It is the widget's own props and its sign-out callback, inherited from `@zitadel/sdk-core` and
 * documented there, plus the standard HTML attributes (`className`, `style`, `id`, `title`,
 * `slot`, `hidden`, `role`, `tabIndex`, `data-*` and `aria-*`). Any other prop is ignored.
 */
export type ZitadelLogoutProps = ZitadelLogoutWidgetProps &
  ZitadelWidgetAttributes & {
    /**
     * Content for the named slots of the element, such as a link with `slot="actions"`.
     *
     * @defaultValue Unset: the element shows only its own content.
     */
    children?: React.ReactNode;
  };

/**
 * Renders the sign-out control as a React component that wraps the `<zitadel-logout>` widget.
 *
 * The component binds the project handle as a DOM property, or the discrete `projectId` and
 * `proxyPath` props as attributes, and forwards the widget's `zitadel-signout` event as the
 * optional `onSignout` callback and its `zitadel-session-error` event as the optional `onSessionError`
 * callback. Use it in an account menu or a profile page. A callback may
 * return a promise: the component registers it on the `waitUntil` of the event detail, so the
 * widget waits for it, for at most two seconds, before it navigates.
 *
 * The project attributes, including `publishable-key` and `theme`, are written into server
 * markup, and an empty `postSignOutUrl` writes no attribute. A forwarded `ref` resolves to the
 * underlying `<zitadel-logout>` element.
 *
 * @example
 * ```tsx
 * import { ZitadelLogout } from "@zitadel/sdk-react";
 *
 * export function AccountMenu() {
 *   return <ZitadelLogout projectId="296547382910273" postSignOutUrl="/" />;
 * }
 * ```
 *
 * @see {@link ZitadelLogoutProps}
 */
export const ZitadelLogout = React.forwardRef<ZitadelLogoutElement, ZitadelLogoutProps>(
  function ZitadelLogout({ onSignout, onSessionError, ...props }, ref) {
    // The standard HTML attributes are the only extra props the element takes.
    const attributes = standardAttributes(props);
    return (
      <ZitadelLogoutElementReact
        {...attributes}
        project={props.project}
        projectId={props.project?.projectId ?? props.projectId}
        proxyPath={proxyPathAttr(props.project?.proxyPath ?? props.proxyPath)}
        theme={props.theme}
        lang={props.lang}
        locales={props.locales}
        profile-url={props.profileUrl || undefined}
        {...projectAttributes(props)}
        post-sign-out-url={props.postSignOutUrl || undefined}
        ref={ref}
        onZitadelSignout={onSignout && ((event) => withDetail(event, onSignout))}
        onZitadelSessionError={onSessionError && ((event) => withDetail(event, onSessionError))}
      >
        {props.children}
      </ZitadelLogoutElementReact>
    );
  },
);

ZitadelLogout.displayName = "ZitadelLogout";

/**
 * The props of {@link ZitadelSession}.
 *
 * It is the widget's own props and its sign-out callback, inherited from `@zitadel/sdk-core` and
 * documented there, plus the standard HTML attributes (`className`, `style`, `id`, `title`,
 * `slot`, `hidden`, `role`, `tabIndex`, `data-*` and `aria-*`). Any other prop is ignored.
 */
export type ZitadelSessionProps = ZitadelSessionWidgetProps &
  ZitadelWidgetAttributes & {
    /**
     * Content for the named slots of the element, such as a link with `slot="actions"`.
     *
     * @defaultValue Unset: the element shows only its own content.
     */
    children?: React.ReactNode;
  };

/**
 * Renders the signed-in "signed in as" card with a sign-out action as a React component that
 * wraps the `<zitadel-session>` widget.
 *
 * The card reads the current session from the same-origin proxy path and shows who is signed in;
 * it shows nothing sensitive and never exposes the session token. Use it in a header or profile
 * page when the stock card is enough. To build your own UI from the same read, use
 * `useSession` instead.
 *
 * The component binds the project handle as a DOM property, or the discrete `projectId` and
 * `proxyPath` props as attributes, and forwards the widget's `zitadel-signout` event as the
 * optional `onSignout` callback. A callback may return a promise: the component registers it on
 * the `waitUntil` of the event detail, so the widget waits for it, for at most two seconds,
 * before it navigates. The project attributes, including `publishable-key`, `heading`,
 * `logout-label`, `variant`, `theme` and `suppress-header`, are written into server markup. A
 * forwarded `ref` resolves to the underlying `<zitadel-session>` element.
 *
 * @example
 * ```tsx
 * import { ZitadelSession } from "@zitadel/sdk-react";
 *
 * export function Header() {
 *   return <ZitadelSession projectId="296547382910273" postSignOutUrl="/login" />;
 * }
 * ```
 *
 * @see {@link ZitadelSessionProps}
 */
export const ZitadelSession = React.forwardRef<ZitadelSessionElement, ZitadelSessionProps>(
  function ZitadelSession({ onSignout, onSessionError, ...props }, ref) {
    // The standard HTML attributes are the only extra props the element takes.
    const attributes = standardAttributes(props);
    return (
      <ZitadelSessionElementReact
        {...attributes}
        project={props.project}
        projectId={props.project?.projectId ?? props.projectId}
        proxyPath={proxyPathAttr(props.project?.proxyPath ?? props.proxyPath)}
        heading={props.heading}
        logout-label={props.logoutLabel}
        variant={props.variant}
        theme={props.theme}
        suppress-header={flag(props.suppressHeader)}
        lang={props.lang}
        locales={props.locales}
        {...projectAttributes(props)}
        post-sign-out-url={props.postSignOutUrl || undefined}
        ref={ref}
        onZitadelSignout={onSignout && ((event) => withDetail(event, onSignout))}
        onZitadelSessionError={onSessionError && ((event) => withDetail(event, onSessionError))}
      >
        {props.children}
      </ZitadelSessionElementReact>
    );
  },
);

ZitadelSession.displayName = "ZitadelSession";

/**
 * What one `<zitadel-my-*>` wrapper is made of.
 *
 * @typeParam Tag - The widget tag the wrapper renders.
 * @example
 * ```ts
 * const entry: MyWidgetEntry<"zitadel-my-profile"> = MY_PROFILE;
 * ```
 */
interface MyWidgetEntry<Tag extends ZitadelWidgetTag> {
  /**
   * The custom element the wrapper renders.
   */
  readonly tag: Tag;
  /**
   * The props written as attributes besides the project coordinates, so server markup has them.
   */
  readonly attributes: readonly string[];
  /**
   * The element events the wrapper forwards to its callback props.
   */
  readonly events: readonly (keyof ZitadelMyEventMap)[];
}

/**
 * The props every `<zitadel-my-*>` wrapper takes.
 *
 * @example
 * ```ts
 * const props: MyWidgetProps = { variant: "page" };
 * ```
 */
type MyWidgetProps = ZitadelMyProfileWidgetProps &
  ZitadelWidgetAttributes & {
    /**
     * The `<zitadel-my-*>` sections nested in the page, each one a tab of it, in written order.
     * Other children are not shown, unless they name one of the page's slots with `slot`.
     *
     * @defaultValue Unset: the page shows its registry tabs.
     */
    children?: React.ReactNode;
  };

/**
 * Builds the `createComponent` binding of one `<zitadel-my-*>` element.
 *
 * @typeParam Tag - The widget tag of the element.
 * @param entry - The tag, attributes and events of the element.
 * @returns The bound element, whose callback props are named by `ZITADEL_MY_EVENT_HANDLERS`.
 * @example
 * ```ts
 * const element = createMyElement(MY_PROFILE);
 * ```
 */
function createMyElement<Tag extends ZitadelWidgetTag>(
  entry: MyWidgetEntry<Tag>,
): React.ElementType {
  return createComponent({
    react: React,
    tagName: entry.tag,
    elementClass: asAttributes(entry.tag, "url", ...entry.attributes),
    events: Object.fromEntries(
      entry.events.map((name) => [ZITADEL_MY_EVENT_HANDLERS[name], eventName(name)]),
    ),
  });
}

/**
 * Renders one `<zitadel-my-*>` element from the props of its wrapper.
 *
 * @typeParam Tag - The widget tag of the element.
 * @param Element - The binding that {@link createMyElement} built for the entry.
 * @param entry - The tag, attributes and events of the element.
 * @param props - The wrapper props.
 * @param ref - The ref forwarded to the element.
 * @returns The element.
 * @example
 * ```ts
 * renderMyWidget(MyProfileElementReact, MY_PROFILE, props, ref);
 * ```
 */
function renderMyWidget<Tag extends ZitadelWidgetTag>(
  Element: React.ElementType,
  entry: MyWidgetEntry<Tag>,
  props: MyWidgetProps,
  ref: React.ForwardedRef<HTMLElementTagNameMap[Tag]>,
) {
  // The standard HTML attributes are the only extra props the element takes.
  const attributes = standardAttributes(props);
  const handlers: ZitadelMyHandlers = props;
  const listeners = entry.events.map((name) => {
    const key = ZITADEL_MY_EVENT_HANDLERS[name];
    const handler: ((detail: ZitadelMyDetail) => unknown) | undefined = handlers[key];
    return [key, handler && ((event: Event) => withDetail(event, handler))];
  });
  return (
    <Element
      {...attributes}
      ref={ref}
      project={props.project}
      projectId={props.project?.projectId ?? props.projectId}
      proxyPath={proxyPathAttr(props.project?.proxyPath ?? props.proxyPath)}
      locales={props.locales}
      lang={props.lang}
      sign-in-url={props.signInUrl || undefined}
      variant={props.variant}
      theme={props.theme}
      suppress-header={flag(props.suppressHeader)}
      {...projectAttributes(props)}
      {...Object.fromEntries(listeners)}
    >
      {props.children}
    </Element>
  );
}

/**
 * The entry of the account page.
 */
const MY_PROFILE: MyWidgetEntry<typeof widgetTags.myProfile> = {
  tag: widgetTags.myProfile,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * The entry of the details element, the signed-in user's own attributes.
 */
const MY_DETAILS: MyWidgetEntry<typeof widgetTags.myDetails> = {
  tag: widgetTags.myDetails,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * The entry of the sessions element, the places the signed-in user is signed in.
 */
const MY_SESSIONS: MyWidgetEntry<typeof widgetTags.mySessions> = {
  tag: widgetTags.mySessions,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * The `createComponent` binding of the account page.
 */
const MyProfileElementReact = createMyElement(MY_PROFILE);

/**
 * The `createComponent` binding of the details element.
 */
const MyDetailsElementReact = createMyElement(MY_DETAILS);

/**
 * The `createComponent` binding of the sessions element.
 */
const MySessionsElementReact = createMyElement(MY_SESSIONS);

/**
 * The entry of the password element, which changes the password of the signed-in user.
 */
const MY_PASSWORD: MyWidgetEntry<typeof widgetTags.myPassword> = {
  tag: widgetTags.myPassword,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * The `createComponent` binding of the password element.
 */
const MyPasswordElementReact = createMyElement(MY_PASSWORD);

/**
 * The entry of the accounts element, which lists and unlinks the linked accounts of the signed-in user.
 */
const MY_ACCOUNTS: MyWidgetEntry<typeof widgetTags.myAccounts> = {
  tag: widgetTags.myAccounts,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * The `createComponent` binding of the accounts element.
 */
const MyAccountsElementReact = createMyElement(MY_ACCOUNTS);

/**
 * The entry of the apps element, which lists the connected apps of the signed-in user and revokes them.
 */
const MY_APPS: MyWidgetEntry<typeof widgetTags.myApps> = {
  tag: widgetTags.myApps,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * The entry of the passkeys element, which lists the passkeys of the signed-in user and adds or removes them.
 */
const MY_PASSKEYS: MyWidgetEntry<typeof widgetTags.myPasskeys> = {
  tag: widgetTags.myPasskeys,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * The entry of the deletion element, which deletes the account of the signed-in user.
 */
const MY_DELETION: MyWidgetEntry<typeof widgetTags.myDeletion> = {
  tag: widgetTags.myDeletion,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * The `createComponent` binding of the apps element.
 */
const MyAppsElementReact = createMyElement(MY_APPS);

/**
 * The `createComponent` binding of the passkeys element.
 */
const MyPasskeysElementReact = createMyElement(MY_PASSKEYS);

/**
 * The `createComponent` binding of the deletion element.
 */
const MyDeletionElementReact = createMyElement(MY_DELETION);

/**
 * The props of {@link ZitadelMyProfile}.
 *
 * It is the widget's own props and event callbacks, inherited from `@zitadel/sdk-core` and
 * documented there, plus the standard HTML attributes (`className`, `style`, `id`, `title`,
 * `slot`, `hidden`, `role`, `tabIndex`, `data-*` and `aria-*`). Any other prop is ignored.
 *
 * @example
 * ```ts
 * const props: ZitadelMyProfileProps = { variant: "page", lang: "de" };
 * ```
 */
export type ZitadelMyProfileProps = MyWidgetProps;

/**
 * Renders the signed-in user's account page as a React component that wraps the
 * `<zitadel-my-profile>` widget.
 *
 * The widget shows who is signed in and the account tabs, and says so when nobody is signed in.
 * Use it on an account page.
 *
 * The component binds the project handle and `locales` as DOM properties, or the discrete
 * `projectId` and `proxyPath` props as attributes. It forwards `zitadel-signout` as `onSignout`,
 * `zitadel-session-error` as `onSessionError` and `zitadel-profile-update` as `onProfileUpdate`.
 * A callback may return a promise: the component registers it on the `waitUntil` of the event
 * detail, when the detail has one. The project attributes, including `publishable-key`, `variant`,
 * `theme`, `lang` and `suppress-header`, are written into server markup. A forwarded `ref`
 * resolves to the underlying `<zitadel-my-profile>` element.
 *
 * @example
 * ```tsx
 * import { ZitadelMyProfile } from "@zitadel/sdk-react";
 *
 * export function AccountPage() {
 *   return <ZitadelMyProfile projectId="296547382910273" variant="page" />;
 * }
 * ```
 *
 * @see {@link ZitadelMyProfileProps}
 */
export const ZitadelMyProfile = React.forwardRef<ZitadelMyProfileElement, ZitadelMyProfileProps>(
  function ZitadelMyProfile(props, ref) {
    return renderMyWidget(MyProfileElementReact, MY_PROFILE, props, ref);
  },
);

ZitadelMyProfile.displayName = "ZitadelMyProfile";

/**
 * The props of {@link ZitadelMyDetails}.
 *
 * It is the widget's own props and event callbacks, inherited from `@zitadel/sdk-core` and
 * documented there, plus the standard HTML attributes (`className`, `style`, `id`, `title`,
 * `slot`, `hidden`, `role`, `tabIndex`, `data-*` and `aria-*`). Any other prop is ignored.
 *
 * @example
 * ```ts
 * const props: ZitadelMyDetailsProps = { variant: "page", lang: "de" };
 * ```
 */
export type ZitadelMyDetailsProps = MyWidgetProps;

/**
 * Renders the signed-in user's own details as a React component that wraps the
 * `<zitadel-my-details>` element.
 *
 * The element shows a form with the user's attributes, as far as the user schema lets them be
 * edited. Use it on its own, or as the details tab of a page. The component binds the project
 * handle and `locales` as DOM properties, or the discrete `projectId` and `proxyPath` props as
 * attributes. It forwards `zitadel-signout` as `onSignout`, `zitadel-session-error` as
 * `onSessionError` and `zitadel-profile-update` as `onProfileUpdate`. A forwarded `ref` resolves
 * to the underlying `<zitadel-my-details>` element.
 *
 * @example
 * ```tsx
 * import { ZitadelMyDetails } from "@zitadel/sdk-react";
 *
 * export function DetailsPage() {
 *   return <ZitadelMyDetails projectId="296547382910273" variant="page" />;
 * }
 * ```
 *
 * @see {@link ZitadelMyDetailsProps}
 */
export const ZitadelMyDetails = React.forwardRef<ZitadelMyDetailsElement, ZitadelMyDetailsProps>(
  function ZitadelMyDetails(props, ref) {
    return renderMyWidget(MyDetailsElementReact, MY_DETAILS, props, ref);
  },
);

ZitadelMyDetails.displayName = "ZitadelMyDetails";

/**
 * The props of {@link ZitadelMySessions}.
 *
 * It is the widget's own props and event callbacks, inherited from `@zitadel/sdk-core` and
 * documented there, plus the standard HTML attributes (`className`, `style`, `id`, `title`,
 * `slot`, `hidden`, `role`, `tabIndex`, `data-*` and `aria-*`). Any other prop is ignored.
 *
 * @example
 * ```ts
 * const props: ZitadelMySessionsProps = { variant: "page", lang: "de" };
 * ```
 */
export type ZitadelMySessionsProps = MyWidgetProps;

/**
 * Renders the places the signed-in user is signed in as a React component that wraps the
 * `<zitadel-my-sessions>` element.
 *
 * The element lists those sessions and lets the visitor sign each of them out. Use it on its own,
 * or as the sessions tab of a page. The component binds the project
 * handle and `locales` as DOM properties, or the discrete `projectId` and `proxyPath` props as
 * attributes. It forwards `zitadel-signout` as `onSignout`, `zitadel-session-error` as
 * `onSessionError` and `zitadel-profile-update` as `onProfileUpdate`. A forwarded `ref` resolves
 * to the underlying `<zitadel-my-sessions>` element.
 *
 * @example
 * ```tsx
 * import { ZitadelMySessions } from "@zitadel/sdk-react";
 *
 * export function SessionsPage() {
 *   return <ZitadelMySessions projectId="296547382910273" variant="page" />;
 * }
 * ```
 *
 * @see {@link ZitadelMySessionsProps}
 */
export const ZitadelMySessions = React.forwardRef<ZitadelMySessionsElement, ZitadelMySessionsProps>(
  function ZitadelMySessions(props, ref) {
    return renderMyWidget(MySessionsElementReact, MY_SESSIONS, props, ref);
  },
);

ZitadelMySessions.displayName = "ZitadelMySessions";

/**
 * The props of {@link ZitadelMyPassword}.
 *
 * It is the widget's own props and event callbacks, inherited from `@zitadel/sdk-core` and
 * documented there, plus the standard HTML attributes (`className`, `style`, `id`, `title`,
 * `slot`, `hidden`, `role`, `tabIndex`, `data-*` and `aria-*`). Any other prop is ignored.
 *
 * @example
 * ```ts
 * const props: ZitadelMyPasswordProps = { variant: "page", lang: "de" };
 * ```
 */
export type ZitadelMyPasswordProps = MyWidgetProps;

/**
 * Renders the password of the signed-in user as a React component that wraps the
 * `<zitadel-my-password>` element.
 *
 * The element asks for the current password and the new one, and changes the password. Use it on
 * its own, or as the password tab of a page. The component binds the project handle and `locales`
 * as DOM properties, or the discrete `projectId` and `proxyPath` props as attributes. It forwards
 * `zitadel-signout` as `onSignout`, `zitadel-session-error` as `onSessionError` and
 * `zitadel-profile-update` as `onProfileUpdate`. A forwarded `ref` resolves to the underlying
 * `<zitadel-my-password>` element.
 *
 * @example
 * ```tsx
 * import { ZitadelMyPassword } from "@zitadel/sdk-react";
 *
 * export function PasswordPage() {
 *   return <ZitadelMyPassword projectId="296547382910273" variant="page" />;
 * }
 * ```
 *
 * @see {@link ZitadelMyPasswordProps}
 */
export const ZitadelMyPassword = React.forwardRef<ZitadelMyPasswordElement, ZitadelMyPasswordProps>(
  function ZitadelMyPassword(props, ref) {
    return renderMyWidget(MyPasswordElementReact, MY_PASSWORD, props, ref);
  },
);

ZitadelMyPassword.displayName = "ZitadelMyPassword";

/**
 * The props of {@link ZitadelMyAccounts}.
 *
 * It is the widget's own props and event callbacks, inherited from `@zitadel/sdk-core` and
 * documented there, plus the standard HTML attributes (`className`, `style`, `id`, `title`,
 * `slot`, `hidden`, `role`, `tabIndex`, `data-*` and `aria-*`). Any other prop is ignored.
 *
 * @example
 * ```ts
 * const props: ZitadelMyAccountsProps = { variant: "page", lang: "de" };
 * ```
 */
export type ZitadelMyAccountsProps = MyWidgetProps;

/**
 * Renders the linked accounts of the signed-in user as a React component that wraps the
 * `<zitadel-my-accounts>` element.
 *
 * The element lists the linked accounts of the signed-in user and unlinks one. Use it on
 * its own, or as the accounts tab of a page. The component binds the project handle and `locales`
 * as DOM properties, or the discrete `projectId` and `proxyPath` props as attributes. It forwards
 * `zitadel-signout` as `onSignout`, `zitadel-session-error` as `onSessionError` and
 * `zitadel-profile-update` as `onProfileUpdate`. A forwarded `ref` resolves to the underlying
 * `<zitadel-my-accounts>` element.
 *
 * @example
 * ```tsx
 * import { ZitadelMyAccounts } from "@zitadel/sdk-react";
 *
 * export function AccountsPage() {
 *   return <ZitadelMyAccounts projectId="296547382910273" variant="page" />;
 * }
 * ```
 *
 * @see {@link ZitadelMyAccountsProps}
 */
export const ZitadelMyAccounts = React.forwardRef<ZitadelMyAccountsElement, ZitadelMyAccountsProps>(
  function ZitadelMyAccounts(props, ref) {
    return renderMyWidget(MyAccountsElementReact, MY_ACCOUNTS, props, ref);
  },
);

ZitadelMyAccounts.displayName = "ZitadelMyAccounts";

/**
 * The props of {@link ZitadelMyApps}.
 *
 * It is the widget's own props and event callbacks, inherited from `@zitadel/sdk-core` and
 * documented there, plus the standard HTML attributes (`className`, `style`, `id`, `title`,
 * `slot`, `hidden`, `role`, `tabIndex`, `data-*` and `aria-*`). Any other prop is ignored.
 *
 * @example
 * ```ts
 * const props: ZitadelMyAppsProps = { variant: "page", lang: "de" };
 * ```
 */
export type ZitadelMyAppsProps = MyWidgetProps;

/**
 * Renders the apps the signed-in user let act for them as a React component that wraps the
 * `<zitadel-my-apps>` element.
 *
 * The element lists the connected apps of the signed-in user and revokes one or all of them. Use
 * it on its own, or as the apps tab of a page. The component binds the project handle and `locales`
 * as DOM properties, or the discrete `projectId` and `proxyPath` props as attributes. It forwards
 * `zitadel-signout` as `onSignout`, `zitadel-session-error` as `onSessionError` and
 * `zitadel-profile-update` as `onProfileUpdate`. A forwarded `ref` resolves to the underlying
 * `<zitadel-my-apps>` element.
 *
 * @example
 * ```tsx
 * import { ZitadelMyApps } from "@zitadel/sdk-react";
 *
 * export function AppsPage() {
 *   return <ZitadelMyApps projectId="296547382910273" variant="page" />;
 * }
 * ```
 *
 * @see {@link ZitadelMyAppsProps}
 */
export const ZitadelMyApps = React.forwardRef<ZitadelMyAppsElement, ZitadelMyAppsProps>(
  function ZitadelMyApps(props, ref) {
    return renderMyWidget(MyAppsElementReact, MY_APPS, props, ref);
  },
);

ZitadelMyApps.displayName = "ZitadelMyApps";

/**
 * The props of {@link ZitadelMyPasskeys}.
 *
 * It is the widget's own props and event callbacks, inherited from `@zitadel/sdk-core` and
 * documented there, plus the standard HTML attributes (`className`, `style`, `id`, `title`,
 * `slot`, `hidden`, `role`, `tabIndex`, `data-*` and `aria-*`). Any other prop is ignored.
 *
 * @example
 * ```ts
 * const props: ZitadelMyPasskeysProps = { variant: "page", lang: "de" };
 * ```
 */
export type ZitadelMyPasskeysProps = MyWidgetProps;

/**
 * Renders the passkeys of the signed-in user as a React component that wraps the
 * `<zitadel-my-passkeys>` element.
 *
 * The element lists the passkeys of the signed-in user and adds or removes them. Use
 * it on its own, or as the passkeys tab of a page. The component binds the project handle and `locales`
 * as DOM properties, or the discrete `projectId` and `proxyPath` props as attributes. It forwards
 * `zitadel-signout` as `onSignout`, `zitadel-session-error` as `onSessionError` and
 * `zitadel-profile-update` as `onProfileUpdate`. A forwarded `ref` resolves to the underlying
 * `<zitadel-my-passkeys>` element.
 *
 * @example
 * ```tsx
 * import { ZitadelMyPasskeys } from "@zitadel/sdk-react";
 *
 * export function PasskeysPage() {
 *   return <ZitadelMyPasskeys projectId="296547382910273" variant="page" />;
 * }
 * ```
 *
 * @see {@link ZitadelMyPasskeysProps}
 */
export const ZitadelMyPasskeys = React.forwardRef<ZitadelMyPasskeysElement, ZitadelMyPasskeysProps>(
  function ZitadelMyPasskeys(props, ref) {
    return renderMyWidget(MyPasskeysElementReact, MY_PASSKEYS, props, ref);
  },
);

ZitadelMyPasskeys.displayName = "ZitadelMyPasskeys";

/**
 * The props of {@link ZitadelMyDeletion}.
 *
 * It is the widget's own props and event callbacks, inherited from `@zitadel/sdk-core` and
 * documented there, plus the standard HTML attributes (`className`, `style`, `id`, `title`,
 * `slot`, `hidden`, `role`, `tabIndex`, `data-*` and `aria-*`). Any other prop is ignored.
 *
 * @example
 * ```ts
 * const props: ZitadelMyDeletionProps = { variant: "page", lang: "de" };
 * ```
 */
export type ZitadelMyDeletionProps = MyWidgetProps;

/**
 * Renders the account deletion of the signed-in user as a React component that wraps the
 * `<zitadel-my-deletion>` element.
 *
 * The element deletes the account of the signed-in user, after a confirmation. Use
 * it on its own, or as the deletion tab of a page. The component binds the project handle and `locales`
 * as DOM properties, or the discrete `projectId` and `proxyPath` props as attributes. It forwards
 * `zitadel-signout` as `onSignout`, `zitadel-session-error` as `onSessionError` and
 * `zitadel-profile-update` as `onProfileUpdate`. A forwarded `ref` resolves to the underlying
 * `<zitadel-my-deletion>` element.
 *
 * @example
 * ```tsx
 * import { ZitadelMyDeletion } from "@zitadel/sdk-react";
 *
 * export function DeletionPage() {
 *   return <ZitadelMyDeletion projectId="296547382910273" variant="page" />;
 * }
 * ```
 *
 * @see {@link ZitadelMyDeletionProps}
 */
export const ZitadelMyDeletion = React.forwardRef<ZitadelMyDeletionElement, ZitadelMyDeletionProps>(
  function ZitadelMyDeletion(props, ref) {
    return renderMyWidget(MyDeletionElementReact, MY_DELETION, props, ref);
  },
);

ZitadelMyDeletion.displayName = "ZitadelMyDeletion";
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
 * @example
 * ```tsx
 * import { ZitadelSignedIn } from "@zitadel/sdk-react";
 *
 * export function Header() {
 *   return (
 *     <ZitadelSignedIn>
 *       <a href="/profile">Profile</a>
 *     </ZitadelSignedIn>
 *   );
 * }
 * ```
 */
export function ZitadelSignedIn({
  children,
}: {
  children?: React.ReactNode | (() => React.ReactNode);
}): React.ReactElement {
  const shown = sessionGate(useSession()) === "signed-in";
  const visible = shown ? children : null;
  const content = typeof visible === "function" ? visible() : visible;
  return <>{content}</>;
}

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
 * @example
 * ```tsx
 * import { ZitadelSignedOut } from "@zitadel/sdk-react";
 *
 * export function Header() {
 *   return (
 *     <ZitadelSignedOut>
 *       <a href="/login">Sign in</a>
 *     </ZitadelSignedOut>
 *   );
 * }
 * ```
 */
export function ZitadelSignedOut({
  children,
}: {
  children?: React.ReactNode | (() => React.ReactNode);
}): React.ReactElement {
  const shown = sessionGate(useSession()) === "signed-out";
  const visible = shown ? children : null;
  const content = typeof visible === "function" ? visible() : visible;
  return <>{content}</>;
}
