import type { ZitadelProject } from "@zitadel/sdk-core/config";
import { proxyPathAttr } from "@zitadel/sdk-core/types";
import type { ZitadelLogin as ZitadelLoginElement } from "@zitadel/components";
import type {
  ZitadelFlowPurpose,
  ZitadelFlowCompleteDetail,
  ZitadelFlowRedirectDetail,
  ZitadelFlowErrorDetail,
  ZitadelFlowInputDetail,
  ZitadelFlowStepDetail,
  ZitadelLoginHandlers,
} from "@zitadel/sdk-core/types";

import { standardAttributes, widgetTags, withDetail } from "@zitadel/sdk-core/types";
import { defineComponent, h, type PropType, ref, toRaw } from "vue";
// Registers <zitadel-login> / <zitadel-logout> with the browser. Imported at
// module load (before render) so the element is upgraded by the time Vue
// patches it — which means Vue binds `project` as a DOM *property* (not a
// stringified attribute).
import "@zitadel/components";

import type { WithZitadelWidgetAttributes } from "../types.js";
import { widgetHandlers } from "./events";
import { forceAttr } from "./forceAttr";

/**
 * The component that {@link ZitadelLogin} is typed from, before the standard HTML attributes are added to
 * its props.
 *
 * Import {@link ZitadelLogin} instead, which has the same runtime value and the complete props type.
 */
