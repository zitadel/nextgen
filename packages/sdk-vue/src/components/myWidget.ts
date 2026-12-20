import type { ZitadelProject } from "@zitadel/sdk-core/config";
import type {
  ZitadelMyConfig,
  ZitadelMyEventMap,
  ZitadelMyDetail,
  ZitadelMyHandlers,
} from "@zitadel/sdk-core/types";

import {
  standardAttributes,
  withDetail,
  ZITADEL_MY_EVENT_HANDLERS,
  type ZitadelWidgetTag,
} from "@zitadel/sdk-core/types";
import { defineComponent, h, type PropType, ref, toRaw } from "vue";
import "@zitadel/components";

import { widgetHandlers } from "./events";
import { proxyPathAttr } from "@zitadel/sdk-core/types";

import { forceAttr } from "./forceAttr";

/**
 * What one `<zitadel-my-*>` wrapper is made of.
 *
 * @example
 * ```ts
 * const entry: MyWidgetEntry = { tag: widgetTags.myProfile, name: "ZitadelMyProfile", attributes: ["lang"], events: ZITADEL_MY_EVENTS };
 * ```
 */
interface MyWidgetEntry {
  /**
   * The custom element the wrapper renders.
   */
  readonly tag: ZitadelWidgetTag;
  /**
   * The component name Vue shows in warnings and devtools.
   */
  readonly name: string;
  /**
   * The string props bound as attributes, so an unset prop keeps the element's default.
   */
  readonly attributes: readonly ("variant" | "theme" | "lang")[];
  /**
   * The element events the wrapper forwards to its callback props.
   */
  readonly events: readonly (keyof ZitadelMyEventMap)[];
}

/**
 * Returns the prop name under which Vue listens to a custom element event.
 *
 * @param name - The event name, such as `zitadel-signout`.
 * @returns The listener prop, such as `onZitadelSignout`.
 * @example
 * ```ts
 * listenerName("zitadel-signout");
 * ```
 */
function listenerName(name: keyof ZitadelMyEventMap): string {
  return `on${name
    .split("-")
    .map((part) => {
      return part.charAt(0).toUpperCase() + part.slice(1);
    })
    .join("")}`;
}

/**
 * Builds the Vue component that wraps one `<zitadel-my-*>` element.
 *
 * @param entry - The tag, component name, attributes and events of the element.
 * @returns The component, without the standard HTML attributes in its props type.
 * @example
 * ```ts
 * const Base = defineMyWidget(MY_PROFILE);
 * ```
 */
