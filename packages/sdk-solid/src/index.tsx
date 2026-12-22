import type {
  ZitadelLogin as ZitadelLoginElement,
  ZitadelLogout as ZitadelLogoutElement,
  ZitadelSession as ZitadelSessionElement,
} from "@zitadel/components";

/*
 * Registers <zitadel-login>, <zitadel-logout> and <zitadel-session> in the browser.
 * The edge build of the components package has no elements, so this does nothing there.
 */
import "@zitadel/components";
import { type JSX, Show } from "solid-js";
import { Dynamic } from "solid-js/web";
import { sessionGate } from "@zitadel/sdk-core/session";

import { withDetail, standardAttributes, widgetTags } from "@zitadel/sdk-core/types";
import {
  configureZitadel,
  getApi,
  getZitadelConfig,
  type ZitadelConfig,
  type ZitadelProject,
} from "@zitadel/sdk-core/config";
import { flagAttr } from "@zitadel/sdk-core/types";

import type {
  ZitadelFlowCompleteDetail,
  ZitadelFlowRedirectDetail,
  ZitadelFlowErrorDetail,
  ZitadelFlowInputDetail,
  ZitadelFlowStepDetail,
  ZitadelSignoutDetail,
  ZitadelSessionErrorDetail,
  ZitadelWidgetAttributes,
} from "./types.js";
import { useSession } from "./hooks/session.js";
import type {
  ZitadelLoginProps as CoreLoginProps,
  ZitadelLogoutProps as CoreLogoutProps,
  ZitadelSessionProps as CoreSessionProps,
} from "@zitadel/sdk-core/types";

/**
 * Adds the three widget tags to Solid's JSX typing, so `<zitadel-login>`, `<zitadel-logout>` and
 * `<zitadel-session>` type-check as intrinsic elements.
 *
 * The components in this package render these tags through `Dynamic`, which does not need the
 * typing, but an app that writes a widget tag by hand in JSX does. Properties that carry objects
 * or booleans use Solid's `prop:` prefix so they are assigned as DOM properties, never as
 * attributes. Event listeners use the `on:` prefix so the custom event names are not lower-cased.
 */
