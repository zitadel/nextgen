import { describe, expect, it } from "vitest";

import { wordedError } from "@/cli/core/error-support";

const errnoError = (code: string) => {
  return Object.assign(new Error(`operation failed (${code})`), { code });
};

describe("the CLI's advice on a file operation failure", () => {
  it.each([
    ["EACCES", "Check file permissions or run with the right user."],
    ["EPERM", "Check file permissions or run with the right user."],
    ["EEXIST", "A file already exists. Use --force to overwrite or remove it first."],
    ["ENOENT", "A required file or directory is missing."],
    [
      "ELINK",
      "Replace the link the message names with a real file or folder inside the project, then run the command again.",
    ],
    [
      "ELOOP",
      "Replace one of the links the message names with a real file or folder, then run the command again.",
    ],
    [
      "EALIAS",
      "Use the file's full name, with no trailing dot or space, no `:` and no short form such as `ZITADE~1`.",
    ],
    ["EOUTSIDE", "Name a path inside the project; the CLI does not read or write outside it."],
  ])("advises on %s", (code, hint) => {
    expect(wordedError(errnoError(code), "/work")).toMatchObject({ hint });
  });

  it("returns an errno code it has no advice for unchanged", () => {
    const error = errnoError("EIO");

    expect(wordedError(error, "/work")).toBe(error);
  });
});
