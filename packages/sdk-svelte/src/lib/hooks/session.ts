import type { Readable } from "svelte/store";
import { sessionStore } from "@zitadel/sdk-core/session";

import { bindResource } from "./bind-resource.js";
import type { ZitadelSessionResult } from "./types.js";

/**
 * Reads whether a user is signed in, and who, for an app's own UI. The store reads the project that
 * `configureZitadel()` set up, so the function takes no options.
 *
 * @returns A readable of the session, with `refresh`.
 */
export function zitadelSession(): Readable<ZitadelSessionResult> &
  Pick<ZitadelSessionResult, "refresh"> {
  return bindResource("zitadelSession", sessionStore());
}