export function defineMyWidget(entry: MyWidgetEntry) {
  return defineComponent({
    name: entry.name,
    // The element takes only the standard attributes (see below), never the rest of `attrs`.
    inheritAttrs: false,
    props: {
      /**
       * The project handle of the account the widget shows.
       *
       * Pass the value that {@link configureZitadel} returns. The component binds it as a DOM
       * property, raw and not as Vue's reactive proxy, because the widget compares it by identity.
       * It also writes the handle's fields as the `project-id`, `proxy-path`, `url` and
       * `publishable-key` attributes, so server-rendered markup carries them before hydration. The
       * publishable key is browser-safe by design. It wins over
       * {@link ZitadelMyProfileProps.projectId} and {@link ZitadelMyProfileProps.proxyPath}.
       *
       * @example
       * ```html
       * <ZitadelMyProfile :project="project" />
       * ```
       */
      project: { type: Object as PropType<ZitadelProject>, default: undefined },
      /**
       * The project id that the widget belongs to.
       *
       * Use it in an app that has no project handle. It is ignored when {@link ZitadelMyProfileProps.project} is set.
       * The component writes it as the `project-id` attribute, so it reaches server-rendered markup.
       *
       * @example
       * ```html
       * <ZitadelMyProfile project-id="296547382910273" />
       * ```
       */
      projectId: { type: String, default: undefined },
      /**
       * The same-origin proxy path that the widget calls.
       *
       * Use it in an app that has no project handle. It is ignored when {@link ZitadelMyProfileProps.project} is set.
       * The component writes it as the `proxy-path` attribute, so it reaches server-rendered markup.
       * The host or dev server of the app must serve the path.
       *
       * @defaultValue "/__nextgen"
       */
      proxyPath: { type: String, default: undefined },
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
       * the {@link ZitadelMyProfileProps.variant}: `"dark"` for `"page"` and `"auto"` for `"widget"`.
       * The component binds it as an attribute, so an unset prop keeps the default of the element.
       */
      theme: { type: String as PropType<"light" | "dark" | "auto">, default: undefined },
      /**
       * Whether to hide the heading of the widget visually while keeping it in the accessibility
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
       * The language of the texts and dates, as a BCP 47 tag such as `"de"`.
       *
       * Unset, the widget uses the language of the browser, then of the page. The component binds it
       * as an attribute, so an unset prop removes the attribute.
       */
      lang: { type: String, default: undefined },
      /**
       * The sign-in page the widget links to when a change needs a recent sign-in, such as adding or
       * removing a passkey. The link returns the visitor to the page they were on.
       *
       * The component binds it as the `sign-in-url` attribute, so an unset prop removes the attribute.
       */
      signInUrl: { type: String, default: undefined },
      /**
       * Custom texts keyed by language code, merged over the built-in texts.
       *
       * The component binds them as a DOM property, raw and not as Vue's reactive proxy.
       */
      locales: {
        type: Object as PropType<ZitadelMyConfig["locales"]>,
        default: undefined,
      },
      /**
       * The callback that runs with the {@link ZitadelSignoutDetail} when the sign-out completes.
       *
       * A template binds it as the listener `@signout="onSignout"`. What the callback returns is
       * registered on the detail's `waitUntil`, so the widget waits for it before it navigates.
       */
      onSignout: {
        type: Function as PropType<ZitadelMyHandlers["onSignout"]>,
        default: undefined,
      },
      /**
       * The callback that runs with the {@link ZitadelSessionErrorDetail} when loading the session or
       * signing out fails with something other than the backend's no-session answer.
       *
       * @example
       * ```html
       * <ZitadelMyProfile :project="project" @session-error="report" />
       * ```
       */
      onSessionError: {
        type: Function as PropType<ZitadelMyHandlers["onSessionError"]>,
        default: undefined,
      },
      /**
       * The callback that runs with the {@link ZitadelProfileUpdateDetail} after the signed-in user
       * changed something on the page.
       *
       * @example
       * ```html
       * <ZitadelMyProfile :project="project" @profile-update="reload" />
       * ```
       */
      onProfileUpdate: {
        type: Function as PropType<ZitadelMyHandlers["onProfileUpdate"]>,
        default: undefined,
      },
    },
    setup(props, { attrs, expose, slots }) {
      const element = ref<HTMLElement | null>(null);
      expose({ element });
      // Resolves the callback, so a `.once` template listener still reaches its handler.
      const handlerFor = widgetHandlers(attrs);

      return () => {
        // The standard HTML attributes are the only extra props the element takes.
        const attributes = standardAttributes(attrs);
        const attr = forceAttr();
        return h(
          entry.tag,
          {
            ...attributes,
            ref: element,
            // Hand the Lit element the raw SDK handle, not Vue's reactive proxy.
            project: toRaw(props.project),
            locales: props.locales === undefined ? undefined : toRaw(props.locales),
            // Kebab-case attributes are what the element reads at upgrade, and the only form a
            // server-rendered page carries. The handle's fields win over the discrete props, as they
            // do in the widget itself.
            "project-id": props.project?.projectId ?? props.projectId,
            "proxy-path": proxyPathAttr(props.project?.proxyPath ?? props.proxyPath),
            url: props.project?.url,
            "publishable-key": props.project?.publishableKey,
            "sign-in-url": props.signInUrl || undefined,
            projectId: props.project?.projectId ?? props.projectId,
            proxyPath: proxyPathAttr(props.project?.proxyPath ?? props.proxyPath),
            // A string prop with a default is bound as an attribute (see `forceAttr`), so an unset
            // prop removes the attribute instead of assigning an empty string.
            ...Object.fromEntries(entry.attributes.map((name) => [`${attr}${name}`, props[name]])),
            "suppress-header": props.suppressHeader ? "" : undefined,
            // The callbacks are props, not an `emits` list: `withDetail` registers what a callback
            // returns on the detail's `waitUntil`, which an `emit` cannot do.
            ...Object.fromEntries(
              entry.events.map((name) => {
                const key = ZITADEL_MY_EVENT_HANDLERS[name];
                return [
                  listenerName(name),
                  (event: Event) => {
                    const declared: ((detail: ZitadelMyDetail) => unknown) | undefined = props[key];
                    withDetail(event, handlerFor(key, declared));
                  },
                ];
              }),
            ),
          },
          slots.default?.(),
        );
      };
    },
  });
}
