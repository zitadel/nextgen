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
import { sessionGate } from "@zitadel/sdk-core/session";
import {
  flagAttr,
  proxyPathAttr,
  standardAttributes,
  withDetail,
  type ZitadelLoginProps as CoreLoginProps,
  type ZitadelLogoutProps as CoreLogoutProps,
  type ZitadelSessionProps as CoreSessionProps,
  type ZitadelStandardAttributeProps,
} from "@zitadel/sdk-core/types";
import type { ZitadelProject } from "@zitadel/sdk-core/config";
import { type Handle, type Props, type RemixNode, ref } from "remix/component";

import { useSession } from "./hooks/session.js";
import { assignGiven } from "./lib/given.js";

/**
 * What a widget component takes besides the widget props: the standard HTML attributes and `mix`,
 * Remix's mixin prop, so a page can style, label and reach the widget without a wrapper element.
 */
type ZitadelWidgetAttributes = ZitadelStandardAttributeProps<Props<"div">> & {
  /**
   * Remix mixins for the widget element, such as `ref(...)` to reach the element or `css(...)`.
   */
  mix?: Props<"div">["mix"];
};

/**
 * The props of {@link ZitadelLogin}: the widget props from `@zitadel/sdk-core`, the standard HTML
 * attributes and `mix`.
 */
export type ZitadelLoginProps = CoreLoginProps & ZitadelWidgetAttributes;

/**
 * The props of {@link ZitadelLogout}: the widget props from `@zitadel/sdk-core`, the standard HTML
 * attributes and `mix`.
 */
export type ZitadelLogoutProps = CoreLogoutProps & ZitadelWidgetAttributes;

/**
 * The props of {@link ZitadelSession}: the widget props from `@zitadel/sdk-core`, the standard HTML
 * attributes and `mix`.
 */
export type ZitadelSessionProps = CoreSessionProps & ZitadelWidgetAttributes;

/**
 * Returns the value in the browser and nothing on the server. Server rendering writes an object
 * prop as `[object Object]`, so the project handle and the locales are property-only values.
 *
 * @param value - The property value.
 * @returns The value in the browser, `undefined` on the server.
 */
function onClient<T>(value: T): T | undefined {
  return typeof document === "undefined" ? undefined : value;
}

/**
 * Returns the attributes on the server and none in the browser. A prop the element has a property
 * for is assigned as a property in the browser, where an unset value must keep the element's own
 * default, and written as an attribute in server markup, where the widget reads it on upgrade.
 *
 * @param attributes - The attributes by name; an `undefined` value writes nothing.
 * @returns The attributes on the server, an empty object in the browser.
 */
function serverOnly(attributes: Record<string, string | undefined>): Record<string, string> {
  if (typeof document !== "undefined") {
    return {};
  }
  return Object.fromEntries(
    Object.entries(attributes).filter((entry): entry is [string, string] => {
      return entry[1] !== undefined;
    }),
  );
}

/**
 * Maps the project coordinates to the attributes the widget reads, so they are present in the
 * server markup. The fields of the handle win over the discrete props, as they do inside the widget.
 *
 * @param props - The component props that carry the project coordinates.
 * @returns The `project-id`, `proxy-path`, `url` and `publishable-key` attributes.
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
 * Renders the `<zitadel-login>` sign-in widget.
 *
 * Use it on the page that signs visitors in. It starts a sign-in or a sign-up, or resumes one, and
 * renders every screen of it, so the app builds none of them. The component assigns the
 * {@link ZitadelProject} handle as a property in the browser, writes the project coordinates as
 * attributes (so they are in server markup), and forwards the `zitadel-*` events of the widget to
 * the optional callbacks. The callbacks and the handle need the component to run in the browser,
 * inside a `clientEntry`. Without a `purpose` the page's `purpose` query parameter decides, and
 * then the sign-in screen opens.
 *
 * A callback may return a promise. The component registers it on the `waitUntil` of the event
 * detail, so the widget waits for it, for at most two seconds, before it navigates. Only
 * `zitadel-login-complete` and `zitadel-login-redirect` carry `waitUntil`.
 *
 * @param handle - The component's handle, whose props are {@link ZitadelLoginProps}.
 * @returns The render function.
 *
 * @example
 * ```tsx
 * import { ZitadelLogin } from "@zitadel/sdk-remix/components";
 *
 * export function LoginPage() {
 *   return () => <ZitadelLogin postSignInUrl="/profile" />;
 * }
 * ```
 */
