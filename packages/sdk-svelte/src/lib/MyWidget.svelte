<script lang="ts">
  import '@zitadel/components';
  import {
    flagAttr,
    proxyPathAttr,
    standardAttributes,
    withDetail,
    ZITADEL_MY_EVENT_HANDLERS,
  } from '@zitadel/sdk-core/types';
  import type { ZitadelMyDetail, ZitadelMyHandlers } from '@zitadel/sdk-core/types';

  import type { MyWidgetEntry } from './my-widgets';
  import type { ZitadelMyProfileProps } from './types';
  import { assignGiven } from './given';
  import { onClient, serverOnly } from './attributes';

  let {
    entry,
    children,
    project,
    projectId,
    proxyPath,
    locales,
    lang,
    signInUrl,
    variant,
    theme,
    suppressHeader,
    onSignout,
    onSessionError,
    onProfileUpdate,
    ...rest
  }: ZitadelMyProfileProps & { entry: MyWidgetEntry } = $props();

  // The standard HTML attributes are the only extra props the element takes.
  const attributes = $derived(standardAttributes(rest));

  let el: HTMLElement | undefined = $state();

  /**
   * Returns the underlying custom element, or `undefined` before the component has mounted.
   */
  export function getElement(): HTMLElement | undefined {
    return el;
  }

  // Props the element has defaults for are assigned only when given; a
  // binding would assign `undefined` and overwrite the default.
  $effect(() => {
    if (el) {
      const values = { variant, theme };
      assignGiven(el, {
        ...Object.fromEntries(entry.attributes.map((name) => [name, values[name]])),
        suppressHeader,
        signInUrl,
      });
    }
  });

  $effect(() => {
    const node = el;
    if (!node) {
      return;
    }
    const listeners = entry.events.map((name) => {
      const listener = (event: Event): void => {
        const handlers: ZitadelMyHandlers = { onSignout, onSessionError, onProfileUpdate };
        const handler: ((detail: ZitadelMyDetail) => unknown) | undefined =
          handlers[ZITADEL_MY_EVENT_HANDLERS[name]];
        withDetail(event, handler);
      };
      node.addEventListener(name, listener);
      return () => {
        node.removeEventListener(name, listener);
      };
    });
    return () => {
      for (const remove of listeners) {
        remove();
      }
    };
  });

  /**
   * Returns the string props of the entry as the attributes a server render writes.
   */
  function serverAttributes(): Record<string, string | undefined> {
    const values = { variant, theme };
    return Object.fromEntries(entry.attributes.map((name) => [name, values[name]]));
  }
</script>

<svelte:element
  this={entry.tag}
  {...attributes}
  bind:this={el}
  project={onClient(project)}
  locales={onClient(locales)}
  lang={lang}
  project-id={project?.projectId ?? projectId}
  proxy-path={proxyPathAttr(project?.proxyPath ?? proxyPath)}
  url={project?.url}
  publishable-key={project?.publishableKey}
  {...serverOnly({
    ...serverAttributes(),
    'suppress-header': flagAttr(suppressHeader),
    'sign-in-url': signInUrl || undefined
  })}
>{@render children?.()}</svelte:element>
