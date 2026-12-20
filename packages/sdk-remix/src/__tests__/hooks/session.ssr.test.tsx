/** @jsxImportSource remix/component */
import { configureZitadel } from "@zitadel/sdk-core/config";
import type { Handle } from "remix/component";
import { renderToString } from "remix/component/server";
import { describe, expect, it } from "vitest";

import { useSession } from "../../components";

configureZitadel({ projectId: "remix-session-ssr", proxyPath: "/__nextgen" });

function Status(handle: Handle) {
  const session = useSession(handle);
  return () => <span>{session.status}</span>;
}

describe("useSession()", () => {
  it("renders the loading status on the server", async () => {
    expect(await renderToString(<Status />)).toContain("loading");
  });
});