export function ZitadelLogin(handle: Handle<ZitadelLoginProps>) {
  let element: ZitadelLoginElement | undefined;
  const assign = () => {
    const props = handle.props;
    if (element) {
      assignGiven(element, {
        lang: props.lang,
        steps: props.steps,
        first: props.first,
        offerPasskey: props.offerPasskey,
        variant: props.variant,
        theme: props.theme,
        suppressHeader: props.suppressHeader,
        suppressPasswordToggle: props.suppressPasswordToggle,
        forcePostSignInUrl: props.forcePostSignInUrl,
      });
    }
  };
  return () => {
    const props = handle.props;
    handle.queueTask(assign);
    return (
      <zitadel-login
        {...standardAttributes(props)}
        {...projectAttributes(props)}
        {...serverOnly({
          lang: props.lang,
          steps: props.steps,
          first: props.first,
          "offer-passkey": flagAttr(props.offerPasskey),
          variant: props.variant,
          theme: props.theme,
          "suppress-header": flagAttr(props.suppressHeader),
          "suppress-password-toggle": flagAttr(props.suppressPasswordToggle),
          "force-post-sign-in-url": flagAttr(props.forcePostSignInUrl),
        })}
        project={onClient(props.project)}
        locales={onClient(props.locales)}
        solveCaptcha={onClient(props.solveCaptcha)}
        purpose={props.purpose}
        account-name={props.accountName}
        user-schema={props.userSchema}
        post-sign-in-url={props.postSignInUrl || undefined}
        resume-attempt-id={props.resumeAttemptId || undefined}
        mix={[
          ref((node: ZitadelLoginElement, signal) => {
            element = node;
            node.addEventListener(
              "zitadel-login-step",
              (event) => {
                withDetail(event, handle.props.onLoginStep);
              },
              { signal },
            );
            node.addEventListener(
              "zitadel-login-input",
              (event) => {
                withDetail(event, handle.props.onLoginInput);
              },
              { signal },
            );
            node.addEventListener(
              "zitadel-login-complete",
              (event) => {
                withDetail(event, handle.props.onLoginComplete);
              },
              { signal },
            );
            node.addEventListener(
              "zitadel-login-redirect",
              (event) => {
                withDetail(event, handle.props.onLoginRedirect);
              },
              { signal },
            );
            node.addEventListener(
              "zitadel-login-error",
              (event) => {
                withDetail(event, handle.props.onLoginError);
              },
              { signal },
            );
          }),
          props.mix,
        ]}
      />
    );
  };
}

/**
 * Renders the `<zitadel-logout>` sign-out widget.
 *
 * Use it where a visitor ends their session. The component assigns the {@link ZitadelProject}
 * handle as a property in the browser, writes the project coordinates as attributes, and forwards
 * the events of the widget to the optional callbacks, which need the component to run in the
 * browser, inside a `clientEntry`.
 *
 * @param handle - The component's handle, whose props are {@link ZitadelLogoutProps}.
 * @returns The render function.
 *
 * @example
 * ```tsx
 * import { ZitadelLogout } from "@zitadel/sdk-remix/components";
 *
 * export function Header() {
 *   return () => <ZitadelLogout postSignOutUrl="/" />;
 * }
 * ```
 */
export function ZitadelLogout(handle: Handle<ZitadelLogoutProps>) {
  let element: ZitadelLogoutElement | undefined;
  const assign = () => {
    if (element) {
      assignGiven(element, { theme: handle.props.theme });
    }
  };
  return () => {
    const props = handle.props;
    handle.queueTask(assign);
    return (
      <zitadel-logout
        {...standardAttributes(props)}
        {...projectAttributes(props)}
        {...serverOnly({ theme: props.theme })}
        project={onClient(props.project)}
        post-sign-out-url={props.postSignOutUrl || undefined}
        mix={[
          ref((node: ZitadelLogoutElement, signal) => {
            element = node;
            node.addEventListener(
              "zitadel-signout",
              (event) => {
                withDetail(event, handle.props.onSignout);
              },
              { signal },
            );
            node.addEventListener(
              "zitadel-session-error",
              (event) => {
                withDetail(event, handle.props.onSessionError);
              },
              { signal },
            );
          }),
          props.mix,
        ]}
      />
    );
  };
}

/**
 * Renders the `<zitadel-session>` card that shows who is signed in, with a sign-out action.
 *
 * Use it after sign-in, for example in a header or on a dashboard. The component assigns the
 * {@link ZitadelProject} handle as a property in the browser, writes the project coordinates as
 * attributes, and forwards the events of the widget to the optional callbacks, which need the
 * component to run in the browser, inside a `clientEntry`.
 *
 * @param handle - The component's handle, whose props are {@link ZitadelSessionProps}.
 * @returns The render function.
 *
 * @example
 * ```tsx
 * import { ZitadelSession } from "@zitadel/sdk-remix/components";
 *
 * export function ProfilePage() {
 *   return () => <ZitadelSession postSignOutUrl="/login" />;
 * }
 * ```
 */