declare module "solid-js" {
  namespace JSX {
    /**
     * The widget tags Solid accepts in JSX.
     */
    interface IntrinsicElements {
      /**
       * The sign-in flow widget. Its attributes and properties mirror the props of
       * {@link ZitadelLogin}.
       */
      [widgetTags.login]: Omit<HTMLAttributes<HTMLElement>, "ref"> & {
        /**
         * The element reference, as a variable or a callback.
         */
        ref?: ZitadelLoginElement | ((el: ZitadelLoginElement) => void);
        /**
         * The project handle, assigned as a DOM property because it carries the publishable key.
         */
        "prop:project"?: ZitadelProject;
        /**
         * The locale overlays, assigned as a DOM property.
         */
        "prop:locales"?: Record<string, Partial<Record<string, string>>>;
        /**
         * The BCP-47 language tag attribute.
         */
        lang?: string;
        /**
         * The project id attribute, present in server markup.
         */
        "project-id"?: string;
        /**
         * The same-origin proxy path attribute, present in server markup.
         */
        "proxy-path"?: string;
        /**
         * The base URL attribute of the Zitadel instance.
         */
        url?: string;
        /**
         * The publishable key attribute, which is browser-safe.
         */
        "publishable-key"?: string;
        /**
         * The purpose of the flow. The older name of `flow-purpose`: both set the same thing, and
         * `flow-purpose` wins when both are set. The default is `login`, and it does not override
         * the page's `flow_purpose` query parameter; any other `purpose` does.
         */
        purpose?: string;
        /**
         * The attribute that selects a flow definition by name.
         */
        "flow-name"?: string;
        /**
         * The screen to open, such as `"register"` for the sign-up screen.
         *
         * It sets the same thing as `purpose`, and wins over it when both are set. When unset, and
         * `purpose` is unset or `login`, the `flow_purpose` query parameter of the page is used,
         * which `signIn()`, the server `ensureAuthenticated()` and the `signedIn()` guards set; a
         * value of that parameter that is not a known purpose is ignored. A value set here is sent
         * as it is, without a check, and the server refuses a purpose that it does not know.
         *
         * @defaultValue unset, so `purpose` applies
         * @example "register"
         */
        "flow-purpose"?: string;
        /**
         * The account name to pre-fill in the sign-in field, such as an email address.
         *
         * It must have at most 254 characters and no control or bidirectional control character. The widget never submits it for
         * the user and never looks it up, and the login hint of an authorization request takes its place.
         * When unset, the `account_name` query parameter of the page is used. It is visible in the URL
         * and in logs, and carries no secret. A value that is not acceptable is ignored with a warning.
         *
         * @example "ada@example.com"
         */
        "account-name"?: string;
        /**
         * The team to scope the sign-in to.
         *
         * It must have at most 128 characters and no control or bidirectional control character. When unset, the `team_id` query
         * parameter of the page is used. A value that is not acceptable is ignored with a warning.
         *
         * @example "team-1"
         */
        "team-id"?: string;
        /**
         * The attribute that names where to go after a successful sign-in.
         */
        "post-sign-in-url"?: string;
        /**
         * Whether the post sign-in URL wins over a return target, as a boolean attribute.
         */
        "attr:force-post-sign-in-url"?: string;
        /**
         * The layout attribute: a framed widget or a full page.
         */
        variant?: "widget" | "page";
        /**
         * The color scheme attribute.
         */
        theme?: "light" | "dark" | "auto";
        /**
         * Whether to hide the widget header, as a boolean attribute.
         */
        "attr:suppress-header"?: string;
        /**
         * Whether to hide the password visibility toggle, as a boolean attribute.
         */
        "attr:suppress-password-toggle"?: string;
        /**
         * Called when the flow shows a new step.
         */
        "on:zitadel-flow-step"?: (event: CustomEvent<ZitadelFlowStepDetail>) => void;
        /**
         * Called when the visitor submits input in a step.
         */
        "on:zitadel-flow-input"?: (event: CustomEvent<ZitadelFlowInputDetail>) => void;
        /**
         * Called when the flow completes.
         */
        "on:zitadel-flow-complete"?: (event: CustomEvent<ZitadelFlowCompleteDetail>) => void;
        /**
         * Called when the flow is about to redirect, for example to an identity provider.
         */
        "on:zitadel-flow-redirect"?: (event: CustomEvent<ZitadelFlowRedirectDetail>) => void;
        /**
         * Called when the flow fails.
         */
        "on:zitadel-flow-error"?: (event: CustomEvent<ZitadelFlowErrorDetail>) => void;
      };
      /**
       * The sign-out widget. Its attributes and properties mirror the props of
       * {@link ZitadelLogout}.
       */
      [widgetTags.logout]: Omit<HTMLAttributes<HTMLElement>, "ref"> & {
        /**
         * The element reference, as a variable or a callback.
         */
        ref?: ZitadelLogoutElement | ((el: ZitadelLogoutElement) => void);
        /**
         * The project handle, assigned as a DOM property because it carries the publishable key.
         */
        "prop:project"?: ZitadelProject;
        /**
         * The project id attribute, present in server markup.
         */
        "project-id"?: string;
        /**
         * The same-origin proxy path attribute, present in server markup.
         */
        "proxy-path"?: string;
        /**
         * The base URL attribute of the Zitadel instance.
         */
        url?: string;
        /**
         * The publishable key attribute, which is browser-safe.
         */
        "publishable-key"?: string;
        /**
         * The attribute that names where to go after sign-out.
         */
        "post-sign-out-url"?: string;
        /**
         * The color scheme attribute.
         */
        theme?: "light" | "dark" | "auto";
        /**
         * Called when the session ends.
         */
        "on:zitadel-signout"?: (event: CustomEvent<ZitadelSignoutDetail>) => void;
        /**
         * Called when loading the session or signing out fails.
         */
        "on:zitadel-session-error"?: (event: CustomEvent<ZitadelSessionErrorDetail>) => void;
      };
      /**
       * The signed-in session card. Its attributes and properties mirror the props of
       * {@link ZitadelSession}.
       */
      [widgetTags.session]: Omit<HTMLAttributes<HTMLElement>, "ref"> & {
        /**
         * The element reference, as a variable or a callback.
         */
        ref?: ZitadelSessionElement | ((el: ZitadelSessionElement) => void);
        /**
         * The project handle, assigned as a DOM property because it carries the publishable key.
         */
        "prop:project"?: ZitadelProject;
        /**
         * The project id attribute, present in server markup.
         */
        "project-id"?: string;
        /**
         * The same-origin proxy path attribute, present in server markup.
         */
        "proxy-path"?: string;
        /**
         * The base URL attribute of the Zitadel instance.
         */
        url?: string;
        /**
         * The publishable key attribute, which is browser-safe.
         */
        "publishable-key"?: string;
        /**
         * The attribute that names where to go after sign-out.
         */
        "post-sign-out-url"?: string;
        /**
         * The heading text attribute of the card.
         */
        heading?: string;
        /**
         * The label attribute of the sign-out action.
         */
        "logout-label"?: string;
        /**
         * The layout attribute: a framed widget or a full page.
         */
        variant?: "widget" | "page";
        /**
         * The color scheme attribute.
         */
        theme?: "light" | "dark" | "auto";
        /**
         * Whether to hide the card header, as a boolean attribute.
         */
        "attr:suppress-header"?: string;
        /**
         * Called when the session ends.
         */
        "on:zitadel-signout"?: (event: CustomEvent<ZitadelSignoutDetail>) => void;
        /**
         * Called when loading the session or signing out fails.
         */
        "on:zitadel-session-error"?: (event: CustomEvent<ZitadelSessionErrorDetail>) => void;
      };
    }
  }
}

