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

/*
 * Registers <zitadel-login>, <zitadel-logout>, <zitadel-session> and the <zitadel-my-*> account
 * widgets in the browser.
 * The edge build of the components package has no elements, so this does nothing there.
 */
import "@zitadel/components";
import { type JSX, type ParentProps, Show } from "solid-js";
import { Dynamic } from "solid-js/web";
import { sessionGate } from "@zitadel/sdk-core/session";

import {
  withDetail,
  standardAttributes,
  widgetTags,
  ZITADEL_MY_EVENT_HANDLERS,
  ZITADEL_MY_EVENTS,
} from "@zitadel/sdk-core/types";
import {
  configureZitadel,
  getApi,
  getZitadelConfig,
  type ZitadelConfig,
  type ZitadelProject,
} from "@zitadel/sdk-core/config";

import type {
  ZitadelFlowCompleteDetail,
  ZitadelFlowRedirectDetail,
  ZitadelFlowErrorDetail,
  ZitadelFlowInputDetail,
  ZitadelFlowStepDetail,
  ZitadelSignoutDetail,
  ZitadelSessionErrorDetail,
  ZitadelProfileUpdateDetail,
  ZitadelWidgetAttributes,
} from "./types.js";
import { useSession } from "./hooks/session.js";
import type {
  ZitadelLoginProps as CoreLoginProps,
  ZitadelLogoutProps as CoreLogoutProps,
  ZitadelMyEventMap,
  ZitadelWidgetTag,
  ZitadelMyDetailsProps as CoreMyDetailsProps,
  ZitadelMyPasswordProps as CoreMyPasswordProps,
  ZitadelMyAccountsProps as CoreMyAccountsProps,
  ZitadelMyAppsProps as CoreMyAppsProps,
  ZitadelMyPasskeysProps as CoreMyPasskeysProps,
  ZitadelMyDeletionProps as CoreMyDeletionProps,
  ZitadelMySessionsProps as CoreMySessionsProps,
  ZitadelMyDetail,
  ZitadelMyProfileProps as CoreMyProfileProps,
  ZitadelSessionProps as CoreSessionProps,
} from "@zitadel/sdk-core/types";

