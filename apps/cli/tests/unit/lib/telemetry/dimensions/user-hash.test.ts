import { createHash } from "node:crypto";

import { describe, expect, it } from "vitest";

import { userHash } from "@/lib/telemetry/dimensions/user-hash";

describe("userHash", () => {
  it("is the hex SHA-256 of the user id", () => {
    const expected = createHash("sha256").update("user_dev").digest("hex");

    expect(userHash.value("user_dev")).toBe(expected);
  });

  it("never returns the user id itself", () => {
    expect(userHash.value("user_dev")).not.toContain("user_dev");
  });
});
