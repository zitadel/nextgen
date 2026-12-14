import type {
  ZitadelStandardAttributeProps,
  ZitadelMyProfileProps as ZitadelMyProfileWidgetProps,
  ZitadelLoginProps as ZitadelLoginWidgetProps,
  ZitadelLogoutProps as ZitadelLogoutWidgetProps,
  ZitadelSessionProps as ZitadelSessionWidgetProps,
} from "@zitadel/sdk-core/types";
import type { Snippet } from "svelte";
import type { HTMLAttributes } from "svelte/elements";

/**
 * The shared SPA widget types, re-exported by name from `@zitadel/sdk-core`.
 *
 * The list is explicit so the package's public surface is exactly what is named
 * here: the config and handler layers, the event-name constants, the event maps
 * and the standard-attribute helpers of the core stay internal. The server-middleware types live in a
 * separate core module and stay out of the browser SDK surface.
 */
export type {
  ZitadelFlowPurpose,
  ZitadelFlowStep,
  ZitadelFlowBehavior,
  ZitadelFlowCompleteDetail,
  ZitadelFlowErrorDetail,
  ZitadelFlowInputDetail,
  ZitadelFlowRedirectDetail,
  ZitadelFlowStepDetail,
  ZitadelSignoutDetail,
  ZitadelSessionErrorDetail,
  ZitadelProfileUpdateDetail,
} from "@zitadel/sdk-core/types";

/**
 * The standard HTML attributes a widget wrapper accepts besides its own props,
 * and nothing else, so no prop the type accepts is dropped.
 *
 * These are `class`, `style`, `id`, `title`, `slot`, `hidden`, `role`,
 * `tabindex`, `data-*` and `aria-*`. The wrapper passes them to the widget
 * element, so a page can position, style and label the widget without an extra
 * wrapper element. Any other prop is ignored. A Svelte quirk applies: removing
 * the `title` prop leaves `title="null"` on the element, because Svelte assigns
 * it as a property.
 */
type ZitadelWidgetAttributes = ZitadelStandardAttributeProps<HTMLAttributes<HTMLElement>>;

/**
 * Props of {@link ZitadelLogin}: the widget's own props and event callbacks
 * plus the standard HTML attributes.
 *
 * Every widget prop is optional; one that is unset keeps the widget's own
 * default.
 */
export type ZitadelLoginProps = ZitadelLoginWidgetProps & ZitadelWidgetAttributes;

/**
 * Props of {@link ZitadelLogout}: the widget's own props and event callback
 * plus the standard HTML attributes.
 *
 * Every widget prop is optional; one that is unset keeps the widget's own
 * default.
 */
export type ZitadelLogoutProps = ZitadelLogoutWidgetProps &
  ZitadelWidgetAttributes & {
    /**
     * Content for the named slots of the element, such as a link with `slot="actions"`.
     *
     * Pass it as `{#snippet children()}`. Svelte takes a `slot` attribute on a direct child of the
     * component as its own named slot, so the element never receives that form.
     *
     * @defaultValue Unset: the element shows only its own content.
     */
    children?: Snippet;
  };

/**
 * Props of {@link ZitadelSession}: the widget's own props and event callback
 * plus the standard HTML attributes.
 *
 * Every widget prop is optional; one that is unset keeps the widget's own
 * default.
 */
export type ZitadelSessionProps = ZitadelSessionWidgetProps &
  ZitadelWidgetAttributes & {
    /**
     * Content for the named slots of the element, such as a link with `slot="actions"`.
     *
     * Pass it as `{#snippet children()}`. Svelte takes a `slot` attribute on a direct child of the
     * component as its own named slot, so the element never receives that form.
     *
     * @defaultValue Unset: the element shows only its own content.
     */
    children?: Snippet;
  };

/**
 * Props of {@link ZitadelMyProfile}: the widget's own props and event callbacks
 * plus the standard HTML attributes.
 *
 * Every widget prop is optional; one that is unset keeps the widget's own
 * default.
 */
export type ZitadelMyProfileProps = ZitadelMyProfileWidgetProps &
  ZitadelWidgetAttributes & {
    /**
     * Content for the named slots of the element, such as a link with `slot="actions"`.
     *
     * Pass it as `{#snippet children()}`. Svelte takes a `slot` attribute on a direct child of the
     * component as its own named slot, so the element never receives that form.
     *
     * @defaultValue Unset: the element shows only its own content.
     */
    children?: Snippet;
  };

/**
 * Props of {@link ZitadelMyDetails}: the widget's own props and event callbacks plus the standard
 * HTML attributes.
 *
 * Every widget prop is optional; one that is unset keeps the widget's own default.
 *
 * @example
 * ```svelte
 * <ZitadelMyDetails project={project} variant="widget" class="details" />
 * ```
 */
export type ZitadelMyDetailsProps = ZitadelMyProfileWidgetProps &
  ZitadelWidgetAttributes & {
    /**
     * Content for the named slots of the element, such as a link with `slot="actions"`.
     *
     * Pass it as `{#snippet children()}`. Svelte takes a `slot` attribute on a direct child of the
     * component as its own named slot, so the element never receives that form.
     *
     * @defaultValue Unset: the element shows only its own content.
     */
    children?: Snippet;
  };