const Base = defineComponent({
  name: "ZitadelLogin",
  // The element takes only the standard attributes (see below), never the rest of `attrs`.
  inheritAttrs: false,
  props: {
    /**
     * The project handle that the widget signs users in to.
     *
     * Pass the value that {@link configureZitadel} returns. The component binds it as a DOM
     * property, raw and not as Vue's reactive proxy, because the widget compares it by identity.
     * It also writes the handle's fields as the `project-id`, `proxy-path`, `url` and
     * `publishable-key` attributes, so server-rendered markup carries them before hydration. The
     * publishable key is browser-safe by design. It wins over
     * {@link ZitadelLoginProps.projectId} and {@link ZitadelLoginProps.proxyPath}.
     *
     * @example
     * ```html
     * <ZitadelLogin :project="project" />
     * ```
     */
    project: { type: Object as PropType<ZitadelProject>, default: undefined },
    /**
     * The project id that the widget signs users in to.
     *
     * Use it only in an app that registers no project. A project handle, or a project registered by `zitadel()` or `configureZitadel()`, takes precedence.
     * The component writes it as the `project-id` attribute, so it reaches server-rendered markup.
     *
     * @example
     * ```html
     * <ZitadelLogin project-id="296547382910273" />
     * ```
     */
    projectId: { type: String, default: undefined },
    /**
     * The same-origin proxy path that the widget calls.
     *
     * Use it only in an app that registers no project. A project handle, or a project registered by `zitadel()` or `configureZitadel()`, takes precedence.
     * The component writes it as the `proxy-path` attribute, so it reaches server-rendered markup.
     * The host or dev server of the app must serve the path.
     *
     * @defaultValue "/__nextgen"
     */
    proxyPath: { type: String, default: undefined },
    /**
     * The purpose of the flow. The older name of {@link ZitadelLoginProps.flowPurpose}: both set
     * the same thing, and {@link ZitadelLoginProps.flowPurpose} wins when both are set. A purpose
     * that is set, `login` included, wins over the page's `flow_purpose` query parameter.
     *
     * Use `"login"` for a sign-in page and the other purposes for registration or recovery pages.
     * The flow starts when the widget mounts, so changing the value later does not restart it.
     *
     * @defaultValue unset, which starts a `login` flow unless the page's `flow_purpose` says otherwise
     */
    purpose: {
      type: String as PropType<ZitadelFlowPurpose>,
      default: undefined,
    },
    /**
     * The address to navigate to after a completed sign-in.
     *
     * A same-origin `next` query parameter on the page wins over it unless
     * {@link ZitadelLoginProps.forcePostSignInUrl} is set. That keeps a user on the route that sent them to
     * the sign-in page. Only a path on the origin of the page is followed. A full URL, a scheme, a
     * protocol-relative address or a path with control characters is refused and the widget falls
     * back to this value. Unset, the widget uses its own default.
     *
     * @example
     * ```html
     * <ZitadelLogin :project="project" post-sign-in-url="/dashboard" />
     * ```
     */
    postSignInUrl: { type: String, default: undefined },
    /**
     * Whether to navigate to {@link ZitadelLoginProps.postSignInUrl} even when the `next` query parameter names a
     * path.
     *
     * Set it on a page that uses `next` for something of its own, or whose router is mounted under
     * a prefix that the plain `next` path lacks. Unset, the `next` parameter wins.
     *
     * @defaultValue false
     */
    forcePostSignInUrl: { type: Boolean, default: undefined },
    /**
     * The id of an existing flow to resume instead of starting a new one.
     *
     * Use it when the server rendered or created the flow and the widget must continue it. Unset,
     * `null` or `""` falls back to the `flow` query parameter, so clearing the prop behaves like
     * never setting it. An id that no longer resolves starts a new flow.
     */
    resumeFlowId: { type: String as PropType<string | null>, default: undefined },
    /**
     * The copy overrides that the widget merges over its built-in dictionaries.
     *
     * The keys are primary language subtags and the values map message keys to text. The component
     * hands the widget the raw object and not Vue's reactive proxy, and binds it as a DOM property.
     * Pass {@link businessLocales} for the business copy overlay.
     *
     * @example
     * ```html
     * <ZitadelLogin :project="project" :locales="{ en: { 'identifier.title': 'Welcome back' } }" />
     * ```
     */
    locales: {
      type: Object as PropType<Record<string, Partial<Record<string, string>>>>,
      default: undefined,
    },
    /**
     * The BCP-47 language tag that overrides the language of the widget.
     *
     * Unset, the widget uses the browser language.
     * The component binds it as an attribute, so an unset prop removes the attribute and the
     * element keeps its own default. Vue would assign an unset property to a custom element as an
     * empty string, which the element cannot tell from an intended empty string.
     *
     * @example "de"
     */
    lang: { type: String, default: undefined },
    /**
     * The name of the flow definition to run.
     *
     * Unset, the widget runs the default flow of the project for the
     * {@link ZitadelLoginProps.purpose}.
     */
    flowName: { type: String, default: undefined },
    /**
     * The screen to open, such as `"register"` for the sign-up screen.
     *
     * It sets the same thing as {@link ZitadelLoginProps.purpose}, and wins over it when both are
     * set. When unset, and `purpose` is unset or `login`, the `flow_purpose` query parameter of the
     * page is used, which `signIn()`, the server `ensureAuthenticated()` and the `signedIn()`
     * guards set; a value of that parameter that is not a known purpose is ignored. A value set
     * here is sent as it is, without a check, and the server refuses a purpose that it does not
     * know.
     *
     * @defaultValue unset, so {@link ZitadelLoginProps.purpose} applies
     * @example "register"
     */
    flowPurpose: {
      type: String as PropType<ZitadelFlowPurpose>,
      default: undefined,
    },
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
    accountName: { type: String, default: undefined },
    /**
     * The team to scope the sign-in to.
     *
     * It must have at most 128 characters and no control or bidirectional control character. When unset, the `team_id` query
     * parameter of the page is used. A value that is not acceptable is ignored with a warning.
     *
     * @example "team-1"
     */
    teamId: { type: String, default: undefined },
    /**
     * The layout of the widget: `"widget"` or `"page"`.
     *
     * The `"widget"` layout is sized by its content and paints no page chrome. The `"page"` layout
     * claims the viewport and paints the surface background, for a dedicated sign-in route.
     * The component binds it as an attribute, so an unset prop removes the attribute and the
     * element keeps its own default. Vue would assign an unset property to a custom element as an
     * empty string, which the element cannot tell from an intended empty string.
     * On the server it is written as a plain attribute.
     *
     * @defaultValue "widget"
     */
    variant: { type: String as PropType<"widget" | "page">, default: undefined },
    /**
     * The color mode of the widget: `"light"`, `"dark"` or `"auto"`.
     *
     * The value `"auto"` follows `prefers-color-scheme`. Unset, the widget follows the branding
     * theme of the tenant and then the default of the {@link ZitadelLoginProps.variant}. The
     * component binds it as an attribute, so an unset prop keeps the default of the element and
     * is not turned into an empty string.
     */
    theme: { type: String as PropType<"light" | "dark" | "auto">, default: undefined },
    /**
     * Whether to hide the heading block of the widget visually while keeping it in the accessibility
     * tree.
     *
     * Set it on a page that already carries its own heading. The component writes it as the
     * `suppress-header` attribute, present when `true` and absent otherwise, so server-rendered
     * markup carries it and an unset prop is the same as `false`.
     *
     * @defaultValue false
     */
    suppressHeader: { type: Boolean, default: undefined },
    /**
     * Whether to hide the show and hide button on password fields.
     *
     * The component writes it as the `suppress-password-toggle` attribute, present when `true` and
     * absent otherwise, so server-rendered markup carries it and an unset prop is the same as
     * `false`.
     *
     * @defaultValue false
     */
    suppressPasswordToggle: { type: Boolean, default: undefined },
    /**
     * The callback that runs with the {@link ZitadelFlowStepDetail} each time the flow enters a
     * step, the first one included.
     *
     * A template binds it as the listener `@flow-step="onStep"`, which Vue hands the component as
     * this prop. The widget does not wait for what the callback returns, because this event's
     * detail carries no `waitUntil`.
     *
     * @example
     * ```html
     * <ZitadelLogin :project="project" @flow-step="onStep" />
     * ```
     */
    onFlowStep: {
      type: Function as PropType<ZitadelLoginHandlers["onFlowStep"]>,
      default: undefined,
    },
    /**
     * The callback that runs with the {@link ZitadelFlowInputDetail} when the user changes a field.
     *
     * It runs for every field of a step, the password field included, where the value is the
     * plain-text password, so never log or persist it. The widget still owns the form: the callback
     * cannot change or cancel the edit, and the widget does not wait for what it returns.
     *
     * @example
     * ```html
     * <ZitadelLogin :project="project" @flow-input="onInput" />
     * ```
     */
    onFlowInput: {
      type: Function as PropType<ZitadelLoginHandlers["onFlowInput"]>,
      default: undefined,
    },
    /**
     * The callback that runs with the {@link ZitadelFlowCompleteDetail} when the flow succeeds.
     *
     * The component registers whatever the callback returns on the detail's `waitUntil`, so an
     * `async` callback finishes, for at most two seconds, before the widget navigates to
     * {@link ZitadelLoginProps.postSignInUrl}. Work the callback starts after it returns still
     * needs `waitUntil` by hand.
     *
     * @example
     * ```html
     * <ZitadelLogin :project="project" @flowComplete="adoptSession" />
     * ```
     */
    onFlowComplete: {
      type: Function as PropType<ZitadelLoginHandlers["onFlowComplete"]>,
      default: undefined,
    },
    /**
     * The callback that runs with the {@link ZitadelFlowRedirectDetail} when the widget is about to
     * hand the browser to an identity provider.
     *
     * Nobody is signed in yet at this point. The component registers whatever the callback returns
     * on the detail's `waitUntil`, so an `async` callback delays the navigation, for at most two
     * seconds.
     *
     * @example
     * ```html
     * <ZitadelLogin :project="project" @flow-redirect="onRedirect" />
     * ```
     */
    onFlowRedirect: {
      type: Function as PropType<ZitadelLoginHandlers["onFlowRedirect"]>,
      default: undefined,
    },
    /**
     * The callback that runs with the {@link ZitadelFlowErrorDetail} when the flow fails.
     *
     * Use it to log the failure or to show your own message beside the widget. The widget does not
     * wait for what the callback returns, because this event's detail carries no `waitUntil`.
     *
     * @example
     * ```html
     * <ZitadelLogin :project="project" @flow-error="console.error" />
     * ```
     */
    onFlowError: {
      type: Function as PropType<ZitadelLoginHandlers["onFlowError"]>,
      default: undefined,
    },
  },
  setup(props, { attrs, expose }) {
    // Template ref to the rendered Lit element. Exposed so a consumer's
    // component `ref` (which resolves to this instance) can reach the DOM node.
    const element = ref<ZitadelLoginElement | null>(null);
    expose({ element });
    // Resolves each callback, so a `.once` template listener still reaches its handler.
    const handlerFor = widgetHandlers(attrs);

    return () => {
      // The standard HTML attributes are the only extra props the element takes.
      const attributes = standardAttributes(attrs);
      const attr = forceAttr();
      return h(widgetTags.login, {
        ...attributes,
        ref: element,
        // Hand the Lit element the raw SDK handle, not Vue's reactive proxy:
        // the widget does identity checks on it (and `render` from test-utils
        // would otherwise pass a wrapped clone).
        project: toRaw(props.project),
        // Kebab-case attributes are what the element reads at upgrade, and the
        // only form a server-rendered page carries (the camelCase keys below
        // render as `projectid=`-style names the element never reads). The
        // handle's fields are mirrored, and win over the discrete props as they
        // do in the widget's `resolveApi`, so a page that passes only `project`
        // is configured before hydration and both channels agree.
        "project-id": props.project?.projectId ?? props.projectId,
        "proxy-path": proxyPathAttr(props.project?.proxyPath ?? props.proxyPath),
        url: props.project?.url,
        "publishable-key": props.project?.publishableKey,
        projectId: props.project?.projectId ?? props.projectId,
        proxyPath: proxyPathAttr(props.project?.proxyPath ?? props.proxyPath),
        purpose: props.purpose,
        "post-sign-in-url": props.postSignInUrl || undefined,
        "force-post-sign-in-url": props.forcePostSignInUrl ? "" : undefined,
        "resume-flow-id": props.resumeFlowId || undefined,
        // Same raw-unwrap rationale as `project`: hand the widget the plain
        // dictionaries, not Vue's reactive proxy.
        locales: props.locales === undefined ? undefined : toRaw(props.locales),
        "flow-name": props.flowName,
        "flow-purpose": props.flowPurpose,
        "account-name": props.accountName,
        "team-id": props.teamId,
        // A string prop with a default is bound as an attribute (the "^" prefix on
        // the client, see `forceAttr`): Vue assigns an unset property as "", which
        // the element cannot tell from an intended empty string, while an unset
        // attribute is simply removed.
        [`${attr}lang`]: props.lang,
        [`${attr}variant`]: props.variant,
        [`${attr}theme`]: props.theme,
        "suppress-header": props.suppressHeader ? "" : undefined,
        "suppress-password-toggle": props.suppressPasswordToggle ? "" : undefined,
        // The callbacks are props, not an `emits` list: `withDetail` hands the
        // detail to the callback and registers what it returns on the detail's
        // `waitUntil`, which an `emit` cannot do because it drops the handler's
        // return value.
        onZitadelFlowStep: (event: Event) =>
          withDetail(event, handlerFor("onFlowStep", props.onFlowStep)),
        onZitadelFlowInput: (event: Event) =>
          withDetail(event, handlerFor("onFlowInput", props.onFlowInput)),
        onZitadelFlowComplete: (event: Event) =>
          withDetail(event, handlerFor("onFlowComplete", props.onFlowComplete)),
        onZitadelFlowRedirect: (event: Event) =>
          withDetail(event, handlerFor("onFlowRedirect", props.onFlowRedirect)),
        onZitadelFlowError: (event: Event) =>
          withDetail(event, handlerFor("onFlowError", props.onFlowError)),
      });
    };
  },
});

