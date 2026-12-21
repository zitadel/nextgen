import type { ZitadelMyApps as ZitadelMyAppsElement } from "@zitadel/components";

import { Component, CUSTOM_ELEMENTS_SCHEMA } from "@angular/core";

import "@zitadel/components";

import { myWidgetTemplate, ZitadelMyWidget } from "./my-widget.js";

/**
 * Renders the apps the signed-in user let act for them inside an Angular template.
 *
 * The component wraps the `<zitadel-my-apps>` element and has the selector
 * `zitadel-auth-my-apps`. Use it on its own or as a tab of an account page. The element lists
 * the connected apps and revokes one or all of them. The server-render behavior is the same as for
 * {@link ZitadelLogin}. The underlying element is reachable through `element`.
 *
 * The standard HTML attributes (`class`, `style`, `id`, `data-*` and `aria-*`) belong to the
 * `zitadel-auth-my-apps` host element, not to the widget inside it.
 *
 * Every input, the callbacks included, is a signal input declared with `input()`, so the component
 * needs Angular 19 or later. The inputs are exactly the keys of {@link ZitadelMyAppsProps}.
 *
 * @example
 * ```html
 * <zitadel-auth-my-apps [project]="project" variant="page" />
 * ```
 */
@Component({
  selector: "zitadel-auth-my-apps",
  standalone: true,
  schemas: [CUSTOM_ELEMENTS_SCHEMA],
  template: myWidgetTemplate("zitadel-my-apps"),
})
export class ZitadelMyApps extends ZitadelMyWidget<ZitadelMyAppsElement> {}
