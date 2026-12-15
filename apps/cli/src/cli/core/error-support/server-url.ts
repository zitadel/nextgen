import type { ServerUrlError, ServerUrlReason } from "@/lib/server/url-error";

import type { Wordings } from "./wording";

/**
 * What the CLI says of each reason `lib/server` states for a server address,
 * keyed by reason.
 */
export const SERVER_URL_WORDINGS = {
  "server-url-invalid": {
    hint: "Use a URL like {example}.",
  },
  "server-url-not-http": {
    hint: "Use a URL like {example}.",
  },
} as const satisfies Wordings<ServerUrlReason, ServerUrlError>;
