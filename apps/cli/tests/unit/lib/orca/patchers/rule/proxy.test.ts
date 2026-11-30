import { describe, expect, it } from "vitest";

import { ManagedFile } from "@/lib/orca/managed-file";
import { PROXY_FILE, managedCopyOp } from "@/lib/orca/patchers/rule/proxy";

/** The copy op for zitadel.js, with the transform and verify its doctor check reads. */
function copyOp() {
  const op = managedCopyOp(PROXY_FILE);
  if (op.kind !== "edit" || op.verify === undefined) {
    throw new Error("the copy must be an edit that carries a verify");
  }
  return { ...op, verify: op.verify };
}

/** The text the CLI ships for zitadel.js. */
function shipped(): string {
  return copyOp().edit(undefined);
}

describe("managedCopyOp", () => {
  it("is a managed, overwriting copy that is infrastructure wiring", () => {
    expect(managedCopyOp(PROXY_FILE)).toMatchObject({
      kind: "edit",
      path: PROXY_FILE,
      managed: true,
      overwrites: true,
      wiring: "infrastructure",
    });
  });

  it("reads the copy the CLI ships as applied", () => {
    expect(copyOp().verify(shipped())).toBe("applied");
  });

  it("reads the shipped copy with CRLF line ends, as a Windows checkout gives it, as applied", () => {
    expect(copyOp().verify(shipped().replace(/\n/g, "\r\n"))).toBe("applied");
  });

  it("reads an older CLI's managed copy as outdated, so doctor --fix replaces it", () => {
    expect(copyOp().verify(`${ManagedFile.MARKER}\nold();\n`)).toEqual({
      outdated: expect.stringContaining("older CLI"),
    });
  });

  it("reads a file the CLI did not write as detached, so it is never taken for the proxy", () => {
    expect(copyOp().verify("export const helper = 1;\n")).toBe("detached");
  });

  it("starts the shipped copy with the managed marker", () => {
    expect(shipped().startsWith(`${ManagedFile.MARKER}\n`)).toBe(true);
  });
});