/**
 * Adds the widget tags to Solid's JSX typing, so every `<zitadel-*>` tag type-checks as an intrinsic
 * element.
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
         * The flow purpose attribute.
         */
        purpose?: string;
        /**
         * The attribute that selects a flow definition by name.
         */
        "flow-name"?: string;
        /**
         * The attribute that names where to go after a successful sign-in.
         */
        "post-sign-in-url"?: string;
        /**
         * The login name the identifier field starts with on the first step.
         */
        "login-hint"?: string;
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
         * The account page the menu links to as "Manage account".
         */
        "profile-url"?: string;
        /**
         * The locale overlays, assigned as a DOM property.
         */
        "prop:locales"?: Record<string, Partial<Record<string, string>>>;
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
       * The signed-in user's account page. Its attributes and properties mirror the props of
       * {@link ZitadelMyProfile}.
       */
      [widgetTags.myProfile]: Omit<HTMLAttributes<HTMLElement>, "ref"> & {
        /**
         * The element reference, as a variable or a callback.
         */
        ref?: ZitadelMyProfileElement | ((el: ZitadelMyProfileElement) => void);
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
         * The BCP-47 language tag attribute.
         */
        lang?: string;
        /**
         * The locale overlays, assigned as a DOM property.
         */
        "prop:locales"?: Record<string, Partial<Record<string, string>>>;
        /**
         * The layout attribute: a framed widget or a full page.
         */
        variant?: "widget" | "page";
        /**
         * The color scheme attribute.
         */
        theme?: "light" | "dark" | "auto";
        /**
         * Whether to hide the widget heading, as a boolean attribute.
         */
        "attr:suppress-header"?: string;
        /**
         * The sign-in page the widget links to when a change needs a recent sign-in.
         */
        "attr:sign-in-url"?: string;
        /**
         * Called when the session ends.
         */
        "on:zitadel-signout"?: (event: CustomEvent<ZitadelSignoutDetail>) => void;
        /**
         * Called when loading the session or signing out fails.
         */
        "on:zitadel-session-error"?: (event: CustomEvent<ZitadelSessionErrorDetail>) => void;
        /**
         * Called after the signed-in user changed something on the page.
         */
        "on:zitadel-profile-update"?: (event: CustomEvent<ZitadelProfileUpdateDetail>) => void;
      };

      /**
       * The signed-in user's own details. Its attributes and properties mirror the props of
       * {@link ZitadelMyDetails}.
       */
      [widgetTags.myDetails]: Omit<HTMLAttributes<HTMLElement>, "ref"> & {
        /**
         * The element reference, as a variable or a callback.
         */
        ref?: ZitadelMyDetailsElement | ((el: ZitadelMyDetailsElement) => void);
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
         * The BCP-47 language tag attribute.
         */
        lang?: string;
        /**
         * The locale overlays, assigned as a DOM property.
         */
        "prop:locales"?: Record<string, Partial<Record<string, string>>>;
        /**
         * The layout attribute: a framed widget or a full page.
         */
        variant?: "widget" | "page";
        /**
         * The color scheme attribute.
         */
        theme?: "light" | "dark" | "auto";
        /**
         * Whether to hide the widget heading, as a boolean attribute.
         */
        "attr:suppress-header"?: string;
        /**
         * The sign-in page the widget links to when a change needs a recent sign-in.
         */
        "attr:sign-in-url"?: string;
        /**
         * Called when the session ends.
         */
        "on:zitadel-signout"?: (event: CustomEvent<ZitadelSignoutDetail>) => void;
        /**
         * Called when loading the session or signing out fails.
         */
        "on:zitadel-session-error"?: (event: CustomEvent<ZitadelSessionErrorDetail>) => void;
        /**
         * Called after the signed-in user changed something on the page.
         */
        "on:zitadel-profile-update"?: (event: CustomEvent<ZitadelProfileUpdateDetail>) => void;
      };

      /**
       * The places the signed-in user is signed in. Its attributes and properties mirror the props of
       * {@link ZitadelMySessions}.
       */
      [widgetTags.mySessions]: Omit<HTMLAttributes<HTMLElement>, "ref"> & {
        /**
         * The element reference, as a variable or a callback.
         */
        ref?: ZitadelMySessionsElement | ((el: ZitadelMySessionsElement) => void);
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
         * The BCP-47 language tag attribute.
         */
        lang?: string;
        /**
         * The locale overlays, assigned as a DOM property.
         */
        "prop:locales"?: Record<string, Partial<Record<string, string>>>;
        /**
         * The layout attribute: a framed widget or a full page.
         */
        variant?: "widget" | "page";
        /**
         * The color scheme attribute.
         */
        theme?: "light" | "dark" | "auto";
        /**
         * Whether to hide the widget heading, as a boolean attribute.
         */
        "attr:suppress-header"?: string;
        /**
         * The sign-in page the widget links to when a change needs a recent sign-in.
         */
        "attr:sign-in-url"?: string;
        /**
         * Called when the session ends.
         */
        "on:zitadel-signout"?: (event: CustomEvent<ZitadelSignoutDetail>) => void;
        /**
         * Called when loading the session or signing out fails.
         */
        "on:zitadel-session-error"?: (event: CustomEvent<ZitadelSessionErrorDetail>) => void;
        /**
         * Called after the signed-in user changed something on the page.
         */
        "on:zitadel-profile-update"?: (event: CustomEvent<ZitadelProfileUpdateDetail>) => void;
      };

      /**
       * The password change of the signed-in user. Its attributes and properties mirror the props of
       * {@link ZitadelMyPassword}.
       */
      [widgetTags.myPassword]: Omit<HTMLAttributes<HTMLElement>, "ref"> & {
        /**
         * The element reference, as a variable or a callback.
         */
        ref?: ZitadelMyPasswordElement | ((el: ZitadelMyPasswordElement) => void);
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
         * The BCP-47 language tag attribute.
         */
        lang?: string;
        /**
         * The locale overlays, assigned as a DOM property.
         */
        "prop:locales"?: Record<string, Partial<Record<string, string>>>;
        /**
         * The layout attribute: a framed widget or a full page.
         */
        variant?: "widget" | "page";
        /**
         * The color scheme attribute.
         */
        theme?: "light" | "dark" | "auto";
        /**
         * Whether to hide the widget heading, as a boolean attribute.
         */
        "attr:suppress-header"?: string;
        /**
         * The sign-in page the widget links to when a change needs a recent sign-in.
         */
        "attr:sign-in-url"?: string;
        /**
         * Called when the session ends.
         */
        "on:zitadel-signout"?: (event: CustomEvent<ZitadelSignoutDetail>) => void;
        /**
         * Called when loading the session or signing out fails.
         */
        "on:zitadel-session-error"?: (event: CustomEvent<ZitadelSessionErrorDetail>) => void;
        /**
         * Called after the signed-in user changed something on the page.
         */
        "on:zitadel-profile-update"?: (event: CustomEvent<ZitadelProfileUpdateDetail>) => void;
      };

      /**
       * The linked accounts of the signed-in user. Its attributes and properties mirror the props of
       * {@link ZitadelMyAccounts}.
       */
      [widgetTags.myAccounts]: Omit<HTMLAttributes<HTMLElement>, "ref"> & {
        /**
         * The element reference, as a variable or a callback.
         */
        ref?: ZitadelMyAccountsElement | ((el: ZitadelMyAccountsElement) => void);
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
         * The BCP-47 language tag attribute.
         */
        lang?: string;
        /**
         * The locale overlays, assigned as a DOM property.
         */
        "prop:locales"?: Record<string, Partial<Record<string, string>>>;
        /**
         * The layout attribute: a framed widget or a full page.
         */
        variant?: "widget" | "page";
        /**
         * The color scheme attribute.
         */
        theme?: "light" | "dark" | "auto";
        /**
         * Whether to hide the widget heading, as a boolean attribute.
         */
        "attr:suppress-header"?: string;
        /**
         * The sign-in page the widget links to when a change needs a recent sign-in.
         */
        "attr:sign-in-url"?: string;
        /**
         * Called when the session ends.
         */
        "on:zitadel-signout"?: (event: CustomEvent<ZitadelSignoutDetail>) => void;
        /**
         * Called when loading the session or signing out fails.
         */
        "on:zitadel-session-error"?: (event: CustomEvent<ZitadelSessionErrorDetail>) => void;
        /**
         * Called after the signed-in user changed something on the page.
         */
        "on:zitadel-profile-update"?: (event: CustomEvent<ZitadelProfileUpdateDetail>) => void;
      };

      /**
       * The connected apps of the signed-in user. Its attributes and properties mirror the props of
       * {@link ZitadelMyApps}.
       */
      [widgetTags.myApps]: Omit<HTMLAttributes<HTMLElement>, "ref"> & {
        /**
         * The element reference, as a variable or a callback.
         */
        ref?: ZitadelMyAppsElement | ((el: ZitadelMyAppsElement) => void);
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
         * The BCP-47 language tag attribute.
         */
        lang?: string;
        /**
         * The locale overlays, assigned as a DOM property.
         */
        "prop:locales"?: Record<string, Partial<Record<string, string>>>;
        /**
         * The layout attribute: a framed widget or a full page.
         */
        variant?: "widget" | "page";
        /**
         * The color scheme attribute.
         */
        theme?: "light" | "dark" | "auto";
        /**
         * Whether to hide the widget heading, as a boolean attribute.
         */
        "attr:suppress-header"?: string;
        /**
         * The sign-in page the widget links to when a change needs a recent sign-in.
         */
        "attr:sign-in-url"?: string;
        /**
         * Called when the session ends.
         */
        "on:zitadel-signout"?: (event: CustomEvent<ZitadelSignoutDetail>) => void;
        /**
         * Called when loading the session or signing out fails.
         */
        "on:zitadel-session-error"?: (event: CustomEvent<ZitadelSessionErrorDetail>) => void;
        /**
         * Called after the signed-in user changed something on the page.
         */
        "on:zitadel-profile-update"?: (event: CustomEvent<ZitadelProfileUpdateDetail>) => void;
      };

      /**
       * The passkeys of the signed-in user. Its attributes and properties mirror the props of
       * {@link ZitadelMyPasskeys}.
       */
      [widgetTags.myPasskeys]: Omit<HTMLAttributes<HTMLElement>, "ref"> & {
        /**
         * The element reference, as a variable or a callback.
         */
        ref?: ZitadelMyPasskeysElement | ((el: ZitadelMyPasskeysElement) => void);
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
         * The BCP-47 language tag attribute.
         */
        lang?: string;
        /**
         * The locale overlays, assigned as a DOM property.
         */
        "prop:locales"?: Record<string, Partial<Record<string, string>>>;
        /**
         * The layout attribute: a framed widget or a full page.
         */
        variant?: "widget" | "page";
        /**
         * The color scheme attribute.
         */
        theme?: "light" | "dark" | "auto";
        /**
         * Whether to hide the widget heading, as a boolean attribute.
         */
        "attr:suppress-header"?: string;
        /**
         * The sign-in page the widget links to when a change needs a recent sign-in.
         */
        "attr:sign-in-url"?: string;
        /**
         * Called when the session ends.
         */
        "on:zitadel-signout"?: (event: CustomEvent<ZitadelSignoutDetail>) => void;
        /**
         * Called when loading the session or signing out fails.
         */
        "on:zitadel-session-error"?: (event: CustomEvent<ZitadelSessionErrorDetail>) => void;
        /**
         * Called after the signed-in user changed something on the page.
         */
        "on:zitadel-profile-update"?: (event: CustomEvent<ZitadelProfileUpdateDetail>) => void;
      };

      /**
       * The account deletion of the signed-in user. Its attributes and properties mirror the props of
       * {@link ZitadelMyDeletion}.
       */
      [widgetTags.myDeletion]: Omit<HTMLAttributes<HTMLElement>, "ref"> & {
        /**
         * The element reference, as a variable or a callback.
         */
        ref?: ZitadelMyDeletionElement | ((el: ZitadelMyDeletionElement) => void);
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
         * The BCP-47 language tag attribute.
         */
        lang?: string;
        /**
         * The locale overlays, assigned as a DOM property.
         */
        "prop:locales"?: Record<string, Partial<Record<string, string>>>;
        /**
         * The layout attribute: a framed widget or a full page.
         */
        variant?: "widget" | "page";
        /**
         * The color scheme attribute.
         */
        theme?: "light" | "dark" | "auto";
        /**
         * Whether to hide the widget heading, as a boolean attribute.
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
        /**
         * Called after the signed-in user changed something on the page.
         */
        "on:zitadel-profile-update"?: (event: CustomEvent<ZitadelProfileUpdateDetail>) => void;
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
         * The locale overlays, assigned as a DOM property.
         */
        "prop:locales"?: Record<string, Partial<Record<string, string>>>;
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
 * Maps a boolean prop to the value of a boolean attribute.
 *
 * @param value - The prop value.
 * @returns An empty string (attribute present) when `true`, otherwise `undefined` (omitted).
 */
function flag(value: boolean | undefined): string | undefined {
  return value ? "" : undefined;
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
    /**
     * Content for the named slots of the element, such as a link with `slot="actions"`.
     *
     * @defaultValue Unset: the element shows only its own content.
     */
    children?: JSX.Element;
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
    /**
     * Content for the named slots of the element, such as a link with `slot="actions"`.
     *
     * @defaultValue Unset: the element shows only its own content.
     */
    children?: JSX.Element;
  };

/**
 * The props of {@link ZitadelMyProfile}: the widget props from `@zitadel/sdk-core`, the standard
 * HTML attributes and a `ref`.
 *
 * The standard HTML attributes let an app style and label the account page without a wrapper
 * element. Nothing else reaches the element: a prop outside the widget props and those attributes
 * is a type error, so nothing the type accepts is dropped.
 *
 * @example
 * ```tsx
 * const props: ZitadelMyProfileProps = { project, class: "account" };
 * ```
 */
export type ZitadelMyProfileProps = CoreMyProfileProps &
  ZitadelWidgetAttributes &
  ParentProps & {
    /**
     * Receives the underlying `<zitadel-my-profile>` element, either as a variable or through a
     * callback.
     *
     * Solid resolves the reference after it creates the element, which happens in the browser
     * only.
     *
     * @example
     * ```tsx
     * <ZitadelMyProfile project={project} ref={(el) => console.log(el.tagName)} />
     * ```
     */
    ref?: ZitadelMyProfileElement | ((el: ZitadelMyProfileElement) => void);
  };

/**
 * The props of {@link ZitadelMyDetails}: the widget props from `@zitadel/sdk-core`, the standard
 * HTML attributes and a `ref`.
 *
 * The standard HTML attributes let an app style and label the account page without a wrapper
 * element. Nothing else reaches the element: a prop outside the widget props and those attributes
 * is a type error, so nothing the type accepts is dropped.
 *
 * @example
 * ```tsx
 * const props: ZitadelMyDetailsProps = { project, class: "account" };
 * ```
 */
export type ZitadelMyDetailsProps = CoreMyDetailsProps &
  ZitadelWidgetAttributes &
  ParentProps & {
    /**
     * Receives the underlying `<zitadel-my-details>` element, either as a variable or through a
     * callback.
     *
     * Solid resolves the reference after it creates the element, which happens in the browser
     * only.
     *
     * @example
     * ```tsx
     * <ZitadelMyDetails project={project} ref={(el) => console.log(el.tagName)} />
     * ```
     */
    ref?: ZitadelMyDetailsElement | ((el: ZitadelMyDetailsElement) => void);
  };

/**
 * The props of {@link ZitadelMySessions}: the widget props from `@zitadel/sdk-core`, the standard
 * HTML attributes and a `ref`.
 *
 * The standard HTML attributes let an app style and label the account page without a wrapper
 * element. Nothing else reaches the element: a prop outside the widget props and those attributes
 * is a type error, so nothing the type accepts is dropped.
 *
 * @example
 * ```tsx
 * const props: ZitadelMySessionsProps = { project, class: "account" };
 * ```
 */
export type ZitadelMySessionsProps = CoreMySessionsProps &
  ZitadelWidgetAttributes &
  ParentProps & {
    /**
     * Receives the underlying `<zitadel-my-sessions>` element, either as a variable or through a
     * callback.
     *
     * Solid resolves the reference after it creates the element, which happens in the browser
     * only.
     *
     * @example
     * ```tsx
     * <ZitadelMySessions project={project} ref={(el) => console.log(el.tagName)} />
     * ```
     */
    ref?: ZitadelMySessionsElement | ((el: ZitadelMySessionsElement) => void);
  };

/**
 * The props of {@link ZitadelMyPassword}: the widget props from `@zitadel/sdk-core`, the standard
 * HTML attributes and a `ref`.
 *
 * The standard HTML attributes let an app style and label the account page without a wrapper
 * element. Nothing else reaches the element: a prop outside the widget props and those attributes
 * is a type error, so nothing the type accepts is dropped.
 *
 * @example
 * ```tsx
 * const props: ZitadelMyPasswordProps = { project, class: "account" };
 * ```
 */
export type ZitadelMyPasswordProps = CoreMyPasswordProps &
  ZitadelWidgetAttributes &
  ParentProps & {
    /**
     * Receives the underlying `<zitadel-my-password>` element, either as a variable or through a
     * callback.
     *
     * Solid resolves the reference after it creates the element, which happens in the browser
     * only.
     *
     * @example
     * ```tsx
     * <ZitadelMyPassword project={project} ref={(el) => console.log(el.tagName)} />
     * ```
     */
    ref?: ZitadelMyPasswordElement | ((el: ZitadelMyPasswordElement) => void);
  };

/**
 * The props of {@link ZitadelMyAccounts}: the widget props from `@zitadel/sdk-core`, the standard
 * HTML attributes and a `ref`.
 *
 * The standard HTML attributes let an app style and label the account page without a wrapper
 * element. Nothing else reaches the element: a prop outside the widget props and those attributes
 * is a type error, so nothing the type accepts is dropped.
 *
 * @example
 * ```tsx
 * const props: ZitadelMyAccountsProps = { project, class: "account" };
 * ```
 */
export type ZitadelMyAccountsProps = CoreMyAccountsProps &
  ZitadelWidgetAttributes &
  ParentProps & {
    /**
     * Receives the underlying `<zitadel-my-accounts>` element, either as a variable or through a
     * callback.
     *
     * Solid resolves the reference after it creates the element, which happens in the browser
     * only.
     *
     * @example
     * ```tsx
     * <ZitadelMyAccounts project={project} ref={(el) => console.log(el.tagName)} />
     * ```
     */
    ref?: ZitadelMyAccountsElement | ((el: ZitadelMyAccountsElement) => void);
  };

/**
 * The props of {@link ZitadelMyApps}: the widget props from `@zitadel/sdk-core`, the standard
 * HTML attributes and a `ref`.
 *
 * The standard HTML attributes let an app style and label the apps page without a wrapper
 * element. Nothing else reaches the element: a prop outside the widget props and those attributes
 * is a type error, so nothing the type accepts is dropped.
 *
 * @example
 * ```tsx
 * const props: ZitadelMyAppsProps = { project, class: "apps" };
 * ```
 */
export type ZitadelMyAppsProps = CoreMyAppsProps &
  ZitadelWidgetAttributes &
  ParentProps & {
    /**
     * Receives the underlying `<zitadel-my-apps>` element, either as a variable or through a
     * callback.
     *
     * Solid resolves the reference after it creates the element, which happens in the browser
     * only.
     *
     * @example
     * ```tsx
     * <ZitadelMyApps project={project} ref={(el) => console.log(el.tagName)} />
     * ```
     */
    ref?: ZitadelMyAppsElement | ((el: ZitadelMyAppsElement) => void);
  };

/**
 * The props of {@link ZitadelMyPasskeys}: the widget props from `@zitadel/sdk-core`, the standard
 * HTML attributes and a `ref`.
 *
 * The standard HTML attributes let an app style and label the passkeys page without a wrapper
 * element. Nothing else reaches the element: a prop outside the widget props and those attributes
 * is a type error, so nothing the type accepts is dropped.
 *
 * @example
 * ```tsx
 * const props: ZitadelMyPasskeysProps = { project, class: "passkeys" };
 * ```
 */
export type ZitadelMyPasskeysProps = CoreMyPasskeysProps &
  ZitadelWidgetAttributes &
  ParentProps & {
    /**
     * Receives the underlying `<zitadel-my-passkeys>` element, either as a variable or through a
     * callback.
     *
     * Solid resolves the reference after it creates the element, which happens in the browser
     * only.
     *
     * @example
     * ```tsx
     * <ZitadelMyPasskeys project={project} ref={(el) => console.log(el.tagName)} />
     * ```
     */
    ref?: ZitadelMyPasskeysElement | ((el: ZitadelMyPasskeysElement) => void);
  };

/**
 * The props of {@link ZitadelMyDeletion}: the widget props from `@zitadel/sdk-core`, the standard
 * HTML attributes and a `ref`.
 *
 * The standard HTML attributes let an app style and label the account deletion page without a wrapper
 * element. Nothing else reaches the element: a prop outside the widget props and those attributes
 * is a type error, so nothing the type accepts is dropped.
 *
 * @example
 * ```tsx
 * const props: ZitadelMyDeletionProps = { project, class: "deletion" };
 * ```
 */
export type ZitadelMyDeletionProps = CoreMyDeletionProps &
  ZitadelWidgetAttributes &
  ParentProps & {
    /**
     * Receives the underlying `<zitadel-my-deletion>` element, either as a variable or through a
     * callback.
     *
     * Solid resolves the reference after it creates the element, which happens in the browser
     * only.
     *
     * @example
     * ```tsx
     * <ZitadelMyDeletion project={project} ref={(el) => console.log(el.tagName)} />
     * ```
     */
    ref?: ZitadelMyDeletionElement | ((el: ZitadelMyDeletionElement) => void);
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
  ZitadelProfileUpdateDetail,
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
export { signIn, signOut } from "@zitadel/sdk-core/session";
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
 * `zitadel-flow-complete`, `zitadel-flow-redirect` and `zitadel-signout` navigate; the other
 * events carry no `waitUntil`, so nothing waits for them.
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
      post-sign-in-url={props.postSignInUrl || undefined}
      login-hint={props.loginHint || undefined}
      attr:force-post-sign-in-url={flag(props.forcePostSignInUrl)}
      resume-flow-id={props.resumeFlowId || undefined}
      variant={props.variant}
      theme={props.theme}
      attr:suppress-header={flag(props.suppressHeader)}
      attr:suppress-password-toggle={flag(props.suppressPasswordToggle)}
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
 * The callback may return a promise. The component registers it on the `waitUntil` of the event
 * detail, so the widget waits for it, for at most two seconds, before it navigates. Only
 * `zitadel-signout` carries `waitUntil`. An empty `postSignOutUrl` writes no attribute. The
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
      profile-url={props.profileUrl || undefined}
      prop:locales={props.locales}
      lang={props.lang}
      theme={props.theme}
      on:zitadel-signout={(event) => withDetail(event, props.onSignout)}
      on:zitadel-session-error={(event) => withDetail(event, props.onSessionError)}
    >
      {props.children}
    </Dynamic>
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
 * The callback may return a promise. The component registers it on the `waitUntil` of the event
 * detail, so the widget waits for it, for at most two seconds, before it navigates. Only
 * `zitadel-signout` carries `waitUntil`. An empty `postSignOutUrl` writes no attribute. The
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
      prop:locales={props.locales}
      lang={props.lang}
      attr:suppress-header={flag(props.suppressHeader)}
      on:zitadel-signout={(event) => withDetail(event, props.onSignout)}
      on:zitadel-session-error={(event) => withDetail(event, props.onSessionError)}
    >
      {props.children}
    </Dynamic>
  );
}

