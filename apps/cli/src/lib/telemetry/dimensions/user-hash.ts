import { createHash } from "node:crypto";

import type { Property } from "@/lib/telemetry/property";

/**
 * The SHA-256 of a signed-in user's id, as the `user_hash` dimension sends it. The id itself is never sent.
 */
class UserHash implements Property<string, string> {
  public value(userId: string): string {
    return createHash("sha256").update(userId).digest("hex");
  }
}

export const userHash = new UserHash();
