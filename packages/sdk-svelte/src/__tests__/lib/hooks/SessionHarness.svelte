<script lang="ts">
  import { useSession } from "../../../lib/hooks/session";

  const session = useSession();
</script>

<span>{$session.status}</span>
