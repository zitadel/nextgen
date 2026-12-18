// Types-only shim: scaffolded Remix apps depend on @zitadel/sdk-remix, not
// @zitadel/components, so the JSX declarations for the <zitadel-*> elements are
// declared here and exposed as `@zitadel/sdk-remix/jsx`. Remix reads the global
// JSX namespace, so they stay out of @zitadel/components/jsx, which React apps
// load. The declaration pass copies this file verbatim into dist/
// (`copyDtsFiles` in vite.config.ts).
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
        "flow-name"?: string;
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
