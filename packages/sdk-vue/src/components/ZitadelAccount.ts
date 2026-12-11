import type { ZitadelProject } from "@zitadel/sdk-core/config";
import type { ZitadelAccount as ZitadelAccountElement } from "@zitadel/components";
import type { ZitadelAccountHandlers } from "@zitadel/sdk-core/types";

import { standardAttributes, widgetTags, withDetail } from "@zitadel/sdk-core/types";
import { defineComponent, h, type PropType, ref, toRaw } from "vue";
import "@zitadel/components";

import type { WithZitadelWidgetAttributes } from "../types.js";
import { widgetHandlers } from "./events";
import { forceAttr, proxyPathAttr } from "./forceAttr";

/**
 * The component that {@link ZitadelAccount} is typed from, before the standard HTML attributes are added to
 * its props.
 *
 * Import {@link ZitadelAccount} instead, which has the same runtime value and the complete props type.
 */
const Base = defineComponent({
  name: "ZitadelAccount",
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
     * {@link ZitadelAccountProps.projectId} and {@link ZitadelAccountProps.proxyPath}.
     *
     * @example
     * ```html
     * <ZitadelAccount :project="project" />
     * ```
     */
    project: { type: Object as PropType<ZitadelProject>, default: undefined },
    /**
     * The project id that the widget belongs to.
     *
     * Use it in an app that has no project handle. It is ignored when {@link ZitadelAccountProps.project} is set.
     * The component writes it as the `project-id` attribute, so it reaches server-rendered markup.
     *
     * @example
     * ```html
     * <ZitadelAccount project-id="296547382910273" />
     * ```
     */
    projectId: { type: String, default: undefined },
    /**
     * The same-origin proxy path that the widget calls.
     *
     * Use it in an app that has no project handle. It is ignored when {@link ZitadelAccountProps.project} is set.
     * The component writes it as the `proxy-path` attribute, so it reaches server-rendered markup.
     * The host or dev server of the app must serve the path.
     *
     * @defaultValue "/__nextgen"
     */
    proxyPath: { type: String, default: undefined },
    /**
     * The id of the only account section to show, without the widget's own navigation.
     *
     * Unset, the widget lists every section it has. The component binds it as an attribute, so an
     * unset prop removes the attribute.
     */
    section: { type: String, default: undefined },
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
     * the {@link ZitadelAccountProps.variant}: `"dark"` for `"page"` and `"auto"` for `"widget"`.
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
     * The callback that runs with the {@link ZitadelSessionErrorDetail} when loading the session
     * fails with something other than the backend's no-session answer.
     *
     * @example
     * ```html
     * <ZitadelAccount :project="project" @session-error="report" />
     * ```
     */
    onSessionError: {
      type: Function as PropType<ZitadelAccountHandlers["onSessionError"]>,
      default: undefined,
    },
  },
  setup(props, { attrs, expose }) {
    const element = ref<ZitadelAccountElement | null>(null);
    expose({ element });
    // Resolves the callback, so a `.once` template listener still reaches its handler.
    const handlerFor = widgetHandlers(attrs);

    return () => {
      // The standard HTML attributes are the only extra props the element takes.
      const attributes = standardAttributes(attrs);
      const attr = forceAttr();
      return h(widgetTags.account, {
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
        // A string prop with a default is bound as an attribute (the "^" prefix on
        // the client, see `forceAttr`): Vue assigns an unset property as "", which
        // the element cannot tell from an intended empty string, while an unset
        // attribute is simply removed.
        [`${attr}section`]: props.section,
        [`${attr}variant`]: props.variant,
        [`${attr}theme`]: props.theme,
        "suppress-header": props.suppressHeader ? "" : undefined,
        // The callback is a prop, not an `emits` list, as on the other widgets.
        onZitadelSessionError: (event: Event) =>
          withDetail(event, handlerFor("onSessionError", props.onSessionError)),
      });
    };
  },
});

/**
 * Renders the signed-in user's account area, the `<zitadel-account>` web component, inside a Vue
 * template.
 *
 * The widget shows who is signed in and the account sections, and says so when nobody is signed
 * in. It renders the same way as {@link ZitadelLogin}: a render function creates the element by its
 * string tag, and the server markup carries the `project-id` and `proxy-path` attributes with
 * nothing inside until hydration.
 *
 * Pass the project handle from {@link configureZitadel} as `project`, or the discrete `project-id`
 * and `proxy-path` props. A Vue `ref` on this component resolves to the component instance and not
 * to the inner element. The rendered element is exposed as `element`, a `Ref` whose value is the
 * `ZitadelAccount` element from `@zitadel/components`, or `null` before mount.
 *
 * @example
 * ```html
 * <script setup lang="ts">
 * import { ZitadelAccount, configureZitadel } from "@zitadel/sdk-vue";
 *
 * const project = configureZitadel({ projectId: "296547382910273" });
 * </script>
 *
 * <template>
 *   <ZitadelAccount :project="project" variant="page" />
 * </template>
 * ```
 */
const ZitadelAccount: WithZitadelWidgetAttributes<typeof Base> = Base;

export default ZitadelAccount;
