<script lang="ts">
  import type { ZitadelMySessions as ZitadelMySessionsElement } from '@zitadel/components';

  import MyWidget from './MyWidget.svelte';
  import { MY_SESSIONS } from './my-widgets';
  import type { ZitadelMySessionsProps } from './types';

  let props: ZitadelMySessionsProps = $props();

  let widget: ReturnType<typeof MyWidget> | undefined = $state();

  /**
   * Returns the underlying `<zitadel-my-sessions>` custom element, or `undefined`
   * before the component has mounted. Exposed as a component method, reachable
   * from a parent via `bind:this` — the Svelte 5 analogue of a React `ref`.
   */
  export function getElement(): ZitadelMySessionsElement | undefined {
    return widget?.getElement() as ZitadelMySessionsElement | undefined;
  }
</script>

<MyWidget {...props} entry={MY_SESSIONS} bind:this={widget} />

<!--
  @component
  Renders the places the signed-in user is signed in as a `<zitadel-my-sessions>` custom element.

  The element lists each session of the signed-in user and lets the visitor sign each one out. Optional props such as `variant`, `theme`, `lang` and `suppressHeader` are assigned only
  when set, so an unset prop keeps the element's own default. `projectId` and `proxyPath` are
  written as the `project-id` and `proxy-path` attributes so server-rendered markup carries them;
  the project handle and `locales` are assigned as properties in the browser. On the server the
  same props are written as attributes, together with `publishable-key`.

  `onSignout`, `onSessionError` and `onProfileUpdate` receive the element's `zitadel-signout`,
  `zitadel-session-error` and `zitadel-profile-update` events.

  Use it on its own or as a tab of an account page. Props are typed by {@link ZitadelMySessionsProps}. `getElement()`
  returns the underlying element, or `undefined` before mount, and is reachable through
  `bind:this`.

  @example
  <script lang="ts">
    import { ZitadelMySessions } from '@zitadel/sdk-svelte';
  </script>

  <ZitadelMySessions {project} variant="page" />
-->
