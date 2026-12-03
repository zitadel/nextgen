import { resourceStore } from "@zitadel/sdk-core/session";

import { bindResource } from "./bind-resource.js";
import type { ZitadelUserResult } from "./types.js";

/**
 * Reads the signed-in user, for an app's own UI that only needs who is signed in.
 *
 * It is the same read as {@link useSession}: a page that uses both makes one request. It has the
 * same status rules: `loading` means unknown, `error` means no answer, and neither means signed out.
 * It reads the project that `configureZitadel()` set up, so the hook takes no options.
 *
 * @example
 * ```html
 * <script setup lang="ts">
 * import { useUser } from "@zitadel/sdk-vue";
 *
 * const { status, user } = useUser();
 * </script>
 *
 * <template>
 *   <p v-if="status === 'authenticated'">Hello, {{ user?.display ?? user?.identifier }}</p>
 * </template>
 * ```
 *
 * @returns The user snapshot and {@link ZitadelUserResult | refresh}, in the form the framework
 *   reads.
 * @see {@link useSession}
 */
export function useUser(): ZitadelUserResult {
  return bindResource("useUser", resourceStore("user"));
}