/**
 * Props of {@link ZitadelMySessions}: the widget's own props and event callbacks plus the standard
 * HTML attributes.
 *
 * Every widget prop is optional; one that is unset keeps the widget's own default.
 *
 * @example
 * ```svelte
 * <ZitadelMySessions project={project} variant="widget" class="sessions" />
 * ```
 */
export type ZitadelMySessionsProps = ZitadelMyProfileWidgetProps &
  ZitadelWidgetAttributes & {
    /**
     * Content for the named slots of the element, such as a link with `slot="actions"`.
     *
     * Pass it as `{#snippet children()}`. Svelte takes a `slot` attribute on a direct child of the
     * component as its own named slot, so the element never receives that form.
     *
     * @defaultValue Unset: the element shows only its own content.
     */
    children?: Snippet;
  };

/**
 * Props of {@link ZitadelMyPassword}: the widget's own props and event callbacks plus the standard
 * HTML attributes.
 *
 * Every widget prop is optional; one that is unset keeps the widget's own default.
 *
 * @example
 * ```svelte
 * <ZitadelMyPassword project={project} variant="widget" class="password" />
 * ```
 */
export type ZitadelMyPasswordProps = ZitadelMyProfileWidgetProps &
  ZitadelWidgetAttributes & {
    /**
     * Content for the named slots of the element, such as a link with `slot="actions"`.
     *
     * Pass it as `{#snippet children()}`. Svelte takes a `slot` attribute on a direct child of the
     * component as its own named slot, so the element never receives that form.
     *
     * @defaultValue Unset: the element shows only its own content.
     */
    children?: Snippet;
  };

/**
 * Props of {@link ZitadelMyAccounts}: the widget's own props and event callbacks plus the standard
 * HTML attributes.
 *
 * Every widget prop is optional; one that is unset keeps the widget's own default.
 *
 * @example
 * ```svelte
 * <ZitadelMyAccounts project={project} variant="widget" class="accounts" />
 * ```
 */
export type ZitadelMyAccountsProps = ZitadelMyProfileWidgetProps &
  ZitadelWidgetAttributes & {
    /**
     * Content for the named slots of the element, such as a link with `slot="actions"`.
     *
     * Pass it as `{#snippet children()}`. Svelte takes a `slot` attribute on a direct child of the
     * component as its own named slot, so the element never receives that form.
     *
     * @defaultValue Unset: the element shows only its own content.
     */
    children?: Snippet;
  };

/**
 * Props of {@link ZitadelMyApps}: the widget's own props and event callbacks plus the standard
 * HTML attributes.
 *
 * Every widget prop is optional; one that is unset keeps the widget's own default.
 *
 * @example
 * ```svelte
 * <ZitadelMyApps project={project} variant="widget" class="apps" />
 * ```
 */
export type ZitadelMyAppsProps = ZitadelMyProfileWidgetProps &
  ZitadelWidgetAttributes & {
    /**
     * Content for the named slots of the element, such as a link with `slot="actions"`.
     *
     * Pass it as `{#snippet children()}`. Svelte takes a `slot` attribute on a direct child of the
     * component as its own named slot, so the element never receives that form.
     *
     * @defaultValue Unset: the element shows only its own content.
     */
    children?: Snippet;
  };

/**
 * Props of {@link ZitadelMyPasskeys}: the widget's own props and event callbacks plus the standard
 * HTML attributes.
 *
 * Every widget prop is optional; one that is unset keeps the widget's own default.
 *
 * @example
 * ```svelte
 * <ZitadelMyPasskeys project={project} variant="widget" class="passkeys" />
 * ```
 */
export type ZitadelMyPasskeysProps = ZitadelMyProfileWidgetProps &
  ZitadelWidgetAttributes & {
    /**
     * Content for the named slots of the element, such as a link with `slot="actions"`.
     *
     * Pass it as `{#snippet children()}`. Svelte takes a `slot` attribute on a direct child of the
     * component as its own named slot, so the element never receives that form.
     *
     * @defaultValue Unset: the element shows only its own content.
     */
    children?: Snippet;
  };

/**
 * Props of {@link ZitadelMyDeletion}: the widget's own props and event callbacks plus the standard
 * HTML attributes.
 *
 * Every widget prop is optional; one that is unset keeps the widget's own default.
 *
 * @example
 * ```svelte
 * <ZitadelMyDeletion project={project} variant="widget" class="deletion" />
 * ```
 */
export type ZitadelMyDeletionProps = ZitadelMyProfileWidgetProps &
  ZitadelWidgetAttributes & {
    /**
     * Content for the named slots of the element, such as a link with `slot="actions"`.
     *
     * Pass it as `{#snippet children()}`. Svelte takes a `slot` attribute on a direct child of the
     * component as its own named slot, so the element never receives that form.
     *
     * @defaultValue Unset: the element shows only its own content.
     */
    children?: Snippet;
  };
