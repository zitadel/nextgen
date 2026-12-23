import type { ElementRef } from "@angular/core";
import type { ZitadelLogin as ZitadelLoginElement } from "@zitadel/components";
import type { ZitadelSignInPurpose, ZitadelLoginHandlers } from "@zitadel/sdk-core/types";
import { withDetail } from "@zitadel/sdk-core/types";

import { Component, computed, CUSTOM_ELEMENTS_SCHEMA, input, viewChild } from "@angular/core";

import type { ZitadelProject } from "@zitadel/sdk-core/config";
import { proxyPathAttr } from "@zitadel/sdk-core/types";

// Registers <zitadel-login> / <zitadel-logout> with the browser.
import "@zitadel/components";

/**
 * Renders the Zitadel sign-in and sign-up inside an Angular template.
 *
 * The component wraps the `<zitadel-login>` widget so that you bind inputs and outputs the Angular
 * way instead of driving a custom element by hand. It has the selector `zitadel-auth-login`, not
 * the element name, and renders the real element in its template under `CUSTOM_ELEMENTS_SCHEMA`.
 * Use it on the page that signs a user in. To show who is signed in or to sign out, use {@link
 * ZitadelSession} or {@link ZitadelLogout}.
 *
 * The {@link ZitadelLogin.project | project} handle is bound as a DOM property. The discrete
 * project id and same-origin proxy path are bound as properties too, and again as the `project-id`
 * and `proxy-path` attributes, so a server-rendered page carries them before hydration. The handle
 * wins over the discrete inputs, as it does inside the widget. Callbacks, `solveCaptcha` and
 * `locales` are properties and are not part of server markup. The boolean options are boolean
 * attributes, present when `true` and absent otherwise, so server markup carries them. The
 * `purpose`, `steps`, `first`, `variant`, `theme` and `lang` inputs and the publishable key of the
 * handle are attributes too. The widget fires `zitadel-*` events, and the component hands each
 * detail to the callback inputs {@link ZitadelLogin.onLoginStep},
 * {@link ZitadelLogin.onLoginInput}, {@link ZitadelLogin.onLoginComplete},
 * {@link ZitadelLogin.onLoginRedirect} and {@link ZitadelLogin.onLoginError}, so a template binds
 * `[onLoginComplete]="onComplete"` and not an output.
 *
 * The callbacks are inputs, not outputs, because an output drops whatever its subscribers return.
 *
 * A callback may return a promise. The component registers it on the `waitUntil` of the event
 * detail, so the widget waits for it, for at most two seconds, before it navigates. Only
 * `zitadel-login-complete` and `zitadel-login-redirect` carry `waitUntil`; the other
 * events, `zitadel-signout` included, carry none, so nothing waits for them.
 *
 * The standard HTML attributes (`class`, `style`, `id`, `data-*` and `aria-*`) belong to the
 * `zitadel-auth-login` host element, not to the widget inside it, so a host `id` or `class` lands on the host and
 * not on the `zitadel-login` element.
 *
 * The widget is defined only in a browser. On the server the tag renders as an unknown element
 * until the browser upgrades it, so mount the component on the client after hydration. A widget
 * that starts before its configuration arrives shows an error instead of the login.
 *
 * Every input, the callbacks included, is a signal input declared with `input()`, so the component
 * needs Angular 19 or later. Templates bind them as they bind any input. The inputs are exactly
 * the keys of {@link ZitadelLoginProps}.
 *
 * The underlying custom element is reachable through {@link ZitadelLogin.element}, the
 * Angular counterpart of a React ref.
 *
 * @example
 * ```html
 * <zitadel-auth-login
 *   [project]="project"
 *   postSignInUrl="/"
 *   [onLoginComplete]="onComplete"
 * />
 * ```
 *
 * @see {@link configureZitadel}
 */