/**
 * Renders the sign-in widget, the `<zitadel-login>` web component, inside a Vue template.
 *
 * Use it on the sign-in route of a client-side app or inside a dialog. The component is a render
 * function that creates the element by its string tag, so Vue never tries to resolve
 * `zitadel-login` as a Vue component and no `compilerOptions.isCustomElement` setting is needed.
 *
 * Pass the project handle from {@link configureZitadel} as `project`, or the discrete `project-id`
 * and `proxy-path` props. The handle wins when both are present. The component accepts the
 * standard HTML attributes as described by {@link ZitadelLoginProps} and passes only those to the
 * element.
 *
 * The widget's events reach the app as the callbacks `onFlowStep`, `onFlowInput`,
 * `onFlowComplete`, `onFlowRedirect` and `onFlowError`, each with the `detail` of the matching
 * `zitadel-*` event: a {@link ZitadelFlowStepDetail} when the flow enters a step, a
 * {@link ZitadelFlowInputDetail} when the user changes a field, a
 * {@link ZitadelFlowCompleteDetail} when the flow succeeds, a {@link ZitadelFlowRedirectDetail}
 * when the widget is about to navigate away, and a {@link ZitadelFlowErrorDetail} when the flow
 * fails. A template writes them as listeners, `@flow-error="onError"`, which Vue hands the
 * component as the `onFlowError` prop; a render function passes the `onFlowError` prop itself.
 *
 * A callback may return a promise. The component registers it on the `waitUntil` of the event
 * detail, so the widget waits for it, for at most two seconds, before it navigates. Only
 * `zitadel-flow-complete` and `zitadel-flow-redirect` carry `waitUntil`; the other
 * events, `zitadel-signout` included, carry none, so nothing waits for them.
 *
 * On the server, and on edge runtimes where the element is not defined, the component renders the
 * tag with its `project-id` and `proxy-path` attributes and nothing inside. The flow itself renders
 * only in the browser, after hydration. A string prop that is left unset is bound as an attribute
 * on the client and removed, so the element keeps its own default. The kebab-case attributes are
 * the only form the widget reads when it upgrades before Vue hydrates, which is why they are
 * written in addition to the properties. Importing the package loads the element definitions in the
 * browser, so the element is upgraded before Vue patches it and the `project` handle is bound as a
 * property and not as a stringified attribute.
 *
 * A Vue `ref` on this component resolves to the component instance and not to the inner element.
 * The rendered element is exposed as `element`, a `Ref` whose value is the `ZitadelLogin` element
 * from `@zitadel/components`, or `null` before mount.
 *
 * @example
 * ```html
 * <script setup lang="ts">
 * import { ZitadelLogin, configureZitadel } from "@zitadel/sdk-vue";
 *
 * const project = configureZitadel({ projectId: "296547382910273" });
 * </script>
 *
 * <template>
 *   <ZitadelLogin :project="project" post-sign-in-url="/dashboard" @flow-error="console.error" />
 * </template>
 * ```
 */
const ZitadelLogin: WithZitadelWidgetAttributes<typeof Base> = Base;

export default ZitadelLogin;
