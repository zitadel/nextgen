import { ZitadelLogin } from "@zitadel/sdk-react";

import {
  NoProjectYet,
  STANDALONE_BODY,
  StandaloneMessage,
  StandaloneScreen,
} from "@/components/standalone-screen";
import { ZitadelLogo } from "@/components/zitadel-logo";
import { InlineCode } from "@/components/ui/inline-code";
import { consentTexts } from "@/features/sign-in/consent-texts";
import { signInTexts } from "@/features/sign-in/sign-in-texts";
import { useConsoleProject } from "@/features/sign-in/use-console-project";
import { withBasePath } from "@/lib/base-path";
import { useTheme } from "@/theme";

// Hides the widget's "Secured with Zitadel" mark, and the footer it sits in,
// which would otherwise keep its gap under the card.
const NO_TRUSTMARK = "[&::part(attribution)]:hidden [&::part(page-shell-footer)]:hidden";

/**
 * The console's sign-in screen (Console ADR 0003), for `/login` and the hosted
 * cloud's `/signup`: the Zitadel logo over the embedded `<zitadel-login>`
 * widget, opened on the purpose the route names. The card's own heading
 * is the screen's: it follows the visitor from sign-in to sign-up and back,
 * which a title of the screen's could not. The widget's "Secured with
 * Zitadel" mark is hidden, since the logo already says whose sign-in this is.
 *
 * A sign-in that answers something else (an app's authorization request)
 * passes a `message`, shown in the logo's place over the widget as it comes.
 *
 * The widget gets a per-element `project` **handle** built from the
 * runtime-discovered project id (Console ADR 0004 §3), not discrete
 * `projectId`/`proxyPath` props: its config precedence is element `project`
 * property → global `configureZitadel()` → declarative attributes
 * (`resolve-api.ts`), and the console's app-wide `configureZitadel()` call
 * carries an empty project id, so attribute-level config would lose to it and
 * the widget would refuse to start a sign-in. When the person is in, the widget
 * exchanges its `handoff_token` for the HttpOnly session cookie before
 * navigating to `postSignInUrl`, a full-document navigation, so the app
 * reboots with the cookie in place.
 *
 * `next` is the sanitized router-relative path to land on, re-joined with the
 * Vite `BASE_URL` so the navigation lands inside the deployed prefix
 * (`/ui/console` in production, `/` in dev). The widget would otherwise return
 * to the page's `next` itself, which lacks the prefix, so `forcePostSignInUrl`
 * keeps it on `postSignInUrl`.
 *
 * The widget resolves its own colour mode (element `theme` → tenant branding
 * → dark) and paints no surface of its own; this screen fixes its background,
 * so it hands the widget the console's resolved theme.
 */
export function SignInScreen({
  purpose,
  message,
  next,
}: {
  purpose: "login" | "register";
  /** In the logo's place: what this sign-in is for, as the screen's `h1` and a line under it. */
  message?: { title: string; description: string };
  next?: string;
}) {
  const { resolved: theme } = useTheme();
  const postSignInUrl = withBasePath(next ?? "/") || "/";

  // With the runtime-discovered publishable key the widget sends the
  // public-plane bearer itself, so the handoff exchange needs no server-side
  // secret injection.
  const project = useConsoleProject();

  return (
    <StandaloneScreen className={message ? undefined : "gap-6 px-6"}>
      {message ? (
        <StandaloneMessage title={message.title} level={1}>
          <p className={STANDALONE_BODY}>{message.description}</p>
        </StandaloneMessage>
      ) : (
        <span role="img" aria-label="Zitadel" className="text-foreground">
          <ZitadelLogo className="h-auto w-[78px]" />
        </span>
      )}
      {project ? (
        <ZitadelLogin
          project={project}
          purpose={purpose}
          theme={theme}
          postSignInUrl={postSignInUrl}
          forcePostSignInUrl
          locales={message ? consentTexts : signInTexts}
          className={message ? undefined : NO_TRUSTMARK}
        />
      ) : (
        <NoProjectSetupHint />
      )}
    </StandaloneScreen>
  );
}

/**
 * Rendered while the deployment has no project. Under Console ADR 0004 §2's
 * transitional cutover rule, the server still discovers the first-created or
 * explicitly pinned project until a human-usable seed transport replaces that
 * fallback. Refreshing after `zitadel project create` picks the new project up via the
 * runtime document.
 */
function NoProjectSetupHint() {
  return (
    <NoProjectYet>
      This deployment has no project to sign in to. Create one from your application with{" "}
      <InlineCode>npx @zitadel/cli project create --origin &lt;your app&apos;s URL&gt;</InlineCode>{" "}
      — the first project becomes the console&apos;s default. Then refresh this page.
    </NoProjectYet>
  );
}