@Component({
  selector: "zitadel-auth-login",
  standalone: true,
  schemas: [CUSTOM_ELEMENTS_SCHEMA],
  host: {
    "(zitadel-login-step)": "forwardLoginStep($event)",
    "(zitadel-login-input)": "forwardLoginInput($event)",
    "(zitadel-login-complete)": "forwardLoginComplete($event)",
    "(zitadel-login-redirect)": "forwardLoginRedirect($event)",
    "(zitadel-login-error)": "forwardLoginError($event)",
  },
  template: `<zitadel-login
    #el
    [project]="project()"
    [projectId]="project()?.projectId ?? projectId()"
    [proxyPath]="proxyPathAttr() ?? undefined"
    [attr.project-id]="project()?.projectId ?? projectId() ?? null"
    [attr.proxy-path]="proxyPathAttr()"
    [attr.url]="project()?.url ?? null"
    [attr.publishable-key]="project()?.publishableKey ?? null"
    [locales]="locales()"
    [attr.lang]="lang() ?? null"
    [attr.purpose]="purpose()"
    [attr.steps]="steps() ?? null"
    [attr.first]="first() ?? null"
    [attr.offer-passkey]="offerPasskey() ? '' : null"
    [solveCaptcha]="solveCaptcha()"
    [attr.account-name]="accountName()"
    [attr.user-schema]="userSchema()"
    [attr.post-sign-in-url]="postSignInUrl() || null"
    [attr.force-post-sign-in-url]="forcePostSignInUrl() ? '' : null"
    [attr.resume-attempt-id]="resumeAttemptId() || null"
    [attr.variant]="variant() ?? null"
    [attr.theme]="theme() ?? null"
    [attr.suppress-header]="suppressHeader() ? '' : null"
    [attr.suppress-password-toggle]="suppressPasswordToggle() ? '' : null"
  ></zitadel-login>`,
})
export class ZitadelLogin {
  /**
   * The project handle that tells the widget which project to talk to.
   *
   * Create it once with {@link configureZitadel} and pass it here. When set, it wins over {@link
   * ZitadelLogin.projectId} and {@link ZitadelLogin.proxyPath}, as it does inside
   * the widget. It is bound as a DOM property, and its project id, proxy path and `url` are also
   * written as the `project-id`, `proxy-path` and `url` attributes, so server-rendered markup
   * carries them before hydration. Unset, the widget falls back to the globally registered project,
   * and then to the `projectId` attribute.
   *
   * @example
   * ```html
   * <zitadel-auth-login [project]="project" />
   * ```
   */
  readonly project = input<ZitadelProject>();
  /**
   * The id of the project the widget works with.
   *
   * Use it when you do not have a project handle. It is read only when {@link
   * ZitadelLogin.project} is unset, and it is written as the `project-id` attribute so it
   * survives server rendering. It is read only when no project is registered.
   *
   * @example
   * ```html
   * <zitadel-auth-login projectId="123456789" />
   * ```
   */
  readonly projectId = input<string>();
  /**
   * The same-origin proxy path the widget calls instead of the Zitadel API directly.
   *
   * The widget requests `${proxyPath}/...` on your app's own origin, so the browser never calls
   * Zitadel across origins and no credentials leave your origin. It is read only when {@link
   * ZitadelLogin.project} is unset, and it is written as the `proxy-path` attribute. Your
   * hosting platform must route this path to Zitadel.
   *
   * @defaultValue "/__nextgen"
   *
   * @example
   * ```html
   * <zitadel-auth-login proxyPath="/auth-proxy" />
   * ```
   */
  readonly proxyPath = input<string>();
  /**
   * The screen to open: `"login"` to sign in, `"register"` to create an account.
   *
   * When unset, the `purpose` query parameter of the page is used, which `signIn()`, the server
   * `ensureAuthenticated()` and the `signedIn()` guards set. A purpose that is set, `login`
   * included, wins over the parameter. The sign-up screen opens only where the project's sign-up
   * policy lets people create an account. It is written as the `purpose` attribute.
   *
   * @defaultValue unset, which opens the sign-in screen unless the page's `purpose` says otherwise
   *
   * @example
   * ```html
   * <zitadel-auth-login purpose="register" />
   * ```
   */
  readonly purpose = input<ZitadelSignInPurpose | undefined>(undefined);
  /**
   * How many screens a login name and a password take.
   *
   * `"two"` asks for the login name first and for the password on the next screen, `"one"` for both
   * at once. It changes the look only: what a person has to prove is the project's setting. It is
   * written as the `steps` attribute.
   *
   * @defaultValue "two"
   *
   * @example
   * ```html
   * <zitadel-auth-login steps="one" />
   * ```
   */
  readonly steps = input<"one" | "two">();
  /**
   * The way to sign in that is offered first where the project allows both.
   *
   * `"passkey"` opens with the passkey button and keeps the password behind a link. It changes the
   * look only: which ways there are is set in the project's user schema. It is written as the
   * `first` attribute.
   *
   * @defaultValue "password"
   *
   * @example
   * ```html
   * <zitadel-auth-login first="passkey" />
   * ```
   */
  readonly first = input<"password" | "passkey">();
  /**
   * Whether people who signed in with a password and have no passkey yet are asked to add one.
   *
   * They can skip it, and are asked again the next time. It is written as the `offer-passkey`
   * attribute, present when `true` and absent otherwise.
   *
   * @defaultValue false
   *
   * @example
   * ```html
   * <zitadel-auth-login [offerPasskey]="true" />
   * ```
   */
  readonly offerPasskey = input<boolean>();
  /**
   * The function that gets the token of the captcha for a sign-up, where the project uses a captcha
   * of its own, such as Cloudflare Turnstile.
   *
   * Show its widget in your page and resolve with the token it gives. Leave it unset with Zitadel's
   * own captcha, which needs no widget. It is a property, so it is not part of server markup.
   *
   * @example
   * ```html
   * <zitadel-auth-login [solveCaptcha]="turnstileToken" />
   * ```
   */
  readonly solveCaptcha = input<() => Promise<string>>();
  /**
   * The account name to pre-fill in the sign-in field, such as an email address.
   *
   * It must have at most 254 characters and no control or bidirectional control character. The widget never submits it for
   * the user and never looks it up, and the login hint of an authorization request takes its place.
   * When unset, the `account_name` query parameter of the page is used. It is visible in the URL
   * and in logs, and carries no secret. A value that is not acceptable is ignored with a warning.
   *
   * @example "ada@example.com"
   */
  readonly accountName = input<string>();
  /**
   * The user schema that a new account gets, by the name of its file in `.zitadel/schemas`.
   *
   * Leave it unset in a project with one user schema. A project with several has to name one before
   * anybody can sign up here. It is written as the `user-schema` attribute.
   *
   * @example "customer"
   */
  readonly userSchema = input<string>();
  /**
   * The URL the widget navigates to after a completed sign-in.
   *
   * When the page's `next` query parameter names a path on the same origin, as the server SDKs'
   * middleware sets it for a signed-out visit to a protected route, the widget returns there
   * instead, unless {@link ZitadelLogin.forcePostSignInUrl} is set. A `next` value is
   * followed only when it is a path on the page's own origin. A full URL, a protocol-relative
   * `//host` value, or one with a backslash or control character is refused and the widget falls
   * back to this URL, so the parameter cannot turn the login page into an open redirect. A sign-in
   * through an identity provider keeps `next`. Unset leaves navigation to your {@link
   * ZitadelLogin.onLoginComplete} callback. It is written as the `post-sign-in-url` attribute.
   *
   * @example
   * ```html
   * <zitadel-auth-login postSignInUrl="/dashboard" />
   * ```
   */
  readonly postSignInUrl = input<string>();
  /**
   * Whether the widget always navigates to {@link ZitadelLogin.postSignInUrl}, even when
   * the page's `next` query parameter names a path.
   *
   * Set it on a page that uses `next` for something of its own. It is written as the
   * `force-post-sign-in-url` attribute, present when `true` and absent otherwise, so server-rendered
   * markup carries it.
   *
   * @defaultValue false
   *
   * @example
   * ```html
   * <zitadel-auth-login postSignInUrl="/home" [forcePostSignInUrl]="true" />
   * ```
   */
  readonly forcePostSignInUrl = input<boolean>();
  /**
   * The id of a sign-in to resume instead of starting a new one.
   *
   * Unset, `null` or `""` falls back to the `sign_in` query parameter of the page, which an identity
   * provider's callback sends the browser back with. A sign-in that is over starts a new one
   * instead. It is written as the `resume-attempt-id` attribute, so a server-rendered page resumes
   * the same sign-in.
   *
   * @example
   * ```html
   * <zitadel-auth-login [resumeAttemptId]="attemptId" />
   * ```
   */
  readonly resumeAttemptId = input<string | null>();
  /**
   * Copy overrides merged over the built-in dictionaries, keyed by primary language subtag.
   *
   * Use it to change a label, or to supply the business copy overlay `businessLocales` that this
   * package re-exports. It is bound as a DOM property, so it is not part of server markup and the
   * widget shows the built-in copy until the browser upgrades it. Unset keeps the built-in copy.
   *
   * @example
   * ```ts
   * locales = { en: { "identifier.title": "Welcome back" } };
   * ```
   */
  readonly locales = input<Record<string, Partial<Record<string, string>>>>();
  /**
   * The BCP 47 language the widget renders in.
   *
   * Unset omits the `lang` attribute, so the widget uses the browser language. It is written as an
   * attribute, so server-rendered markup carries it.
   *
   * @example
   * ```html
   * <zitadel-auth-login lang="de" />
   * ```
   */
  readonly lang = input<string>();
  /**
   * The surface variant of the widget.
   *
   * `"widget"` is content-sized and paints no page chrome, so it fits inside your own layout.
   * `"page"` claims the viewport, paints the surface background and loads the brand font, so it
   * suits a page that holds nothing else. Unset omits the `variant` attribute and the widget uses
   * its default.
   *
   * @defaultValue "widget"
   *
   * @example
   * ```html
   * <zitadel-auth-login variant="page" />
   * ```
   */
  readonly variant = input<"widget" | "page">();
  /**
   * The colour mode of the widget.
   *
   * Use `"auto"` to follow the operating system through `prefers-color-scheme`, or `"light"` or
   * `"dark"` to pin one mode. Unset omits the `theme` attribute, so the widget follows the
   * tenant's branding theme and then the variant default, which is `"dark"` for the `"page"`
   * variant and `"auto"` for the `"widget"` variant.
   *
   * @example
   * ```html
   * <zitadel-auth-login theme="dark" />
   * ```
   */
  readonly theme = input<"light" | "dark" | "auto">();
  /**
   * Whether the widget hides its own heading block.
   *
   * The heading stays in the accessibility tree and is only hidden visually, so use it on a page
   * that already carries its own heading. It is written as the `suppress-header` attribute,
   * present when `true` and absent otherwise. Unset is the same as `false` and keeps the heading
   * visible.
   *
   * @defaultValue false
   *
   * @example
   * ```html
   * <zitadel-auth-login [suppressHeader]="true" />
   * ```
   */
  readonly suppressHeader = input<boolean>();
  /**
   * Whether the widget hides the show and hide button on password fields.
   *
   * The widget shows the button by default, and it sits in the tab order right after the field. The
   * option is named negatively because a boolean attribute can only switch something on. It is
   * written as the `suppress-password-toggle` attribute, present when `true` and absent otherwise. The
   * setting belongs to the embedding page and is not stored with the tenant's branding. Unset keeps
   * the button.
   *
   * @defaultValue false
   *
   * @example
   * ```html
   * <zitadel-auth-login [suppressPasswordToggle]="true" />
   * ```
   */
  readonly suppressPasswordToggle = input<boolean>();
  /**
   * The callback the component runs with the `zitadel-login-step` detail each time the widget shows
   * a step, the first one included.
   *
   * Use it to track progress through a sign-in, for analytics or a step indicator. It is an input
   * and not an output, so bind the function itself and not a call: `[onLoginStep]="onStep"`. The
   * widget does not wait for what the callback returns, because the detail of this event carries no
   * `waitUntil`.
   *
   * @example
   * ```html
   * <zitadel-auth-login [onLoginStep]="onStep" />
   * ```
   */
  readonly onLoginStep = input<ZitadelLoginHandlers["onLoginStep"]>();
  /**
   * The callback the component runs with the `zitadel-login-input` detail when the visitor edits a
   * field.
   *
   * The detail carries the field name and its new value exactly as typed. It runs for every field
   * of a step, including the password field, where the value is the plain-text password, so never
   * log or store it. The widget still owns the form: the callback cannot change or cancel the edit,
   * and the widget does not wait for what it returns.
   *
   * @example
   * ```html
   * <zitadel-auth-login [onLoginInput]="onInput" />
   * ```
   */
  readonly onLoginInput = input<ZitadelLoginHandlers["onLoginInput"]>();
  /**
   * The callback the component runs with the `zitadel-login-complete` detail when the sign-in
   * succeeds.
   *
   * Use it to start your own session or to navigate. The component registers whatever the callback
   * returns on the detail's `waitUntil`, so an `async` callback finishes, for at most two seconds,
   * before the widget navigates to {@link ZitadelLogin.postSignInUrl}. Extra work that the
   * callback starts later still needs `waitUntil` by hand.
   *
   * @example
   * ```html
   * <zitadel-auth-login [onLoginComplete]="onComplete" />
   * ```
   */
  readonly onLoginComplete = input<ZitadelLoginHandlers["onLoginComplete"]>();

