import type { ElementRef } from "@angular/core";
import type { ZitadelLogout as ZitadelLogoutElement } from "@zitadel/components";
import type { ZitadelLogoutHandlers } from "@zitadel/sdk-core/types";
import { withDetail } from "@zitadel/sdk-core/types";

import { Component, computed, CUSTOM_ELEMENTS_SCHEMA, input, viewChild } from "@angular/core";

import type { ZitadelProject } from "@zitadel/sdk-core/config";
import { proxyPathAttr } from "@zitadel/sdk-core/types";

import "@zitadel/components";

/**
 * Renders the sign-out widget inside an Angular template.
 *
 * The component wraps the `<zitadel-logout>` widget and has the selector `zitadel-auth-logout`. Use
 * it where a user ends their session. The inputs and the server-render behavior are the same as for
 * {@link ZitadelLogin}. The widget fires `zitadel-signout`, and the component hands its detail to
 * the callback input {@link ZitadelLogout.onSignout}, so a template binds `[onSignout]="fn"` and
 * not an output. The underlying element is reachable through {@link ZitadelLogout.element}.
 *
 * The callback is an input, not an output, because an output drops whatever its subscribers return.
 * Nothing waits for the callback's return value, because the `zitadel-signout` event carries no
 * `waitUntil`, so an `async` handler may still be running when the widget navigates.
 *
 * The standard HTML attributes (`class`, `style`, `id`, `data-*` and `aria-*`) belong to the
 * `zitadel-auth-logout` host element, not to the widget inside it, so a host `id` or `class` lands on the host and
 * not on the `zitadel-logout` element.
 *
 * Every input, the callback included, is a signal input declared with `input()`, so the component
 * needs Angular 19 or later. The inputs are exactly the keys of {@link ZitadelLogoutProps}.
 *
 * @example
 * ```html
 * <zitadel-auth-logout [project]="project" postSignOutUrl="/login" [onSignout]="onSignout" />
 * ```
 */
@Component({
  selector: "zitadel-auth-logout",
  standalone: true,
  schemas: [CUSTOM_ELEMENTS_SCHEMA],
  host: {
    "(zitadel-signout)": "forwardSignout($event)",
    "(zitadel-session-error)": "forwardSessionError($event)",
  },
  template: `<zitadel-logout
    #el
    [project]="project()"
    [projectId]="project()?.projectId ?? projectId()"
    [proxyPath]="proxyPathAttr() ?? undefined"
    [attr.project-id]="project()?.projectId ?? projectId() ?? null"
    [attr.proxy-path]="proxyPathAttr()"
    [attr.url]="project()?.url ?? null"
    [attr.publishable-key]="project()?.publishableKey ?? null"
    [attr.post-sign-out-url]="postSignOutUrl() || null"
    [attr.profile-url]="profileUrl() || null"
    [attr.lang]="lang() ?? null"
    [locales]="locales()"
    [attr.theme]="theme() ?? null"
    (zitadel-signout)="forwardSignout($event)"
    (zitadel-session-error)="forwardSessionError($event)"
  ><ng-content></ng-content></zitadel-logout>`,
})
export class ZitadelLogout {
  /**
   * The project handle that tells the widget which project to talk to.
   *
   * Create it once with {@link configureZitadel} and pass it here. When set, it wins over {@link
   * ZitadelLogout.projectId} and {@link ZitadelLogout.proxyPath}, as it does
   * inside the widget. It is bound as a DOM property, and its project id, proxy path and `url` are
   * also written as the `project-id`, `proxy-path` and `url` attributes, so server-rendered markup
   * carries them before hydration. Unset, the widget falls back to the globally registered project,
   * and then to the `projectId` attribute.
   *
   * @example
   * ```html
   * <zitadel-auth-logout [project]="project" />
   * ```
   */
  readonly project = input<ZitadelProject>();
  /**
   * The id of the project the widget works with.
   *
   * Use it when you do not have a project handle. It is read only when {@link
   * ZitadelLogout.project} is unset, and it is written as the `project-id` attribute so it
   * survives server rendering. It is read only when no project is registered.
   *
   * @example
   * ```html
   * <zitadel-auth-logout projectId="123456789" />
   * ```
   */
  readonly projectId = input<string>();
  /**
   * The same-origin proxy path the widget calls instead of the Zitadel API directly.
   *
   * The widget requests `${proxyPath}/...` on your app's own origin, so the browser never calls
   * Zitadel across origins and no credentials leave your origin. It is read only when {@link
   * ZitadelLogout.project} is unset, and it is written as the `proxy-path` attribute. Your
   * hosting platform must route this path to Zitadel.
   *
   * @defaultValue "/__nextgen"
   *
   * @example
   * ```html
   * <zitadel-auth-logout proxyPath="/auth-proxy" />
   * ```
   */
  readonly proxyPath = input<string>();
  /**
   * The URL the widget navigates to after sign-out.
   *
   * Unset leaves navigation to your {@link ZitadelLogout.onSignout} callback, so use it when the
   * destination is static. Navigation does not wait for what that callback returns, because the sign-out event carries no
   * `waitUntil`. It is written as the `post-sign-out-url`
   * attribute.
   *
   * @example
   * ```html
   * <zitadel-auth-logout postSignOutUrl="/login" />
   * ```
   */
  readonly postSignOutUrl = input<string>();
  /**
   * The account page the menu links to as "Manage account".
   *
   * Unset shows no link. Only an `http:` or `https:` address is used. It is written as the
   * `profile-url` attribute.
   *
   * @example
   * ```html
   * <zitadel-auth-logout profileUrl="/account" />
   * ```
   */
  readonly profileUrl = input<string>();
  /**
   * The BCP 47 language the menu texts are shown in.
   *
   * Unset omits the `lang` attribute, so the widget uses the browser language. It is written as an
   * attribute, so server-rendered markup carries it.
   *
   * @example
   * ```html
   * <zitadel-auth-logout lang="de" />
   * ```
   */
  readonly lang = input<string>();
  /**
   * Copy overrides merged over the built-in dictionaries, keyed by primary language subtag.
   *
   * It is bound as a DOM property, so it is not part of server markup and the widget shows the
   * built-in copy until the browser upgrades it. Unset keeps the built-in copy.
   *
   * @example
   * ```ts
   * locales = { en: { "logout.profile": "Account" } };
   * ```
   */
  readonly locales = input<Record<string, Partial<Record<string, string>>>>();
  /**
   * The colour mode of the widget.
   *
   * Use `"auto"` to follow the operating system through `prefers-color-scheme`, or `"light"` or
   * `"dark"` to pin one mode. Unset omits the `theme` attribute and the widget uses `"auto"`.
   *
   * @example
   * ```html
   * <zitadel-auth-logout theme="dark" />
   * ```
   */
  readonly theme = input<"light" | "dark" | "auto">();
  /**
   * The callback the component runs with the `zitadel-signout` detail when the user signs out.
   *
   * Use it to clear your own app state. It is an input and not an output, so bind the function
   * itself and not a call: `[onSignout]="onSignout"`. The widget does not wait for what the callback
   * returns, because the sign-out event carries no `waitUntil`. Finish any work an `async` callback
   * starts before it returns.
   *
   * @example
   * ```html
   * <zitadel-auth-logout [onSignout]="onSignout" />
   * ```
   */
  readonly onSignout = input<ZitadelLogoutHandlers["onSignout"]>();

