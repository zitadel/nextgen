<script lang="ts">
  import type { ZitadelMyAccounts as ZitadelMyAccountsElement } from '@zitadel/components';

  import MyWidget from './MyWidget.svelte';
  import { MY_ACCOUNTS } from './my-widgets';
  import type { ZitadelMyAccountsProps } from './types';

  let props: ZitadelMyAccountsProps = $props();

  let widget: ReturnType<typeof MyWidget> | undefined = $state();

  /**
   * Returns the underlying `<zitadel-my-accounts>` custom element, or `undefined`
   * before the component has mounted. Exposed as a component method, reachable
   * from a parent via `bind:this` — the Svelte 5 analogue of a React `ref`.
   */
  export function getElement(): ZitadelMyAccountsElement | undefined {
    return widget?.getElement() as ZitadelMyAccountsElement | undefined;
  }
</script>

<MyWidget {...props} entry={MY_ACCOUNTS} bind:this={widget} />

<!--
  @component
  Renders the linked accounts of the signed-in user as a `<zitadel-my-accounts>` custom element.

  The element lists the linked accounts of the signed-in user and unlinks one. Optional props such as `variant`, `theme`, `lang` and `suppressHeader` are assigned only
  when set, so an unset prop keeps the element's own default. `projectId` and `proxyPath` are
  written as the `project-id` and `proxy-path` attributes so server-rendered markup carries them;
  the project handle and `locales` are assigned as properties in the browser. On the server the
  same props are written as attributes, together with `publishable-key`.

  `onSignout`, `onSessionError` and `onProfileUpdate` receive the element's `zitadel-signout`,
  `zitadel-session-error` and `zitadel-profile-update` events.

  Use it on its own or as a tab of an account page. Props are typed by
  {@link ZitadelMyAccountsProps}. `getElement()` returns the underlying element, or `undefined`
  before mount, and is reachable through `bind:this`.

  @example
  <script lang="ts">
    import { ZitadelMyAccounts } from '@zitadel/sdk-svelte';
  </script>

  <ZitadelMyAccounts {project} variant="page" />
-->
