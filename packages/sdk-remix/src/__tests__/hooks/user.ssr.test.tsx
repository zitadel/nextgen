/** @jsxImportSource remix/component */
import { configureZitadel } from "@zitadel/sdk-core/config";
import type { Handle } from "remix/component";
import { renderToString } from "remix/component/server";
import { describe, expect, it } from "vitest";

import { useUser } from "../../components";

configureZitadel({ projectId: "remix-user-ssr", proxyPath: "/__nextgen" });

function Status(handle: Handle) {
  const user = useUser(handle);
  return () => <span>{user.status}</span>;
}

describe("useUser()", () => {
  it("renders the loading status on the server", async () => {
    expect(await renderToString(<Status />)).toContain("loading");
  });
});
