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
    steps,
    first,
    offerPasskey,
    solveCaptcha,
    accountName,
    userSchema,
    postSignInUrl,
    forcePostSignInUrl,
    resumeAttemptId,
    locales,
    lang,
    variant,
    theme,
    suppressHeader,
    suppressPasswordToggle,
    onLoginStep,
    onLoginInput,
    onLoginComplete,
    onLoginRedirect,
    onLoginError,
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
        steps,
        first,
        offerPasskey,
        solveCaptcha,
        variant,
        theme,
        suppressHeader,
        suppressPasswordToggle,
        forcePostSignInUrl,
      });
    }
  });

  $effect(() => {
    const node = el;
    if (!node) {
      return;
    }
    const step = (event: Event): void => {
      withDetail(event, onLoginStep);
    };
    const input = (event: Event): void => {
      withDetail(event, onLoginInput);
    };
    const complete = (event: Event): void => {
      withDetail(event, onLoginComplete);
    };
    const redirect = (event: Event): void => {
      withDetail(event, onLoginRedirect);
    };
    const error = (event: Event): void => {
      withDetail(event, onLoginError);
    };
    node.addEventListener('zitadel-login-step', step);
    node.addEventListener('zitadel-login-input', input);
    node.addEventListener('zitadel-login-complete', complete);
    node.addEventListener('zitadel-login-redirect', redirect);
    node.addEventListener('zitadel-login-error', error);
    return () => {
      node.removeEventListener('zitadel-login-step', step);
      node.removeEventListener('zitadel-login-input', input);
      node.removeEventListener('zitadel-login-complete', complete);
      node.removeEventListener('zitadel-login-redirect', redirect);
      node.removeEventListener('zitadel-login-error', error);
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
    steps,
    first,
    'offer-passkey': flagAttr(offerPasskey),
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
  resume-attempt-id={resumeAttemptId || undefined}
  account-name={accountName}
  user-schema={userSchema}
></zitadel-login>

<!--
  @component
  Renders the sign-in or sign-up screens as a `<zitadel-login>` custom element.

  The wrapper is compiled by the application's Svelte build, which is why the package ships its
  source through the `svelte` export condition. It writes `projectId` and `proxyPath` as the
  `project-id` and `proxy-path` attributes, so server-rendered markup already carries the
  configuration, and assigns the project handle and `solveCaptcha` as properties only once the
  browser runs, because neither can be written into markup. Pass either the project handle or the two plain
  values; the handle wins when both are given.

  Optional widget props such as `steps`, `first`, `offerPasskey`, `variant`, `theme`, `lang`,
  `suppressHeader`, `suppressPasswordToggle` and `forcePostSignInUrl` are assigned only when set, so
  an unset prop keeps the element's own default instead of overwriting it with `undefined`. On the server they
  are written as attributes, and so are `publishable-key` and the project fields. An unset or empty
  `resumeAttemptId` and `postSignInUrl` write no attribute, a `false` flag writes none, and an empty
  `proxyPath` is written as `/`.

  A callback may return a promise. The component registers it on the `waitUntil` of the event
  detail, so the widget waits for it, for at most two seconds, before it navigates. Only
  `zitadel-login-complete` and `zitadel-login-redirect` carry `waitUntil`; the other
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
