import { describe, expect, it } from "vitest";

import { ZitadelLibError } from "@/lib/lib-error";
import { PM } from "@/lib/pm";
import { InstallError, ReleaseLookupError } from "@/lib/upgrade";

const INSTALL = PM.named("npm").addExact(["@zitadel/api@2.0.0"]);

describe("ReleaseLookupError", () => {
  it("is named, and says only that no release was found", () => {
    const error = new ReleaseLookupError();

    expect([error.name, error.message]).toEqual([
      "ReleaseLookupError",
      "Could not look up the latest Zitadel release",
    ]);
  });
});

describe("InstallError", () => {
  it("carries the install and what the package manager failed with", () => {
    const cause = new Error("exit 1");

    const error = new InstallError(INSTALL, cause);

    expect([error.name, error.command, error.cause]).toEqual(["InstallError", INSTALL, cause]);
  });
});

describe("the upgrade errors' codes and reasons", () => {
  it.each([
    ["ReleaseLookupError", new ReleaseLookupError(), "E_NETWORK", "upgrade-release-lookup-failed"],
    [
      "InstallError",
      new InstallError(INSTALL, new Error("exit 1")),
      "E_VALIDATION",
      "upgrade-install-failed",
    ],
  ] as const)(
    "gives %s the code %s and the reason %s, and is a ZitadelLibError",
    (name, error, code, reason) => {
      expect([error.name, error.code, error.reason]).toEqual([name, code, reason]);
      expect(error).toBeInstanceOf(ZitadelLibError);
    },
  );
});