/**
 * Maps the project coordinates to the attributes the widget reads, so they are present in the
 * server markup.
 *
 * Solid assigns the {@link ZitadelProject} handle to the element as a DOM property, and a property
 * is never written into server HTML. Without these attributes a server-rendered page would carry
 * no project coordinates until hydration. The handle also stays a property, because it carries the
 * publishable key and is what the element prefers once Solid hydrates. The fields of the handle
 * win over the discrete props, as they do inside the widget. An empty proxy path is written as
 * `/`, because the widget treats an empty `proxy-path` attribute as unset and falls back to its
 * default, while `/` normalizes to the site root.
 *
 * @param props - The component props that carry the project coordinates.
 * @returns The `project-id`, `proxy-path`, `url` and `publishable-key` attributes. A value is `undefined`, and so
 * omitted from the markup, when neither the handle nor the discrete prop sets it.
 */
function projectAttributes(props: {
  readonly project?: ZitadelProject;
  readonly projectId?: string;
  readonly proxyPath?: string;
}) {
  const proxyPath = props.project?.proxyPath ?? props.proxyPath;
  return {
    "project-id": props.project?.projectId ?? props.projectId,
    "proxy-path": proxyPath === "" ? "/" : proxyPath,
    url: props.project?.url,
    "publishable-key": props.project?.publishableKey,
  };
}

/**
 * The props of {@link ZitadelLogin}: the widget props from `@zitadel/sdk-core`, the standard HTML
 * attributes and a `ref`.
 *
 * The standard HTML attributes let an app style and label the
 * sign-in flow without a wrapper element. Nothing else reaches the element: a prop outside the widget
 * props and those attributes is a type error, so nothing the type accepts is dropped. The widget
 * props themselves are documented once, in `@zitadel/sdk-core`.
 *
 * @example
 * ```tsx
 * const props: ZitadelLoginProps = { project, class: "auth-card" };
 * ```
 */
export type ZitadelLoginProps = CoreLoginProps &
  ZitadelWidgetAttributes & {
    /**
     * Receives the underlying `<zitadel-login>` element, either as a variable or through a
     * callback.
     *
     * Use it to reach the upgraded web component imperatively, for example to call a method on it
     * or to read a property. Solid resolves the reference after it creates the element, which
     * happens in the browser only: it is never called while rendering on the server, and the
     * element is not upgraded yet at that moment if the components module has not registered it.
     *
     * @example
     * ```tsx
     * <ZitadelLogin project={project} ref={(el) => console.log(el.tagName)} />
     * ```
     */
    ref?: ZitadelLoginElement | ((el: ZitadelLoginElement) => void);
  };

