import { configureZitadel } from "@zitadel/sdk-core/config";
import { renderToString } from "solid-js/web";
import { describe, expect, it } from "vitest";

import { createSession } from "../../index";

configureZitadel({ projectId: "solid-session-ssr", proxyPath: "/__nextgen" });

function Status() {
  const session = createSession();
  return <span>{session.status}</span>;
}

describe("createSession()", () => {
  it("renders the loading status on the server", () => {
    expect(renderToString(() => <Status />)).toContain("loading");
  });
});
