// The JSX typings of the <zitadel-*> elements, which src/widgets.tsx renders.
// They are internal: apps use the components. Remix reads the global JSX
// namespace, so they stay out of @zitadel/components/jsx, which React apps load.
import type { ZitadelLogin, ZitadelLogout, ZitadelSession } from "@zitadel/components";

/**
 * What a Remix host element takes besides its own attributes: `children`, the
 * `key` and `mix` props (Remix's mixin prop, which the elements' attributes do
 * not replace), and the global HTML attributes a page sets on any element.
 */
interface RemixHostAttributes {
  children?: unknown;
  key?: unknown;
  mix?: unknown;
  id?: string;
  className?: string;
  slot?: string;
  title?: string;
}

declare global {
  namespace JSX {
    interface IntrinsicElements {
      "zitadel-login": RemixHostAttributes & {
        project?: ZitadelLogin["project"];
        variant?: ZitadelLogin["variant"];
        theme?: ZitadelLogin["theme"];
        suppressHeader?: ZitadelLogin["suppressHeader"];
        "suppress-header"?: boolean;
        suppressPasswordToggle?: ZitadelLogin["suppressPasswordToggle"];
        "suppress-password-toggle"?: boolean;
        /**
         * The purpose of the flow. The older name of {@link ZitadelLogin.flowPurpose}: both set the
         * same thing, and {@link ZitadelLogin.flowPurpose} wins when both are set. The default is
         * `login`, and it does not override the page's `flow_purpose` query parameter; any other
         * `purpose` does.
         */
        purpose?: ZitadelLogin["purpose"];
        /**
         * The screen to open, such as `"register"` for the sign-up screen.
         *
         * It sets the same thing as {@link ZitadelLogin.purpose}, and wins over it when both are
         * set. When unset, and `purpose` is unset or `login`, the `flow_purpose` query parameter of
         * the page is used, which `signIn()`, the server `ensureAuthenticated()` and the
         * `signedIn()` guards set; a value of that parameter that is not a known purpose is
         * ignored. A value set here is sent as it is, without a check, and the server refuses a
         * purpose that it does not know.
         *
         * @defaultValue unset, so {@link ZitadelLogin.purpose} applies
         * @example "register"
         */
        flowPurpose?: ZitadelLogin["flowPurpose"];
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
        accountName?: ZitadelLogin["accountName"];
        /**
         * The team to scope the sign-in to.
         *
         * It must have at most 128 characters and no control or bidirectional control character. When unset, the `team_id` query
         * parameter of the page is used. A value that is not acceptable is ignored with a warning.
         *
         * @example "team-1"
         */
        teamId?: ZitadelLogin["teamId"];
        "flow-name"?: string;
        /**
         * The screen to open, such as `"register"` for the sign-up screen.
         *
         * It sets the same thing as {@link ZitadelLogin.purpose}, and wins over it when both are
         * set. When unset, and `purpose` is unset or `login`, the `flow_purpose` query parameter of
         * the page is used, which `signIn()`, the server `ensureAuthenticated()` and the
         * `signedIn()` guards set; a value of that parameter that is not a known purpose is
         * ignored. A value set here is sent as it is, without a check, and the server refuses a
         * purpose that it does not know.
         *
         * @defaultValue unset, so {@link ZitadelLogin.purpose} applies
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
        "project-id"?: string;
        "proxy-path"?: string;
        "publishable-key"?: string;
        url?: string;
        "post-sign-in-url"?: string;
        forcePostSignInUrl?: ZitadelLogin["forcePostSignInUrl"];
        "force-post-sign-in-url"?: boolean;
        "resume-flow-id"?: string;
        "preview-state"?: ZitadelLogin["previewState"];
        "preview-success-step"?: string;
        lang?: string;
        locales?: ZitadelLogin["locales"];
      };
      "zitadel-session": RemixHostAttributes & {
        project?: ZitadelSession["project"];
        variant?: ZitadelSession["variant"];
        theme?: ZitadelSession["theme"];
        suppressHeader?: ZitadelSession["suppressHeader"];
        "suppress-header"?: boolean;
        "project-id"?: string;
        "proxy-path"?: string;
        "publishable-key"?: string;
        url?: string;
        "post-sign-out-url"?: string;
        heading?: string;
        "logout-label"?: string;
      };
      "zitadel-logout": RemixHostAttributes & {
        project?: ZitadelLogout["project"];
        theme?: ZitadelLogout["theme"];
        "project-id"?: string;
        "proxy-path"?: string;
        "publishable-key"?: string;
        url?: string;
        "post-sign-out-url"?: string;
      };
    }
  }
}

// In a declaration file every top-level declaration is exported unless an
// explicit export exists, so this keeps RemixHostAttributes private.
// biome-ignore lint/complexity/noUselessEmptyExport: needed in a .d.ts, see above
export {};
