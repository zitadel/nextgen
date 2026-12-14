import { render } from "lit";
import { describe, expect, it } from "vitest";

import { MY_TABS, type MyTabProps } from "./registry.js";

/**
 * The props a page hands its tabs when the page has no language set.
 */
const UNSET_PROPS: MyTabProps = {
  project: undefined,
  projectId: "",
  proxyPath: "",
  url: "",
  publishableKey: "",
  theme: "",
  lang: "",
  locales: undefined,
  signInUrl: "",
};

describe("the embedded tabs of the account page", () => {
  it("does not write an empty lang attribute on an embedded section", () => {
    const host = document.createElement("div");
    const details = MY_TABS.find((tab) => tab.id === "details");
    render(details?.render(UNSET_PROPS), host);

    expect(host.firstElementChild?.hasAttribute("lang")).toBe(false);
  });
});
