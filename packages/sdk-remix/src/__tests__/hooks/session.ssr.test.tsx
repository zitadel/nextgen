/** @jsxImportSource remix/component */
import { configureZitadel } from "@zitadel/sdk-core/config";
import type { Handle } from "remix/component";
import { renderToString } from "remix/component/server";
import { describe, expect, it } from "vitest";

import { useSession, useUser } from "../../index";

configureZitadel({ projectId: "remix-session-ssr", proxyPath: "/__nextgen" });

function Status(handle: Handle) {
  const session = useSession(handle);
  return () => <span>{session.status}</span>;
}

function UserStatus(handle: Handle) {
  const user = useUser(handle);
  return () => <span>{user.status}</span>;
}

describe("useSession() on the server", () => {
  it("renders the loading status and reads nothing", async () => {
    expect(await renderToString(<Status />)).toContain("loading");
  });
});

describe("useUser() on the server", () => {
  it("renders the loading status", async () => {
    expect(await renderToString(<UserStatus />)).toContain("loading");
  });
});
