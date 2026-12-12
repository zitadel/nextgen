import type { ZitadelMyProfile as ZitadelMyProfileElement } from "@zitadel/components";

import { Component, CUSTOM_ELEMENTS_SCHEMA } from "@angular/core";

import "@zitadel/components";

import { myWidgetTemplate, ZitadelMyWidget } from "./my-widget.js";

/**
 * Renders the signed-in user's account page inside an Angular template.
 *
 * The component wraps the `<zitadel-my-profile>` widget and has the selector
 * `zitadel-auth-my-profile`. Use it on an account page. The widget shows who is signed in and the
 * account tabs, and says so when nobody is signed in. The server-render behavior is the same as for
 * {@link ZitadelLogin}. The underlying element is reachable through `element`.
 *
 * The standard HTML attributes (`class`, `style`, `id`, `data-*` and `aria-*`) belong to the
 * `zitadel-auth-my-profile` host element, not to the widget inside it.
 *
 * Every input, the callbacks included, is a signal input declared with `input()`, so the component
 * needs Angular 19 or later. The inputs are exactly the keys of {@link ZitadelMyProfileProps}.
 *
 * @example
 * ```html
 * <zitadel-auth-my-profile [project]="project" variant="page" />
 * ```
 */
@Component({
  selector: "zitadel-auth-my-profile",
  standalone: true,
  schemas: [CUSTOM_ELEMENTS_SCHEMA],
  template: myWidgetTemplate("zitadel-my-profile"),
})
export class ZitadelMyProfile extends ZitadelMyWidget<ZitadelMyProfileElement> {}