/**
 * The props of {@link ZitadelLogout}: the widget props from `@zitadel/sdk-core`, the standard HTML
 * attributes and a `ref`.
 *
 * The standard HTML attributes let an app style and label the
 * sign-out button without a wrapper element. Nothing else reaches the element: a prop outside the widget
 * props and those attributes is a type error, so nothing the type accepts is dropped. The widget
 * props themselves are documented once, in `@zitadel/sdk-core`.
 *
 * @example
 * ```tsx
 * const props: ZitadelLogoutProps = { project, class: "auth-card" };
 * ```
 */
export type ZitadelLogoutProps = CoreLogoutProps &
  ZitadelWidgetAttributes & {
    /**
     * Receives the underlying `<zitadel-logout>` element, either as a variable or through a
     * callback.
     *
     * Use it to reach the upgraded web component imperatively, for example to call a method on it
     * or to read a property. Solid resolves the reference after it creates the element, which
     * happens in the browser only: it is never called while rendering on the server, and the
     * element is not upgraded yet at that moment if the components module has not registered it.
     *
     * @example
     * ```tsx
     * <ZitadelLogout project={project} ref={(el) => console.log(el.tagName)} />
     * ```
     */
    ref?: ZitadelLogoutElement | ((el: ZitadelLogoutElement) => void);
  };

/**
 * The props of {@link ZitadelSession}: the widget props from `@zitadel/sdk-core`, the standard HTML
 * attributes and a `ref`.
 *
 * The standard HTML attributes let an app style and label the
 * signed-in session card without a wrapper element. Nothing else reaches the element: a prop outside the widget
 * props and those attributes is a type error, so nothing the type accepts is dropped. The widget
 * props themselves are documented once, in `@zitadel/sdk-core`.
 *
 * @example
 * ```tsx
 * const props: ZitadelSessionProps = { project, class: "auth-card" };
 * ```
 */
export type ZitadelSessionProps = CoreSessionProps &
  ZitadelWidgetAttributes & {
    /**
     * Receives the underlying `<zitadel-session>` element, either as a variable or through a
     * callback.
     *
     * Use it to reach the upgraded web component imperatively, for example to call a method on it
     * or to read a property. Solid resolves the reference after it creates the element, which
     * happens in the browser only: it is never called while rendering on the server, and the
     * element is not upgraded yet at that moment if the components module has not registered it.
     *
     * @example
     * ```tsx
     * <ZitadelSession project={project} ref={(el) => console.log(el.tagName)} />
     * ```
     */
    ref?: ZitadelSessionElement | ((el: ZitadelSessionElement) => void);
  };

/**
 * Re-exports the configuration helpers of `@zitadel/sdk-core`, so an app needs no direct dependency on
 * it.
 *
 * {@link configureZitadel} creates the project handle that the components take as `project`,
 * {@link getZitadelConfig} reads the configuration back and {@link getApi} returns the API client
 * for the configured project.
 */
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
} from "./types.js";

/*
 * Re-exported so scaffolded apps can wire the business copy overlay without a
 * direct @zitadel/components dependency (strict package managers reject those).
 */
export { businessLocales } from "@zitadel/components";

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
export { onSignedIn, onSignedOut, signIn, signOut } from "@zitadel/sdk-core/session";
export type { ZitadelSignInOptions, ZitadelSignOutOptions } from "@zitadel/sdk-core/session";
export { useSession } from "./hooks/session.js";
export type { ZitadelSessionResult } from "./hooks/types.js";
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
export { useUser } from "./hooks/user.js";
export type { ZitadelUserResult } from "./hooks/types.js";
export { userStore } from "@zitadel/sdk-core/session";
export type {
  ZitadelUserSnapshot,
  ZitadelUserStore,
} from "@zitadel/sdk-core/session";

