import { afterEach, describe, expect, it, vi } from "vitest";

import { SignInError } from "@/lib/sign-in";
import { signInRequest } from "@/lib/sign-in/http";
import { rejectionOf } from "@tests/helpers/thrown-value";

describe("signInRequest over plain HTTP", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("refuses to send a sign-in request to a server off this machine, sending nothing", async () => {
    vi.stubEnv("ZITADEL_ALLOW_INSECURE_HTTP", "");
    const sent = vi.spyOn(globalThis, "fetch");

    const refusal = await rejectionOf(() => {
      return signInRequest(
        "http://zitadel.example:8080/oauth/token",
        { method: "POST", body: "grant_type=refresh_token&refresh_token=refresh_1" },
        new AbortController().signal,
      );
    });

    expect(refusal).toBeInstanceOf(SignInError);
    expect(refusal).toMatchObject({
      code: "E_VALIDATION",
      reason: "sign-in-insecure-transport",
      message: "A sign-in is not sent to http://zitadel.example:8080 over plain HTTP",
    });
    expect(sent).not.toHaveBeenCalled();
  });
});
