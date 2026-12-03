<script lang="ts">
  import { zitadelSession } from "../../../lib/hooks/session";

  const session = zitadelSession();
</script>

<span>{$session.status}</span>
