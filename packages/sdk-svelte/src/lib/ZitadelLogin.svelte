<script lang="ts">
  import '@zitadel/components';
  import { standardAttributes } from '@zitadel/sdk-core/types';
  import type { ZitadelLogin as ZitadelLoginElement } from '@zitadel/components';

  import type { ZitadelLoginProps } from './types';
  import { assignGiven } from './given';
  import { withDetail } from '@zitadel/sdk-core/types';
    import { flagAttr, proxyPathAttr } from '@zitadel/sdk-core/types';
  import { onClient, serverOnly } from './attributes';

  let {
    project,
    projectId,
    proxyPath,
    purpose,
    flowName,
    flowPurpose,
    accountName,
    teamId,
    postSignInUrl,
    forcePostSignInUrl,
    resumeFlowId,
    locales,
    lang,
    variant,
    theme,
    suppressHeader,
    suppressPasswordToggle,
    onFlowStep,
    onFlowInput,
    onFlowComplete,
    onFlowRedirect,
    onFlowError,
    ...rest
  }: ZitadelLoginProps = $props();

  // The standard HTML attributes are the only extra props the element takes.
  const attributes = $derived(standardAttributes(rest));

  let el: ZitadelLoginElement | undefined = $state();

  /**
   * Returns the underlying `<zitadel-login>` custom element, or `undefined`
   * before the component has mounted. Exposed as a component method, reachable
   * from a parent via `bind:this` — the Svelte 5 analogue of a React `ref`.
   */
  export function getElement(): ZitadelLoginElement | undefined {
    return el;
  }

  // Props the element has defaults for are assigned only when given; a
  // binding would assign `undefined` and overwrite the default.
  $effect(() => {
    if (el) {
      assignGiven(el, {
        lang,
        variant,
        theme,
        suppressHeader,
        suppressPasswordToggle,
        forcePostSignInUrl,
      });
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
    const step = (event: Event): void => {
      withDetail(event, onFlowStep);
    };
    const input = (event: Event): void => {
      withDetail(event, onFlowInput);
    };
    const complete = (event: Event): void => {
      withDetail(event, onFlowComplete);
    };
    const redirect = (event: Event): void => {
      withDetail(event, onFlowRedirect);
    };
    const error = (event: Event): void => {
      withDetail(event, onFlowError);
    };
    node.addEventListener('zitadel-flow-step', step);
    node.addEventListener('zitadel-flow-input', input);
    node.addEventListener('zitadel-flow-complete', complete);
    node.addEventListener('zitadel-flow-redirect', redirect);
    node.addEventListener('zitadel-flow-error', error);
    return () => {
      node.removeEventListener('zitadel-flow-step', step);
      node.removeEventListener('zitadel-flow-input', input);
      node.removeEventListener('zitadel-flow-complete', complete);
      node.removeEventListener('zitadel-flow-redirect', redirect);
      node.removeEventListener('zitadel-flow-error', error);
    };
  });
</script>

<zitadel-login
  {...attributes}
  bind:this={el}
  project={onClient(project)}
  {purpose}
  locales={onClient(locales)}
  {...serverOnly({
    variant,
    theme,
    lang,
    'suppress-header': flagAttr(suppressHeader),
    'suppress-password-toggle': flagAttr(suppressPasswordToggle),
    'force-post-sign-in-url': flagAttr(forcePostSignInUrl)
  })}
  project-id={project?.projectId ?? projectId}
  proxy-path={proxyPathAttr(project?.proxyPath ?? proxyPath)}
  url={project?.url}
  publishable-key={project?.publishableKey}
  post-sign-in-url={postSignInUrl || undefined}
  resume-flow-id={resumeFlowId || undefined}
  flow-name={flowName}
  flow-purpose={flowPurpose}
  account-name={accountName}
  team-id={teamId}
></zitadel-login>

<!--
  @component
  Renders the sign-in or sign-up flow as a `<zitadel-login>` custom element.

  The wrapper is compiled by the application's Svelte build, which is why the package ships its
  source through the `svelte` export condition. It writes `projectId` and `proxyPath` as the
  `project-id` and `proxy-path` attributes, so server-rendered markup already carries the
  configuration, and assigns the project handle as a property only once the browser runs, because
  the handle is not serializable into markup. Pass either the project handle or the two plain
  values; the handle wins when both are given.

  Optional widget props such as `variant`, `theme`, `lang`, `suppressHeader`,
  `suppressPasswordToggle` and `forcePostSignInUrl` are assigned only when set, so an unset prop
  keeps the element's own default instead of overwriting it with `undefined`. On the server they
  are written as attributes, and so are `publishable-key` and the project fields. An unset or empty
  `resumeFlowId` and `postSignInUrl` write no attribute, a `false` flag writes none, and an empty
  `proxyPath` is written as `/`.

  A callback may return a promise. The component registers it on the `waitUntil` of the event
  detail, so the widget waits for it, for at most two seconds, before it navigates. Only
  `zitadel-flow-complete` and `zitadel-flow-redirect` carry `waitUntil`; the other
  events, `zitadel-signout` included, carry none, so nothing waits for them.

  Use it on the page that signs a visitor in or up. Props are typed by {@link ZitadelLoginProps}.
  `getElement()` returns the underlying element, or `undefined` before mount, and is reachable
  through `bind:this`. The component renders an inert element on the server and becomes
  interactive after hydration.

  @example
  <script lang="ts">
    import { ZitadelLogin } from '@zitadel/sdk-svelte';
  </script>

  <ZitadelLogin {project} postSignInUrl="/" />
-->
