import { _resetConfigForTesting } from "@zitadel/api/config";
import { getZitadelConfig } from "@zitadel/sdk-core/config";
import { describeClientEntry } from "@zitadel/server-sdk-contract/client";
import { afterEach, describe, expect, it, vi } from "vitest";

import * as entry from "../client";
import * as components from "../components";

describeClientEntry(entry, {
  configureZitadel:
    "fills an unset release from NEXT_PUBLIC_ZITADEL_RELEASE, which Next.js inlines on the server and in the browser alike",
});

describe("configureZitadel", () => {
  afterEach(() => {
    _resetConfigForTesting();
    vi.unstubAllEnvs();
  });

  it("requests the release NEXT_PUBLIC_ZITADEL_RELEASE names when none is given", () => {
    vi.stubEnv("NEXT_PUBLIC_ZITADEL_RELEASE", "rel_build");

    const project = entry.configureZitadel({ projectId: "proj_1" });

    expect(project.release).toBe("rel_build");
  });

  it("lets a release passed in win over NEXT_PUBLIC_ZITADEL_RELEASE", () => {
    vi.stubEnv("NEXT_PUBLIC_ZITADEL_RELEASE", "rel_build");

    const project = entry.configureZitadel({ projectId: "proj_1", release: "rel_given" });

    expect(project.release).toBe("rel_given");
  });

  it("requests nothing when NEXT_PUBLIC_ZITADEL_RELEASE is empty", () => {
    vi.stubEnv("NEXT_PUBLIC_ZITADEL_RELEASE", "");

    const project = entry.configureZitadel({ projectId: "proj_1" });

    expect(project.release).toBeUndefined();
  });

  it("registers the handle the shared getZitadelConfig returns", () => {
    const project = entry.configureZitadel({ projectId: "proj_1" });

    expect(getZitadelConfig()).toBe(project);
  });

  it("is the same function in the components entry", () => {
    expect(components.configureZitadel).toBe(entry.configureZitadel);
  });
});
