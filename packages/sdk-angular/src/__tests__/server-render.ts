import { Component, EnvironmentInjector, runInInjectionContext } from "@angular/core";
import type { ActivatedRouteSnapshot, RouterStateSnapshot } from "@angular/router";
import { provideRouter } from "@angular/router";

import { signedIn, signedOut } from "../router/public-api";
import { bootstrapApplication, provideClientHydration } from "@angular/platform-browser";
import { provideServerRendering, renderApplication } from "@angular/platform-server";

import { BindHarness, ServiceHarness, UserBindHarness } from "./lib/hooks/bind-harness.component";
import { ZitadelLogin } from "../lib/zitadel-login.component";
import { ZitadelLogout } from "../lib/zitadel-logout.component";
import { ZitadelSession } from "../lib/zitadel-session.component";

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
      UserBindHarness,
      ZitadelLogin,
      ZitadelLogout,
      ZitadelSession,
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
 * Runs one of the route guards inside a real Angular server application.
 *
 * @param guard - The guard to run, by name, with its default options.
 * @returns `"rendered"` when the guard lets the route through, and otherwise the message it threw.
 */
export async function renderGuardedServer(guard: "signedIn" | "signedOut"): Promise<string> {
  const outcome = { message: "" };

  @Component({ selector: "app-root", template: "" })
  class Root {}

  await renderApplication(
    async (context) => {
      const appRef = await bootstrapApplication(
        Root,
        { providers: [provideServerRendering(), provideRouter([])] },
        context,
      );
      const run = guard === "signedIn" ? signedIn() : signedOut();
      try {
        const result = await runInInjectionContext(appRef.injector.get(EnvironmentInjector), () => {
          return run({} as ActivatedRouteSnapshot, { url: "/profile" } as RouterStateSnapshot);
        });
        outcome.message = result === true ? "rendered" : String(result);
      } catch (error) {
        outcome.message = error instanceof Error ? error.message : String(error);
      }
      return appRef;
    },
    { document: "<!doctype html><html><head></head><body><app-root></app-root></body></html>" },
  );
  return outcome.message;
}
