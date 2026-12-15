import type { SyncStateError, SyncStateReason } from "@/lib/sync/errors";

import type { Wordings } from "./wording";

/** What the CLI says of each reason the sync state cannot be used, one wording each. */
export const SYNC_WORDINGS = {
  "sync-state-unreadable": {
    hint: "The file records which platform resource each local file was synced as. Fix or remove it, then run this command again.",
  },
} as const satisfies Wordings<SyncStateReason, SyncStateError>;
