import type { ElementRef } from "@angular/core";
import type { ZitadelAccount as ZitadelAccountElement } from "@zitadel/components";
import type { ZitadelAccountHandlers } from "@zitadel/sdk-core/types";
import { withDetail } from "@zitadel/sdk-core/types";

import { Component, computed, CUSTOM_ELEMENTS_SCHEMA, input, viewChild } from "@angular/core";

import type { ZitadelProject } from "@zitadel/sdk-core/config";

import "@zitadel/components";

/**
 * Renders the signed-in user's account area inside an Angular template.
 *
 * The component wraps the `<zitadel-account>` widget and has the selector `zitadel-auth-account`.
 * Use it on an account page. The widget shows who is signed in and the account sections, and says
 * so when nobody is signed in. The server-render behavior is the same as for {@link ZitadelLogin}.
 * The underlying element is reachable through {@link ZitadelAccount.element}.
 *
 * The standard HTML attributes (`class`, `style`, `id`, `data-*` and `aria-*`) belong to the
 * `zitadel-auth-account` host element, not to the widget inside it.
 *
 * Every input, the callback included, is a signal input declared with `input()`, so the component
 * needs Angular 19 or later. The inputs are exactly the keys of {@link ZitadelAccountProps}.
 *
 * @example
 * ```html
 * <zitadel-auth-account [project]="project" variant="page" />
 * ```
 */
@Component({
  selector: "zitadel-auth-account",
  standalone: true,
  schemas: [CUSTOM_ELEMENTS_SCHEMA],
  template: `<zitadel-account
    #el
    [project]="project()"
    [projectId]="project()?.projectId ?? projectId()"
    [proxyPath]="proxyPathAttr() ?? undefined"
    [attr.project-id]="project()?.projectId ?? projectId() ?? null"
    [attr.proxy-path]="proxyPathAttr()"
    [attr.url]="project()?.url ?? null"
    [attr.publishable-key]="project()?.publishableKey ?? null"
    [attr.section]="section() ?? null"
    [attr.variant]="variant() ?? null"
    [attr.theme]="theme() ?? null"
    [attr.suppress-header]="suppressHeader() ? '' : null"
    (zitadel-session-error)="forwardSessionError($event)"
  ></zitadel-account>`,
})
export class ZitadelAccount {
  /**
   * The project handle that tells the widget which project to talk to.
   *
   * Create it once with {@link configureZitadel} and pass it here. When set, it wins over {@link
   * ZitadelAccount.projectId} and {@link ZitadelAccount.proxyPath}, as it does inside the widget.
   * It is bound as a DOM property, and its project id, proxy path and `url` are also written as
   * attributes, so server-rendered markup carries them before hydration.
   *
   * @example
   * ```html
   * <zitadel-auth-account [project]="project" />
   * ```
   */
  readonly project = input<ZitadelProject>();
  /**
   * The id of the project the widget works with.
   *
   * Use it when you do not have a project handle. It is read only when {@link
   * ZitadelAccount.project} is unset.
   *
   * @example
   * ```html
   * <zitadel-auth-account projectId="123456789" />
   * ```
   */
  readonly projectId = input<string>();
  /**
   * The same-origin proxy path the widget calls instead of the Zitadel API directly.
   *
   * It is read only when {@link ZitadelAccount.project} is unset. Your hosting platform must route
   * this path to Zitadel.
   *
   * @defaultValue "/__nextgen"
   *
   * @example
   * ```html
   * <zitadel-auth-account proxyPath="/auth-proxy" />
   * ```
   */
  readonly proxyPath = input<string>();
  /**
   * The id of the only account section to show, without the widget's own navigation.
   *
   * Unset, the widget lists every section it has.
   *
   * @example
   * ```html
   * <zitadel-auth-account section="profile" />
   * ```
   */
  readonly section = input<string>();
  /**
   * The surface variant of the widget.
   *
   * `"widget"` is content-sized and paints no page chrome. `"page"` claims the viewport and paints
   * the surface background. Unset omits the `variant` attribute and the widget uses its default.
   *
   * @defaultValue "widget"
   *
   * @example
   * ```html
   * <zitadel-auth-account variant="page" />
   * ```
   */
  readonly variant = input<"widget" | "page">();
  /**
   * The colour mode of the widget.
   *
   * Use `"auto"` to follow the operating system through `prefers-color-scheme`, or `"light"` or
   * `"dark"` to pin one mode. Unset omits the `theme` attribute.
   *
   * @example
   * ```html
   * <zitadel-auth-account theme="dark" />
   * ```
   */
  readonly theme = input<"light" | "dark" | "auto">();
  /**
   * Whether the widget hides its own heading.
   *
   * The heading stays in the accessibility tree and is only hidden visually.
   *
   * @defaultValue false
   *
   * @example
   * ```html
   * <zitadel-auth-account [suppressHeader]="true" />
   * ```
   */
  readonly suppressHeader = input<boolean>();
  /**
   * The callback the component runs with the `zitadel-session-error` detail when loading the
   * session fails with something other than the backend's no-session answer.
   *
   * It is an input, bound as `[onSessionError]="onSessionError"`, as on the other widgets.
   */
  readonly onSessionError = input<ZitadelAccountHandlers["onSessionError"]>();

  /**
   * The value of the `proxy-path` attribute: the handle's path, else the discrete input.
   *
   * An empty path means the origin root, but the widget treats an empty `proxy-path` attribute as
   * unset, so it is written as `/`. The template reads it, so you do not.
   */
  protected readonly proxyPathAttr = computed(() => {
    const path = this.project()?.proxyPath ?? this.proxyPath();
    return path === "" ? "/" : (path ?? null);
  });

  private readonly elementRef = viewChild<ElementRef<ZitadelAccountElement>>("el");

  /**
   * The underlying `<zitadel-account>` custom element, or `null` before the view is
   * initialized.
   *
   * Use it for what the inputs do not cover, such as attaching an extra listener.
   */
  get element(): ZitadelAccountElement | null {
    return this.elementRef()?.nativeElement ?? null;
  }

  /**
   * Hands a `zitadel-session-error` DOM event's detail to {@link ZitadelAccount.onSessionError}.
   *
   * The template calls it, so you do not. It is public only because Angular templates read it.
   *
   * @param event - The DOM event; anything that is not a `CustomEvent` is ignored.
   */
  forwardSessionError(event: Event): void {
    withDetail(event, this.onSessionError());
  }
}
