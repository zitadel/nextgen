import { DEFAULT_SERVER } from "@zitadel/config/server";
import { describe, expect, it } from "vitest";

import { cliProjectCreate } from "./cli-hint";

describe("cliProjectCreate", () => {
  it("leaves the server out when it is the CLI's own default", () => {
    expect(cliProjectCreate(DEFAULT_SERVER)).toBe(
      "npx @zitadel/cli@latest project create --origin http://localhost:3000",
    );
  });

  it("names any other server, a local one included", () => {
    expect(cliProjectCreate("http://localhost:8080")).toBe(
      "npx @zitadel/cli@latest project create --origin http://localhost:3000 --server http://localhost:8080",
    );
  });

  it("names the residency last, when one is chosen", () => {
    expect(cliProjectCreate(DEFAULT_SERVER, "us1")).toBe(
      "npx @zitadel/cli@latest project create --origin http://localhost:3000 --residency us1",
    );
  });
});
