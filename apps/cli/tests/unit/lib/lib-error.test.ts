import { describe, expect, it } from "vitest";

import { type ZitadelErrorCode, ZitadelLibError } from "@/lib/lib-error";

class Reflected extends ZitadelLibError {
  override readonly code: ZitadelErrorCode = "E_VALIDATION";
  override readonly reason = "json-not-an-object";
  readonly filePath = "a.json";
}

class Stated extends ZitadelLibError {
  override readonly code: ZitadelErrorCode = "E_VALIDATION";
  override readonly reason = "json-not-an-object";
  readonly hidden = "a field";

  constructor() {
    super("failed");
    this.state({ file: "a.json" }, { cwd: "/app" });
  }
}

describe("ZitadelLibError", () => {
  it("reports its fields when it states nothing", () => {
    expect(new Reflected("failed").details).toEqual({ file_path: "a.json" });
  });

  it("reports only what it stated, not its fields", () => {
    expect(new Stated().details).toEqual({ file: "a.json" });
  });

  it("keeps the facts stated for the wording out of the report", () => {
    expect(new Stated().adviceFacts).toEqual({ cwd: "/app" });
  });

  it("keeps what the run gave out of the report", () => {
    const error = new Reflected("failed").given({ retry: "zitadel start" });

    expect(error.runFacts).toEqual({ retry: "zitadel start" });
    expect(error.details).toEqual({ file_path: "a.json" });
  });

  it("returns itself from given, to throw again", () => {
    const error = new Reflected("failed");

    expect(error.given({})).toBe(error);
  });
});
