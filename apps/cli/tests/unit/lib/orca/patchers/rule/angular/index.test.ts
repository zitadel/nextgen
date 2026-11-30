import { describe, expect, it } from "vitest";

import { ManagedFile } from "@/lib/orca/managed-file";
import { PROXY_CONF_SOURCE, proxyConfEdit } from "@/lib/orca/patchers/rule/angular/templates";

describe("proxyConfEdit", () => {
  it("writes the wrapper that requires zitadel.js when the file is absent", () => {
    expect(proxyConfEdit()(undefined)).toBe(PROXY_CONF_SOURCE);
  });

  it("requires zitadel.js from the wrapper", () => {
    expect(PROXY_CONF_SOURCE).toContain('require("./zitadel.js").zitadelProxy(process.env)');
  });

  it("replaces a managed proxy file", () => {
    expect(proxyConfEdit()(`${ManagedFile.MARKER}\nold\n`)).toBe(PROXY_CONF_SOURCE);
  });

  it("leaves a proxy file the developer wrote", () => {
    expect(proxyConfEdit()("module.exports = {};\n")).toBe("module.exports = {};\n");
  });
});
