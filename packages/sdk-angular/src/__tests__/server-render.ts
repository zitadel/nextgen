import { Component } from "@angular/core";
import {
  provideRouter,
  RouterOutlet,
  withEnabledBlockingInitialNavigation,
  withNavigationErrorHandler,
} from "@angular/router";

import { signedIn, signedOut } from "../router/public-api";
import { bootstrapApplication, provideClientHydration } from "@angular/platform-browser";
import { provideServerRendering, renderApplication } from "@angular/platform-server";

import {
  BindHarness,
  ServiceHarness,
  ServiceSwitchHarness,
  UserBindHarness,
} from "./lib/hooks/bind-harness.component";
import { ROUTED, RoutedRoot } from "./lib/hooks/routed-harness.component";
import { ZitadelLogin } from "../lib/zitadel-login.component";
import { ZitadelLogout } from "../lib/zitadel-logout.component";
import { ZitadelSession } from "../lib/zitadel-session.component";
import { ZitadelMyProfile } from "../lib/zitadel-my-profile.component";
import { ZitadelMyDetails } from "../lib/zitadel-my-details.component";
import { ZitadelMyPassword } from "../lib/zitadel-my-password.component";
import { ZitadelMyAccounts } from "../lib/zitadel-my-accounts.component";
import { ZitadelMyApps } from "../lib/zitadel-my-apps.component";
import { ZitadelMyPasskeys } from "../lib/zitadel-my-passkeys.component";
import { ZitadelMyDeletion } from "../lib/zitadel-my-deletion.component";
import { ZitadelMySessions } from "../lib/zitadel-my-sessions.component";
import { ZitadelSignedIn } from "../lib/zitadel-signed-in.directive";
import { ZitadelSignedOut } from "../lib/zitadel-signed-out.directive";

/**
 * Renders `template` to a document string with the real Angular server renderer.
 *
 * It runs in Node (through the command in server-render.command.ts): a browser cannot host
 * Angular's server platform, which needs a DOM of its own.
 *
 * @param template - The template to render, which may bind the names in `bindings`.
 * @param bindings - The values the template binds, for a property or a callback that has no
 *   attribute form and so cannot be written into the template itself.
 * @returns The rendered document.
 */
export async function renderServer(
  template: string,
  bindings: Readonly<Record<string, unknown>> = {},
): Promise<string> {
  @Component({
    selector: "app-root",
    standalone: true,
    imports: [
      BindHarness,
      ServiceHarness,
      ServiceSwitchHarness,
      UserBindHarness,
      ZitadelMyProfile,
      ZitadelMyPassword,
      ZitadelMyAccounts,
      ZitadelMyApps,
      ZitadelMyPasskeys,
      ZitadelMyDeletion,
      ZitadelMyDetails,
      ZitadelMySessions,
      ZitadelLogin,
      ZitadelLogout,
      ZitadelSession,
      ZitadelLogin,
      ZitadelLogout,
      ZitadelSession,
      ZitadelSignedIn,
      ZitadelSignedOut,
    ],
    template,
  })
  class Root {
    constructor() {
      Object.assign(this, bindings);
    }
  }
  return renderApplication(
    (context) =>
      bootstrapApplication(
        Root,
        { providers: [provideServerRendering(), provideClientHydration()] },
        context,
      ),
    { document: "<!doctype html><html><head></head><body><app-root></app-root></body></html>" },
  );
}

/**
 * Server-renders `/profile` of a real Angular application whose route has one of the guards.
 *
 * @param guard - The guard of the route, by name, with its default options.
 * @returns `"rendered"` when the page rendered, and otherwise the message the navigation failed with.
 */
export async function renderGuardedServer(guard: "signedIn" | "signedOut"): Promise<string> {
  const failures: string[] = [];

  @Component({ template: "guarded page" })
  class Guarded {}

  @Component({ selector: "app-root", imports: [RouterOutlet], template: "<router-outlet />" })
  class Root {}

  const html = await renderApplication(
    (context) =>
      bootstrapApplication(
        Root,
        {
          providers: [
            provideServerRendering(),
            provideRouter(
              [
                {
                  path: "profile",
                  component: Guarded,
                  canActivate: [guard === "signedIn" ? signedIn() : signedOut()],
                },
              ],
              withEnabledBlockingInitialNavigation(),
              withNavigationErrorHandler((event) => {
                failures.push(
                  event.error instanceof Error ? event.error.message : String(event.error),
                );
              }),
            ),
          ],
        },
        context,
      ),
    {
      document: "<!doctype html><html><head></head><body><app-root></app-root></body></html>",
      url: "/profile",
    },
  ).catch((error: unknown) => {
    failures.push(error instanceof Error ? error.message : String(error));
    return "";
  });
  if (html.includes("guarded page")) {
    return "rendered";
  }
  return failures.join(" | ");
}

/**
 * Renders a routed application whose page reads the session service, behind `signedOut()`.
 *
 * @returns The rendered document.
 */
export async function renderRoutedServer(): Promise<string> {
  return renderApplication(
    (context) =>
      bootstrapApplication(
        RoutedRoot,
        {
          providers: [
            provideServerRendering(),
            provideClientHydration(),
            provideRouter(ROUTED, withEnabledBlockingInitialNavigation()),
          ],
        },
        context,
      ),
    {
      document: "<!doctype html><html><head></head><body><app-root></app-root></body></html>",
      url: "/",
    },
  );
}
