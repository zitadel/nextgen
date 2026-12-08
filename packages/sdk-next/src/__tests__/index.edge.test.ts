import * as root from "@zitadel/sdk-next";
import { describe, expect, it } from "vitest";

describe("the package root in the edge runtime", () => {
  it("loads and exports the server helpers", () => {
    expect(root.getAuth).toBeTypeOf("function");
    expect(root.ZitadelProvider).toBeTypeOf("function");
    expect(root.zitadelMiddleware).toBeTypeOf("function");
  });
});
