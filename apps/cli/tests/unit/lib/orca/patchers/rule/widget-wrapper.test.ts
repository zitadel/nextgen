import { describe, expect, it } from "vitest";

import { Folder } from "@/lib/folder";

const RULE_DIR = new Folder(`${process.cwd()}/src/lib/orca/patchers/rule`);

const FULL_VIEWPORT_WRAPPER = /position:\s*"?fixed"?[\s\S]*?color-?[sS]cheme/g;

const CENTERED = /align-?[iI]tems:\s*"?center/;

describe("the full-viewport wrapper around a login widget", () => {
  it.each([
    "angular",
    "qwik",
    "qwik-router",
    "react",
    "solid",
    "solid-start",
    "svelte",
    "sveltekit",
    "tanstack-start",
    "vue",
  ])("centers the widget in the %s templates", async (framework) => {
    const source = (await RULE_DIR.readIfExists(`${framework}/templates.ts`)) ?? "";
    const wrappers = source.match(FULL_VIEWPORT_WRAPPER) ?? [];

    expect(wrappers.length).toBeGreaterThan(0);
    expect(wrappers.filter((wrapper) => !CENTERED.test(wrapper))).toEqual([]);
  });

  it("gives each Angular component host the width the widget fills", async () => {
    const source = (await RULE_DIR.readIfExists("angular/templates.ts")) ?? "";
    const hosts = source.match(/<zitadel-auth-(?:login|session)\n[\s\S]*?><\/zitadel-auth-/g) ?? [];

    expect(hosts).toHaveLength(3);
    expect(hosts.filter((host) => !host.includes("display:block;width:100%"))).toEqual([]);
  });
});
