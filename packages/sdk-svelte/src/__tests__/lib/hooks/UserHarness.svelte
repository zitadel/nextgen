<script lang="ts">
  import { useUser } from "../../../lib/hooks/user";

  const user = useUser();
</script>

<span>{$user.status}</span>
