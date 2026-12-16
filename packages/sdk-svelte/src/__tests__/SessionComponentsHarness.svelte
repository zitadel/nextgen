<script lang="ts">
  import { SIGNED_IN_CONTENT, SIGNED_OUT_CONTENT } from '@zitadel/client-sdk-contract/session-components';

  import ZitadelSignedIn from '../lib/ZitadelSignedIn.svelte';
  import ZitadelSignedOut from '../lib/ZitadelSignedOut.svelte';

  let { beside = '' }: { beside?: string } = $props();
</script>

{beside}<ul><ZitadelSignedIn><li>{SIGNED_IN_CONTENT}</li></ZitadelSignedIn><ZitadelSignedOut><li>{SIGNED_OUT_CONTENT}</li></ZitadelSignedOut></ul>
