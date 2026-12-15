<script lang="ts">
  import { bindResource } from "../../../lib/hooks/bind-resource";

  const bound = bindResource("useThing", "session");
</script>

<span>{$bound.status}</span>
