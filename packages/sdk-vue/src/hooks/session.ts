import { resourceStore } from "@zitadel/sdk-core/session";

import { bindResource } from "./bind-resource.js";
import type { ZitadelSessionResult } from "./types.js";

/**
 * Reads whether a user is signed in, and who, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up, so the hook takes no options.
 *
 * @returns The session's fields as refs, and `refresh`.
 */
export function useSession(): ZitadelSessionResult {
  return bindResource("useSession", resourceStore("session"));
}