export function ZitadelSession(handle: Handle<ZitadelSessionProps>) {
  let element: ZitadelSessionElement | undefined;
  const assign = () => {
    const props = handle.props;
    if (element) {
      assignGiven(element, {
        heading: props.heading,
        logoutLabel: props.logoutLabel,
        variant: props.variant,
        theme: props.theme,
        suppressHeader: props.suppressHeader,
      });
    }
  };
  return () => {
    const props = handle.props;
    handle.queueTask(assign);
    return (
      <zitadel-session
        {...standardAttributes(props)}
        {...projectAttributes(props)}
        {...serverOnly({
          heading: props.heading,
          "logout-label": props.logoutLabel,
          variant: props.variant,
          theme: props.theme,
          "suppress-header": flagAttr(props.suppressHeader),
        })}
        project={onClient(props.project)}
        post-sign-out-url={props.postSignOutUrl || undefined}
        mix={[
          ref((node: ZitadelSessionElement, signal) => {
            element = node;
            node.addEventListener(
              "zitadel-signout",
              (event) => {
                withDetail(event, handle.props.onSignout);
              },
              { signal },
            );
            node.addEventListener(
              "zitadel-session-error",
              (event) => {
                withDetail(event, handle.props.onSessionError);
              },
              { signal },
            );
          }),
          props.mix,
        ]}
      />
    );
  };
}

/**
 * The content of {@link ZitadelSignedIn} and {@link ZitadelSignedOut}: elements, or a function that
 * returns them and runs only while they are shown.
 */
type ZitadelGateProps = {
  children?: RemixNode | (() => RemixNode);
};

/**
 * Renders the content of a session gate.
 *
 * @param children - The elements, or a function that returns them.
 * @returns The content.
 */
function contentOf(children: ZitadelGateProps["children"]): RemixNode {
  return typeof children === "function" ? children() : children;
}

/**
 * Shows its content only while a user is signed in, for an app's own UI.
 *
 * It reads the same session as `useSession` and takes no props. It shows nothing on the server, on
 * the edge, while hydrating, while the session is loading and when the first read failed; use
 * `useSession` to render those states. A session revoked elsewhere shows after `refresh()` or a
 * reload.
 *
 * It is for display only and is not access control: do not put private data inside it, and protect
 * pages and data on the server.
 *
 * Do not put `ZitadelLogin` inside `ZitadelSignedOut`: a signed-in user can still need the login
 * page.
 *
 * @param handle - The component's handle, whose props carry the content.
 * @returns The render function.
 *
 * @example
 * ```tsx
 * import { ZitadelSignedIn } from "@zitadel/sdk-remix/components";
 *
 * export function Header() {
 *   return () => (
 *     <ZitadelSignedIn>
 *       <a href="/profile">Profile</a>
 *     </ZitadelSignedIn>
 *   );
 * }
 * ```
 */
export function ZitadelSignedIn(handle: Handle<ZitadelGateProps>) {
  const session = useSession(handle);
  return () => {
    return sessionGate(session) === "signed-in" ? contentOf(handle.props.children) : null;
  };
}

/**
 * Shows its content only while no user is signed in, for an app's own UI.
 *
 * It reads the same session as `useSession` and takes no props. It shows nothing on the server, on
 * the edge, while hydrating, while the session is loading and when the first read failed; use
 * `useSession` to render those states. A session revoked elsewhere shows after `refresh()` or a
 * reload.
 *
 * It is for display only and is not access control: do not put private data inside it, and protect
 * pages and data on the server.
 *
 * Do not put `ZitadelLogin` inside `ZitadelSignedOut`: a signed-in user can still need the login
 * page.
 *
 * @param handle - The component's handle, whose props carry the content.
 * @returns The render function.
 *
 * @example
 * ```tsx
 * import { ZitadelSignedOut } from "@zitadel/sdk-remix/components";
 *
 * export function Header() {
 *   return () => (
 *     <ZitadelSignedOut>
 *       <a href="/login">Sign in</a>
 *     </ZitadelSignedOut>
 *   );
 * }
 * ```
 */
export function ZitadelSignedOut(handle: Handle<ZitadelGateProps>) {
  const session = useSession(handle);
  return () => {
    return sessionGate(session) === "signed-out" ? contentOf(handle.props.children) : null;
  };
}
