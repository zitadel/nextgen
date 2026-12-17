<script lang="ts">
  import type { ZitadelMyApps as ZitadelMyAppsElement } from '@zitadel/components';

  import MyWidget from './MyWidget.svelte';
  import { MY_APPS } from './my-widgets';
  import type { ZitadelMyAppsProps } from './types';

  let props: ZitadelMyAppsProps = $props();

  let widget: ReturnType<typeof MyWidget> | undefined = $state();

  /**
   * Returns the underlying `<zitadel-my-apps>` custom element, or `undefined`
   * before the component has mounted. Exposed as a component method, reachable
   * from a parent via `bind:this` — the Svelte 5 analogue of a React `ref`.
   */
  export function getElement(): ZitadelMyAppsElement | undefined {
    return widget?.getElement() as ZitadelMyAppsElement | undefined;
  }
</script>

<MyWidget {...props} entry={MY_APPS} bind:this={widget} />

<!--
  @component
  Renders the apps the signed-in user let act for them as a `<zitadel-my-apps>` custom element.

  The element lists the connected apps of the signed-in user and revokes one or all of them. Optional props such as `variant`, `theme`, `lang` and `suppressHeader` are assigned only
  when set, so an unset prop keeps the element's own default. `projectId` and `proxyPath` are
  written as the `project-id` and `proxy-path` attributes so server-rendered markup carries them;
  the project handle and `locales` are assigned as properties in the browser. On the server the
  same props are written as attributes, together with `publishable-key`.

  `onSignout`, `onSessionError` and `onProfileUpdate` receive the element's `zitadel-signout`,
  `zitadel-session-error` and `zitadel-profile-update` events.

  Use it on its own or as a tab of an account page. Props are typed by
  {@link ZitadelMyAppsProps}. `getElement()` returns the underlying element, or `undefined`
  before mount, and is reachable through `bind:this`.

  @example
  <script lang="ts">
    import { ZitadelMyApps } from '@zitadel/sdk-svelte';
  </script>

  <ZitadelMyApps {project} variant="page" />
-->
