<script lang="ts">
  import '@zitadel/components';
  import { standardAttributes } from '@zitadel/sdk-core/types';
  import type { ZitadelSession as ZitadelSessionElement } from '@zitadel/components';

  import type { ZitadelSessionProps } from './types';
  import { assignGiven } from './given';
  import { withDetail } from '@zitadel/sdk-core/types';
    import { flagAttr, proxyPathAttr } from '@zitadel/sdk-core/types';
  import { onClient, serverOnly } from './attributes';

  let {
    project,
    projectId,
    proxyPath,
    postSignOutUrl,
    heading,
    logoutLabel,
    variant,
    theme,
    suppressHeader,
    onSignout,
    onSessionError,
    ...rest
  }: ZitadelSessionProps = $props();

  // The standard HTML attributes are the only extra props the element takes.
  const attributes = $derived(standardAttributes(rest));

  let el: ZitadelSessionElement | undefined = $state();

  /**
   * Returns the underlying `<zitadel-session>` custom element, or `undefined`
   * before the component has mounted. Exposed as a component method, reachable
   * from a parent via `bind:this` — the Svelte 5 analogue of a React `ref`.
   */
  export function getElement(): ZitadelSessionElement | undefined {
    return el;
  }

  // Props the element has defaults for are assigned only when given; a
  // binding would assign `undefined` and overwrite the default.
  $effect(() => {
    if (el) {
      assignGiven(el, { heading, logoutLabel, variant, theme, suppressHeader });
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
    const onSignoutEvent = (event: Event): void => {
      withDetail(event, onSignout);
    };
    const onSessionErrorEvent = (event: Event): void => {
      withDetail(event, onSessionError);
    };
    node.addEventListener('zitadel-signout', onSignoutEvent);
    node.addEventListener('zitadel-session-error', onSessionErrorEvent);
    return () => {
      node.removeEventListener('zitadel-signout', onSignoutEvent);
      node.removeEventListener('zitadel-session-error', onSessionErrorEvent);
    };
  });
</script>

<zitadel-session
  {...attributes}
  bind:this={el}
  project={onClient(project)}
  project-id={project?.projectId ?? projectId}
  proxy-path={proxyPathAttr(project?.proxyPath ?? proxyPath)}
  url={project?.url}
  publishable-key={project?.publishableKey}
  post-sign-out-url={postSignOutUrl || undefined}
  {...serverOnly({
    heading,
    'logout-label': logoutLabel,
    variant,
    theme,
    'suppress-header': flagAttr(suppressHeader)
  })}
></zitadel-session>

<!--
  @component
  Renders the signed-in session card as a `<zitadel-session>` custom element.

  The card shows who is signed in and offers a sign-out action. Optional props such as `heading`,
  `logoutLabel`, `variant`, `theme` and `suppressHeader` are assigned only when set, so an unset
  prop keeps the element's own default instead of blanking it. `projectId` and `proxyPath` are
  written as the `project-id` and `proxy-path` attributes so server-rendered markup carries them;
  the project handle is assigned as a property in the browser and wins over the plain values when
  both are given. On the server the same props are written as attributes, together with
  `publishable-key`, and an empty `postSignOutUrl` writes no attribute.

  `onSignout` receives the element's `zitadel-signout` event. A callback may return a promise.
  Nothing waits for it, because the `zitadel-signout` event carries no `waitUntil`.

  Use it to show the current user, for example on a profile or dashboard page. Props are typed by
  {@link ZitadelSessionProps}. `getElement()` returns the underlying element, or `undefined`
  before mount, and is reachable through `bind:this`.

  @example
  <script lang="ts">
    import { ZitadelSession } from '@zitadel/sdk-svelte';
  </script>

  <ZitadelSession {project} postSignOutUrl="/login" />
-->
