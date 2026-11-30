import { describe, expect, it } from "vitest";

import { closeServerBuilds, recordServerBuild } from "./server-build.mjs";

/**
 * A stub of the one method the record needs, so a test can say what closing does without a Vite
 * server. Each test drains the record first, because it is shared by every copy of the module in
 * the process.
 */
function closer(close: () => Promise<void>): { close: () => Promise<void> } {
  return { close };
}

describe("closeServerBuilds", () => {
  it("closes every recorded server", async () => {
    await closeServerBuilds();
    const closed: string[] = [];
    recordServerBuild(
      closer(async () => {
        closed.push("first");
      }),
    );
    recordServerBuild(
      closer(async () => {
        closed.push("second");
      }),
    );

    await closeServerBuilds();

    expect(closed).toEqual(expect.arrayContaining(["first", "second"]));
  });

  it("closes the rest when one server refuses, and keeps that one for a later call", async () => {
    await closeServerBuilds();
    const closed: string[] = [];
    let refusals = 0;
    recordServerBuild(
      closer(async () => {
        refusals += 1;
        if (refusals === 1) {
          throw new Error("already shut down");
        }
        closed.push("stubborn");
      }),
    );
    recordServerBuild(
      closer(async () => {
        closed.push("willing");
      }),
    );

    await expect(closeServerBuilds()).resolves.toBeUndefined();

    expect(closed).toEqual(["willing"]);

    await closeServerBuilds();

    expect(closed).toEqual(["willing", "stubborn"]);
  });

  it("forgets what it closed, so a second call does nothing", async () => {
    await closeServerBuilds();
    let closes = 0;
    recordServerBuild(
      closer(async () => {
        closes += 1;
      }),
    );

    await closeServerBuilds();
    await closeServerBuilds();

    expect(closes).toBe(1);
  });

  it("closes a server a command opened while an earlier close was still running", async () => {
    await closeServerBuilds();
    const closed: string[] = [];
    let late = false;
    recordServerBuild(
      closer(async () => {
        if (!late) {
          late = true;
          recordServerBuild(
            closer(async () => {
              closed.push("late");
            }),
          );
        }
        closed.push("early");
      }),
    );

    await closeServerBuilds();

    expect(closed).toEqual(["early", "late"]);
  });
});
