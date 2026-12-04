import { resourceStore } from "@zitadel/sdk-core/session";

import { bindResource } from "./bind-resource.js";
import type { ZitadelSessionResult } from "./types.js";

/**
 * Reads whether a user is signed in, and who, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up, so the hook takes no options.
 *
 * @example
 * ```html
 * <script setup lang="ts">
 * import { useSession } from "@zitadel/sdk-vue";
 *
 * const { status, session } = useSession();
 * </script>
 *
 * <template>
 *   <span v-if="status === 'error'" role="alert">Session unavailable</span>
 *   <a v-else-if="status === 'authenticated'" href="/profile">
 *     {{ session?.display ?? session?.identifier ?? "Account" }}
 *   </a>
 *   <a v-else-if="status === 'unauthenticated'" href="/login">Sign in</a>
 * </template>
 * ```
 *
 * @returns The session's fields as refs, and `refresh`.
 */
export function useSession(): ZitadelSessionResult {
  return bindResource("useSession", resourceStore("session"));
}
