import { describe, expect, it } from "vitest";

import { requireHookContext } from "../../hooks/guard.js";
import { ZitadelRuntimeError } from "../../runtime-error.js";

describe("requireHookContext()", () => {
  it("does nothing inside the framework's cleanup place", () => {
    expect(() => requireHookContext("useSession", true)).not.toThrow();
  });

  it("passes when the second argument is omitted", () => {
    expect(() => requireHookContext("useSession")).not.toThrow();
  });

  it("throws the stable code outside it, and names the hook", () => {
    let thrown: unknown;
    try {
      requireHookContext("useUser", false);
    } catch (error) {
      thrown = error;
    }

    expect(thrown).toBeInstanceOf(ZitadelRuntimeError);
    expect((thrown as ZitadelRuntimeError).code).toBe("E_ZITADEL_HOOK_OUTSIDE_COMPONENT");
    expect((thrown as Error).message).toMatch(/^useUser\(\) must be called/);
  });
});
