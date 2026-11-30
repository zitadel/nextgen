import { describe, expect, it } from "vitest";

import { ZitadelError } from "@/lib/errors";
import { ManagedFile } from "@/lib/orca/managed-file";
import { proxyConfEdit, proxyConfSource } from "@/lib/orca/patchers/rule/angular/templates";
import { thrownBy } from "@tests/helpers/thrown-value";

const SERVER = "https://zitadel.example.com";

describe("proxyConfEdit", () => {
  it("writes the wrapper that requires zitadel.js when the file is absent", () => {
    expect(proxyConfEdit(SERVER)(undefined)).toBe(proxyConfSource(SERVER));
  });

  it("requires zitadel.js with the setup address as the fallback", () => {
    expect(proxyConfSource(SERVER)).toContain(`loadZitadel().zitadelProxy(env, "${SERVER}")`);
  });

  it("reads the env files without writing to the process environment", () => {
    expect(proxyConfSource(SERVER)).not.toContain("process.loadEnvFile");
  });

  it("names the ES module problem when zitadel.js cannot be required", () => {
    expect(proxyConfSource(SERVER)).toContain('package.json must not set "type": "commonjs"');
  });

  it("replaces a managed proxy file", () => {
    expect(proxyConfEdit(SERVER)(`${ManagedFile.MARKER}\nold\n`)).toBe(proxyConfSource(SERVER));
  });

  it("refuses a proxy.conf.cjs the developer wrote", () => {
    const thrown = thrownBy(() => proxyConfEdit(SERVER)("module.exports = {};\n"));

    expect(thrown).toBeInstanceOf(ZitadelError);
    expect(thrown).toMatchObject({ message: expect.stringMatching(/written by the developer/) });
  });

  it("names proxy.conf.local.cjs as the place for the developer's entries", () => {
    const thrown = thrownBy(() => proxyConfEdit(SERVER)("module.exports = {};\n"));

    expect(thrown).toMatchObject({ hint: expect.stringContaining("proxy.conf.local.cjs") });
  });

  it("spreads the developer's proxy.conf.local.cjs after the managed proxy", () => {
    expect(proxyConfSource(SERVER)).toContain("proxy.conf.local.cjs");
    expect(proxyConfSource(SERVER)).toContain(
      `module.exports = { ...loadZitadel().zitadelProxy(env, "${SERVER}"), ...ownEntries };`,
    );
  });

  it("keeps the CRLF line ends of a managed wrapper a Windows checkout gave it", () => {
    const crlf = proxyConfSource(SERVER).replace(/\n/g, "\r\n");

    expect(proxyConfEdit(SERVER)(crlf)).toBe(crlf);
  });
});
