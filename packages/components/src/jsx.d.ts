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
          /**
           * The screen to open: `"login"` to sign in, `"register"` to create an account.
           *
           * When unset, the `purpose` query parameter of the page is used, which `signIn()`, the server
           * `ensureAuthenticated()` and the `signedIn()` guards set, and `login` applies when there is
           * none. A value that is neither of the two is ignored, with a warning when it is set here. Both
           * screens link to each other, and the sign-up screen opens only where the project's sign-up
           * policy lets people create an account.
           *
           * @defaultValue unset, which opens the sign-in screen unless the page's `purpose` says otherwise
           * @example "register"
           */
          purpose?: ZitadelLogin["purpose"];
          /**
           * How many screens a login name and a password take.
           *
           * `"two"` asks for the login name first and for the password on the next screen. `"one"` asks for
           * both at once, on the sign-in screen and on the sign-up screen. It changes the look only: what a
           * person has to prove is the project's setting.
           *
           * @defaultValue "two"
           * @example "one"
           */
          steps?: ZitadelLogin["steps"];
          /**
           * The way to sign in that is offered first where the project allows both.
           *
           * `"passkey"` opens with the passkey button and keeps the password behind a link. It changes the
           * look only: which ways there are is set in the project's user schema.
           *
           * @defaultValue "password"
           * @example "passkey"
           */
          first?: ZitadelLogin["first"];
          /**
           * Whether people who signed in with a password and have no passkey yet are asked to add one. They
           * can skip it, and are asked again the next time. It has no effect in a project without passkeys.
           *
           * @defaultValue false
           */
          offerPasskey?: ZitadelLogin["offerPasskey"];
          /**
           * Whether people who signed in with a password and have no passkey yet are asked to add one. They
           * can skip it, and are asked again the next time. It has no effect in a project without passkeys.
           *
           * @defaultValue false
           */
          "offer-passkey"?: boolean;
          /**
           * Gets the token of the captcha for a sign-up, where the project uses a captcha of its own, such
           * as Cloudflare Turnstile. Show its widget in your page and resolve with the token it gives. It is
           * called when a person sends the sign-up form, and again when the server refuses a token.
           *
           * Leave it unset with Zitadel's own captcha, which needs no widget.
           */
          solveCaptcha?: ZitadelLogin["solveCaptcha"];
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
           * The user schema a new account gets, by the name of its file in `.zitadel/schemas`. Leave it
           * unset in a project with one user schema; a project with several has to name one before anybody
           * can sign up here.
           *
           * @example "customer"
           */
          userSchema?: ZitadelLogin["userSchema"];
          /**
           * The user schema a new account gets, by the name of its file in `.zitadel/schemas`. Leave it
           * unset in a project with one user schema; a project with several has to name one before anybody
           * can sign up here.
           *
           * @example "customer"
           */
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
