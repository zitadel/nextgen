import { widgetTags, ZITADEL_MY_EVENTS } from "@zitadel/sdk-core/types";

import type { WithZitadelWidgetAttributes } from "../types.js";

import { defineMyWidget } from "./myWidget";

/**
 * The component that {@link ZitadelMySessions} is typed from, before the standard HTML attributes are
 * added to its props.
 */
const Base = defineMyWidget({
  tag: widgetTags.mySessions,
  name: "ZitadelMySessions",
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
});

/**
 * Renders the places the signed-in user is signed in, the `<zitadel-my-sessions>` web component,
 * inside a Vue template.
 *
 * The element lists each session of the signed-in user and lets the visitor sign each one out. It renders the same way as {@link ZitadelLogin}: a render function creates the element by its string
 * tag, and the server markup carries the `project-id` and `proxy-path` attributes with nothing
 * inside until hydration.
 *
 * Pass the project handle from {@link configureZitadel} as `project`, or the discrete `project-id`
 * and `proxy-path` props. The element's events reach the app as the `onSignout`, `onSessionError`
 * and `onProfileUpdate` callbacks. A Vue `ref` on this component resolves to the component instance
 * and not to the inner element. The rendered element is exposed as `element`, a `Ref` whose value is
 * the `ZitadelMySessions` element from `@zitadel/components`, or `null` before mount.
 *
 * @example
 * ```html
 * <script setup lang="ts">
 * import { ZitadelMySessions, configureZitadel } from "@zitadel/sdk-vue";
 *
 * const project = configureZitadel({ projectId: "296547382910273" });
 * </script>
 *
 * <template>
 *   <ZitadelMySessions :project="project" variant="page" />
 * </template>
 * ```
 */
const ZitadelMySessions: WithZitadelWidgetAttributes<typeof Base> = Base;

export default ZitadelMySessions;
