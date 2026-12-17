import type { ZitadelMySessions as ZitadelMySessionsElement } from "@zitadel/components";

import { Component, CUSTOM_ELEMENTS_SCHEMA } from "@angular/core";

import "@zitadel/components";

import { myWidgetTemplate, ZitadelMyWidget } from "./my-widget.js";

/**
 * Renders the places the signed-in user is signed in inside an Angular template.
 *
 * The component wraps the `<zitadel-my-sessions>` element and has the selector
 * `zitadel-auth-my-sessions`. Use it on its own or as a tab of an account page. The element lists
 * each session of the signed-in user and lets the visitor sign each one out. The server-render behavior is the same as for
 * {@link ZitadelLogin}. The underlying element is reachable through `element`.
 *
 * The standard HTML attributes (`class`, `style`, `id`, `data-*` and `aria-*`) belong to the
 * `zitadel-auth-my-sessions` host element, not to the widget inside it.
 *
 * Every input, the callbacks included, is a signal input declared with `input()`, so the component
 * needs Angular 19 or later. The inputs are exactly the keys of {@link ZitadelMySessionsProps}.
 *
 * @example
 * ```html
 * <zitadel-auth-my-sessions [project]="project" variant="page" />
 * ```
 */
@Component({
  selector: "zitadel-auth-my-sessions",
  standalone: true,
  schemas: [CUSTOM_ELEMENTS_SCHEMA],
  template: myWidgetTemplate("zitadel-my-sessions"),
})
export class ZitadelMySessions extends ZitadelMyWidget<ZitadelMySessionsElement> {}
