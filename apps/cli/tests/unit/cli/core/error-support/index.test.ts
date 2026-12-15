import { describe, expect, it } from "vitest";

import { wordedError } from "@/cli/core/error-support";
import { NO_ADVICE_WORDINGS } from "@/cli/core/error-support/no-advice";
import { UnavailableError } from "@/lib/backend";
import { ZitadelError } from "@/lib/errors";
import { GitDidNotStartError, RepositoryError } from "@/lib/git/errors";
import { PM } from "@/lib/pm";
import { InstallError, ReleaseLookupError } from "@/lib/upgrade/errors";
import { WizardDefinitionError } from "@/lib/wizard";

describe("wordedError", () => {
  it("advises a backend failure that was unreachable as a ZitadelError", () => {
    const failure = wordedError(
      new UnavailableError("GET failed", { why: "unreachable" }),
      "/work",
    );

    expect(failure).toBeInstanceOf(ZitadelError);
    expect(failure).toMatchObject({
      code: "E_NETWORK",
      hint: expect.stringContaining("Check your connection"),
    });
  });
});

describe("the reasons with no advice", () => {
  it.each([
    ["a git failure", new RepositoryError("why").reason],
    ["a git that did not start", new GitDidNotStartError("why").reason],
    ["a release lookup", new ReleaseLookupError().reason],
    [
      "an install",
      new InstallError(PM.named("npm").addExact(["@zitadel/api@2.0.0"]), new Error("exit 1"))
        .reason,
    ],
    ["a wizard definition", new WizardDefinitionError("why").reason],
  ] as const)("words the reason of %s", (_label, reason) => {
    expect(Object.keys(NO_ADVICE_WORDINGS)).toContain(reason);
  });
});
