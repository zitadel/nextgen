import type { ZitadelProject } from "@zitadel/sdk-core/config";
import type { ZitadelSession as ZitadelSessionElement } from "@zitadel/components";
import type { ZitadelSessionHandlers, ZitadelSignoutDetail } from "@zitadel/sdk-core/types";

import { standardAttributes, widgetTags, withDetail } from "@zitadel/sdk-core/types";
import { defineComponent, h, type PropType, ref, toRaw } from "vue";
import "@zitadel/components";

import type { WithZitadelWidgetAttributes } from "../types.js";
import { widgetHandlers } from "./events";
import { forceAttr, proxyPathAttr } from "./forceAttr";

/**
 * The component that {@link ZitadelSession} is typed from, before the standard HTML attributes are added to
 * its props.
 *
 * Import {@link ZitadelSession} instead, which has the same runtime value and the complete props type.
 */
const Base = defineComponent({
  name: "ZitadelSession",
  // The element takes only the standard attributes (see below), never the rest of `attrs`.
  inheritAttrs: false,
  props: {
    /**
     * The project handle that the widget signs users out of.
     *
     * Pass the value that {@link configureZitadel} returns. The component binds it as a DOM
     * property, raw and not as Vue's reactive proxy, because the widget compares it by identity.
     * It also writes the handle's fields as the `project-id`, `proxy-path`, `url` and
     * `publishable-key` attributes, so server-rendered markup carries them before hydration. The
     * publishable key is browser-safe by design. It wins over
     * {@link ZitadelSessionProps.projectId} and {@link ZitadelSessionProps.proxyPath}.
     *
     * @example
     * ```html
     * <ZitadelSession :project="project" />
     * ```
     */
    project: { type: Object as PropType<ZitadelProject>, default: undefined },
    /**
     * The project id that the widget belongs to.
     *
     * Use it only in an app that registers no project. A project handle, or a project registered by `zitadel()` or `configureZitadel()`, takes precedence.
     * The component writes it as the `project-id` attribute, so it reaches server-rendered markup.
     *
     * @example
     * ```html
     * <ZitadelSession project-id="296547382910273" />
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
     * The address to navigate to after a completed sign-out.
     *
     * Unset, the widget uses its own default navigation.
     *
     * @example
     * ```html
     * <ZitadelSession :project="project" post-sign-out-url="/" />
     * ```
     */
    postSignOutUrl: { type: String, default: undefined },
    /**
     * The BCP-47 language tag that overrides the language of the card texts.
     *
     * Unset, the widget uses the browser language.
     */
    lang: { type: String, default: undefined },
    /**
     * The copy overrides that the widget merges over its built-in dictionaries.
     *
     * The component hands the widget the raw object and not Vue's reactive proxy, and binds it as a
     * DOM property.
     *
     * @example
     * ```html
     * <ZitadelSession :project="project" :locales="{ en: { 'signed-in.logout': 'Leave' } }" />
     * ```
     */
    locales: {
      type: Object as PropType<Record<string, Partial<Record<string, string>>>>,
      default: undefined,
    },
    /**
     * The text of the heading of the card.
     *
     * Unset, the widget keeps its own text, "Signed in as". The component binds it as an
     * attribute, so an unset prop removes the attribute. Bound as a property, Vue would have
     * rendered an empty heading.
     */
    heading: { type: String, default: undefined },
    /**
     * The label of the sign-out action.
     *
     * Unset, the widget keeps its own label, "Sign out". The component binds it as an attribute,
     * so an unset prop removes the attribute.
     */
    logoutLabel: { type: String, default: undefined },
    /**
     * The layout of the widget: `"widget"` or `"page"`.
     *
     * The `"widget"` layout is sized by its content and paints no page chrome. The `"page"` layout
     * claims the viewport and paints the surface background. The component binds it as an
     * attribute, so an unset prop removes the attribute and the element keeps its default.
     *
     * @defaultValue "widget"
     */
    variant: { type: String as PropType<"widget" | "page">, default: undefined },
    /**
     * The color mode of the widget: `"light"`, `"dark"` or `"auto"`.
     *
     * The value `"auto"` follows `prefers-color-scheme`. Unset, the widget follows the default of
     * the {@link ZitadelSessionProps.variant}: `"dark"` for `"page"` and `"auto"` for `"widget"`.
     * The component binds it as an attribute, so an unset prop keeps the default of the element.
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
     * The callback that runs with the {@link ZitadelSignoutDetail} when the sign-out completes.
     *
     * A template binds it as the listener `@signout="onSignout"`, which Vue hands the component as
     * this prop. The component registers whatever the callback returns on the detail's `waitUntil`,
     * so an `async` callback finishes, for at most two seconds, before the widget navigates to
     * {@link ZitadelSessionProps.postSignOutUrl}. Work the callback starts after it returns still
     * needs `waitUntil` by hand.
     *
     * @example
     * ```html
     * <ZitadelSession :project="project" @signout="clearStore" />
     * ```
     */
    onSignout: {
      type: Function as PropType<ZitadelSessionHandlers["onSignout"]>,
      default: undefined,
    },
    /**
     * The callback that runs with the {@link ZitadelSessionErrorDetail} when loading the session or
     * signing out fails with something other than the backend's no-session answer.
     */
    onSessionError: {
      type: Function as PropType<ZitadelSessionHandlers["onSessionError"]>,
      default: undefined,
    },
  },
  setup(props, { attrs, expose, slots }) {
    const element = ref<ZitadelSessionElement | null>(null);
    expose({ element });
    // Resolves the callback, so a `.once` template listener still reaches its handler.
    const handlerFor = widgetHandlers(attrs);

    return () => {
      // The standard HTML attributes are the only extra props the element takes.
      const attributes = standardAttributes(attrs);
      const attr = forceAttr();
      return h(
        widgetTags.session,
        {
          ...attributes,
          ref: element,
          // Hand the Lit element the raw SDK handle, not Vue's reactive proxy.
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
          "post-sign-out-url": props.postSignOutUrl || undefined,
          [`${attr}lang`]: props.lang,
          locales: props.locales === undefined ? undefined : toRaw(props.locales),
          // A string prop with a default is bound as an attribute (the "^" prefix on
          // the client, see `forceAttr`): Vue assigns an unset property as "", which
          // the element cannot tell from an intended empty string, while an unset
          // attribute is simply removed.
          [`${attr}heading`]: props.heading,
          [`${attr}logout-label`]: props.logoutLabel,
          [`${attr}variant`]: props.variant,
          [`${attr}theme`]: props.theme,
          "suppress-header": props.suppressHeader ? "" : undefined,
          // The callback is a prop, not an `emits` list: `withDetail` hands the
          // detail to the callback and registers what it returns on the detail's
          // `waitUntil`, which an `emit` cannot do because it drops the handler's
          // return value.
          onZitadelSignout: (event: Event) =>
            withDetail(event, handlerFor("onSignout", props.onSignout)),
          onZitadelSessionError: (event: Event) =>
            withDetail(event, handlerFor("onSessionError", props.onSessionError)),
        },
        slots.default?.(),
      );
    };
  },
});

