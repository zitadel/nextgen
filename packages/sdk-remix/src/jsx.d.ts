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
        purpose?: ZitadelLogin["purpose"];
        steps?: ZitadelLogin["steps"];
        first?: ZitadelLogin["first"];
        offerPasskey?: ZitadelLogin["offerPasskey"];
        "offer-passkey"?: boolean;
        solveCaptcha?: ZitadelLogin["solveCaptcha"];
        accountName?: ZitadelLogin["accountName"];
        "account-name"?: string;
        userSchema?: ZitadelLogin["userSchema"];
        "user-schema"?: string;
        "project-id"?: string;
        "proxy-path"?: string;
        "publishable-key"?: string;
        url?: string;
        "post-sign-in-url"?: string;
        forcePostSignInUrl?: ZitadelLogin["forcePostSignInUrl"];
        "force-post-sign-in-url"?: boolean;
        "resume-attempt-id"?: string;
        "preview-state"?: ZitadelLogin["previewState"];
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
