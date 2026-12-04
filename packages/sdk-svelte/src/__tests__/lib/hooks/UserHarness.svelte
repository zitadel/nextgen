<script lang="ts">
  import { zitadelUser } from "../../../lib/hooks/user";

  const user = zitadelUser();
</script>

<span>{$user.status}</span>
