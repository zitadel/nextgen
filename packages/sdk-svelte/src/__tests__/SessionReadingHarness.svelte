<script lang="ts">
  import { SIGNED_IN_CONTENT, SIGNED_OUT_CONTENT } from '@zitadel/client-sdk-contract/session-components';

  import ZitadelSignedIn from '../lib/ZitadelSignedIn.svelte';
  import ZitadelSignedOut from '../lib/ZitadelSignedOut.svelte';

  let { read }: { read: (content: string) => string } = $props();
</script>

<ZitadelSignedIn>{read(SIGNED_IN_CONTENT)}</ZitadelSignedIn><ZitadelSignedOut>{read(SIGNED_OUT_CONTENT)}</ZitadelSignedOut>
