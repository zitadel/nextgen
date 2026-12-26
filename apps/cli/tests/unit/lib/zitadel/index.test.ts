import { describe, expect, it } from "vitest";

import {
  claimName,
  environmentVariable,
  objectType,
  propertyName,
  propertyPath,
} from "@/lib/zitadel";

describe("the zitadel library", () => {
  it.each([
    ["claimName", claimName],
    ["environmentVariable", environmentVariable],
    ["objectType", objectType],
    ["propertyName", propertyName],
    ["propertyPath", propertyPath],
  ])("exports %s, so a caller can brand a name without a cast", (_name, brand) => {
    const branded = brand("given");

    expect(branded).toBe("given");
  });
});
