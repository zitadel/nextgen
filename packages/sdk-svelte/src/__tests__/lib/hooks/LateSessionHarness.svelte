<script lang="ts">
  import { onMount } from "svelte";

  import { zitadelSession } from "../../../lib/hooks/session";

  let status = $state("not called");

  onMount(() => {
    return zitadelSession().subscribe((snapshot) => {
      status = snapshot.status;
    });
  });
</script>

<span>{status}</span>