  /**
   * The callback the component runs with the `zitadel-session-error` detail when loading the
   * session or signing out fails with something other than the backend's no-session answer.
   *
   * It is an input, bound as `[onSessionError]="onSessionError"`, for the same reason as
   * {@link ZitadelLogout.onSignout}.
   */
  readonly onSessionError = input<ZitadelLogoutHandlers["onSessionError"]>();

  /**
   * The value of the `proxy-path` attribute: the handle's path, else the discrete input.
   *
   * An empty path means the origin root, because the API client strips trailing slashes, but the
   * widget treats an empty `proxy-path` attribute as unset and falls back to `/__nextgen`. The
   * value `/` survives that and normalizes to the root. The template reads it, so you do not.
   */
  protected readonly proxyPathAttr = computed(() => {
    const path = this.project()?.proxyPath ?? this.proxyPath();
    return proxyPathAttr(path) ?? null;
  });

  private readonly elementRef = viewChild<ElementRef<ZitadelLogoutElement>>("el");

  /**
   * The underlying `<zitadel-logout>` custom element, or `null` before the view is
   * initialized.
   *
   * Use it for what the inputs do not cover, such as calling a method on the element or attaching
   * an extra listener. It is `null` until Angular has rendered the template.
   */
  get element(): ZitadelLogoutElement | null {
    return this.elementRef()?.nativeElement ?? null;
  }

  /**
   * Hands a `zitadel-signout` DOM event's detail to {@link ZitadelLogout.onSignout}. The widget does not wait
   * for what the callback returns.
   *
   * The host listener calls it, so you do not. It is public only because Angular host bindings read it.
   *
   * @param event - The DOM event; anything that is not a `CustomEvent` is ignored.
   */
  forwardSignout(event: Event): void {
    withDetail(event, this.onSignout());
  }

  /**
   * Hands a `zitadel-session-error` DOM event's detail to {@link ZitadelLogout.onSessionError}.
   *
   * The host listener calls it, so you do not. It is public only because Angular host bindings read it.
   *
   * @param event - The DOM event; anything that is not a `CustomEvent` is ignored.
   */
  forwardSessionError(event: Event): void {
    withDetail(event, this.onSessionError());
  }
}
