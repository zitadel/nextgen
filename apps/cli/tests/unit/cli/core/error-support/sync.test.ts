import { describe, expect, it } from "vitest";

import { SYNC_WORDINGS } from "@/cli/core/error-support/sync";

describe("SYNC_WORDINGS", () => {
  it.each([
    {
      reason: "sync-state-unreadable" as const,
      hint: "The file records which platform resource each local file was synced as. Fix or remove it, then run this command again.",
    },
  ])("advises on $reason", ({ reason, hint }) => {
    expect(SYNC_WORDINGS[reason]).toEqual({ hint });
  });
});
