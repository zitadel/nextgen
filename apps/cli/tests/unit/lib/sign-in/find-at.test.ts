import { describe, expect, it, vi } from "vitest";

import { SignIn } from "@/lib/sign-in";

vi.mock("@/lib/telemetry/identity", async (importOriginal) => {
  return {
    ...(await importOriginal<typeof import("@/lib/telemetry/identity")>()),
    telemetryConfigDir: () => undefined,
  };
});

describe("SignIn.findAt on a machine with no config directory", () => {
  it("finds nobody signed in, where SignIn.at refuses", () => {
    const run = { env: {}, signal: new AbortController().signal };

    expect(SignIn.findAt("https://zitadel.example", run)).toBeUndefined();
    expect(() => SignIn.at("https://zitadel.example", run)).toThrow(
      "There is no config directory to keep the sign-in in",
    );
  });
});
