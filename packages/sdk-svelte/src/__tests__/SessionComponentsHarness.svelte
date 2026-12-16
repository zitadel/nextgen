<script lang="ts">
  import { NESTED_CONTENT, SIGNED_IN_CONTENT, SIGNED_OUT_CONTENT } from '@zitadel/client-sdk-contract/session-components';

  import ZitadelSignedIn from '../lib/ZitadelSignedIn.svelte';
  import ZitadelSignedOut from '../lib/ZitadelSignedOut.svelte';
  import SessionTextHarness from './SessionTextHarness.svelte';

  let { beside = '' }: { beside?: string } = $props();
</script>

{beside}<table><tbody><ZitadelSignedIn><tr><td><SessionTextHarness text={SIGNED_IN_CONTENT} /><ZitadelSignedOut>{NESTED_CONTENT}</ZitadelSignedOut></td></tr></ZitadelSignedIn><ZitadelSignedOut><tr><td><SessionTextHarness text={SIGNED_OUT_CONTENT} /><ZitadelSignedIn>{NESTED_CONTENT}</ZitadelSignedIn></td></tr></ZitadelSignedOut></tbody></table>
