import { describe, expect, it } from "vitest";

import { isNuxtStarterAppVue, rendersNuxtPage } from "@/lib/orca/patchers/rule/nuxt/app-vue";

const STARTER = `<template>
  <div>
    <NuxtRouteAnnouncer />
    <NuxtWelcome />
  </div>
</template>
`;

describe("isNuxtStarterAppVue", () => {
  it("recognises the file nuxt/starter writes", () => {
    expect(isNuxtStarterAppVue(STARTER)).toBe(true);
  });

  it("ignores whitespace and comments, so a re-indented starter still counts", () => {
    expect(
      isNuxtStarterAppVue(
        "<template><div><!-- welcome --><NuxtRouteAnnouncer/><NuxtWelcome/></div></template>",
      ),
    ).toBe(true);
  });

  it.each([
    ["an app that renders its own page", "<template><div><NuxtPage /></div></template>"],
    ["the starter with a stylesheet added", `${STARTER}<style>body { margin: 0; }</style>\n`],
    [
      "the starter without the route announcer",
      "<template>\n  <div>\n    <NuxtWelcome />\n  </div>\n</template>\n",
    ],
    ["an empty file", ""],
  ])("does not treat %s as the starter", (_label, source) => {
    expect(isNuxtStarterAppVue(source)).toBe(false);
  });
});

describe("rendersNuxtPage", () => {
  it.each([
    ["the PascalCase element", "<template><NuxtPage /></template>"],
    ["the kebab-case element", "<template><nuxt-page></nuxt-page></template>"],
    ["an element with attributes", '<template><NuxtPage :keepalive="true" /></template>'],
  ])("finds %s", (_label, source) => {
    expect(rendersNuxtPage(source)).toBe(true);
  });

  it.each([
    ["a file with no page router", STARTER],
    ["a commented-out page router", "<template><!-- <NuxtPage /> --><div /></template>"],
    ["an element that only shares the prefix", "<template><NuxtPageHeader /></template>"],
  ])("does not find a page router in %s", (_label, source) => {
    expect(rendersNuxtPage(source)).toBe(false);
  });
});