/**
 * Renders the `<zitadel-login>` sign-in flow widget.
 *
 * Use it on the page that signs visitors in. It starts a flow for the given purpose, or resumes
 * one, and renders every screen of it, so the app builds none of them. The component binds the
 * {@link ZitadelProject} handle as a DOM property, writes the project coordinates as attributes
 * (so they are in server markup), and forwards the `zitadel-*` events of the widget to the
 * optional callbacks.
 *
 * The component builds its element with Solid's `Dynamic` and the tag name, on purpose. A DOM
 * template that Solid's compiler creates at import time needs a DOM, so the published dist could
 * not load or server-render on edge runtimes such as Cloudflare Workers and Vercel Edge. With
 * `Dynamic` the dist loads anywhere and server rendering writes a plain custom element tag with
 * its attributes. Do not replace `Dynamic` with a literal `<zitadel-login>` tag in this package.
 *
 * On the server only the tag and its attributes are written; the widget upgrades and starts its
 * flow in the browser after hydration. The attributes `project-id`, `proxy-path`, `url`,
 * `publishable-key`, `variant`, `theme`, `lang`, `suppress-header`, `suppress-password-toggle`
 * and `force-post-sign-in-url` are written into server markup. An unset or empty `resumeFlowId`
 * and `postSignInUrl` write no attribute, a `false` flag writes none, and an empty `proxyPath` is
 * written as `/`.
 *
 * A callback may return a promise. The component registers it on the `waitUntil` of the event
 * detail, so the widget waits for it, for at most two seconds, before it navigates. Only
 * `zitadel-flow-complete` and `zitadel-flow-redirect` carry `waitUntil`; the other
 * events, `zitadel-signout` included, carry none, so nothing waits for them.
 *
 * The standard HTML attributes are passed to the element with Solid's
 * `attr:` prefix, because Solid would otherwise assign them to a custom element as properties.
 * The `purpose` defaults to `login`.
 *
 * @param props - The widget props, the standard HTML attributes and an optional `ref`.
 * @returns The JSX element of the widget.
 *
 * @example
 * ```tsx
 * import { configureZitadel, ZitadelLogin } from "@zitadel/sdk-solid";
 *
 * const project = configureZitadel({ projectId: "my-project" });
 *
 * export function LoginPage() {
 *   return <ZitadelLogin project={project} onFlowComplete={() => console.log("signed in")} />;
 * }
 * ```
 */
export function ZitadelLogin(props: ZitadelLoginProps): JSX.Element {
  // The standard HTML attributes are the only extra props the element takes. Solid would assign
  // them to a custom element as properties, so they take its `attr:` prefix.
  const attributes = () => standardAttributes(props, "attr:");
  return (
    <Dynamic
      component={widgetTags.login}
      {...attributes()}
      ref={props.ref}
      prop:project={props.project}
      prop:locales={props.locales}
      lang={props.lang}
      {...projectAttributes(props)}
      purpose={props.purpose ?? "login"}
      flow-name={props.flowName}
      flow-purpose={props.flowPurpose}
      account-name={props.accountName}
      team-id={props.teamId}
      post-sign-in-url={props.postSignInUrl || undefined}
      attr:force-post-sign-in-url={flagAttr(props.forcePostSignInUrl)}
      resume-flow-id={props.resumeFlowId || undefined}
      variant={props.variant}
      theme={props.theme}
      attr:suppress-header={flagAttr(props.suppressHeader)}
      attr:suppress-password-toggle={flagAttr(props.suppressPasswordToggle)}
      on:zitadel-flow-step={(event) => withDetail(event, props.onFlowStep)}
      on:zitadel-flow-input={(event) => withDetail(event, props.onFlowInput)}
      on:zitadel-flow-complete={(event) => withDetail(event, props.onFlowComplete)}
      on:zitadel-flow-redirect={(event) => withDetail(event, props.onFlowRedirect)}
      on:zitadel-flow-error={(event) => withDetail(event, props.onFlowError)}
    />
  );
}

/**
 * Renders the `<zitadel-logout>` sign-out widget.
 *
 * Use it where a visitor ends their session. The component binds the {@link ZitadelProject}
 * handle as a DOM property, writes the project coordinates as attributes (so they are in server
 * markup), and forwards the `zitadel-signout` event of the widget to the optional callback.
 *
 * The component builds its element with Solid's `Dynamic` and the tag name, on purpose. A DOM
 * template that Solid's compiler creates at import time needs a DOM, so the published dist could
 * not load or server-render on edge runtimes. With `Dynamic` the dist loads anywhere. Do not
 * replace it with a literal `<zitadel-logout>` tag.
 *
 * The callback may return a promise. Nothing waits for it, because the `zitadel-signout` event carries no `waitUntil`. An empty `postSignOutUrl` writes no attribute. The
 * standard HTML attributes are passed with Solid's `attr:` prefix.
 *
 * @param props - The widget props, the standard HTML attributes and an optional `ref`.
 * @returns The JSX element of the widget.
 *
 * @example
 * ```tsx
 * import { ZitadelLogout } from "@zitadel/sdk-solid";
 *
 * <ZitadelLogout project={project} postSignOutUrl="/" />;
 * ```
 */
