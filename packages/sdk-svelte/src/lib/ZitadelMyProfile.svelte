<script lang="ts">
  import type { ZitadelMyProfile as ZitadelMyProfileElement } from '@zitadel/components';
  import type { Snippet } from 'svelte';

  import MyWidget from './MyWidget.svelte';
  import { MY_PROFILE } from './my-widgets';
  import type { ZitadelMyProfileProps } from './types';

  let props: ZitadelMyProfileProps & { children?: Snippet } = $props();

  let widget: ReturnType<typeof MyWidget> | undefined = $state();

  /**
   * Returns the underlying `<zitadel-my-profile>` custom element, or `undefined`
   * before the component has mounted. Exposed as a component method, reachable
   * from a parent via `bind:this` — the Svelte 5 analogue of a React `ref`.
   */
  export function getElement(): ZitadelMyProfileElement | undefined {
    return widget?.getElement() as ZitadelMyProfileElement | undefined;
  }
</script>

<MyWidget {...props} entry={MY_PROFILE} bind:this={widget} />

<!--
  @component
  Renders the signed-in user's account page as a `<zitadel-my-profile>` custom element.

  The widget shows who is signed in and the account tabs, and says so when nobody is signed
  in. Optional props such as `variant`, `theme`, `lang` and `suppressHeader` are assigned only
  when set, so an unset prop keeps the element's own default. `projectId` and `proxyPath` are
  written as the `project-id` and `proxy-path` attributes so server-rendered markup carries them;
  the project handle and `locales` are assigned as properties in the browser. On the server the
  same props are written as attributes, together with `publishable-key`.

  `onSignout`, `onSessionError` and `onProfileUpdate` receive the element's `zitadel-signout`,
  `zitadel-session-error` and `zitadel-profile-update` events.

  Use it on an account page. Props are typed by {@link ZitadelMyProfileProps}. `getElement()`
  returns the underlying element, or `undefined` before mount, and is reachable through
  `bind:this`.

  @example
  <script lang="ts">
    import { ZitadelMyProfile } from '@zitadel/sdk-svelte';
  </script>

  <ZitadelMyProfile {project} variant="page" />
-->
