import { Component, inject, InjectionToken } from "@angular/core";
import { RouterOutlet, type Routes } from "@angular/router";

import { injectSession } from "../../../lib/hooks/inject-session";
import { signedOut } from "../../../router/public-api";

/**
 * Where the routed page records the status its first render shows.
 */
export const FIRST_STATUSES = new InjectionToken<(status: string) => void>("FIRST_STATUSES", {
  providedIn: "root",
  factory: () => {
    return () => {
      return;
    };
  },
});

@Component({
  selector: "routed-harness",
  template: `<span>{{ session.status() }}</span>`,
})
class RoutedHarness {
  protected readonly session = injectSession();

  constructor() {
    inject(FIRST_STATUSES)(this.session.status());
  }
}

@Component({
  selector: "app-root",
  imports: [RouterOutlet],
  template: "<router-outlet />",
})
export class RoutedRoot {}

export const ROUTED: Routes = [
  { path: "", component: RoutedHarness, canActivate: [signedOut({ redirectTo: "/elsewhere" })] },
];
