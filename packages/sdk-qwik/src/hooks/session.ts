import { useBindResource } from "./bind-resource.js";
import type { ZitadelSessionResult } from "./types.js";

/**
 * Reads whether a user is signed in, and who, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up, so the hook takes no options.
 *
 * @returns The session's fields, and `refresh`.
 */
export function useSession(): ZitadelSessionResult {
  return useBindResource("useSession", "session");
}
