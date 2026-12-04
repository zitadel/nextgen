<script lang="ts">
  import { sessionStore } from "@zitadel/sdk-core/session";

  import { bindResource } from "../../../lib/hooks/bind-resource";

  const bound = bindResource("useThing", sessionStore());
</script>

<span>{$bound.status}</span>
