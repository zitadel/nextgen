<script lang="ts">
  import '@zitadel/components';
  import { standardAttributes } from '@zitadel/sdk-core/types';
  import type { ZitadelAccount as ZitadelAccountElement } from '@zitadel/components';

  import type { ZitadelAccountProps } from './types';
  import { assignGiven } from './given';
  import { withDetail } from '@zitadel/sdk-core/types';
  import { flag, onClient, proxyPathAttr, serverOnly } from './attributes';

  let {
    project,
    projectId,
    proxyPath,
    section,
    variant,
    theme,
    suppressHeader,
    onSessionError,
    ...rest
  }: ZitadelAccountProps = $props();

  // The standard HTML attributes are the only extra props the element takes.
  const attributes = $derived(standardAttributes(rest));

  let el: ZitadelAccountElement | undefined = $state();

  /**
   * Returns the underlying `<zitadel-account>` custom element, or `undefined`
   * before the component has mounted. Exposed as a component method, reachable
   * from a parent via `bind:this` — the Svelte 5 analogue of a React `ref`.
   */
  export function getElement(): ZitadelAccountElement | undefined {
    return el;
  }

  // Props the element has defaults for are assigned only when given; a
  // binding would assign `undefined` and overwrite the default.
  $effect(() => {
    if (el) {
      assignGiven(el, { section, variant, theme, suppressHeader });
    }
  });

  $effect(() => {
    const node = el;
    if (!node) {
      return;
    }
    const onSessionErrorEvent = (event: Event): void => {
      withDetail(event, onSessionError);
    };
    node.addEventListener('zitadel-session-error', onSessionErrorEvent);
    return () => {
      node.removeEventListener('zitadel-session-error', onSessionErrorEvent);
    };
  });
</script>

<zitadel-account
  {...attributes}
  bind:this={el}
  project={onClient(project)}
  project-id={project?.projectId ?? projectId}
  proxy-path={proxyPathAttr(project?.proxyPath ?? proxyPath)}
  url={project?.url}
  publishable-key={project?.publishableKey}
  {...serverOnly({
    section,
    variant,
    theme,
    'suppress-header': flag(suppressHeader)
  })}
></zitadel-account>

<!--
  @component
  Renders the signed-in user's account area as a `<zitadel-account>` custom element.

  The widget shows who is signed in and the account sections, and says so when nobody is signed
  in. Optional props such as `section`, `variant`, `theme` and `suppressHeader` are assigned only
  when set, so an unset prop keeps the element's own default. `projectId` and `proxyPath` are
  written as the `project-id` and `proxy-path` attributes so server-rendered markup carries them;
  the project handle is assigned as a property in the browser and wins over the plain values when
  both are given. On the server the same props are written as attributes, together with
  `publishable-key`.

  `onSessionError` receives the element's `zitadel-session-error` event.

  Use it on an account page. Props are typed by {@link ZitadelAccountProps}. `getElement()` returns
  the underlying element, or `undefined` before mount, and is reachable through `bind:this`.

  @example
  <script lang="ts">
    import { ZitadelAccount } from '@zitadel/sdk-svelte';
  </script>

  <ZitadelAccount {project} variant="page" />
-->
