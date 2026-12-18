/**
 * JSX declarations for the shipped orchestrator elements, for React and Remix.
 *
 * Hand-authored and copied verbatim into `dist/` at build time (tsdown's
 * `copy` — dts-bundling ambient `declare module` and `declare global` files is
 * fragile), then exposed as the types-only `@zitadel/components/jsx` entry.
 * React apps pull it in with `/// <reference types="@zitadel/components/jsx" />`
 * (or through the `@zitadel/sdk-next/jsx` shim). Remix apps get the same
 * elements through the `@zitadel/sdk-remix/jsx` shim, which carries the same
 * reference.
 *
 * Property types index into the element classes' public surface, so the
 * package self-import below is the only type source and the file works
 * unchanged from `src/` and `dist/`. It is excluded from this package's own
 * tsconfig programs (React's types are not installed here); the
 * `jsx-declarations.spec.ts` drift guard keeps both blocks aligned with the
 * classes' reactive properties, and the demo apps typecheck the chain.
 *
 * Remix reads the global `JSX` namespace (`@remix-run/component`'s
 * `runtime/vnode.d.ts`), so its block is a `declare global`. That block does not
 * use React's types: its base, `RemixHostAttributes`, is written out here. The
 * React block's `import type React from "react"` is the only import that needs
 * React's types, so a Remix-only app depends on `skipLibCheck` for that line
 * alone.
 */
import type React from "react";
import type { ZitadelLogin, ZitadelLogout, ZitadelSession } from "@zitadel/components";

declare module "react" {
  namespace JSX {
    interface IntrinsicElements {
      // `RefAttributes` carries React's `ref`/`key` (HTMLAttributes alone has
      // neither) and preserves the concrete element type on the ref.
      "zitadel-login": React.HTMLAttributes<HTMLElement> &
        React.RefAttributes<ZitadelLogin> & {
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
      "zitadel-session": React.HTMLAttributes<HTMLElement> &
        React.RefAttributes<ZitadelSession> & {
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
      "zitadel-logout": React.HTMLAttributes<HTMLElement> &
        React.RefAttributes<ZitadelLogout> & {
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