/**
 * What one `<zitadel-my-*>` wrapper is made of.
 *
 * @example
 * ```ts
 * const entry: MyWidgetEntry = MY_PROFILE;
 * ```
 */
interface MyWidgetEntry<Tag extends ZitadelWidgetTag = ZitadelWidgetTag> {
  /**
   * The custom element the wrapper renders.
   */
  readonly tag: Tag;
  /**
   * The string props written onto the element besides the project coordinates.
   */
  readonly attributes: readonly ("variant" | "theme" | "lang")[];
  /**
   * The element events the wrapper forwards to its callback props.
   */
  readonly events: readonly (keyof ZitadelMyEventMap)[];
}

/**
 * Builds the Solid component that wraps one `<zitadel-my-*>` element.
 *
 * It builds its element with `Dynamic`, for the reason given at {@link ZitadelSession}.
 *
 * @param entry - The tag, attributes and events of the element.
 * @returns A component taking the widget props, the standard HTML attributes and a `ref`.
 * @example
 * ```ts
 * const Widget = createMyWidget(MY_PROFILE);
 * ```
 */
function createMyWidget<
  Tag extends ZitadelWidgetTag,
  Props extends (
    | ZitadelMyProfileProps
    | ZitadelMyDetailsProps
    | ZitadelMySessionsProps
    | ZitadelMyPasswordProps
    | ZitadelMyAccountsProps
    | ZitadelMyAppsProps
    | ZitadelMyPasskeysProps
    | ZitadelMyDeletionProps
  ) &
    ParentProps,