/**
 * Renders the "signed in as" card, the `<zitadel-session>` web component, inside a Vue template.
 *
 * Use it after sign-in to show who is signed in and to offer the sign-out action. It renders the
 * same way as {@link ZitadelLogin}: a render function creates the element by its string tag, and
 * the server markup carries the `project-id` and `proxy-path` attributes with nothing inside until
 * hydration.
 *
 * Pass the project handle from {@link configureZitadel} as `project`, or the discrete `project-id`
 * and `proxy-path` props. The widget's event reaches the app as the `onSignout` callback, with a
 * {@link ZitadelSignoutDetail} as its argument. A template writes it as the listener
 * `@signout="onSignout"`, which Vue hands the component as the `onSignout` prop; a render function
 * passes the prop itself. The component declares no `emits`, so the callback is called directly and
 * what it returns is registered on the detail's `waitUntil`: an `async` handler finishes before the
 * widget navigates, for at most two seconds. Unset
 * string props are bound as attributes on the client and removed, so the element keeps its own
 * default, and a server render writes plain attributes. The kebab-case attributes are the form the
 * widget reads when it upgrades before Vue hydrates.
 *
 * A Vue `ref` on this component resolves to the component instance and not to the inner element.
 * The rendered element is exposed as `element`, a `Ref` whose value is the `ZitadelSession`
 * element from `@zitadel/components`, or `null` before mount.
 *
 * @example
 * ```html
 * <script setup lang="ts">
 * import { ZitadelSession, configureZitadel } from "@zitadel/sdk-vue";
 *
 * const project = configureZitadel({ projectId: "296547382910273" });
 * </script>
 *
 * <template>
 *   <ZitadelSession :project="project" heading="Your account" @signout="onSignout" />
 * </template>
 * ```
 */
const ZitadelSession: WithZitadelWidgetAttributes<typeof Base> = Base;

export default ZitadelSession;
