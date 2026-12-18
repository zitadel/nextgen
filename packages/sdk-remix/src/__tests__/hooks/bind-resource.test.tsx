/** @jsxImportSource remix/component */
import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import type { Handle } from "remix/component";
import { render } from "remix/component/test";
import { describe, expect } from "vitest";

import { bindResource } from "../../hooks/bind-resource";
import { useSession, type ZitadelRemixHandle } from "../../index";

const PROJECT_ID = "remix-bind";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

function Bound(handle: Handle) {
  const bound = bindResource(handle, "useThing", "session");
  return () => <span>{bound.status}</span>;
}

describe("bindResource()", () => {
  it("shows the store's status after the component is in the DOM", async () => {
    applySession(null);
    await sessionStore().refresh();
    const { $, cleanup } = render(<Bound />);

    await expect.poll(() => $("span")?.textContent).toBe("unauthenticated");
    cleanup();
  });

  it("throws the hook guard when a hook is called without a component", () => {
    expect(() => useSession(undefined as unknown as ZitadelRemixHandle)).toThrow(
      "useSession() must be called in a component's setup",
    );
  });
});
