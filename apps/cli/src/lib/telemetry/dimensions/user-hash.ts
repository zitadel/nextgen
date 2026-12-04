import { createHash } from "node:crypto";

import type { Property } from "@/lib/telemetry/property";

/**
 * The `user_hash` dimension: the SHA-256 of a signed-in user's id, as lowercase hex.
 *
 * The hash is unkeyed on purpose. A keyed scheme would need a secret the CLI cannot keep, since
 * the CLI ships to every user, and the console would have to share it. The id is random, so
 * nobody can recover it from the hash by guessing. Anyone who already holds a member's id can
 * compute the same hash and match it to that member's events (ADR 096).
 */
class UserHash implements Property<string, string> {
  /**
   * The hash of a user id.
   *
   * @param userId - The signed-in user's id, as the sign-in file keeps it.
   * @returns The SHA-256 of `userId` as 64 lowercase hex characters.
   */
  public value(userId: string): string {
    return createHash("sha256").update(userId).digest("hex");
  }
}

export const userHash = new UserHash();
