<script lang="ts">
  import type { ZitadelProject } from '@zitadel/sdk-core/config';
  import type { Component } from 'svelte';

  import type { ZitadelMyProfileProps } from '../../lib/types';

  const { Widget, project }: { Widget: Component<ZitadelMyProfileProps>; project: ZitadelProject } =
    $props();
</script>

<Widget {project}>
  {#snippet children()}
    <a slot="actions" href="/help">Help</a>
  {/snippet}
</Widget>
