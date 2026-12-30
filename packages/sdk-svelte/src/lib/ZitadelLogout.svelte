<script lang="ts">
  import '@zitadel/components';
  import { standardAttributes } from '@zitadel/sdk-core/types';
  import type { ZitadelLogout as ZitadelLogoutElement } from '@zitadel/components';

  import type { ZitadelLogoutProps } from './types';
  import { assignGiven } from './given';
  import { withDetail } from '@zitadel/sdk-core/types';
    import { proxyPathAttr } from '@zitadel/sdk-core/types';
  import { onClient, serverOnly } from './attributes';

  let {
    project,
    projectId,
    proxyPath,
    postSignOutUrl,
    theme,
    onSignout,
    onSessionError,
    ...rest
  }: ZitadelLogoutProps = $props();

  // The standard HTML attributes are the only extra props the element takes.
  const attributes = $derived(standardAttributes(rest));

  let el: ZitadelLogoutElement | undefined = $state();

  /**
   * Returns the underlying `<zitadel-logout>` custom element, or `undefined`
   * before the component has mounted. Exposed as a component method, reachable
   * from a parent via `bind:this` — the Svelte 5 analogue of a React `ref`.
   */
  export function getElement(): ZitadelLogoutElement | undefined {
    return el;
  }

  // Props the element has defaults for are assigned only when given; a
  // binding would assign `undefined` and overwrite the default.
  $effect(() => {
    if (el) {
      assignGiven(el, { theme });
    }
  });

  // Svelte assigns `title` as a property, which turns a removed one into the text "null".
  // The effect reads a derived value, so a change of another attribute does not run it and
  // a title the page set on the element itself stays.
  const title = $derived(attributes.title);
  $effect(() => {
    if (el && title === undefined) {
      el.removeAttribute('title');
    }
  });

  $effect(() => {
    const node = el;
    if (!node) {
      return;
    }
    const signout = (event: Event): void => {
      withDetail(event, onSignout);
    };
    const sessionError = (event: Event): void => {
      withDetail(event, onSessionError);
    };
    node.addEventListener('zitadel-signout', signout);
    node.addEventListener('zitadel-session-error', sessionError);
    return () => {
      node.removeEventListener('zitadel-signout', signout);
      node.removeEventListener('zitadel-session-error', sessionError);
    };
  });
</script>

<zitadel-logout
  {...attributes}
  bind:this={el}
  project={onClient(project)}
  project-id={project?.projectId ?? projectId}
  proxy-path={proxyPathAttr(project?.proxyPath ?? proxyPath)}
  url={project?.url}
  publishable-key={project?.publishableKey}
  post-sign-out-url={postSignOutUrl || undefined}
  {...serverOnly({ theme })}
></zitadel-logout>

<!--
  @component
  Renders the sign-out control as a `<zitadel-logout>` custom element.

  Like the other wrappers, it writes `projectId` and `proxyPath` as the `project-id` and
  `proxy-path` attributes so server-rendered markup carries them, assigns the project handle as a
  property in the browser (the handle wins over the plain values when both are given), and
  forwards the element's `zitadel-signout` event to `onSignout`. A callback may return a promise.
  Nothing waits for it, because the `zitadel-signout` event carries no `waitUntil`.
  `theme` is assigned only when set, so an unset prop keeps the element's own default, and it is
  written as an attribute on the server together with `publishable-key`. An empty
  `postSignOutUrl` writes no attribute.

  Use it where the application offers a stand-alone sign-out button. Use the session card instead
  when the signed-in identity should be shown as well. Props are typed by
  {@link ZitadelLogoutProps}. `getElement()` returns the underlying element, or `undefined`
  before mount, and is reachable through `bind:this`.

  @example
  <script lang="ts">
    import { ZitadelLogout } from '@zitadel/sdk-svelte';
  </script>

  <ZitadelLogout {project} postSignOutUrl="/login" />
-->
