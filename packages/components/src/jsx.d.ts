/**
 * React JSX declarations for the shipped orchestrator elements.
 *
 * Hand-authored and copied verbatim into `dist/` at build time (tsdown's
 * `copy` — dts-bundling ambient `declare module` files is fragile), then
 * exposed as the types-only `@zitadel/components/jsx` entry. React apps pull
 * it in with `/// <reference types="@zitadel/components/jsx" />` (or through
 * the `@zitadel/sdk-next/jsx` shim).
 *
 * Property types index into the element classes' public surface, so the
 * package self-import below is the only type source and the file works
 * unchanged from `src/` and `dist/`. It is excluded from this package's own
 * tsconfig programs (React's types are not installed here); the
 * `jsx-declarations.spec.ts` drift guard keeps the entries aligned with the
 * classes' reactive properties, and the demo apps typecheck the chain.
 */
import type React from "react";
import type {
  ZitadelLogin,
  ZitadelLogout,
  ZitadelMyDetails,
  ZitadelMyAccounts,
  ZitadelMyApps,
  ZitadelMyPassword,
  ZitadelMySessions,
  ZitadelMyProfile,
  ZitadelSession,
} from "@zitadel/components";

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
          "login-hint"?: string;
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
          lang?: ZitadelSession["lang"];
          locales?: ZitadelSession["locales"];
        };
      "zitadel-my-profile": React.HTMLAttributes<HTMLElement> &
        React.RefAttributes<ZitadelMyProfile> & {
          project?: ZitadelMyProfile["project"];
          variant?: ZitadelMyProfile["variant"];
          theme?: ZitadelMyProfile["theme"];
          suppressHeader?: ZitadelMyProfile["suppressHeader"];
          "suppress-header"?: boolean;
          lang?: ZitadelMyProfile["lang"];
          locales?: ZitadelMyProfile["locales"];
          signInUrl?: ZitadelMyProfile["signInUrl"];
          "sign-in-url"?: string;
          "project-id"?: string;
          "proxy-path"?: string;
          "publishable-key"?: string;
          url?: string;
        };
      "zitadel-my-details": React.HTMLAttributes<HTMLElement> &
        React.RefAttributes<ZitadelMyDetails> & {
          embedded?: ZitadelMyDetails["embedded"];
          project?: ZitadelMyDetails["project"];
          variant?: ZitadelMyDetails["variant"];
          theme?: ZitadelMyDetails["theme"];
          suppressHeader?: ZitadelMyDetails["suppressHeader"];
          "suppress-header"?: boolean;
          lang?: ZitadelMyDetails["lang"];
          locales?: ZitadelMyDetails["locales"];
          signInUrl?: ZitadelMyDetails["signInUrl"];
          "sign-in-url"?: string;
          "project-id"?: string;
          "proxy-path"?: string;
          "publishable-key"?: string;
          url?: string;
        };
      "zitadel-my-accounts": React.HTMLAttributes<HTMLElement> &
        React.RefAttributes<ZitadelMyAccounts> & {
          embedded?: ZitadelMyAccounts["embedded"];
          project?: ZitadelMyAccounts["project"];
          variant?: ZitadelMyAccounts["variant"];
          theme?: ZitadelMyAccounts["theme"];
          suppressHeader?: ZitadelMyAccounts["suppressHeader"];
          "suppress-header"?: boolean;
          lang?: ZitadelMyAccounts["lang"];
          locales?: ZitadelMyAccounts["locales"];
          signInUrl?: ZitadelMyAccounts["signInUrl"];
          "sign-in-url"?: string;
          "project-id"?: string;
          "proxy-path"?: string;
          "publishable-key"?: string;
          url?: string;
        };
      "zitadel-my-apps": React.HTMLAttributes<HTMLElement> &
        React.RefAttributes<ZitadelMyApps> & {
          embedded?: ZitadelMyApps["embedded"];
          project?: ZitadelMyApps["project"];
          variant?: ZitadelMyApps["variant"];
          theme?: ZitadelMyApps["theme"];
          suppressHeader?: ZitadelMyApps["suppressHeader"];
          "suppress-header"?: boolean;
          lang?: ZitadelMyApps["lang"];
          locales?: ZitadelMyApps["locales"];
          signInUrl?: ZitadelMyApps["signInUrl"];
          "sign-in-url"?: string;
          "project-id"?: string;
          "proxy-path"?: string;
          "publishable-key"?: string;
          url?: string;
        };
      "zitadel-my-passkeys": React.HTMLAttributes<HTMLElement> &
        React.RefAttributes<ZitadelMyPasskeys> & {
          embedded?: ZitadelMyPasskeys["embedded"];
          project?: ZitadelMyPasskeys["project"];
          variant?: ZitadelMyPasskeys["variant"];
          theme?: ZitadelMyPasskeys["theme"];
          suppressHeader?: ZitadelMyPasskeys["suppressHeader"];
          "suppress-header"?: boolean;
          lang?: ZitadelMyPasskeys["lang"];
          locales?: ZitadelMyPasskeys["locales"];
          signInUrl?: ZitadelMyPasskeys["signInUrl"];
          "sign-in-url"?: string;
          "project-id"?: string;
          "proxy-path"?: string;
          "publishable-key"?: string;
          url?: string;
        };
      "zitadel-my-deletion": React.HTMLAttributes<HTMLElement> &
        React.RefAttributes<ZitadelMyDeletion> & {
          embedded?: ZitadelMyDeletion["embedded"];
          project?: ZitadelMyDeletion["project"];
          variant?: ZitadelMyDeletion["variant"];
          theme?: ZitadelMyDeletion["theme"];
          suppressHeader?: ZitadelMyDeletion["suppressHeader"];
          "suppress-header"?: boolean;
          lang?: ZitadelMyDeletion["lang"];
          locales?: ZitadelMyDeletion["locales"];
          signInUrl?: ZitadelMyDeletion["signInUrl"];
          "sign-in-url"?: string;
          "project-id"?: string;
          "proxy-path"?: string;
          "publishable-key"?: string;
          url?: string;
        };
      "zitadel-my-password": React.HTMLAttributes<HTMLElement> &
        React.RefAttributes<ZitadelMyPassword> & {
          embedded?: ZitadelMyPassword["embedded"];
          project?: ZitadelMyPassword["project"];
          variant?: ZitadelMyPassword["variant"];
          theme?: ZitadelMyPassword["theme"];
          suppressHeader?: ZitadelMyPassword["suppressHeader"];
          "suppress-header"?: boolean;
          lang?: ZitadelMyPassword["lang"];
          locales?: ZitadelMyPassword["locales"];
          signInUrl?: ZitadelMyPassword["signInUrl"];
          "sign-in-url"?: string;
          "project-id"?: string;
          "proxy-path"?: string;
          "publishable-key"?: string;
          url?: string;
        };
      "zitadel-my-sessions": React.HTMLAttributes<HTMLElement> &
        React.RefAttributes<ZitadelMySessions> & {
          embedded?: ZitadelMySessions["embedded"];
          project?: ZitadelMySessions["project"];
          variant?: ZitadelMySessions["variant"];
          theme?: ZitadelMySessions["theme"];
          suppressHeader?: ZitadelMySessions["suppressHeader"];
          "suppress-header"?: boolean;
          lang?: ZitadelMySessions["lang"];
          locales?: ZitadelMySessions["locales"];
          signInUrl?: ZitadelMySessions["signInUrl"];
          "sign-in-url"?: string;
          "project-id"?: string;
          "proxy-path"?: string;
          "publishable-key"?: string;
          url?: string;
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
          "profile-url"?: string;
          lang?: ZitadelLogout["lang"];
          locales?: ZitadelLogout["locales"];
        };
    }
  }
}