  /**
   * The callback the component runs with the `zitadel-login-redirect` detail when the widget hands
   * the browser to an identity provider.
   *
   * Nobody is signed in yet at this point. The component registers whatever the callback returns on
   * the detail's `waitUntil`, so an `async` callback delays the navigation, for at most two
   * seconds.
   *
   * @example
   * ```html
   * <zitadel-auth-login [onLoginRedirect]="onRedirect" />
   * ```
   */
  readonly onLoginRedirect = input<ZitadelLoginHandlers["onLoginRedirect"]>();
  /**
   * The callback the component runs with the `zitadel-login-error` detail when the sign-in fails.
   *
   * Use it to log failures or to show your own message next to the widget. The widget does not wait
   * for what the callback returns, because the detail of this event carries no `waitUntil`.
   *
   * @example
   * ```html
   * <zitadel-auth-login [onLoginError]="onError" />
   * ```
   */
  readonly onLoginError = input<ZitadelLoginHandlers["onLoginError"]>();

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

  private readonly elementRef = viewChild<ElementRef<ZitadelLoginElement>>("el");

  /**
   * The underlying `<zitadel-login>` custom element, or `null` before the view is initialized.
   *
   * Use it for what the inputs do not cover, such as calling a method on the element or attaching
   * an extra listener. It is `null` until Angular has rendered the template.
   */
  get element(): ZitadelLoginElement | null {
    return this.elementRef()?.nativeElement ?? null;
  }

