import { expect, describe, it } from "vitest";

import { FlowDriver } from "../../../src/flow/driver";

describe("FlowDriver", () => {
  it("rotates and clears _zflow_ cookies regardless of Set-Cookie header order", () => {
    const driver = new FlowDriver({
      baseUrl: "http://localhost:8080",
      projectId: "proj_1",
      projectSecret: "sec_1",
      origin: "http://localhost:3000",
    });
    const responseWith = (...cookies: string[]) =>
      new Response("{}", {
        headers: cookies.map((cookie): [string, string] => ["set-cookie", cookie]),
      });

    driver.absorb(responseWith("_zflow_a=1; Path=/", "_zflow_b=2; Path=/", "_zflow_a=; Max-Age=0"));
    driver.absorb(responseWith("_zflow_b=; Max-Age=0"));
    expect(driver.cookieHeader()).toBe("");
  });
});
