import { Component } from "@angular/core";
import { bootstrapApplication, provideClientHydration } from "@angular/platform-browser";
import { provideServerRendering, renderApplication } from "@angular/platform-server";

import { ZitadelLogin } from "../lib/zitadel-login.component";
import { ZitadelLogout } from "../lib/zitadel-logout.component";
import { ZitadelSession } from "../lib/zitadel-session.component";

/**
 * Renders `template` to a document string with the real Angular server renderer. It runs in Node
 * (through the command in server-render.command.ts): a browser cannot host Angular's server
 * platform, which needs a DOM of its own.
 */
export async function renderServer(template: string): Promise<string> {
  @Component({
    selector: "app-root",
    standalone: true,
    imports: [ZitadelLogin, ZitadelLogout, ZitadelSession],
    template,
  })
  class Root {}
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