  /**
   * Hands a `zitadel-login-step` DOM event's detail to {@link ZitadelLogin.onLoginStep}.
   *
   * The host listener calls it, so you do not. It is public only because Angular host bindings read it.
   *
   * @param event - The DOM event; anything that is not a `CustomEvent` is ignored.
   */
  forwardLoginStep(event: Event): void {
    withDetail(event, this.onLoginStep());
  }

  /**
   * Hands a `zitadel-login-input` DOM event's detail to {@link ZitadelLogin.onLoginInput}.
   *
   * The host listener calls it, so you do not. It is public only because Angular host bindings read it.
   *
   * @param event - The DOM event; anything that is not a `CustomEvent` is ignored.
   */
  forwardLoginInput(event: Event): void {
    withDetail(event, this.onLoginInput());
  }

  /**
   * Hands a `zitadel-login-complete` DOM event's detail to {@link ZitadelLogin.onLoginComplete},
   * and registers what the callback returns on the detail's `waitUntil`.
   *
   * The host listener calls it, so you do not. It is public only because Angular host bindings read it.
   *
   * @param event - The DOM event; anything that is not a `CustomEvent` is ignored.
   */
  forwardLoginComplete(event: Event): void {
    withDetail(event, this.onLoginComplete());
  }

  /**
   * Hands a `zitadel-login-redirect` DOM event's detail to {@link ZitadelLogin.onLoginRedirect},
   * and registers what the callback returns on the detail's `waitUntil`.
   *
   * The host listener calls it, so you do not. It is public only because Angular host bindings read it.
   *
   * @param event - The DOM event; anything that is not a `CustomEvent` is ignored.
   */
  forwardLoginRedirect(event: Event): void {
    withDetail(event, this.onLoginRedirect());
  }

  /**
   * Hands a `zitadel-login-error` DOM event's detail to {@link ZitadelLogin.onLoginError}.
   *
   * The host listener calls it, so you do not. It is public only because Angular host bindings read it.
   *
   * @param event - The DOM event; anything that is not a `CustomEvent` is ignored.
   */
  forwardLoginError(event: Event): void {
    withDetail(event, this.onLoginError());
  }
}
