import { describe, expect, it } from "vitest";

import { closeServerBuilds, recordServerBuild } from "./server-build.mjs";

describe("closeServerBuilds", () => {
  it("closes every recorded server", async () => {
    const closed: string[] = [];
    recordServerBuild({ close: async () => void closed.push("first") });
    recordServerBuild({ close: async () => void closed.push("second") });

    await closeServerBuilds();

    expect(closed.sort()).toEqual(["first", "second"]);
  });

  it("closes the rest when one server refuses, and keeps that one for a later call", async () => {
    const closed: string[] = [];
    let refusals = 0;
    const stubborn = {
      close: async () => {
        refusals += 1;
        if (refusals === 1) {
          throw new Error("already shut down");
        }
        closed.push("stubborn");
      },
    };
    recordServerBuild(stubborn);
    recordServerBuild({
      close: async () => {
        closed.push("willing");
      },
    });
    await expect(closeServerBuilds()).resolves.toBeUndefined();

    expect(closed).toEqual(["willing"]);

    await closeServerBuilds();

    expect(closed.sort()).toEqual(["stubborn", "willing"]);
  });

  it("forgets what it closed, so a second call does nothing", async () => {
    let closes = 0;
    recordServerBuild({
      close: async () => {
        closes += 1;
      },
    });

    await closeServerBuilds();
    await closeServerBuilds();

    expect(closes).toBe(1);
  });
});
