import type { ElementRef } from "@angular/core";
import type { ZitadelMyConfig, ZitadelMyHandlers } from "@zitadel/sdk-core/types";

import { computed, Directive, input, viewChild } from "@angular/core";
import { withDetail } from "@zitadel/sdk-core/types";

import type { ZitadelProject } from "@zitadel/sdk-core/config";

/**
 * Builds the template of a component that wraps one `<zitadel-my-*>` element.
 *
 * Every such element takes the same attributes and dispatches the same events, so only the tag
 * differs between the components.
 *
 * @param tag - The element's tag name.
 * @returns The Angular template.
 * @example
 * ```ts
 * const template = myWidgetTemplate("zitadel-my-profile");
 * ```
 */
export function myWidgetTemplate(
  tag:
    | "zitadel-my-details"
    | "zitadel-my-profile"
    | "zitadel-my-sessions"
    | "zitadel-my-password"
    | "zitadel-my-accounts"
    | "zitadel-my-apps"
    | "zitadel-my-passkeys"
    | "zitadel-my-deletion",
): string {
  return `<${tag}
    #el
    [project]="project()"
    [projectId]="project()?.projectId ?? projectId()"
    [proxyPath]="proxyPathAttr() ?? undefined"
    [locales]="locales()"
    [attr.project-id]="project()?.projectId ?? projectId() ?? null"
    [attr.proxy-path]="proxyPathAttr()"
    [attr.url]="project()?.url ?? null"
    [attr.publishable-key]="project()?.publishableKey ?? null"
    [attr.lang]="lang() ?? null"
    [attr.sign-in-url]="signInUrl() ?? null"
    [attr.variant]="variant() ?? null"
    [attr.theme]="theme() ?? null"
    [attr.suppress-header]="suppressHeader() ? '' : null"
    (zitadel-signout)="forwardSignout($event)"
    (zitadel-session-error)="forwardSessionError($event)"
    (zitadel-profile-update)="forwardProfileUpdate($event)"
  ><ng-content></ng-content></${tag}>`;
}

/**
 * The inputs and event forwarding shared by every component that wraps a `<zitadel-my-*>` element.
 *
 * @typeParam Element - The element the component wraps.
 * @example
 * ```ts
 * class Wrapper extends ZitadelMyWidget<HTMLElement> {}
 * ```
 */
@Directive()
export abstract class ZitadelMyWidget<Element extends HTMLElement> {
  /**
   * The project handle that tells the widget which project to talk to.
   *
   * Create it once with {@link configureZitadel} and pass it here. When set, it wins over `projectId` and `proxyPath`, as it does inside the widget.
   * It is bound as a DOM property, and its project id, proxy path and `url` are also written as
   * attributes, so server-rendered markup carries them before hydration.
   *
   * @example
   * ```html
   * <zitadel-auth-my-profile [project]="project" />
   * ```
   */
  readonly project = input<ZitadelProject>();
  /**
   * The id of the project the widget works with.
   *
   * Use it when you do not have a project handle. It is read only when `project` is unset.
   *
   * @example
   * ```html
   * <zitadel-auth-my-profile projectId="123456789" />
   * ```
   */
  readonly projectId = input<string>();
  /**
   * The same-origin proxy path the widget calls instead of the Zitadel API directly.
   *
   * It is read only when `project` is unset. Your hosting platform must route
   * this path to Zitadel.
   *
   * @defaultValue "/__nextgen"
   *
   * @example
   * ```html
   * <zitadel-auth-my-profile proxyPath="/auth-proxy" />
   * ```
   */
  readonly proxyPath = input<string>();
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
   * <zitadel-auth-my-profile variant="page" />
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
   * <zitadel-auth-my-profile theme="dark" />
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
   * <zitadel-auth-my-profile [suppressHeader]="true" />
   * ```
   */
  readonly suppressHeader = input<boolean>();
  /**
   * The language of the texts and dates, as a BCP 47 tag such as `"de"`.
   *
   * Unset, the widget uses the language of the browser, then of the page.
   *
   * @example
   * ```html
   * <zitadel-auth-my-profile lang="de" />
   * ```
   */
  readonly lang = input<string>();
  /**
   * The sign-in page the widget links to when a change needs a recent sign-in, such as adding or
   * removing a passkey. The link returns the visitor to the page they were on.
   *
   * Unset, the widget shows the message without a link.
   *
   * @example
   * ```html
   * <zitadel-auth-my-passkeys sign-in-url="https://auth.example.com/ui/login" />
   * ```
   */
  readonly signInUrl = input<string>();
  /**
   * Custom texts keyed by language code, merged over the built-in texts.
   *
   * It is bound as a DOM property.
   *
   * @example
   * ```html
   * <zitadel-auth-my-profile [locales]="locales" />
   * ```
   */
  readonly locales = input<ZitadelMyConfig["locales"]>();
  /**
   * The callback the component runs with the `zitadel-signout` detail. What it returns is
   * registered on the detail's `waitUntil`.
   *
   * It is an input, bound as `[onSignout]="onSignout"`, as on the other widgets.
   */
  readonly onSignout = input<ZitadelMyHandlers["onSignout"]>();
  /**
   * The callback the component runs with the `zitadel-session-error` detail when loading the
   * session fails with something other than the backend's no-session answer.
   *
   * It is an input, bound as `[onSessionError]="onSessionError"`, as on the other widgets.
   */
  readonly onSessionError = input<ZitadelMyHandlers["onSessionError"]>();
  /**
   * The callback the component runs with the `zitadel-profile-update` detail after the signed-in
   * user changed something on the page.
   *
   * It is an input, bound as `[onProfileUpdate]="onProfileUpdate"`.
   */
  readonly onProfileUpdate = input<ZitadelMyHandlers["onProfileUpdate"]>();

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

  private readonly elementRef = viewChild<ElementRef<Element>>("el");

  /**
   * The underlying custom element, or `null` before the view is initialized.
   *
   * Use it for what the inputs do not cover, such as attaching an extra listener.
   */
  get element(): Element | null {
    return this.elementRef()?.nativeElement ?? null;
  }

  /**
   * Hands a `zitadel-signout` DOM event's detail to `onSignout`.
   *
   * The template calls it, so you do not. It is public only because Angular templates read it.
   *
   * @param event - The DOM event; anything that is not a `CustomEvent` is ignored.
   */
  forwardSignout(event: Event): void {
    withDetail(event, this.onSignout());
  }

  /**
   * Hands a `zitadel-session-error` DOM event's detail to `onSessionError`.
   *
   * The template calls it, so you do not. It is public only because Angular templates read it.
   *
   * @param event - The DOM event; anything that is not a `CustomEvent` is ignored.
   */
  forwardSessionError(event: Event): void {
    withDetail(event, this.onSessionError());
  }

  /**
   * Hands a `zitadel-profile-update` DOM event's detail to
   * `onProfileUpdate`.
   *
   * The template calls it, so you do not. It is public only because Angular templates read it.
   *
   * @param event - The DOM event; anything that is not a `CustomEvent` is ignored.
   */
  forwardProfileUpdate(event: Event): void {
    withDetail(event, this.onProfileUpdate());
  }
}