export function ZitadelLogout(props: ZitadelLogoutProps): JSX.Element {
  // The standard HTML attributes are the only extra props the element takes. Solid would assign
  // them to a custom element as properties, so they take its `attr:` prefix.
  const attributes = () => standardAttributes(props, "attr:");
  return (
    <Dynamic
      component={widgetTags.logout}
      {...attributes()}
      ref={props.ref}
      prop:project={props.project}
      {...projectAttributes(props)}
      post-sign-out-url={props.postSignOutUrl || undefined}
      theme={props.theme}
      on:zitadel-signout={(event) => withDetail(event, props.onSignout)}
      on:zitadel-session-error={(event) => withDetail(event, props.onSessionError)}
    />
  );
}

/**
 * Renders the `<zitadel-session>` card that shows who is signed in, with a sign-out action.
 *
 * Use it after sign-in, for example in a header or on a dashboard. The component binds the
 * {@link ZitadelProject} handle as a DOM property, writes the project coordinates as attributes
 * (so they are in server markup), and forwards the `zitadel-signout` event of the widget to the
 * optional callback.
 *
 * The component builds its element with Solid's `Dynamic` and the tag name, on purpose. A DOM
 * template that Solid's compiler creates at import time needs a DOM, so the published dist could
 * not load or server-render on edge runtimes. With `Dynamic` the dist loads anywhere. Do not
 * replace it with a literal `<zitadel-session>` tag.
 *
 * The callback may return a promise. Nothing waits for it, because the `zitadel-signout` event carries no `waitUntil`. An empty `postSignOutUrl` writes no attribute. The
 * standard HTML attributes are passed with Solid's `attr:` prefix.
 *
 * @param props - The widget props, the standard HTML attributes and an optional `ref`.
 * @returns The JSX element of the widget.
 *
 * @example
 * ```tsx
 * import { ZitadelSession } from "@zitadel/sdk-solid";
 *
 * <ZitadelSession project={project} heading="Signed in" />;
 * ```
 */
export function ZitadelSession(props: ZitadelSessionProps): JSX.Element {
  // The standard HTML attributes are the only extra props the element takes. Solid would assign
  // them to a custom element as properties, so they take its `attr:` prefix.
  const attributes = () => standardAttributes(props, "attr:");
  return (
    <Dynamic
      component={widgetTags.session}
      {...attributes()}
      ref={props.ref}
      prop:project={props.project}
      {...projectAttributes(props)}
      post-sign-out-url={props.postSignOutUrl || undefined}
      heading={props.heading}
      logout-label={props.logoutLabel}
      variant={props.variant}
      theme={props.theme}
      attr:suppress-header={flagAttr(props.suppressHeader)}
      on:zitadel-signout={(event) => withDetail(event, props.onSignout)}
      on:zitadel-session-error={(event) => withDetail(event, props.onSessionError)}
    />
  );
}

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
 * import { ZitadelSignedIn } from "@zitadel/sdk-solid";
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
export function ZitadelSignedIn(props: {
  children?: JSX.Element | (() => JSX.Element);
}): JSX.Element {
  const session = useSession();
  const shown = () => {
    return sessionGate(session) === "signed-in";
  };
  const content = () => {
    const visible = props.children;
    return typeof visible === "function" ? visible() : visible;
  };
  return <Show when={shown()}>{content()}</Show>;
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
 * import { ZitadelSignedOut } from "@zitadel/sdk-solid";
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
export function ZitadelSignedOut(props: {
  children?: JSX.Element | (() => JSX.Element);
}): JSX.Element {
  const session = useSession();
  const shown = () => {
    return sessionGate(session) === "signed-out";
  };
  const content = () => {
    const visible = props.children;
    return typeof visible === "function" ? visible() : visible;
  };
  return <Show when={shown()}>{content()}</Show>;
}
