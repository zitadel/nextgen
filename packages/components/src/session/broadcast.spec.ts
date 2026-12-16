import { execFile } from "node:child_process";
import { join } from "node:path";
import { promisify } from "node:util";

import { describe, expect, it } from "vitest";

import { SessionBroadcast } from "./broadcast.js";

describe("SessionBroadcast", () => {
  it("lets a Node process with a DOM shim exit once it has imported the module", async () => {
    const script = `globalThis.document = {}; await import(${JSON.stringify(
      join(process.cwd(), "src/session/broadcast.ts"),
    )});`;

    const run = promisify(execFile)(process.execPath, ["--input-type=module", "-e", script], {
      timeout: 10_000,
    });

    await expect(run).resolves.toBeDefined();
  });

  it("shares one broadcast per page", () => {
    expect(SessionBroadcast.shared()).toBe(SessionBroadcast.shared());
  });

  it("makes a new shared broadcast once the shared one is closed", () => {
    const first = SessionBroadcast.shared();
    first?.close();

    const second = SessionBroadcast.shared();

    expect(second).not.toBe(first);
    expect(() => {
      second?.announce("signed-in");
    }).not.toThrow();
  });
});
