<script lang="ts">
  import { useMyProfile } from "../../../lib/hooks/me";

  const profile = useMyProfile();
</script>

<div>
  <span data-status>{$profile.status}</span>
  <span data-name>{$profile.data?.display ?? "none"}</span>
  <button
    type="button"
    onclick={() => {
      void profile.refresh();
    }}>Refresh</button
  >
</div>
