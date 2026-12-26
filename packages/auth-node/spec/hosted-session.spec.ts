import { createServer } from "node:http";
import type { AddressInfo } from "node:net";

import { ZitadelProjectId } from "../src/identifier/identifiers.ts";
import { ZitadelSecret } from "../src/credential/credential.ts";
import { ZitadelHostedSession } from "../src/session/hosted.ts";
import { application } from "./fixture.ts";

// The session API is not part of the mock server.
async function api(): Promise<{ url: string; close(): void }> {
  const http = createServer((request, response) => {
    const known = request.headers.cookie?.includes("zitadel_session=good") === true;
    response.writeHead(known ? 200 : 401, { "content-type": "application/json" });
    response.end(
      JSON.stringify(known ? { user_id: "ada", session_id: "s1", project_id: "p1" } : {}),
    );
  });
  await new Promise<void>((done) => http.listen(0, "127.0.0.1", done));
  return {
    url: `http://127.0.0.1:${(http.address() as AddressInfo).port}`,
    close: () => void http.close(),
  };
}

describe("a hosted session", () => {
  it("asks the server who the user is", async () => {
    const server = await api();
    const hosted = new ZitadelHostedSession({
      projectId: ZitadelProjectId.from("p1"),
      projectSecret: ZitadelSecret.from("s".repeat(32)),
      fetch,
    });
    await using app = await application(server.url, { sessionSource: hosted });
    app.protect("/orders", app.auth.guards.login());
    const headers = { cookie: "zitadel_session_p1=good" };
    const response = await fetch(`${app.url}/orders`, { headers, redirect: "manual" });
    await expect(response.text()).resolves.toBe("ada");
    server.close();
  });
});
