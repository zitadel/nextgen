<script lang="ts">
  import type { ZitadelMyDetails as ZitadelMyDetailsElement } from '@zitadel/components';

  import MyWidget from './MyWidget.svelte';
  import { MY_DETAILS } from './my-widgets';
  import type { ZitadelMyDetailsProps } from './types';

  let props: ZitadelMyDetailsProps = $props();

  let widget: ReturnType<typeof MyWidget> | undefined = $state();

  /**
   * Returns the underlying `<zitadel-my-details>` custom element, or `undefined`
   * before the component has mounted. Exposed as a component method, reachable
   * from a parent via `bind:this` — the Svelte 5 analogue of a React `ref`.
   */
  export function getElement(): ZitadelMyDetailsElement | undefined {
    return widget?.getElement() as ZitadelMyDetailsElement | undefined;
  }
</script>

<MyWidget {...props} entry={MY_DETAILS} bind:this={widget} />

<!--
  @component
  Renders the signed-in user's own details as a `<zitadel-my-details>` custom element.

  The element shows a form with the user's attributes, as far as the user schema lets them be
  edited. Optional props such as `variant`, `theme`, `lang` and `suppressHeader` are assigned only
  when set, so an unset prop keeps the element's own default. `projectId` and `proxyPath` are
  written as the `project-id` and `proxy-path` attributes so server-rendered markup carries them;
  the project handle and `locales` are assigned as properties in the browser. On the server the
  same props are written as attributes, together with `publishable-key`.

  `onSignout`, `onSessionError` and `onProfileUpdate` receive the element's `zitadel-signout`,
  `zitadel-session-error` and `zitadel-profile-update` events.

  Use it on its own or as a tab of an account page. Props are typed by {@link ZitadelMyDetailsProps}. `getElement()`
  returns the underlying element, or `undefined` before mount, and is reachable through
  `bind:this`.

  @example
  <script lang="ts">
    import { ZitadelMyDetails } from '@zitadel/sdk-svelte';
  </script>

  <ZitadelMyDetails {project} variant="page" />
-->
