import {
  computed,
  Directive,
  effect,
  inject,
  TemplateRef,
  untracked,
  ViewContainerRef,
} from "@angular/core";
import { sessionGate } from "@zitadel/sdk-core/session";

import { injectSession } from "./hooks/inject-session.js";

/**
 * Shows its content only while no user is signed in, for an app's own UI.
 *
 * It reads the same session as `injectSession` and takes no props. It shows nothing on the server, on the
 * edge, while hydrating, while the session is loading and when the first read failed; use
 * `injectSession` to render those states. A session revoked elsewhere shows after `refresh()` or a reload.
 *
 * It is for display only and is not access control: do not put private data inside it, and protect
 * pages and data on the server.
 *
 * Do not put `ZitadelLogin` inside `ZitadelSignedOut`: a signed-in user can still need the login
 * page. Code in the content runs only while it is shown. In the React and Qwik based SDKs, pass the
 * content as a function for this, such as `{() => <p>{session?.display}</p>}`, and call no hooks in it.
 *
 * @example
 * ```ts
 * import { Component } from "@angular/core";
 * import { ZitadelSignedOut } from "@zitadel/sdk-angular";
 *
 * @Component({
 *   selector: "app-header",
 *   imports: [ZitadelSignedOut],
 *   template: `<a *zitadelSignedOut href="/login">Sign in</a>`,
 * })
 * export class Header {}
 * ```
 */
@Directive({
  selector: "[zitadelSignedOut]",
  standalone: true,
})
export class ZitadelSignedOut {
  /**
   * Creates the template's view while the session matches, and clears it while it does not.
   */
  constructor() {
    const session = injectSession();
    const template = inject(TemplateRef);
    const container = inject(ViewContainerRef);
    const shown = computed(() => {
      return sessionGate({ status: session.status() }) === "signed-out";
    });
    effect(() => {
      const show = shown();
      untracked(() => {
        container.clear();
        if (show) {
          container.createEmbeddedView(template);
        }
      });
    });
  }
}
