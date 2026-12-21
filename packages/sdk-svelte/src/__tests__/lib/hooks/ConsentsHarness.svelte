<script lang="ts">
  import { useMyConsents } from "../../../lib/hooks/me";

  const consents = useMyConsents();
</script>

<div>
  <span data-count>{$consents.data?.consents.length ?? "unread"}</span>
  <button
    type="button"
    onclick={() => {
      void consents.remove("consent-1");
    }}>Remove</button
  >
</div>
