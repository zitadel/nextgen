import { configureZitadel } from "@zitadel/sdk-core/config";
import { renderToString } from "solid-js/web";
import { describe, expect, it } from "vitest";

import { createUser } from "../../index";

configureZitadel({ projectId: "solid-user-ssr", proxyPath: "/__nextgen" });

function Status() {
  const user = createUser();
  return <span>{user.status}</span>;
}

describe("createUser()", () => {
  it("renders the loading status on the server", () => {
    expect(renderToString(() => <Status />)).toContain("loading");
  });
});
