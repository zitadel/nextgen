<script lang="ts">
  import type { ZitadelProject } from '@zitadel/sdk-core/config';

  import ZitadelLogout from '../../lib/ZitadelLogout.svelte';
  import ZitadelSession from '../../lib/ZitadelSession.svelte';

  const { project }: { project: ZitadelProject } = $props();
</script>

<ZitadelLogout {project}>
  {#snippet children()}
    <a slot="actions" href="/help">Help</a>
  {/snippet}
</ZitadelLogout>

<ZitadelSession {project}>
  {#snippet children()}
    <a slot="actions" href="/help">Help</a>
  {/snippet}
</ZitadelSession>
