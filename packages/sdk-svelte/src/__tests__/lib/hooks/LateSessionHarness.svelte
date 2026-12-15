<script lang="ts">
  import { onMount } from "svelte";

  import { useSession } from "../../../lib/hooks/session";

  let status = $state("not called");

  onMount(() => {
    return useSession().subscribe((snapshot) => {
      status = snapshot.status;
    });
  });
</script>

<span>{status}</span>
