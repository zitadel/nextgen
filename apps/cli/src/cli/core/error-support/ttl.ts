import type { TtlError, TtlReason } from "@/lib/ttl";

import type { Wordings } from "./wording";

/** What the CLI says of each reason a string is not a TTL, one wording each. */
export const TTL_WORDINGS = {
  "ttl-invalid": {
    hint: "Use a whole number followed by s, m, h or d, e.g. 7d, 12h or 90m.",
  },
} as const satisfies Wordings<TtlReason, TtlError>;
