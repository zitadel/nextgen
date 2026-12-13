import type { ZitadelMyAccounts as ZitadelMyAccountsElement } from "@zitadel/components";

import { Component, CUSTOM_ELEMENTS_SCHEMA } from "@angular/core";

import "@zitadel/components";

import { myWidgetTemplate, ZitadelMyWidget } from "./my-widget.js";

/**
 * Renders the linked accounts of the signed-in user inside an Angular template.
 *
 * The component wraps the `<zitadel-my-accounts>` element and has the selector
 * `zitadel-auth-my-accounts`. Use it on its own or as a tab of an account page. The element lists
 * the linked accounts and unlinks one. The server-render behavior is the same as for
 * {@link ZitadelLogin}. The underlying element is reachable through `element`.
 *
 * The standard HTML attributes (`class`, `style`, `id`, `data-*` and `aria-*`) belong to the
 * `zitadel-auth-my-accounts` host element, not to the widget inside it.
 *
 * Every input, the callbacks included, is a signal input declared with `input()`, so the component
 * needs Angular 19 or later. The inputs are exactly the keys of {@link ZitadelMyAccountsProps}.
 *
 * @example
 * ```html
 * <zitadel-auth-my-accounts [project]="project" variant="page" />
 * ```
 */
@Component({
  selector: "zitadel-auth-my-accounts",
  standalone: true,
  schemas: [CUSTOM_ELEMENTS_SCHEMA],
  template: myWidgetTemplate("zitadel-my-accounts"),
})
export class ZitadelMyAccounts extends ZitadelMyWidget<ZitadelMyAccountsElement> {}
