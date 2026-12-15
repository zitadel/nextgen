import { describe, expect, it } from "vitest";

import { ZitadelRuntimeError } from "../runtime-error.js";

describe("ZitadelRuntimeError", () => {
  it("is an Error named ZitadelRuntimeError", () => {
    const error = new ZitadelRuntimeError("E_ZITADEL_CONFIG", "no project id");

    expect(error).toBeInstanceOf(Error);
    expect(error.name).toBe("ZitadelRuntimeError");
  });

  it("carries the stable code it is given", () => {
    const error = new ZitadelRuntimeError("E_ZITADEL_HOOK_OUTSIDE_COMPONENT", "outside");

    expect(error.code).toBe("E_ZITADEL_HOOK_OUTSIDE_COMPONENT");
  });

  it("carries the message it is given", () => {
    const error = new ZitadelRuntimeError("E_ZITADEL_CONFIG", "no project id");

    expect(error.message).toBe("no project id");
  });
});