>(entry: MyWidgetEntry<Tag>): (props: Props) => JSX.Element {
  return function MyWidget(props: Props): JSX.Element {
    // The standard HTML attributes are the only extra props the element takes. Solid would assign
    // them to a custom element as properties, so they take its `attr:` prefix.
    const attributes = () => standardAttributes(props, "attr:");
    const values = () => Object.fromEntries(entry.attributes.map((name) => [name, props[name]]));
    const listeners = () =>
      Object.fromEntries(
        entry.events.map((name) => [
          `on:${name}`,
          (event: Event) => {
            const handler: ((detail: ZitadelMyDetail) => unknown) | undefined =
              props[ZITADEL_MY_EVENT_HANDLERS[name]];
            withDetail(event, handler);
          },
        ]),
      );
    return (
      <Dynamic
        component={entry.tag as string}
        {...attributes()}
        ref={props.ref}
        prop:project={props.project}
        prop:locales={props.locales}
        {...projectAttributes(props)}
        {...values()}
        attr:suppress-header={flag(props.suppressHeader)}
        attr:sign-in-url={props.signInUrl || undefined}
        {...listeners()}
      >
        {props.children}
      </Dynamic>
    );
  };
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
 * Renders the `<zitadel-my-profile>` page of the signed-in user.
 *
 * The widget shows who is signed in and the account tabs, and says so when nobody is signed in.
 * The component binds the {@link ZitadelProject} handle and `locales` as DOM properties, writes the
 * project coordinates as attributes (so they are in server markup), and forwards the widget's
 * `zitadel-signout`, `zitadel-session-error` and `zitadel-profile-update` events to the optional
 * `onSignout`, `onSessionError` and `onProfileUpdate` callbacks.
 *
 * @param props - The widget props, the standard HTML attributes and an optional `ref`.
 * @returns The JSX element of the widget.
 *
 * @example
 * ```tsx
 * import { ZitadelMyProfile } from "@zitadel/sdk-solid";
 *
 * <ZitadelMyProfile project={project} variant="page" />;
 * ```
 */
export const ZitadelMyProfile: (props: ZitadelMyProfileProps) => JSX.Element = createMyWidget<
  typeof widgetTags.myProfile,
  ZitadelMyProfileProps
>(MY_PROFILE);

/**
 * The entry of the details element.
 */
const MY_DETAILS: MyWidgetEntry<typeof widgetTags.myDetails> = {
  tag: widgetTags.myDetails,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * The entry of the sessions element.
 */
const MY_SESSIONS: MyWidgetEntry<typeof widgetTags.mySessions> = {
  tag: widgetTags.mySessions,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * The entry of the password element.
 */
const MY_PASSWORD: MyWidgetEntry<typeof widgetTags.myPassword> = {
  tag: widgetTags.myPassword,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * The entry of the accounts element.
 */
const MY_ACCOUNTS: MyWidgetEntry<typeof widgetTags.myAccounts> = {
  tag: widgetTags.myAccounts,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * The entry of the apps element.
 */
const MY_APPS: MyWidgetEntry<typeof widgetTags.myApps> = {
  tag: widgetTags.myApps,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * The entry of the passkeys element.
 */
const MY_PASSKEYS: MyWidgetEntry<typeof widgetTags.myPasskeys> = {
  tag: widgetTags.myPasskeys,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * The entry of the deletion element.
 */
const MY_DELETION: MyWidgetEntry<typeof widgetTags.myDeletion> = {
  tag: widgetTags.myDeletion,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * Renders the `<zitadel-my-details>` element of the signed-in user.
 *
 * The element shows a form with the user's attributes, as far as the user schema lets them be edited.
 * The component binds the {@link ZitadelProject} handle and `locales` as DOM properties, writes the
 * project coordinates as attributes (so they are in server markup), and forwards the widget's
 * `zitadel-signout`, `zitadel-session-error` and `zitadel-profile-update` events to the optional
 * `onSignout`, `onSessionError` and `onProfileUpdate` callbacks.
 *
 * @param props - The widget props, the standard HTML attributes and an optional `ref`.
 * @returns The JSX element of the widget.
 *
 * @example
 * ```tsx
 * import { ZitadelMyDetails } from "@zitadel/sdk-solid";
 *
 * <ZitadelMyDetails project={project} variant="page" />;
 * ```
 */
export const ZitadelMyDetails: (props: ZitadelMyDetailsProps) => JSX.Element = createMyWidget<
  typeof widgetTags.myDetails,
  ZitadelMyDetailsProps
>(MY_DETAILS);

/**
 * Renders the `<zitadel-my-sessions>` element of the signed-in user.
 *
 * The element lists each session of the signed-in user and lets the visitor sign each one out.
 * The component binds the {@link ZitadelProject} handle and `locales` as DOM properties, writes the
 * project coordinates as attributes (so they are in server markup), and forwards the widget's
 * `zitadel-signout`, `zitadel-session-error` and `zitadel-profile-update` events to the optional
 * `onSignout`, `onSessionError` and `onProfileUpdate` callbacks.
 *
 * @param props - The widget props, the standard HTML attributes and an optional `ref`.
 * @returns The JSX element of the widget.
 *
 * @example
 * ```tsx
 * import { ZitadelMySessions } from "@zitadel/sdk-solid";
 *
 * <ZitadelMySessions project={project} variant="page" />;
 * ```
 */
export const ZitadelMySessions: (props: ZitadelMySessionsProps) => JSX.Element = createMyWidget<
  typeof widgetTags.mySessions,
  ZitadelMySessionsProps
>(MY_SESSIONS);

/**
 * Renders the `<zitadel-my-password>` element of the signed-in user.
 *
 * The element asks for the current password and the new one, and changes the password.
 * The component binds the {@link ZitadelProject} handle and `locales` as DOM properties, writes the
 * project coordinates as attributes (so they are in server markup), and forwards the widget's
 * `zitadel-signout`, `zitadel-session-error` and `zitadel-profile-update` events to the optional
 * `onSignout`, `onSessionError` and `onProfileUpdate` callbacks.
 *
 * @param props - The widget props, the standard HTML attributes and an optional `ref`.
 * @returns The JSX element of the widget.
 *
 * @example
 * ```tsx
 * import { ZitadelMyPassword } from "@zitadel/sdk-solid";
 *
 * <ZitadelMyPassword project={project} variant="page" />;
 * ```
 */
export const ZitadelMyPassword: (props: ZitadelMyPasswordProps) => JSX.Element = createMyWidget<
  typeof widgetTags.myPassword,
  ZitadelMyPasswordProps
>(MY_PASSWORD);

/**
 * Renders the `<zitadel-my-accounts>` element of the signed-in user.
 *
 * The element lists the linked accounts of the signed-in user and unlinks one.
 * The component binds the {@link ZitadelProject} handle and `locales` as DOM properties, writes the
 * project coordinates as attributes (so they are in server markup), and forwards the widget's
 * `zitadel-signout`, `zitadel-session-error` and `zitadel-profile-update` events to the optional
 * `onSignout`, `onSessionError` and `onProfileUpdate` callbacks.
 *
 * @param props - The widget props, the standard HTML attributes and an optional `ref`.
 * @returns The JSX element of the widget.
 *
 * @example
 * ```tsx
 * import { ZitadelMyAccounts } from "@zitadel/sdk-solid";
 *
 * <ZitadelMyAccounts project={project} variant="page" />;
 * ```
 */
export const ZitadelMyAccounts: (props: ZitadelMyAccountsProps) => JSX.Element = createMyWidget<
  typeof widgetTags.myAccounts,
  ZitadelMyAccountsProps
>(MY_ACCOUNTS);

/**
 * Renders the `<zitadel-my-apps>` element of the signed-in user.
 *
 * The element lists the connected apps of the signed-in user and revokes one or all of them.
 * The component binds the {@link ZitadelProject} handle and `locales` as DOM properties, writes the
 * project coordinates as attributes (so they are in server markup), and forwards the widget's
 * `zitadel-signout`, `zitadel-session-error` and `zitadel-profile-update` events to the optional
 * `onSignout`, `onSessionError` and `onProfileUpdate` callbacks.
 *
 * @param props - The widget props, the standard HTML attributes and an optional `ref`.
 * @returns The JSX element of the widget.
 *
 * @example
 * ```tsx
 * import { ZitadelMyApps } from "@zitadel/sdk-solid";
 *
 * <ZitadelMyApps project={project} variant="page" />;
 * ```
 */
export const ZitadelMyApps: (props: ZitadelMyAppsProps) => JSX.Element = createMyWidget<
  typeof widgetTags.myApps,
  ZitadelMyAppsProps
>(MY_APPS);

/**
 * Renders the `<zitadel-my-passkeys>` element of the signed-in user.
 *
 * The element lists the passkeys of the signed-in user and adds or removes them.
 * The component binds the {@link ZitadelProject} handle and `locales` as DOM properties, writes the
 * project coordinates as attributes (so they are in server markup), and forwards the widget's
 * `zitadel-signout`, `zitadel-session-error` and `zitadel-profile-update` events to the optional
 * `onSignout`, `onSessionError` and `onProfileUpdate` callbacks.
 *
 * @param props - The widget props, the standard HTML attributes and an optional `ref`.
 * @returns The JSX element of the widget.
 *
 * @example
 * ```tsx
 * import { ZitadelMyPasskeys } from "@zitadel/sdk-solid";
 *
 * <ZitadelMyPasskeys project={project} variant="page" />;
 * ```
 */
export const ZitadelMyPasskeys: (props: ZitadelMyPasskeysProps) => JSX.Element = createMyWidget<
  typeof widgetTags.myPasskeys,
  ZitadelMyPasskeysProps
>(MY_PASSKEYS);

/**
 * Renders the `<zitadel-my-deletion>` element of the signed-in user.
 *
 * The element deletes the account of the signed-in user, after a confirmation.
 * The component binds the {@link ZitadelProject} handle and `locales` as DOM properties, writes the
 * project coordinates as attributes (so they are in server markup), and forwards the widget's
 * `zitadel-signout`, `zitadel-session-error` and `zitadel-profile-update` events to the optional
 * `onSignout`, `onSessionError` and `onProfileUpdate` callbacks.
 *
 * @param props - The widget props, the standard HTML attributes and an optional `ref`.
 * @returns The JSX element of the widget.
 *
 * @example
 * ```tsx
 * import { ZitadelMyDeletion } from "@zitadel/sdk-solid";
 *
 * <ZitadelMyDeletion project={project} variant="page" />;
 * ```
 */
export const ZitadelMyDeletion: (props: ZitadelMyDeletionProps) => JSX.Element = createMyWidget<
  typeof widgetTags.myDeletion,
  ZitadelMyDeletionProps
>(MY_DELETION);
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
